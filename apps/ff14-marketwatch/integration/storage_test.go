//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

func setupTestDB(t *testing.T) (*sql.DB, *db.Queries) {
	t.Helper()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}

	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	goose.SetBaseFS(db.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.Up(sqlDB, "migrations"); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	t.Cleanup(func() {
		sqlDB.ExecContext(context.Background(), `
			TRUNCATE TABLE market_snapshots, scrape_jobs, items RESTART IDENTITY CASCADE
		`)
		sqlDB.Close()
	})

	return sqlDB, db.New(sqlDB)
}

// TestUpsertItem_NewAndUpdate verifies upsert creates a new item and then updates it.
func TestUpsertItem_NewAndUpdate(t *testing.T) {
	_, q := setupTestDB(t)
	ctx := context.Background()

	params := db.UpsertItemParams{
		ID:       99999,
		NameCn:   "測試物品",
		Level:    50,
		Job:      "CRP",
		Category: "軍需品",
	}
	if err := q.UpsertItem(ctx, params); err != nil {
		t.Fatalf("first upsert: %v", err)
	}

	item, err := q.GetItem(ctx, 99999)
	if err != nil {
		t.Fatalf("get item: %v", err)
	}
	if item.NameCn != "測試物品" {
		t.Errorf("NameCn: got %q, want 測試物品", item.NameCn)
	}
	if item.Level != 50 {
		t.Errorf("Level: got %d, want 50", item.Level)
	}

	// update via second upsert
	params.NameCn = "更新物品"
	params.Level = 80
	if err := q.UpsertItem(ctx, params); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	item2, err := q.GetItem(ctx, 99999)
	if err != nil {
		t.Fatalf("get item after update: %v", err)
	}
	if item2.NameCn != "更新物品" {
		t.Errorf("updated NameCn: got %q, want 更新物品", item2.NameCn)
	}
	if item2.Level != 80 {
		t.Errorf("updated Level: got %d, want 80", item2.Level)
	}
}

