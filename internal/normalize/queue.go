package normalize

import (
	"sync"

	"nearshore-multibeam-correction-archive/internal/domain"
)

type Queue struct {
	capacity int
	mu       sync.Mutex
	items    []Ping
}

func NewQueue(capacity int) *Queue {
	if capacity <= 0 {
		capacity = 1
	}
	return &Queue{capacity: capacity}
}

func (q *Queue) Enqueue(p Ping) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) >= q.capacity {
		return domain.NewError(domain.CodeQueueSaturated, domain.ClassRetryable, true, "normalization queue is saturated", nil)
	}
	q.items = append(q.items, p)
	return nil
}

func (q *Queue) Drain() []Ping {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := append([]Ping(nil), q.items...)
	q.items = q.items[:0]
	return out
}
