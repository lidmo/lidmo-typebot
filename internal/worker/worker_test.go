package worker

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lidmo/lidmo-typebot/internal/bridge"
)

func rd(phone, event string) bridge.ReceivedData {
	return bridge.ReceivedData{From: phone, EventID: event}
}

func TestSubmit_SamePhone_RunsSeriallyInOrder(t *testing.T) {
	var mu sync.Mutex
	var order []string
	done := make(chan struct{}, 3)
	h := func(_ context.Context, d bridge.ReceivedData) error {
		mu.Lock()
		order = append(order, d.EventID)
		mu.Unlock()
		done <- struct{}{}
		return nil
	}
	w := New(h, nil)
	w.Submit(rd("5511", "e1"))
	w.Submit(rd("5511", "e2"))
	w.Submit(rd("5511", "e3"))
	for i := 0; i < 3; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("timeout waiting for handlers")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 3 || order[0] != "e1" || order[1] != "e2" || order[2] != "e3" {
		t.Errorf("order = %v, want [e1 e2 e3]", order)
	}
}

func TestSubmit_DifferentPhones_RunConcurrently(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	h := func(_ context.Context, d bridge.ReceivedData) error {
		started <- d.From
		<-release
		return nil
	}
	w := New(h, nil)
	w.Submit(rd("A", "e1"))
	w.Submit(rd("B", "e2"))

	seen := 0
	for seen < 2 {
		select {
		case <-started:
			seen++
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d handler(s) started; phones not concurrent", seen)
		}
	}
	close(release)
}

func TestSubmit_ConcurrentSameEventID_HandlerSeesSerialAccess(t *testing.T) {
	var inside int32
	var maxInside int32
	done := make(chan struct{}, 2)
	h := func(_ context.Context, d bridge.ReceivedData) error {
		n := atomic.AddInt32(&inside, 1)
		if n > atomic.LoadInt32(&maxInside) {
			atomic.StoreInt32(&maxInside, n)
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&inside, -1)
		done <- struct{}{}
		return nil
	}
	w := New(h, nil)
	w.Submit(rd("5511", "dup"))
	w.Submit(rd("5511", "dup"))
	for i := 0; i < 2; i++ {
		<-done
	}
	if atomic.LoadInt32(&maxInside) != 1 {
		t.Errorf("max concurrent handlers for one phone = %d, want 1", maxInside)
	}
}

func TestShutdown_DrainsInFlight(t *testing.T) {
	var count int32
	gate := make(chan struct{})
	h := func(_ context.Context, _ bridge.ReceivedData) error {
		<-gate
		atomic.AddInt32(&count, 1)
		return nil
	}
	w := New(h, nil)
	w.Submit(rd("A", "e1"))
	w.Submit(rd("A", "e2"))
	w.Submit(rd("B", "e3"))

	errc := make(chan error, 1)
	go func() { errc <- w.Shutdown(context.Background()) }()
	close(gate) // let all handlers finish
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not return")
	}
	if atomic.LoadInt32(&count) != 3 {
		t.Errorf("processed = %d, want 3", count)
	}
}

func TestSubmit_HandlerError_Logged_DoesNotBlockOtherPhones(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	bRan := make(chan struct{}, 1)
	h := func(_ context.Context, d bridge.ReceivedData) error {
		if d.From == "A" {
			return context.DeadlineExceeded // any error
		}
		bRan <- struct{}{}
		return nil
	}
	w := New(h, log)
	w.Submit(rd("A", "e1"))
	w.Submit(rd("B", "e2"))

	select {
	case <-bRan:
	case <-time.After(2 * time.Second):
		t.Fatal("phone B blocked by phone A error")
	}
	if err := w.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("handler error was not logged")
	}
}
