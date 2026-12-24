package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

type Progress struct {
	Stage   string  `json:"stage"`
	Percent float64 `json:"percent"`
	Speed   float64 `json:"speed"`
}

type Report func(Progress)

func number(s string) float64 {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0
	}
	return n
}

func (o Option) streams() []string {
	if o.Video == "" {
		return []string{o.audioID}
	}
	if o.videoID == o.audioID {
		return []string{o.videoID}
	}
	return []string{o.videoID, o.audioID}
}

func (t Tools) fetch(ctx context.Context, dir string, raw []byte, o Option, report Report) ([]string, error) {
	ids := o.streams()
	progress := map[string]float64{}
	share := 0.9
	if o.EncodeVideo {
		share = 0.4
	} else if o.EncodeAudio {
		share = 0.75
	}
	output := &lineWriter{line: func(s string) {
		parts := strings.Fields(s)
		if len(parts) != 6 || parts[0] != "DL" {
			return
		}
		id := parts[1]
		total := number(parts[3])
		if total == 0 {
			total = number(parts[4])
		}
		if total > 0 {
			progress[id] = max(progress[id], min(1, number(parts[2])/total))
		}
		p := 0.0
		for _, stream := range ids {
			p += progress[stream] / float64(len(ids))
		}
		report(Progress{"다운로드 중", 100 * share * p, number(parts[5])})
	}}
	// Use separate exact format IDs, then map the streams ourselves. Passing
	// the metadata over stdin avoids writing signed source URLs to disk.
	args := append(t.common(),
		"--load-info-json", "-", "--no-simulate", "--no-overwrites", "--no-mtime",
		"--abort-on-unavailable-fragments", "--fixup", "never", "--newline", "--progress", "--progress-delta", "0.25",
		"--progress-template", "download:DL %(info.format_id)s %(progress.downloaded_bytes)s %(progress.total_bytes)s %(progress.total_bytes_estimate)s %(progress.speed)s",
		"--format", strings.Join(ids, ","), "--output", "stream-%(format_id)s.%(ext)s")
	report(Progress{"다운로드 중", 0, 0})
	if err := run(ctx, dir, t.ytdlp(), args, bytes.NewReader(raw), output, "다운로드에 실패했습니다. 연결을 확인하고 다시 시도해 주세요."); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("임시 폴더를 읽을 수 없습니다.")
	}
	var files []string
	for _, id := range ids {
		found := ""
		for _, e := range entries {
			name := e.Name()
			ext := filepath.Ext(name)
			if strings.TrimSuffix(name, ext) == "stream-"+id && e.Type().IsRegular() && ext != ".part" && ext != ".ytdl" {
				found = name
				break
			}
		}
		if found == "" {
			return nil, errors.New("선택한 트랙을 받지 못했습니다. 다른 형식을 선택해 주세요.")
		}
		files = append(files, found)
	}
	return files, nil
}

