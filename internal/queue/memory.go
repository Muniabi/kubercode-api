package queue

import (
	"context"
	"sync"
	"time"
)

// MemoryQueue is a local fallback when Redis is unavailable (dev only).
type MemoryQueue struct {
	ch chan string
	mu sync.Mutex
}

func NewMemoryQueue(buffer int) *MemoryQueue {
	if buffer < 1 {
		buffer = 64
	}
	return &MemoryQueue{ch: make(chan string, buffer)}
}

func (q *MemoryQueue) Enqueue(ctx context.Context, jobID string) error {
	select {
	case q.ch <- jobID:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		select {
		case q.ch <- jobID:
			return nil
		case <-time.After(2 * time.Second):
			return context.DeadlineExceeded
		}
	}
}

func (q *MemoryQueue) Dequeue(ctx context.Context, timeout time.Duration) (string, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case id := <-q.ch:
		return id, nil
	case <-timer.C:
		return "", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (q *MemoryQueue) Close() error { return nil }
