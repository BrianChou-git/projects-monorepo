package httpclient_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

func newTestClient(cfg httpclient.Config) *httpclient.Client {
	if cfg.UserAgent == "" {
		cfg.UserAgent = "test-agent"
	}
	// Fast backoff for unit tests.
	if cfg.InitialBackoff == 0 {
		cfg.InitialBackoff = 1 * time.Millisecond
	}
	return httpclient.New(cfg)
}

// 1. Happy path: 200 response decodes correctly.
func TestGetJSON_HappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"key": "value"})
	}))
	defer srv.Close()

	c := newTestClient(httpclient.Config{RateLimit: rate.Inf, Burst: 100})

	var out map[string]string
	if err := c.GetJSON(context.Background(), srv.URL, &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["key"] != "value" {
		t.Fatalf("got %q, want %q", out["key"], "value")
	}
}

// 2. 5xx retries N times then succeeds.
func TestDo_5xxRetryThenSuccess(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := newTestClient(httpclient.Config{RateLimit: rate.Inf, Burst: 100, MaxRetries: 3})

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	resp, err := c.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got status %d, want 200", resp.StatusCode)
	}
	if attempts.Load() != 3 {
		t.Fatalf("got %d attempts, want 3", attempts.Load())
	}
}

// 3. 5xx retries exhausted returns error.
func TestDo_5xxExhaustsRetries(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := newTestClient(httpclient.Config{RateLimit: rate.Inf, Burst: 100, MaxRetries: 2})

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	_, err := c.Do(context.Background(), req)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	// MaxRetries=2 means 1 initial + 2 retries = 3 total attempts.
	if attempts.Load() != 3 {
		t.Fatalf("got %d attempts, want 3", attempts.Load())
	}
}

// 4. 4xx is not retried.
func TestDo_4xxNoRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestClient(httpclient.Config{RateLimit: rate.Inf, Burst: 100, MaxRetries: 3})

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	resp, err := c.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("got status %d, want 404", resp.StatusCode)
	}
	if attempts.Load() != 1 {
		t.Fatalf("got %d attempts, want 1 (no retry on 4xx)", attempts.Load())
	}
}

// 5. Rate limiter throttles requests (10 req at 5/s with burst=5 should take > 1s).
func TestDo_RateLimiter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := httpclient.New(httpclient.Config{
		UserAgent:      "test",
		RateLimit:      5,
		Burst:          5,
		MaxRetries:     0,
		InitialBackoff: 1 * time.Millisecond,
	})

	start := time.Now()
	for i := 0; i < 10; i++ {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
		resp, err := c.Do(context.Background(), req)
		if err != nil {
			t.Fatalf("request %d failed: %v", i, err)
		}
		resp.Body.Close()
	}
	elapsed := time.Since(start)
	if elapsed < time.Second {
		t.Fatalf("10 requests at 5/s with burst=5 should take >1s, took %s", elapsed)
	}
}

// 6. Context cancel interrupts rate-limit Wait.
func TestDo_ContextCancelInterruptsWait(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// 1 req/hour, burst=1. First request drains the burst token immediately.
	// Second request must wait ~1 hour — context timeout will interrupt it.
	c := httpclient.New(httpclient.Config{
		UserAgent:      "test",
		RateLimit:      rate.Every(time.Hour),
		Burst:          1,
		MaxRetries:     0,
		InitialBackoff: 1 * time.Millisecond,
	})

	// Drain the burst token.
	req1, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	resp1, err := c.Do(context.Background(), req1)
	if err != nil {
		t.Fatalf("first request failed: %v", err)
	}
	resp1.Body.Close()

	// Second request should block until context expires.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	_, err = c.Do(ctx, req2)
	if err == nil {
		t.Fatal("expected context cancellation error, got nil")
	}
}

// 7. User-Agent header is set on every request.
func TestDo_UserAgent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	const wantUA = "my-custom-agent/1.0"
	c := httpclient.New(httpclient.Config{
		UserAgent:      wantUA,
		RateLimit:      rate.Inf,
		Burst:          100,
		MaxRetries:     0,
		InitialBackoff: 1 * time.Millisecond,
	})

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	resp, err := c.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if gotUA != wantUA {
		t.Fatalf("User-Agent: got %q, want %q", gotUA, wantUA)
	}
}
