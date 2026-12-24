package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBatchStop(t *testing.T) {
	b := NewBatch(Tools{})
	defer b.Close()
	started := make(chan string, 3)
	done := make(chan error, 3)
	for _, id := range []string{"aaaaaaaaaaa", "bbbbbbbbbbb", "ccccccccccc"} {
		go func(id string) {
			done <- b.run(id, func(ctx context.Context) error {
				started <- id
				<-ctx.Done()
				return ctx.Err()
			})
		}(id)
	}
	next := func() string {
		select {
		case id := <-started:
			return id
		case <-time.After(2 * time.Second):
			t.Fatal("worker did not start")
		}
		return ""
	}
	first, second := next(), next()
	select {
	case <-started:
		t.Fatal("three workers started concurrently")
	case <-time.After(30 * time.Millisecond):
	}
	b.Stop(first, true)
	if id := next(); id == first || id == second {
		t.Fatal("the waiting item did not start")
	}
	b.Close()
	for i := 0; i < 3; i++ {
		if err := <-done; !errors.Is(err, ErrCancelled) {
			t.Fatal(err)
		}
	}
	if err := b.run("aaaaaaaaaaa", func(context.Context) error { return nil }); err == nil {
		t.Fatal("job accepted after close")
	}
}
