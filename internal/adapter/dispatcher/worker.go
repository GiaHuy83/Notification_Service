package dispatcher

import (
	"context"
	"fmt"
	"sync"
)

// HandlerFunc processes a single notification ID asynchronously.
type HandlerFunc func(ctx context.Context, notificationID string)

// WorkerPool implements domain.Dispatcher using an in-process buffered channel
// and goroutine worker pool (Render Free compatible). Can be swapped for a Redis,
// RabbitMQ, or Kafka consumer in Phase 2 without changing core service logic.
type WorkerPool struct {
	jobs    chan string
	handler HandlerFunc
	wg      sync.WaitGroup
	once    sync.Once
}

// NewWorkerPool starts `concurrency` background workers consuming from a buffered queue.
func NewWorkerPool(concurrency, bufferSize int, handler HandlerFunc) *WorkerPool {
	if concurrency <= 0 {
		concurrency = 4
	}
	if bufferSize <= 0 {
		bufferSize = 512
	}
	wp := &WorkerPool{
		jobs:    make(chan string, bufferSize),
		handler: handler,
	}
	for i := 0; i < concurrency; i++ {
		wp.wg.Add(1)
		go func() {
			defer wp.wg.Done()
			for id := range wp.jobs {
				if wp.handler != nil {
					wp.handler(context.Background(), id)
				}
			}
		}()
	}
	return wp
}

// Enqueue pushes a notification ID into the async worker queue.
func (wp *WorkerPool) Enqueue(ctx context.Context, notificationID string) error {
	select {
	case wp.jobs <- notificationID:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("enqueue cancelled: %w", ctx.Err())
	}
}

// Close closes the queue and waits for all in-flight jobs to drain gracefully.
func (wp *WorkerPool) Close() {
	wp.once.Do(func() {
		close(wp.jobs)
		wp.wg.Wait()
	})
}
