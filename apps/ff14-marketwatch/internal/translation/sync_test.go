package translation_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

// mockItemUpdater satisfies translation.ItemUpdater without a real database.
type mockItemUpdater struct {
	items   []db.Item
	updated []db.UpdateItemTranslationParams
}

func (m *mockItemUpdater) ListAllItems(ctx context.Context) ([]db.Item, error) {
	return m.items, nil
}

func (m *mockItemUpdater) UpdateItemTranslation(ctx context.Context, arg db.UpdateItemTranslationParams) error {
	m.updated = append(m.updated, arg)
	return nil
}

func newTestFetcherForSync(t *testing.T) *translation.Fetcher {
	t.Helper()
	hc := httpclient.New(httpclient.Config{
		UserAgent: "test/1.0",
		RateLimit: rate.Inf,
		Burst:     100,
	})
	return translation.NewFetcher(hc)
}

func TestFetchAndSync_Success(t *testing.T) {
	const tcCSV = "key,0,1,2,3,4,5,6,7,8,9,10,11,12,13\n" +
		"#,Singular,Plural,D1,D2,D3,StackSize,PriceMid,PriceLow,CanBeHq,Name,Sort,UT,ID,GL\n" +
		"int32,str,str,str,str,str,int32,int32,int32,bool,str,X,bit,bit,bit\n" +
		"42,風之碎晶,風之碎晶之複,,,, 99,3,2,0,風之碎晶,1,0,0,0\n"
	const enCSV = "#,Singular,Plural,Description,Name,StackSize\n" +
		"42,Wind Shard,Wind Shards,,Wind Shard,99\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tc" {
			_, _ = w.Write([]byte(tcCSV))
		} else {
			_, _ = w.Write([]byte(enCSV))
		}
	}))
	defer srv.Close()

	mock := &mockItemUpdater{
		items: []db.Item{{ID: 42, NameCn: "test"}},
	}
	fetcher := newTestFetcherForSync(t)

	updated, missingTC, missingEN, err := translation.FetchAndSync(
		t.Context(), mock, fetcher,
		srv.URL+"/tc",
		srv.URL+"/en",
	)
	if err != nil {
		t.Fatalf("FetchAndSync: %v", err)
	}
	if updated != 1 {
		t.Errorf("updated: got %d, want 1", updated)
	}
	if missingTC != 0 || missingEN != 0 {
		t.Errorf("missing: TC=%d EN=%d, want 0/0", missingTC, missingEN)
	}
	if len(mock.updated) != 1 {
		t.Fatalf("UpdateItemTranslation call count: got %d, want 1", len(mock.updated))
	}
	if mock.updated[0].NameTc.String != "風之碎晶" {
		t.Errorf("NameTc: got %q, want 風之碎晶", mock.updated[0].NameTc.String)
	}
	if mock.updated[0].NameEn.String != "Wind Shard" {
		t.Errorf("NameEn: got %q, want Wind Shard", mock.updated[0].NameEn.String)
	}
}

func TestFetchAndSync_MissingItems(t *testing.T) {
	// Item 99 exists in DB but not in CSVs → missingTC=1, missingEN=1.
	const tcCSV = "key,0,1,2,3,4,5,6,7,8,9,10,11,12,13\n" +
		"#,Singular,Plural,D1,D2,D3,StackSize,PriceMid,PriceLow,CanBeHq,Name,Sort,UT,ID,GL\n" +
		"int32,str,str,str,str,str,int32,int32,int32,bool,str,X,bit,bit,bit\n" +
		"1,アイテム,アイテム之複,,,, 99,3,2,0,アイテム,1,0,0,0\n"
	const enCSV = "#,Singular,Plural,Description,Name,StackSize\n" +
		"1,Item,Items,,Item,99\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tc" {
			_, _ = w.Write([]byte(tcCSV))
		} else {
			_, _ = w.Write([]byte(enCSV))
		}
	}))
	defer srv.Close()

	mock := &mockItemUpdater{
		items: []db.Item{{ID: 99, NameCn: "missing item"}},
	}
	fetcher := newTestFetcherForSync(t)

	updated, missingTC, missingEN, err := translation.FetchAndSync(
		t.Context(), mock, fetcher,
		srv.URL+"/tc",
		srv.URL+"/en",
	)
	if err != nil {
		t.Fatalf("FetchAndSync: %v", err)
	}
	if updated != 1 {
		t.Errorf("updated: got %d, want 1", updated)
	}
	if missingTC != 1 {
		t.Errorf("missingTC: got %d, want 1", missingTC)
	}
	if missingEN != 1 {
		t.Errorf("missingEN: got %d, want 1", missingEN)
	}
	// Should still have called UpdateItemTranslation with empty strings.
	if len(mock.updated) != 1 {
		t.Fatalf("UpdateItemTranslation calls: got %d, want 1", len(mock.updated))
	}
	arg := mock.updated[0]
	if arg.NameTc.Valid {
		t.Errorf("NameTc should be null for missing item, got %v", arg.NameTc)
	}
	if arg.NameEn.Valid {
		t.Errorf("NameEn should be null for missing item, got %v", arg.NameEn)
	}
}

func TestFetchAndSync_FetchError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "server error", http.StatusInternalServerError)
	}))
	defer srv.Close()

	fetcher := newTestFetcherForSync(t)
	_, _, _, err := translation.FetchAndSync(t.Context(), nil, fetcher, srv.URL, srv.URL)
	if err == nil {
		t.Error("expected error when fetch returns 500, got nil")
	}
}

func TestNullStringContract(t *testing.T) {
	cases := []struct {
		input string
		valid bool
	}{
		{"", false},
		{"hello", true},
		{"風之碎晶", true},
	}
	for _, c := range cases {
		ns := sql.NullString{String: c.input, Valid: c.input != ""}
		if ns.Valid != c.valid {
			t.Errorf("input=%q: Valid=%v, want %v", c.input, ns.Valid, c.valid)
		}
	}
}
