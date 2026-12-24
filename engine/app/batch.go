package app

import (
	"context"
	"errors"
	"sync"
)

// Batch owns the metadata and cancellations for the items in one window.
// The UI may submit a whole list, but only two external jobs run at a time.
type Batch struct {
	mu      sync.Mutex
	tools   Tools
	media   map[string]*Media
	jobs    map[string]context.CancelFunc
	slots   chan struct{}
	done    sync.WaitGroup
	closing bool
}

func NewBatch(tools Tools) *Batch {
	return &Batch{tools: tools, media: map[string]*Media{}, jobs: map[string]context.CancelFunc{}, slots: make(chan struct{}, 2)}
}

var ErrCancelled = errors.New("작업을 취소했습니다.")

func (b *Batch) run(id string, work func(context.Context) error, ready ...chan struct{}) error {
	b.mu.Lock()
	if len(ready) > 0 {
		close(ready[0])
	}
	if b.closing || b.jobs[id] != nil || !videoID.MatchString(id) {
		b.mu.Unlock()
		return errors.New("이미 처리 중이거나 올바르지 않은 링크입니다.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.jobs[id] = cancel
	b.done.Add(1)
	b.mu.Unlock()
	defer func() {
		cancel()
		b.mu.Lock()
		delete(b.jobs, id)
		b.mu.Unlock()
		b.done.Done()
	}()
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	case <-ctx.Done():
		return ErrCancelled
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	err := work(ctx)
	if errors.Is(err, context.Canceled) {
		return ErrCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("요청 시간이 초과됐습니다. 잠시 후 다시 시도해 주세요.")
	}
	return err
}

func (b *Batch) Inspect(id string, ready ...chan struct{}) (*Media, error) {
	var m *Media
	err := b.run(id, func(ctx context.Context) error {
		var err error
		m, err = b.tools.Inspect(ctx, "https://www.youtube.com/watch?v="+id)
		if err == nil {
			b.mu.Lock()
			defer b.mu.Unlock()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			b.media[id] = m
		}
		return err
	}, ready...)
	return m, err
}

func (b *Batch) Download(id, folder string, index int, report Report, ready ...chan struct{}) (string, error) {
	var file string
	err := b.run(id, func(ctx context.Context) error {
		b.mu.Lock()
		m := b.media[id]
		b.mu.Unlock()
		var err error
		file, err = b.tools.Save(ctx, folder, m, index, report)
		return err
	}, ready...)
	return file, err
}

func (b *Batch) Stop(id string, forget bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if cancel := b.jobs[id]; cancel != nil {
		cancel()
	}
	if forget {
		delete(b.media, id)
	}
}

func (b *Batch) Close() {
	b.mu.Lock()
	b.closing = true
	for _, cancel := range b.jobs {
		cancel()
	}
	b.mu.Unlock()
	b.done.Wait()
}
