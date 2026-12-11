// Package cache holds the latest GoAccess payload in memory so the WebSocket
// reader and the Prometheus collector can operate on different goroutines
// without coordinating directly.
package cache

import (
	"sync"
	"time"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
)

// State is a thread-safe holder for the most recent GoAccess snapshot.
//
// The reader goroutine replaces the payload via Set on every WebSocket frame;
// the Prometheus collector reads it via Snapshot on every scrape. Payloads are
// treated as immutable once stored, so the returned copy is safe to iterate
// without holding the lock.
type State struct {
	mu         sync.RWMutex
	payload    parser.Payload
	hasPayload bool
	lastUpdate time.Time
	connected  bool
}

// New returns an empty State with no payload yet.
func New() *State { return &State{} }

// Set replaces the current snapshot and stamps LastUpdate with time.Now().
func (s *State) Set(p parser.Payload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.payload = p
	s.hasPayload = true
	s.lastUpdate = time.Now()
}

// Snapshot returns the current payload, whether one has been received yet, and
// the wall-clock time of the last Set call.
func (s *State) Snapshot() (payload parser.Payload, ready bool, lastUpdate time.Time) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.payload, s.hasPayload, s.lastUpdate
}

// Ready reports whether at least one payload has been ingested. Useful for the
// /ready HTTP endpoint without copying the whole payload.
func (s *State) Ready() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hasPayload
}

// LastUpdate returns the timestamp of the most recent Set call, or the zero
// value if no payload has been ingested yet.
func (s *State) LastUpdate() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastUpdate
}

// SetConnected records whether the WebSocket runner currently holds an open
// connection. Independent from Ready: the runner may be connected before the
// first payload arrives, or disconnected after payloads have been ingested.
func (s *State) SetConnected(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.connected = v
}

// Connected reports the current WebSocket connection state.
func (s *State) Connected() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.connected
}
