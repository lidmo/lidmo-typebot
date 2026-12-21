package store

import (
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestSession_SetThenGetThenClear(t *testing.T) {
	s := openTemp(t)

	if _, found, err := s.Session("+55999"); err != nil || found {
		t.Fatalf("initial Session: found=%v err=%v, want found=false", found, err)
	}

	if err := s.SetSession("+55999", "sess-1"); err != nil {
		t.Fatalf("SetSession: %v", err)
	}
	id, found, err := s.Session("+55999")
	if err != nil || !found || id != "sess-1" {
		t.Fatalf("after set: id=%q found=%v err=%v, want sess-1,true", id, found, err)
	}

	if err := s.ClearSession("+55999"); err != nil {
		t.Fatalf("ClearSession: %v", err)
	}
	if _, found, _ := s.Session("+55999"); found {
		t.Fatal("after clear: found=true, want false")
	}
}

func TestEventProcessed_IsFalseThenMarkThenIsTrue(t *testing.T) {
	s := openTemp(t)

	if done, err := s.IsEventProcessed("evt-1"); err != nil || done {
		t.Fatalf("initial IsEventProcessed: done=%v err=%v, want false", done, err)
	}
	if err := s.MarkEventProcessed("evt-1"); err != nil {
		t.Fatalf("MarkEventProcessed: %v", err)
	}
	if done, err := s.IsEventProcessed("evt-1"); err != nil || !done {
		t.Fatalf("after mark: done=%v err=%v, want true", done, err)
	}
	// unrelated event still false
	if done, _ := s.IsEventProcessed("evt-2"); done {
		t.Fatal("evt-2 reported processed")
	}
}
