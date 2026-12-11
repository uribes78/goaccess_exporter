package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/cache"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestHealthAndReadyEndpoints(t *testing.T) {
	state := cache.New()
	srv := NewServer(":0", state, prometheus.NewRegistry(), testLogger(), "")
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("health status: got %d want %d", rr.Code, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "\"ready\":false") {
		t.Fatalf("health body missing ready=false: %s", rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/ready", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready before payload: got %d want %d", rr.Code, http.StatusServiceUnavailable)
	}

	state.Set(parser.Payload{})
	req = httptest.NewRequest(http.MethodGet, "/ready", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("ready after payload: got %d want %d", rr.Code, http.StatusOK)
	}
}

func TestMetricsRequiresAPIKey(t *testing.T) {
	state := cache.New()
	reg := prometheus.NewRegistry()
	srv := NewServer(":0", state, reg, testLogger(), "secret-key")
	h := srv.Handler()

	cases := []struct {
		name       string
		setHeader  func(*http.Request)
		wantStatus int
	}{
		{
			name:       "missing key",
			setHeader:  func(r *http.Request) {},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "wrong key",
			setHeader: func(r *http.Request) {
				r.Header.Set("X-API-Key", "wrong")
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "x-api-key",
			setHeader: func(r *http.Request) {
				r.Header.Set("X-API-Key", "secret-key")
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "bearer token",
			setHeader: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer secret-key")
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			tc.setHeader(req)
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status: got %d want %d body=%s", rr.Code, tc.wantStatus, rr.Body.String())
			}
		})
	}
}

func TestMetricsQueryParamBackwardCompatible(t *testing.T) {
	state := cache.New()
	srv := NewServer(":0", state, prometheus.NewRegistry(), testLogger(), "secret-key")
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/metrics?api_key=secret-key", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status: got %d want %d", rr.Code, http.StatusOK)
	}
}

func TestServerRunShutdown(t *testing.T) {
	state := cache.New()
	srv := NewServer("127.0.0.1:0", state, prometheus.NewRegistry(), testLogger(), "")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not shut down")
	}
}
