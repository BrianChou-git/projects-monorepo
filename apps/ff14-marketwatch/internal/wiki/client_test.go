package wiki_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

// wikiAPIResponse mirrors the MediaWiki action=parse&prop=text envelope.
type wikiAPIResponse struct {
	Parse struct {
		Text struct {
			Content string `json:"*"`
		} `json:"text"`
	} `json:"parse"`
}

func newTestHTTPClient() *httpclient.Client {
	return httpclient.New(httpclient.Config{
		UserAgent:      "test-agent",
		RateLimit:      rate.Inf,
		Burst:          100,
		MaxRetries:     2,
		InitialBackoff: 1 * time.Millisecond,
	})
}

// htmlEnvelope wraps an HTML string into the MediaWiki API JSON envelope.
func htmlEnvelope(html string) []byte {
	resp := wikiAPIResponse{}
	resp.Parse.Text.Content = html
	b, _ := json.Marshal(resp)
	return b
}

// 1. FetchPage happy path: mock returns valid JSON, client returns HTML content.
func TestFetchPage_HappyPath(t *testing.T) {
	const wantHTML = "<table><tr><td>1</td></tr></table>"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify the request includes the page parameter in the URL.
		if r.URL.Query().Get("action") != "parse" {
			t.Errorf("expected action=parse, got %q", r.URL.Query().Get("action"))
		}
		if r.URL.Query().Get("prop") != "text" {
			t.Errorf("expected prop=text, got %q", r.URL.Query().Get("prop"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(htmlEnvelope(wantHTML))
	}))
	defer srv.Close()

	c := wiki.New(newTestHTTPClient(), srv.URL)
	got, err := c.FetchPage(context.Background(), "筹备军需品列表/刻木匠")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != wantHTML {
		t.Errorf("got HTML %q, want %q", got, wantHTML)
	}
}

// 2. FetchPage returns error when JSON is missing parse.text.*.
func TestFetchPage_MissingTextField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"parse":{"title":"test"}}`))
	}))
	defer srv.Close()

	c := wiki.New(newTestHTTPClient(), srv.URL)
	_, err := c.FetchPage(context.Background(), "test-page")
	if err == nil {
		t.Error("expected error for missing parse.text.*, got nil")
	}
}

// 3. FetchPage retries on 5xx and succeeds after recovery.
func TestFetchPage_5xxRetry(t *testing.T) {
	var attempts atomic.Int32
	const wantHTML = "<table><tr><td>1</td></tr></table>"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(htmlEnvelope(wantHTML))
	}))
	defer srv.Close()

	c := wiki.New(newTestHTTPClient(), srv.URL)
	got, err := c.FetchPage(context.Background(), "test-page")
	if err != nil {
		t.Fatalf("unexpected error after retry: %v", err)
	}
	if got != wantHTML {
		t.Errorf("got %q, want %q", got, wantHTML)
	}
	if attempts.Load() != 3 {
		t.Errorf("got %d attempts, want 3", attempts.Load())
	}
}

// 4. FetchPage returns error when HTTP status is non-2xx (after retries exhausted).
func TestFetchPage_NonOKStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	hc := httpclient.New(httpclient.Config{
		UserAgent:      "test",
		RateLimit:      rate.Inf,
		Burst:          100,
		MaxRetries:     0,
		InitialBackoff: 1 * time.Millisecond,
	})
	c := wiki.New(hc, srv.URL)
	_, err := c.FetchPage(context.Background(), "test-page")
	if err == nil {
		t.Error("expected error for 500 response, got nil")
	}
}

// minimalJobHTML returns a single-item HTML page for any job code.
// Used by FetchAllItems tests so that ParseJobPage succeeds on each sub-page.
func minimalJobHTML(job string) string {
	return `<table><tbody>` +
		`<tr><td>1</td><td>` +
		`<span class="item-link" data-name="1234" data-type="item">` +
		`<span class="link-block"><span class="item-baseinfo">` +
		`<span class="item-name"><a href="/wiki/物品:测试物品">测试物品</a></span>` +
		`</span></span></span>` +
		`</td><td></td><td></td></tr>` +
		`</tbody></table>`
}

// 5. FetchAllItems makes exactly 8 requests (one per crafting job) and combines results.
func TestFetchAllItems_MakesEightRequests(t *testing.T) {
	var requestCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write(htmlEnvelope(minimalJobHTML("")))
	}))
	defer srv.Close()

	c := wiki.New(newTestHTTPClient(), srv.URL)
	items, err := c.FetchAllItems(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if requestCount.Load() != 8 {
		t.Errorf("got %d requests, want 8 (one per crafting job)", requestCount.Load())
	}
	if len(items) != 8 {
		t.Errorf("got %d items, want 8 (1 per job × 8 jobs)", len(items))
	}
}

// 6. FetchAllItems propagates error when a job sub-page fetch fails.
func TestFetchAllItems_PropagatesError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	hc := httpclient.New(httpclient.Config{
		UserAgent:      "test",
		RateLimit:      rate.Inf,
		Burst:          100,
		MaxRetries:     0,
		InitialBackoff: 1 * time.Millisecond,
	})
	c := wiki.New(hc, srv.URL)
	_, err := c.FetchAllItems(context.Background())
	if err == nil {
		t.Error("expected error when sub-page fetch fails, got nil")
	}
}