func ffmpegArgs(o Option, files []string, output string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-n", "-nostats", "-progress", "pipe:1"}
	for _, f := range files {
		args = append(args, "-i", f)
	}
	if o.Video != "" {
		args = append(args, "-map", "0:v:0")
		switch {
		case !o.EncodeVideo:
			args = append(args, "-c:v", "copy")
		case o.Video == "H.264":
			args = append(args, "-c:v", "libx264", "-threads", "2", "-preset", "veryfast", "-crf", "19", "-pix_fmt", "yuv420p")
		case o.Video == "H.265":
			args = append(args, "-c:v", "libx265", "-threads", "2", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p", "-x265-params", "log-level=error:pools=2:frame-threads=2")
		}
		if o.Video == "H.265" && o.Ext == "mp4" {
			args = append(args, "-tag:v", "hvc1")
		}
	} else {
		args = append(args, "-vn")
	}
	args = append(args, "-map", fmt.Sprintf("%d:a:0", len(files)-1), "-map_metadata", "-1", "-map_chapters", "-1")
	if !o.EncodeAudio {
		args = append(args, "-c:a", "copy")
	} else {
		encoder := map[string]string{"MP3": "libmp3lame", "AAC": "aac", "Opus": "libopus", "FLAC": "flac", "WAV": "pcm_s16le"}[o.Audio]
		args = append(args, "-c:a", encoder)
		rate := o.kbps
		if o.Video != "" {
			rate = 192
		}
		if rate > 0 {
			args = append(args, "-ac", "2", "-b:a", fmt.Sprintf("%dk", rate))
		}
	}
	if o.Ext == "mp4" || o.Ext == "m4a" {
		args = append(args, "-movflags", "+faststart")
	}
	if o.Ext == "wav" {
		args = append(args, "-rf64", "auto")
	}
	return append(args, output)
}

func (t Tools) verify(ctx context.Context, dir, path string, o Option) error {
	args := []string{"-v", "error", "-show_entries", "stream=codec_type,codec_name", "-of", "json", path}
	var out bytes.Buffer
	err := run(ctx, dir, t.FFprobe, args, nil, &out, "저장한 파일을 읽을 수 없습니다.")
	if err != nil {
		return err
	}
	var result struct {
		Streams []struct {
			Type string `json:"codec_type"`
			Name string `json:"codec_name"`
		} `json:"streams"`
	}
	var video, audio string
	if json.Unmarshal(out.Bytes(), &result) == nil {
		for _, s := range result.Streams {
			if s.Type == "video" {
				video = s.Name
			}
			if s.Type == "audio" {
				audio = s.Name
			}
		}
	}
	expected := map[string]string{"H.264": "h264", "H.265": "hevc", "VP9": "vp9", "AV1": "av1", "MP3": "mp3", "AAC": "aac", "Opus": "opus", "FLAC": "flac", "WAV": "pcm_s16le"}
	if audio != expected[o.Audio] || video != expected[o.Video] {
		return errors.New("결과 파일의 코덱이 선택한 형식과 다릅니다. 다른 형식을 시도해 주세요.")
	}
	return nil
}

func (t Tools) Save(ctx context.Context, folder string, m *Media, index int, report Report) (string, error) {
	if m == nil || index < 0 || index >= len(m.Options) {
		return "", errors.New("링크와 저장 형식을 다시 확인해 주세요.")
	}
	o := m.Options[index]
	dir, err := os.MkdirTemp(folder, ".damda-")
	if err != nil {
		return "", errors.New("저장 폴더를 사용할 수 없습니다. 다른 폴더를 선택해 주세요.")
	}
	defer func() {
		// Allow a cancelled subprocess to close its remaining handles.
		for i := 0; i < 4; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	files, err := t.fetch(ctx, dir, m.raw, o, report)
	if err != nil {
		return "", err
	}
	stage, base := "파일 정리 중", 90.0
	if o.EncodeVideo {
		stage, base = "영상 변환 중", 40
	} else if o.EncodeAudio {
		stage, base = "오디오 변환 중", 75
	}
	report(Progress{stage, base, 0})
	output := &lineWriter{line: func(line string) {
		if rest, ok := strings.CutPrefix(line, "out_time_us="); ok && m.Duration > 0 {
			p := min(1, number(rest)/1e6/m.Duration)
			report(Progress{stage, base + (99-base)*p, 0})
		}
	}}
	result := "output." + o.Ext
	err = run(ctx, dir, t.FFmpeg, ffmpegArgs(o, files, result), nil, output, "파일 변환에 실패했습니다. 다른 코덱을 선택해 주세요.")
	if err != nil {
		return "", err
	}
	report(Progress{"파일 확인 중", 99, 0})
	if err := t.verify(ctx, dir, result, o); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	name, err := saveUnique(filepath.Join(dir, result), folder, m.Title, o.Ext)
	if err != nil {
		return "", err
	}
	report(Progress{"저장 완료", 100, 0})
	return name, nil
}

var deviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])([ .]|$)`)

func safeName(title string, limit int) string {
	name := strings.Map(func(c rune) rune {
		if strings.ContainsRune("<>:\"/\\|?*", c) || unicode.IsControl(c) || unicode.In(c, unicode.Cf) {
			return '_'
		}
		return c
	}, title)
	name = strings.Trim(name, " .")
	if name == "" {
		name = "YouTube"
	}
	if deviceName.MatchString(name) {
		name = "_" + name
	}
	var units int
	for index, c := range name {
		units += utf16.RuneLen(c)
		if units > limit || index >= 195 {
			name = name[:index]
			break
		}
	}
	return strings.TrimRight(name, " .")
}

func saveUnique(src, folder, title, ext string) (string, error) {
	budget := min(150, 240-len(utf16.Encode([]rune(folder))))
	if budget < 8 {
		return "", errors.New("저장 경로가 너무 깁니다. 더 짧은 경로를 선택해 주세요.")
	}
	base := safeName(title, budget)
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name += fmt.Sprintf(" (%d)", n)
		}
		name += "." + ext
		err := publish(src, filepath.Join(folder, name))
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", errors.New("파일을 저장할 수 없습니다. 폴더 권한을 확인해 주세요.")
		}
	}
}
