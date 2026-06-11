package translation_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

func newTestFetcher(t *testing.T) *translation.Fetcher {
	t.Helper()
	hc := httpclient.New(httpclient.Config{
		UserAgent: "test/1.0",
		RateLimit: rate.Inf,
		Burst:     100,
	})
	return translation.NewFetcher(hc)
}

func TestFetcher_Fetch_TC(t *testing.T) {
	const csv = "key,0,1,2,3,4,5,6,7,8,9,10,11,12,13\n" +
		"#,Singular,Plural,D1,D2,D3,StackSize,PriceMid,PriceLow,CanBeHq,Name,Sort,UT,ID,GL\n" +
		"int32,str,str,str,str,str,int32,int32,int32,bool,str,X,bit,bit,bit\n" +
		"0,,,,,,0,0,0,0,,1,0,0,0\n" +
		"1,風之碎晶,風之碎晶之複,,,, 99,3,2,0,風之碎晶,1,0,0,0\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(csv))
	}))
	defer srv.Close()

	f := newTestFetcher(t)
	m, err := f.Fetch(t.Context(), srv.URL, translation.TCParser{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}

	if m[1] != "風之碎晶" {
		t.Errorf("id=1: got %q, want 風之碎晶", m[1])
	}
	if _, ok := m[0]; ok {
		t.Error("id=0 should be filtered")
	}
}

func TestFetcher_Fetch_EN(t *testing.T) {
	const csv = "#,Singular,Plural,Description,Name,StackSize\n" +
		"0,,,,, 0\n" +
		"1,Wind Shard,Wind Shards,,Wind Shard,99\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(csv))
	}))
	defer srv.Close()

	f := newTestFetcher(t)
	m, err := f.Fetch(t.Context(), srv.URL, translation.ENParser{})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}

	if m[1] != "Wind Shard" {
		t.Errorf("id=1: got %q, want Wind Shard", m[1])
	}
}

func TestFetcher_Fetch_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	f := newTestFetcher(t)
	_, err := f.Fetch(t.Context(), srv.URL, translation.ENParser{})
	if err == nil {
		t.Error("expected error on HTTP 404")
	}
}
