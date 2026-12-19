package rex

import (
	"context"
	"io"
	"sync"
)

type queue struct {
	mu     sync.Mutex
	lines  [][]byte
	popped int
	ended  bool
	err    error
	wake   chan struct{}
}

func newQueue() *queue {
	return &queue{wake: make(chan struct{})}
}

func (q *queue) broadcast() {
	close(q.wake)
	q.wake = make(chan struct{})
}

func (q *queue) push(line []byte) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.lines = append(q.lines, line)
	q.broadcast()
}

func (q *queue) end(err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.ended {
		return
	}
	q.ended = true
	q.err = err
	q.broadcast()
}

func (q *queue) clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.lines = nil
}

func (q *queue) consumed() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.popped
}

func (q *queue) next(ctx context.Context) ([]byte, error) {
	for {
		q.mu.Lock()
		if len(q.lines) > 0 {
			line := q.lines[0]
			q.lines = q.lines[1:]
			q.popped++
			q.mu.Unlock()
			return line, nil
		}
		if q.ended {
			err := q.err
			q.mu.Unlock()
			if err == nil {
				return nil, io.EOF
			}
			return nil, err
		}
		wake := q.wake
		q.mu.Unlock()

		select {
		case <-wake:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
