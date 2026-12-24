package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const link = "https://www.youtube.com/watch?v=0123456789_"

func TestLinks(t *testing.T) {
	for _, s := range []string{link, "youtu.be/0123456789_?si=test", "https://m.youtube.com/shorts/0123456789_",
		"http://music.youtube.com/watch?list=test&v=0123456789_#fragment", "https://www.youtube-nocookie.com/embed/0123456789_"} {
		if got, err := CanonicalURL(s); got != link || err != nil {
			t.Fatal(s, got, err)
		}
	}
	for _, s := range []string{"--exec", "ftp://youtu.be/0123456789_", "https://youtube.com@foo.com/watch?v=0123456789_",
		"https://youtube.com.example.org/watch?v=0123456789_", "youtube.com/playlist?list=abc", "https://youtu.be/0123456789__/test"} {
		if _, err := CanonicalURL(s); err == nil {
			t.Fatal(s)
		}
	}
}

func TestCatalog(t *testing.T) {
	raw := []byte(`{"id":"0123456789_","title":"한국어","formats":[
		{"format_id":"1","width":1080,"height":1920,"vcodec":"vp09.0","acodec":"none","fps":59.94},
		{"format_id":"2","width":720,"height":1280,"vcodec":"avc1.0","acodec":"none"},
		{"format_id":"3","width":1440,"height":2560,"vcodec":"av01.0","dynamic_range":"HDR10","acodec":"none"},
		{"format_id":"4","width":2160,"height":3840,"vcodec":"av01.0","has_drm":true},
		{"format_id":"5","width":100,"height":300,"vcodec":"none","acodec":"none"},
		{"format_id":"../../bad","width":80,"height":200,"vcodec":"av01.0"},
		{"format_id":"6","vcodec":"none","acodec":"opus","abr":130,"language_preference":10},
		{"format_id":"7","vcodec":"none","acodec":"mp4a.40","abr":180,"language_preference":-1}
	]}`)
	m, err := parseMedia(raw, link)
	if err != nil {
		t.Fatal(err)
	}
	if m.Options[0].Quality != "1440p HDR" || m.Options[0].Video != "AV1" {
		t.Fatal(m.Options[0])
	}
	var got []string
	for _, o := range m.Options {
		if o.audioID != "6" || o.videoID == "4" || strings.Contains(o.videoID, "..") {
			t.Fatal(o)
		}
		if o.Quality == "1440p HDR" && o.EncodeVideo {
			t.Fatal(o)
		}
		if o.Audio == "AAC" && !o.EncodeAudio {
			t.Fatal(o)
		}
		if !slices.Contains(got, o.Quality) {
			got = append(got, o.Quality)
		}
	}
	if !slices.Equal(got, []string{"1440p HDR", "1080p60", "720p", ""}) {
		t.Fatal(got)
	}
	if _, err := parseMedia([]byte(`{"id":"0123456789_","is_live":true}`), link); err == nil {
		t.Fatal("accepted live stream")
	}
}

