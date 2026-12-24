package main

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"

	"damda/android/app"
)

// Expand only the read-only, checksum-pinned runtime archives from the APK.
// Preserve relative SONAME links and install via rename after both archives finish.
func unpack(archive, dir string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	links := map[string]string{}
	for _, entry := range z.File {
		if !filepath.IsLocal(entry.Name) {
			return errors.New("invalid runtime path")
		}
		dest := filepath.Join(dir, entry.Name)
		if entry.FileInfo().IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		src, err := entry.Open()
		if err != nil {
			return err
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			target, err := io.ReadAll(io.LimitReader(src, 4096))
			src.Close()
			if err != nil || !filepath.IsLocal(string(target)) {
				return errors.New("invalid runtime link")
			}
			links[dest] = string(target)
			continue
		}
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0400)
		if err != nil {
			src.Close()
			return err
		}
		_, err = io.Copy(f, src)
		closeErr := f.Close()
		src.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	for name, target := range links {
		if err := os.Symlink(target, name); err != nil {
			return err
		}
	}
	return nil
}

func prepareTools(bin, home string) (app.Tools, error) {
	binary := func(name string) string { return filepath.Join(bin, "lib"+name+".so") }
	t := app.Tools{Python: binary("python"), YTDLP: filepath.Join(home, "yt-dlp"),
		QuickJS: binary("qjs"), FFmpeg: binary("ffmpeg"), FFprobe: binary("ffprobe")}
	root := filepath.Join(home, "packages-0.18.1")
	if _, err := os.Stat(root); os.IsNotExist(err) {
		temp, err := os.MkdirTemp(home, "install-")
		if err != nil {
			return t, err
		}
		defer os.RemoveAll(temp)
		for _, pkg := range []string{"python", "ffmpeg"} {
			if err := unpack(binary(pkg+".zip"), filepath.Join(temp, pkg)); err != nil {
				return t, err
			}
		}
		if err := os.Rename(temp, root); err != nil {
			if _, stat := os.Stat(root); stat != nil {
				return t, err
			}
		}
	}
	python := filepath.Join(root, "python", "usr")
	for key, value := range map[string]string{
		"PYTHONHOME": python, "HOME": home,
		"LD_LIBRARY_PATH":         filepath.Join(python, "lib") + ":" + filepath.Join(root, "ffmpeg", "usr", "lib"),
		"SSL_CERT_FILE":           filepath.Join(python, "etc", "tls", "cert.pem"),
		"PYTHONDONTWRITEBYTECODE": "1", "PATH": bin + ":" + os.Getenv("PATH"),
	} {
		if err := os.Setenv(key, value); err != nil {
			return t, err
		}
	}
	return t, nil
}