// TestUpdateItemTranslation_NullableNameTC confirms name_tc can be null and then updated.
func TestUpdateItemTranslation_NullableNameTC(t *testing.T) {
	_, q := setupTestDB(t)
	ctx := context.Background()

	if err := q.UpsertItem(ctx, db.UpsertItemParams{
		ID: 99998, NameCn: "翻譯測試", Level: 1, Job: "BSM", Category: "軍需品",
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	item, _ := q.GetItem(ctx, 99998)
	if item.NameTc.Valid {
		t.Error("expected NameTc to be NULL initially")
	}

	if err := q.UpdateItemTranslation(ctx, db.UpdateItemTranslationParams{
		ID:     99998,
		NameTc: sql.NullString{String: "鍛造測試", Valid: true},
		NameEn: sql.NullString{String: "Forge Test", Valid: true},
	}); err != nil {
		t.Fatalf("update translation: %v", err)
	}

	item2, _ := q.GetItem(ctx, 99998)
	if !item2.NameTc.Valid || item2.NameTc.String != "鍛造測試" {
		t.Errorf("NameTc: got %v, want 鍛造測試", item2.NameTc)
	}
	if !item2.NameEn.Valid || item2.NameEn.String != "Forge Test" {
		t.Errorf("NameEn: got %v, want Forge Test", item2.NameEn)
	}
}

// TestInsertMarketSnapshot_AndLatestView writes two snapshots for the same item and
// verifies latest_market view returns only the most recent one.
func TestInsertMarketSnapshot_AndLatestView(t *testing.T) {
	_, q := setupTestDB(t)
	ctx := context.Background()

	if err := q.UpsertItem(ctx, db.UpsertItemParams{
		ID: 99997, NameCn: "市場測試", Level: 1, Job: "CUL", Category: "軍需品",
	}); err != nil {
		t.Fatalf("upsert item: %v", err)
	}

	snap1 := db.InsertMarketSnapshotParams{
		ItemID:     99997,
		WorldOrDc:  "陸行鳥",
		MinPriceNq: sql.NullInt32{Int32: 100, Valid: true},
	}
	if err := q.InsertMarketSnapshot(ctx, snap1); err != nil {
		t.Fatalf("insert snap1: %v", err)
	}

	// small sleep to ensure fetched_at differs
	time.Sleep(10 * time.Millisecond)

	snap2 := db.InsertMarketSnapshotParams{
		ItemID:     99997,
		WorldOrDc:  "陸行鳥",
		MinPriceNq: sql.NullInt32{Int32: 200, Valid: true},
	}
	if err := q.InsertMarketSnapshot(ctx, snap2); err != nil {
		t.Fatalf("insert snap2: %v", err)
	}

	latest, err := q.GetLatestMarketForItem(ctx, db.GetLatestMarketForItemParams{
		ItemID:    99997,
		WorldOrDc: "陸行鳥",
	})
	if err != nil {
		t.Fatalf("get latest market: %v", err)
	}
	if !latest.MinPriceNq.Valid || latest.MinPriceNq.Int32 != 200 {
		t.Errorf("latest min_price_nq: got %v, want 200", latest.MinPriceNq)
	}
}

// TestScrapeJob_Lifecycle verifies CreateScrapeJob → FinishScrapeJob state transitions.
func TestScrapeJob_Lifecycle(t *testing.T) {
	_, q := setupTestDB(t)
	ctx := context.Background()

	jobID, err := q.CreateScrapeJob(ctx, "wiki_items")
	if err != nil {
		t.Fatalf("create scrape job: %v", err)
	}
	if jobID == 0 {
		t.Fatal("expected non-zero job ID")
	}

	jobs, err := q.ListRecentScrapeJobs(ctx, 5)
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs) == 0 {
		t.Fatal("expected at least 1 job")
	}
	running := jobs[0]
	if running.Status != "running" {
		t.Errorf("status after create: got %q, want running", running.Status)
	}
	if running.JobType != "wiki_items" {
		t.Errorf("job_type: got %q, want wiki_items", running.JobType)
	}

	if err := q.FinishScrapeJob(ctx, db.FinishScrapeJobParams{
		ID:         jobID,
		Status:     "success",
		ItemsCount: sql.NullInt32{Int32: 42, Valid: true},
		Error:      sql.NullString{},
	}); err != nil {
		t.Fatalf("finish scrape job: %v", err)
	}

	jobs2, _ := q.ListRecentScrapeJobs(ctx, 5)
	done := jobs2[0]
	if done.Status != "success" {
		t.Errorf("status after finish: got %q, want success", done.Status)
	}
	if !done.ItemsCount.Valid || done.ItemsCount.Int32 != 42 {
		t.Errorf("items_count: got %v, want 42", done.ItemsCount)
	}
	if !done.FinishedAt.Valid {
		t.Error("expected finished_at to be set")
	}
}

// TestRefreshItemsEndToEnd verifies the full items pipeline:
// mock wiki client → upsert items → mock translation fetcher → update translations.
func TestRefreshItemsEndToEnd(t *testing.T) {
	_, q := setupTestDB(t)
	ctx := context.Background()

	// mock translation server serving TC and EN CSV
	const tcCSV = "key,0,1,2,3,4,5,6,7,8,9,10,11,12,13\n" +
		"#,Singular,Plural,D1,D2,D3,StackSize,PriceMid,PriceLow,CanBeHq,Name,Sort,UT,ID,GL\n" +
		"int32,str,str,str,str,str,int32,int32,int32,bool,str,X,bit,bit,bit\n" +
		"99996,礦石,礦石之複,,,, 99,1,1,0,礦石,1,0,0,0\n"
	const enCSV = "#,Singular,Plural,Description,Name,StackSize\n" +
		"99996,Ore,Ores,,Ore,999\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tc") {
			_, _ = w.Write([]byte(tcCSV))
		} else {
			_, _ = w.Write([]byte(enCSV))
		}
	}))
	defer srv.Close()

	// seed one item directly (simulates wiki upsert)
	if err := q.UpsertItem(ctx, db.UpsertItemParams{
		ID: 99996, NameCn: "礦石CN", Level: 1, Job: "MIN", Category: "軍需品",
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	hc := httpclient.New(httpclient.Config{
		UserAgent: "test/1.0",
		RateLimit: rate.Inf,
		Burst:     100,
	})
	fetcher := translation.NewFetcher(hc)

	updated, missingTC, missingEN, err := translation.FetchAndSync(
		ctx, q, fetcher,
		srv.URL+"/tc",
		srv.URL+"/en",
	)
	if err != nil {
		t.Fatalf("FetchAndSync: %v", err)
	}

	if updated != 1 {
		t.Errorf("updated: got %d, want 1", updated)
	}
	if missingTC != 0 {
		t.Errorf("missingTC: got %d, want 0", missingTC)
	}
	if missingEN != 0 {
		t.Errorf("missingEN: got %d, want 0", missingEN)
	}

	item, err := q.GetItem(ctx, 99996)
	if err != nil {
		t.Fatalf("get item: %v", err)
	}
	if !item.NameTc.Valid || item.NameTc.String != "礦石" {
		t.Errorf("NameTc: got %v, want 礦石", item.NameTc)
	}
	if !item.NameEn.Valid || item.NameEn.String != "Ore" {
		t.Errorf("NameEn: got %v, want Ore", item.NameEn)
	}
}