func TestPublishRace(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in")
	if err := os.WriteFile(src, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if safeName("CON.txt", 100) != "_CON.txt" || safeName(".. :A / B .", 100) != "_A _ B" {
		t.Fatal("unsafe name")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tmp := filepath.Join(dir, string(rune('a'+i)))
			if err := os.WriteFile(tmp, []byte("new"), 0600); err != nil {
				t.Error(err)
				return
			}
			if _, err := saveUnique(tmp, dir, "같은 이름?", "mp4"); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	results, _ := filepath.Glob(filepath.Join(dir, "*.mp4"))
	if len(results) != 8 {
		t.Fatal(results)
	}
}

func TestIntegration(t *testing.T) {
	if os.Getenv("DAMDA_INTEGRATION") != "1" {
		t.Skip("set DAMDA_INTEGRATION=1 with yt-dlp and FFmpeg on PATH")
	}
	bin := func(name string) string {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	tools := Tools{YTDLP: bin("yt-dlp"), FFmpeg: bin("ffmpeg"), FFprobe: bin("ffprobe")}
	if py := os.Getenv("DAMDA_PYTHON"); py != "" {
		tools.Python = py
	}
	dir := t.TempDir()
	create := func(file string, args ...string) {
		t.Helper()
		args = append([]string{"-loglevel", "error", "-f", "lavfi"}, args...)
		args = append(args, "-t", "1.2", filepath.Join(dir, file))
		if out, err := exec.Command(tools.FFmpeg, args...).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	create("video.mp4", "-i", "testsrc2=size=320x180:rate=24", "-c:v", "libx264")
	create("vp9.webm", "-i", "testsrc2=size=320x180:rate=24", "-c:v", "libvpx-vp9", "-deadline", "realtime")
	create("av1.mp4", "-i", "testsrc2=size=320x180:rate=24", "-c:v", "libaom-av1", "-cpu-used", "8")
	create("audio.m4a", "-i", "sine=frequency=440", "-c:a", "aac")
	create("audio.webm", "-i", "sine=frequency=880", "-c:a", "libopus")
	create("both.mp4", "-i", "testsrc2=size=320x180:rate=24", "-f", "lavfi", "-i", "sine=frequency=660", "-c:v", "libx264", "-c:a", "aac")
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()
	formats := []map[string]any{}
	for _, row := range [][]string{{"137", "video.mp4", "avc1.64001e", "none"}, {"248", "vp9.webm", "vp9", "none"},
		{"399", "av1.mp4", "av01.0.01", "none"}, {"140", "audio.m4a", "none", "mp4a.40.2"}, {"251", "audio.webm", "none", "opus"}} {
		formats = append(formats, map[string]any{"format_id": row[0], "url": server.URL + "/" + row[1], "vcodec": row[2], "acodec": row[3],
			"ext": filepath.Ext(row[1])[1:], "width": 320, "height": 180, "abr": 128, "protocol": "http"})
	}
	input := map[string]any{"id": "0123456789_", "title": "첫 영상 : 파일 테스트", "duration": 1.2,
		"extractor": "youtube", "extractor_key": "Youtube", "formats": formats}
	media := func() *Media {
		fixture, _ := json.Marshal(input)
		// Round-trip through yt-dlp to include the same default selection,
		// requested_formats, and derived fields as Inspect would receive.
		dump := exec.Command(tools.ytdlp(), append(tools.common(), "--dump-single-json", "--skip-download", "--load-info-json", "-")...)
		dump.Stdin = bytes.NewReader(fixture)
		raw, err := dump.Output()
		if err != nil {
			t.Fatal(err)
		}
		m, err := parseMedia(raw, link)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := media()
	folder := filepath.Join(dir, "한글 폴더 100%")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	testSave := func(t *testing.T, m *Media, i int) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		var last float64
		var measured bool
		name, err := tools.Save(ctx, folder, m, i, func(p Progress) {
			if p.Percent < last-0.01 {
				t.Errorf("backwards progress %v -> %v", last, p)
			}
			if p.Stage == "다운로드 중" && p.Percent > 0 {
				measured = true
			}
			last = p.Percent
		})
		if err != nil {
			t.Fatal(err)
		}
		if !measured || last != 100 {
			t.Fatalf("download progress %v, end %v", measured, last)
		}
		stat, err := os.Stat(filepath.Join(folder, name))
		if err != nil || stat.Size() < 500 {
			t.Fatal(name, err)
		}
	}
	for i, o := range m.Options {
		if o.kbps != 0 && o.kbps != 192 {
			continue
		}
		t.Run(strings.Join([]string{o.Video, o.Audio, o.Rate, o.Ext}, "-"), func(t *testing.T) { testSave(t, m, i) })
	}
	input["formats"] = []map[string]any{{"format_id": "18", "url": server.URL + "/both.mp4", "ext": "mp4", "vcodec": "avc1", "acodec": "mp4a", "width": 320, "height": 180, "protocol": "http"}}
	t.Run("progressive", func(t *testing.T) { testSave(t, media(), 0) })
	input["formats"] = append([]map[string]any{formats[1]}, formats[4])
	t.Run("H264-AAC-conversion", func(t *testing.T) {
		onlyVP9 := media()
		for i, o := range onlyVP9.Options {
			if o.Video == "H.264" && o.Audio == "AAC" && o.EncodeVideo && o.EncodeAudio {
				testSave(t, onlyVP9, i)
				return
			}
		}
		t.Fatal("missing conversion")
	})
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond*80)
		defer cancel()
		if _, err := tools.Save(ctx, folder, m, 0, func(Progress) {}); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		if leftovers, _ := filepath.Glob(filepath.Join(folder, ".damda-*")); len(leftovers) > 0 {
			t.Fatal(leftovers)
		}
	})
}
