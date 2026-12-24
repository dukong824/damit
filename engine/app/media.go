// Package app builds a catalog from yt-dlp and saves exactly one selected item.
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	videoID  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	formatID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,100}$`)
	errURL   = errors.New("YouTube 영상 링크를 확인해 주세요.")
)

func CanonicalURL(input string) (string, error) {
	s := strings.TrimSpace(input)
	if len(s) > 4096 {
		return "", errURL
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Port() != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errURL
	}
	path := strings.Split(strings.Trim(u.Path, "/"), "/")
	var id string
	switch strings.ToLower(u.Host) {
	case "www.youtu.be", "youtu.be":
		if len(path) == 1 {
			id = path[0]
		}
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtube-nocookie.com", "www.youtube-nocookie.com":
		if len(path) == 1 && path[0] == "watch" {
			id = u.Query().Get("v")
		} else if len(path) == 2 && slices.Contains([]string{"shorts", "live", "embed", "v"}, path[0]) {
			id = path[1]
		}
	}
	if !videoID.MatchString(id) {
		return "", errURL
	}
	return "https://www.youtube.com/watch?v=" + id, nil
}

// The only values sent back by the UI are a video ID and a catalog index.
// The source identifiers and all FFmpeg arguments stay in this package.
type Media struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Channel  string   `json:"channel"`
	Duration float64  `json:"duration"`
	Options  []Option `json:"options"`
	raw      []byte
}

type Option struct {
	Quality          string `json:"quality"`
	Video            string `json:"video"`
	Audio            string `json:"audio"`
	Rate             string `json:"rate"`
	Ext              string `json:"ext"`
	Size             int64  `json:"size"` // approximate output size if known
	EncodeVideo      bool   `json:"encodeVideo"`
	EncodeAudio      bool   `json:"encodeAudio"`
	videoID, audioID string
	kbps             int
}

type metadata struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Channel    string  `json:"channel"`
	Uploader   string  `json:"uploader"`
	Duration   float64 `json:"duration"`
	LiveStatus string  `json:"live_status"`
	IsLive     bool    `json:"is_live"`
	Formats    []track `json:"formats"`
}

type track struct {
	ID                 string  `json:"format_id"`
	Video              string  `json:"vcodec"`
	Audio              string  `json:"acodec"`
	DRM                any     `json:"has_drm"`
	Note               string  `json:"format_note"`
	DynamicRange       string  `json:"dynamic_range"`
	Width              int     `json:"width"`
	Height             int     `json:"height"`
	FPS                float64 `json:"fps"`
	Bitrate            float64 `json:"tbr"`
	AudioRate          float64 `json:"abr"`
	Bytes              float64 `json:"filesize"`
	Estimate           float64 `json:"filesize_approx"`
	LanguagePreference float64 `json:"language_preference"`
}

func videoName(v string) string {
	switch {
	case strings.HasPrefix(v, "avc"), v == "h264":
		return "H.264"
	case strings.HasPrefix(v, "vp9"), strings.HasPrefix(v, "vp09"):
		return "VP9"
	case strings.HasPrefix(v, "av01"), v == "av1":
		return "AV1"
	case strings.HasPrefix(v, "hev"), strings.HasPrefix(v, "hvc"):
		return "H.265"
	}
	return ""
}

func audioName(a string) string {
	switch {
	case strings.HasPrefix(a, "mp4a"), a == "aac":
		return "AAC"
	case strings.HasPrefix(a, "opus"):
		return "Opus"
	}
	return ""
}

func (f track) size(seconds float64) int64 {
	if f.Bytes > 0 {
		return int64(f.Bytes)
	}
	if f.Estimate > 0 {
		return int64(f.Estimate)
	}
	return int64(f.Bitrate * 125 * seconds)
}

func (f track) resolution() int {
	if f.Width > 0 && f.Width < f.Height {
		return f.Width
	}
	return f.Height
}

func (f track) hdr() bool {
	return strings.HasPrefix(f.DynamicRange, "HDR") || f.DynamicRange == "HLG" || strings.Contains(f.Note, "HDR")
}

func (f track) quality() string {
	q := fmt.Sprintf("%dp", f.resolution())
	if f.FPS > 30.1 {
		q += strconv.Itoa(int(math.Round(f.FPS)))
	}
	if f.hdr() {
		q += " HDR"
	}
	return q
}

func (f track) rate() int {
	if f.AudioRate > 0 {
		return int(math.Round(f.AudioRate))
	}
	if f.Video == "" {
		return int(math.Round(f.Bitrate))
	}
	return 0
}

func parseMedia(raw []byte, canonical string) (*Media, error) {
	var meta metadata
	if err := json.Unmarshal(raw, &meta); err != nil || !videoID.MatchString(meta.ID) || !strings.HasSuffix(canonical, "="+meta.ID) {
		return nil, errors.New("영상 정보를 읽지 못했습니다. 링크를 다시 확인해 주세요.")
	}
	if meta.IsLive || meta.LiveStatus == "is_live" || meta.LiveStatus == "is_upcoming" {
		return nil, errors.New("진행 중이거나 예정된 라이브 방송은 저장할 수 없습니다.")
	}
	m := &Media{ID: meta.ID, Title: meta.Title, Channel: meta.Channel, Duration: meta.Duration, raw: raw}
	if m.Title == "" {
		m.Title = m.ID
	}
	if m.Channel == "" {
		m.Channel = meta.Uploader
	}
	var videos, audios []track
	for _, f := range meta.Formats {
		if !formatID.MatchString(f.ID) || (f.DRM != nil && f.DRM != false) {
			continue
		}
		f.Video, f.Audio = videoName(f.Video), audioName(f.Audio)
		if f.Video != "" && f.resolution() > 0 {
			videos = append(videos, f)
		}
		if f.Audio != "" {
			audios = append(audios, f)
		}
	}
	if len(audios) == 0 {
		return nil, errors.New("저장할 수 있는 오디오 트랙이 없습니다. 다른 영상을 선택해 주세요.")
	}

	// Prefer a separate track in the video's original language to a dubbed
	// version, including when the latter has a higher bitrate.
	slices.SortStableFunc(audios, func(a, b track) int {
		if a.LanguagePreference != b.LanguagePreference {
			if a.LanguagePreference > b.LanguagePreference {
				return -1
			}
			return 1
		}
		if (a.Video == "") != (b.Video == "") {
			if a.Video == "" {
				return -1
			}
			return 1
		}
		return b.rate() - a.rate()
	})
	best := audios[0]
	native := make(map[string]track)
	for _, a := range audios {
		if a.LanguagePreference == best.LanguagePreference && native[a.Audio].ID == "" {
			native[a.Audio] = a
		}
	}

	slices.SortStableFunc(videos, func(a, b track) int {
		if a.resolution() != b.resolution() {
			return b.resolution() - a.resolution()
		}
		if a.hdr() != b.hdr() {
			if a.hdr() {
				return 1
			}
			return -1
		}
		if a.FPS != b.FPS {
			if a.FPS > b.FPS {
				return -1
			}
			return 1
		}
		if (a.Audio == "") != (b.Audio == "") {
			if a.Audio == "" {
				return -1
			}
			return 1
		}
		if a.Bitrate > b.Bitrate {
			return -1
		}
		if a.Bitrate < b.Bitrate {
			return 1
		}
		return 0
	})
	var qualities []string
	groups := make(map[string]map[string]track)
	for _, v := range videos {
		q := v.quality()
		if groups[q] == nil {
			qualities = append(qualities, q)
			groups[q] = map[string]track{"": v}
		}
		if groups[q][v.Video].ID == "" {
			groups[q][v.Video] = v
		}
	}
	for _, q := range qualities {
		sources := groups[q]
		// Place native codecs before conversion options. Do not silently
		// tone-map HDR to SDR or upscale missing resolutions.
		for _, transcode := range []bool{false, true} {
			for _, vc := range []string{"H.264", "VP9", "AV1", "H.265"} {
				v := sources[vc]
				if (v.ID == "") != transcode {
					continue
				}
				if transcode {
					v = sources[""]
					if v.hdr() || (vc != "H.264" && vc != "H.265") {
						continue
					}
				}
				codecs := []string{"AAC", "Opus"}
				if vc == "VP9" || (vc == "AV1" && native["AAC"].ID == "") {
					slices.Reverse(codecs)
				}
				for _, ac := range codecs {
					a := native[ac]
					if a.ID == "" {
						a = best
					}
					o := Option{Quality: q, Video: vc, Audio: ac, Ext: container(vc, ac), videoID: v.ID, audioID: a.ID, EncodeVideo: transcode, EncodeAudio: a.Audio != ac}
					if !transcode && !o.EncodeAudio && v.size(m.Duration) > 0 {
						if a.ID == v.ID {
							o.Size = v.size(m.Duration)
						} else if a.size(m.Duration) > 0 && a.Video == "" {
							o.Size = v.size(m.Duration) + a.size(m.Duration)
						}
					}
					m.Options = append(m.Options, o)
				}
			}
		}
	}
	m.Options = append(m.Options, audioOptions(best, native, m.Duration)...)
	return m, nil
}

func container(video, audio string) string {
	if audio == "Opus" && (video == "VP9" || video == "AV1") {
		return "webm"
	}
	if audio == "AAC" && video != "VP9" {
		return "mp4"
	}
	return "mkv"
}

func audioOptions(best track, native map[string]track, seconds float64) []Option {
	var options []Option
	for _, codec := range []string{"MP3", "AAC", "Opus", "FLAC", "WAV"} {
		ext := strings.ToLower(codec)
		if codec == "AAC" {
			ext = "m4a"
		}
		if a := native[codec]; a.ID != "" {
			label := "원본 유지"
			if a.rate() > 0 {
				label = fmt.Sprintf("원본 · %d kbps", a.rate())
			}
			size := a.size(seconds)
			if a.Video != "" {
				size = int64(float64(a.rate()) * seconds * 125)
			}
			options = append(options, Option{Audio: codec, Ext: ext, Rate: label, Size: size, audioID: a.ID})
		}
		rates := []int{192, 320, 256, 160, 128, 96}
		if codec == "Opus" {
			rates = []int{160, 256, 192, 128, 96}
		}
		if codec == "FLAC" || codec == "WAV" {
			rates = []int{0}
		}
		for _, rate := range rates {
			label := fmt.Sprintf("%d kbps", rate)
			if rate == 0 {
				label = "무손실 변환"
			}
			options = append(options, Option{Audio: codec, Ext: ext, Rate: label, Size: int64(float64(rate) * seconds * 125),
				audioID: best.ID, EncodeAudio: true, kbps: rate})
		}
	}
	return options
}

// Defaults lets the user choose an audio preset before pasting a link.
func Defaults() []Option {
	return audioOptions(track{}, nil, 0)
}
