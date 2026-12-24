package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"damda/android/app"
)

func TestCommands(t *testing.T) {
	work := t.TempDir()
	input, write := io.Pipe()
	output, read := io.Pipe()
	tool := filepath.Join(work, "test-inspect")
	// Fake only the subprocess response, then traverse the real JSON interface.
	const testdata = `{"id":"abcdefghijk","title":"밤 하늘","formats":[{"format_id":"140","acodec":"mp4a.40","url":"https://example.invalid/secret-token","abr":128}]}`
	if err := os.WriteFile(tool, []byte("#!/bin/sh\necho '"+testdata+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer read.Close()
		serve(input, read, work, func() (app.Tools, error) { return app.Tools{YTDLP: tool}, nil })
	}()
	defer write.Close()
	dec := json.NewDecoder(output)
	enc := json.NewEncoder(write)
	for _, c := range []command{{Seq: 1, Op: "defaults"}, {Seq: 2, Op: "inspect", ID: "abcdefghijk"},
		{Seq: 3, Op: "download", ID: "abcdefghijk", Index: 10000}, {Seq: 4, Op: "stop", ID: "abcdefghijk", Forget: true},
		{Seq: 5, Op: "inspect", ID: "--invalid"}} {
		if err := enc.Encode(c); err != nil {
			t.Fatal(err)
		}
		var r struct {
			Seq  int64
			Type string
			Data json.RawMessage
		}
		if err := dec.Decode(&r); err != nil {
			t.Fatal(err)
		}
		want := "result"
		if c.Seq == 3 || c.Seq == 5 {
			want = "error"
		}
		if r.Seq != c.Seq || r.Type != want {
			t.Fatalf("unexpected response %+v", r)
		}
		if c.Seq == 2 && (!bytes.Contains(r.Data, []byte("밤 하늘")) || bytes.Contains(r.Data, []byte("secret-token"))) {
			t.Fatal("metadata exposure or title loss")
		}
	}
}

func TestRuntimeExtraction(t *testing.T) {
	for _, test := range []struct {
		path, target string
		valid        bool
	}{
		{"usr/lib/a", "a.1", true}, {"../invalid", "a.1", false}, {"usr/lib/test", "../../bad", false},
	} {
		dir := t.TempDir()
		src := filepath.Join(dir, "runtime.zip")
		f, err := os.Create(src)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		h := &zip.FileHeader{Name: test.path}
		h.SetMode(os.ModeSymlink | 0777)
		link, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(link, strings.NewReader(test.target))
		out, err := zw.Create("usr/lib/a.1")
		if err != nil {
			t.Fatal(err)
		}
		out.Write([]byte("ok"))
		if err = zw.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
		err = unpack(src, filepath.Join(dir, "out"))
		if (err == nil) != test.valid {
			t.Fatalf("%+v: %v", test, err)
		}
		if test.valid {
			b, err := os.ReadFile(filepath.Join(dir, "out", test.path))
			if err != nil || string(b) != "ok" {
				t.Fatal(err)
			}
		}
	}
}
