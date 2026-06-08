package universalis_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

func newTestHTTPClient() *httpclient.Client {
	return httpclient.New(httpclient.Config{
		UserAgent:      "test-agent",
		RateLimit:      rate.Inf,
		Burst:          100,
		MaxRetries:     2,
		InitialBackoff: 1 * time.Millisecond,
	})
}

// 1. FetchSingle happy path.
func TestFetchSingle_HappyPath(t *testing.T) {
	want := universalis.CurrentResponse{
		ItemID:              5057,
		MinPrice:            2,
		MinPriceNQ:          2,
		MinPriceHQ:          40,
		RegularSaleVelocity: 6.74,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/陸行鳥/5057" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(want)
	}))
	defer srv.Close()

	c := universalis.NewWithBaseURL(newTestHTTPClient(), srv.URL)
	got, err := c.FetchSingle(context.Background(), "陸行鳥", 5057)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ItemID != want.ItemID {
		t.Errorf("ItemID: got %d, want %d", got.ItemID, want.ItemID)
	}
	if got.MinPrice != want.MinPrice {
		t.Errorf("MinPrice: got %d, want %d", got.MinPrice, want.MinPrice)
	}
	if got.RegularSaleVelocity != want.RegularSaleVelocity {
		t.Errorf("RegularSaleVelocity: got %f, want %f", got.RegularSaleVelocity, want.RegularSaleVelocity)
	}
}

// 2a. FetchMulti with a single ID uses FetchSingle path (CurrentResponse format, not MultiItemResponse).
func TestFetchMulti_SingleID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Universalis returns CurrentResponse directly for single-item paths.
		_ = json.NewEncoder(w).Encode(universalis.CurrentResponse{ItemID: 5057, MinPrice: 42})
	}))
	defer srv.Close()

	c := universalis.NewWithBaseURL(newTestHTTPClient(), srv.URL)
	result, err := c.FetchMulti(context.Background(), "陸行鳥", []int{5057})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, ok := result[5057]
	if !ok {
		t.Fatal("item 5057 not in result map")
	}
	if got.MinPrice != 42 {
		t.Errorf("MinPrice: got %d, want 42", got.MinPrice)
	}
}

// 2. FetchMulti batches 250 IDs into 3 requests (100+100+50).
func TestFetchMulti_AutoBatch(t *testing.T) {
	var requestCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		// Return an empty MultiItemResponse for each batch.
		_ = json.NewEncoder(w).Encode(universalis.MultiItemResponse{
			Items: map[string]universalis.CurrentResponse{},
		})
	}))
	defer srv.Close()

	ids := make([]int, 250)
	for i := range ids {
		ids[i] = i + 1
	}

	c := universalis.NewWithBaseURL(newTestHTTPClient(), srv.URL)
	_, err := c.FetchMulti(context.Background(), "陸行鳥", ids)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if requestCount.Load() != 3 {
		t.Errorf("got %d requests for 250 IDs, want 3 (100+100+50)", requestCount.Load())
	}
}

// 3. FetchMulti handles partial unresolvedItems correctly.
func TestFetchMulti_UnresolvedItems(t *testing.T) {
	resolved := universalis.CurrentResponse{ItemID: 100, MinPrice: 500}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(universalis.MultiItemResponse{
			Items:           map[string]universalis.CurrentResponse{"100": resolved},
			UnresolvedItems: []int{999},
		})
	}))
	defer srv.Close()

	c := universalis.NewWithBaseURL(newTestHTTPClient(), srv.URL)
	result, err := c.FetchMulti(context.Background(), "陸行鳥", []int{100, 999})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := result[999]; ok {
		t.Error("unresolved item 999 should not appear in result")
	}
	if got := result[100]; got == nil || got.MinPrice != 500 {
		t.Errorf("resolved item 100: got %v, want MinPrice=500", got)
	}
}

// 4. 5xx causes retries; success after N failures.
func TestFetchSingle_5xxRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(universalis.CurrentResponse{ItemID: 5057, MinPrice: 1})
	}))
	defer srv.Close()

	c := universalis.NewWithBaseURL(newTestHTTPClient(), srv.URL)
	got, err := c.FetchSingle(context.Background(), "陸行鳥", 5057)
	if err != nil {
		t.Fatalf("unexpected error after retry: %v", err)
	}
	if got.MinPrice != 1 {
		t.Errorf("MinPrice: got %d, want 1", got.MinPrice)
	}
	if attempts.Load() != 3 {
		t.Errorf("got %d attempts, want 3", attempts.Load())
	}
}

// 5. FetchDataCenters happy path.
func TestFetchDataCenters_HappyPath(t *testing.T) {
	want := []universalis.DataCenter{
		{Name: "陸行鳥", Region: "繁中服", Worlds: []int{4028, 4029, 4030}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/data-centers" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(want)
	}))
	defer srv.Close()

	c := universalis.NewWithBaseURL(newTestHTTPClient(), srv.URL)
	dcs, err := c.FetchDataCenters(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(dcs) != 1 {
		t.Fatalf("got %d data centers, want 1", len(dcs))
	}
	if dcs[0].Name != "陸行鳥" {
		t.Errorf("DC name: got %q, want %q", dcs[0].Name, "陸行鳥")
	}
	if dcs[0].Region != "繁中服" {
		t.Errorf("DC region: got %q, want %q", dcs[0].Region, "繁中服")
	}
}
