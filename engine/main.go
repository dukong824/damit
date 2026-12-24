// Damda's Android worker reads newline-delimited JSON on stdin, never a network port.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"damda/android/app"
)

type command struct {
	Seq    int64  `json:"seq"`
	Op     string `json:"op"`
	ID     string `json:"id"`
	Index  int    `json:"index"`
	Forget bool   `json:"forget"`
}

func serve(in io.Reader, out io.Writer, work string, init func() (app.Tools, error)) {
	var output sync.Mutex
	enc := json.NewEncoder(out)
	send := func(c command, kind string, value any, err error) {
		output.Lock()
		defer output.Unlock()
		if err != nil {
			kind, value = "error", err.Error()
		}
		enc.Encode(map[string]any{"seq": c.Seq, "id": c.ID, "type": kind, "data": value})
	}
	var batch *app.Batch
	var tasks sync.WaitGroup
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		var c command
		if json.Unmarshal(scanner.Bytes(), &c) != nil || c.Seq < 1 {
			continue
		}
		switch c.Op {
		case "defaults":
			send(c, "result", app.Defaults(), nil)
		case "stop":
			if batch != nil {
				batch.Stop(c.ID, c.Forget)
			}
			send(c, "result", true, nil)
		case "inspect", "download":
			if batch == nil {
				t, err := init()
				if err != nil {
					send(c, "error", "다운로드 도구를 준비할 수 없습니다. 저장 공간을 확인해 주세요.", nil)
					continue
				}
				batch = app.NewBatch(t)
			}
			tasks.Add(1)
			// Register first so that an immediate 'stop' cannot overtake the job.
			started := make(chan struct{})
			go func() {
				defer tasks.Done()
				if c.Op == "inspect" {
					m, err := batch.Inspect(c.ID, started)
					send(c, "result", m, err)
					return
				}
				dir := filepath.Join(work, strconv.FormatInt(c.Seq, 10))
				if os.Mkdir(dir, 0700) != nil {
					close(started)
					send(c, "error", "임시 저장 공간을 확인해 주세요.", nil)
					return
				}
				file, err := batch.Download(c.ID, dir, c.Index, func(p app.Progress) {
					if p.Percent >= 100 {
						return
					}
					p.Percent *= .96
					send(c, "progress", p, nil)
				}, started)
				if err != nil {
					os.RemoveAll(dir)
				}
				send(c, "file", file, err)
			}()
			<-started
		default:
			send(c, "error", nil, errors.New("지원되지 않는 요청입니다."))
		}
	}
	if batch != nil {
		batch.Close()
	}
	tasks.Wait()
}

func main() {
	if len(os.Args) != 4 {
		os.Exit(2)
	}
	bin, home, work := os.Args[1], os.Args[2], os.Args[3]
	os.Setenv("TMPDIR", work)
	serve(os.Stdin, os.Stdout, work, func() (app.Tools, error) { return prepareTools(bin, home) })
}
