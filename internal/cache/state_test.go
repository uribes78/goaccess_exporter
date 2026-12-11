package cache

import (
	"sync"
	"testing"
	"time"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
)

func TestStateLifecycle(t *testing.T) {
	s := New()
	if s.Ready() {
		t.Fatal("new state should not be ready")
	}
	if s.Connected() {
		t.Fatal("new state should not be connected")
	}
	if !s.LastUpdate().IsZero() {
		t.Fatal("new state should have zero last update")
	}

	s.SetConnected(true)
	if !s.Connected() {
		t.Fatal("expected connected")
	}
	s.SetConnected(false)
	if s.Connected() {
		t.Fatal("expected disconnected")
	}

	before := time.Now()
	s.Set(parser.Payload{General: parser.General{TotalRequests: 42}})
	after := time.Now()

	p, ready, ts := s.Snapshot()
	if !ready {
		t.Fatal("expected ready")
	}
	if p.General.TotalRequests != 42 {
		t.Fatalf("unexpected payload: %+v", p.General)
	}
	if ts.Before(before) || ts.After(after.Add(time.Second)) {
		t.Fatalf("unexpected timestamp: %v", ts)
	}
	if !s.Ready() {
		t.Fatal("expected Ready true")
	}
	if s.LastUpdate().IsZero() {
		t.Fatal("expected LastUpdate set")
	}
}

func TestStateConcurrentAccess(t *testing.T) {
	s := New()
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				s.Set(parser.Payload{General: parser.General{TotalRequests: uint64(i*1000 + j)}})
				s.SetConnected(j%2 == 0)
				_, _, _ = s.Snapshot()
				_ = s.Ready()
				_ = s.Connected()
				_ = s.LastUpdate()
			}
		}(i)
	}
	wg.Wait()
	if !s.Ready() {
		t.Fatal("expected ready after concurrent writes")
	}
}
