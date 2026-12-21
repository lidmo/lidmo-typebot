// Package worker runs inbound handlers asynchronously, serialized per phone:
// at most one handler in flight per phone, in submission order, while different
// phones run concurrently.
package worker

import (
	"context"
	"io"
	"log/slog"
	"sync"

	"github.com/lidmo/lidmo-typebot/internal/bridge"
)

// Worker is an ack-then-async per-phone serial executor.
type Worker struct {
	handler func(context.Context, bridge.ReceivedData) error
	log     *slog.Logger
	ctx     context.Context

	mu     sync.Mutex
	queues map[string]*phoneQueue
	wg     sync.WaitGroup
}

type phoneQueue struct {
	items   []bridge.ReceivedData
	running bool
}

// New builds a Worker. A nil logger discards logs.
func New(handler func(context.Context, bridge.ReceivedData) error, log *slog.Logger) *Worker {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Worker{
		handler: handler,
		log:     log,
		ctx:     context.Background(),
		queues:  map[string]*phoneQueue{},
	}
}

// Submit enqueues d for its phone and returns immediately. Items for one phone
// run in submission order; a per-phone drain goroutine starts on demand.
func (w *Worker) Submit(d bridge.ReceivedData) {
	w.mu.Lock()
	q := w.queues[d.From]
	if q == nil {
		q = &phoneQueue{}
		w.queues[d.From] = q
	}
	q.items = append(q.items, d)
	start := !q.running
	if start {
		q.running = true
		w.wg.Add(1)
	}
	w.mu.Unlock()

	if start {
		go w.drain(d.From, q)
	}
}

// drain processes one phone's queue FIFO until empty, then exits. The
// empty-check and the running flag are flipped under the same lock Submit uses,
// so an item enqueued concurrently either joins this drain or restarts one.
func (w *Worker) drain(phone string, q *phoneQueue) {
	defer w.wg.Done()
	for {
		w.mu.Lock()
		if len(q.items) == 0 {
			q.running = false
			w.mu.Unlock()
			return
		}
		d := q.items[0]
		q.items = q.items[1:]
		w.mu.Unlock()

		if err := w.handler(w.ctx, d); err != nil {
			w.log.Warn("inbound handler failed", "from", phone, "event_id", d.EventID, "error", err)
		}
	}
}

// Shutdown waits for all in-flight and queued work to drain, or until ctx is done.
func (w *Worker) Shutdown(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
