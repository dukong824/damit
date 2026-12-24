package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Tools struct {
	YTDLP, FFmpeg, FFprobe, Python, QuickJS string
}

// The interpreter and the programs it starts live in the APK's native library
// directory. No shell or untrusted command text is involved.
func (t Tools) ytdlp() string {
	if t.Python != "" {
		return t.Python
	}
	return t.YTDLP
}

func (t Tools) common() []string {
	args := []string{}
	if t.Python != "" {
		args = append(args, "-B", t.YTDLP)
	}
	args = append(args, "--ignore-config", "--no-plugin-dirs", "--no-playlist", "--no-warnings",
		"--encoding", "utf-8", "--color", "never", "--ffmpeg-location", t.FFmpeg,
		"--socket-timeout", "18", "--retries", "3", "--extractor-retries", "2",
		"--no-cache-dir", "--no-js-runtimes")
	if t.QuickJS != "" {
		args = append(args, "--js-runtimes", "quickjs:"+t.QuickJS)
	}
	return args
}

func (t Tools) Inspect(ctx context.Context, input string) (*Media, error) {
	u, err := CanonicalURL(input)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var out bytes.Buffer
	args := append(t.common(), "--dump-single-json", "--skip-download", "--", u)
	if err := run(ctx, "", t.ytdlp(), args, nil, &out, "영상 정보를 불러오지 못했습니다. 링크와 인터넷 연결을 확인해 주세요."); err != nil {
		return nil, err
	}
	return parseMedia(out.Bytes(), u)
}

type lineWriter struct {
	buffer string
	line   func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buffer += string(p)
	for {
		line, rest, found := strings.Cut(w.buffer, "\n")
		if !found {
			break
		}
		w.buffer = rest
		w.line(strings.TrimSpace(line))
	}
	if len(w.buffer) > 65536 {
		w.buffer = ""
	}
	return len(p), nil
}

func run(ctx context.Context, dir, bin string, args []string, stdin io.Reader, stdout io.Writer, fallback string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	cmd.Stdout, cmd.Stderr, cmd.Stdin = stdout, &stderr, stdin
	prepare(cmd)
	if err := cmd.Start(); err != nil {
		return errors.New(filepath.Base(bin) + " 실행에 실패했습니다. 앱을 다시 시작해 주세요.")
	}
	kill, release := watchProcess(cmd)
	defer release()
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	select {
	case err := <-finished:
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return toolError(stderr.String(), fallback)
	case <-ctx.Done():
		kill()
		<-finished
		return ctx.Err()
	}
}

func toolError(detail, fallback string) error {
	s := strings.ToLower(detail)
	switch {
	case strings.Contains(s, "private video"), strings.Contains(s, "members-only"):
		return errors.New("비공개 또는 회원 전용 영상은 지원하지 않습니다.")
	case strings.Contains(s, "sign in"), strings.Contains(s, "login required"):
		return errors.New("YouTube에서 로그인을 요구하는 영상입니다. 로그인 없이 볼 수 있는 영상만 지원합니다.")
	case strings.Contains(s, "drm protected"):
		return errors.New("DRM으로 보호된 영상은 저장할 수 없습니다.")
	case strings.Contains(s, "video unavailable"), strings.Contains(s, "not available in your country"):
		return errors.New("현재 이 영상을 재생할 수 없습니다. 링크를 확인해 주세요.")
	case strings.Contains(s, "requested format is not available"), strings.Contains(s, "403: forbidden"):
		return errors.New("선택한 형식에 접근할 수 없습니다. 링크를 다시 불러오거나 다른 형식을 선택해 주세요.")
	case strings.Contains(s, "no space left"), strings.Contains(s, "disk full"), strings.Contains(s, "not enough space"):
		return errors.New("디스크 여유 공간이 부족합니다. 다른 저장 폴더를 선택해 주세요.")
	case strings.Contains(s, "permission denied"), strings.Contains(s, "access is denied"):
		return errors.New("파일을 쓸 수 없습니다. 다른 저장 폴더를 선택해 주세요.")
	case strings.Contains(s, "is scheduled"), strings.Contains(s, "live event will begin"):
		return errors.New("예정된 라이브 방송은 저장할 수 없습니다.")
	case strings.Contains(s, "timed out"), strings.Contains(s, "connection failed"), strings.Contains(s, "resolve"):
		return errors.New("YouTube에 연결하지 못했습니다. 인터넷 연결을 확인하고 다시 시도해 주세요.")
	case strings.Contains(s, "http error 429"):
		return errors.New("YouTube에서 요청을 일시적으로 제한했습니다. 잠시 후 다시 시도해 주세요.")
	}
	return errors.New(fallback)
}
