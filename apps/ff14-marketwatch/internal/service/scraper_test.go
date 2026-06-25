//go:build integration

package service

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"golang.org/x/time/rate"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
)

func setupScraperTestDB(t *testing.T) *db.Queries {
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
		_, _ = sqlDB.ExecContext(context.Background(), `
			TRUNCATE TABLE market_snapshots, scrape_jobs, items RESTART IDENTITY CASCADE
		`)
		sqlDB.Close()
	})

	return db.New(sqlDB)
}

type fakeWikiScraper struct {
	items []wiki.Item
	err   error
}

func (f *fakeWikiScraper) FetchAllItems(ctx context.Context) ([]wiki.Item, error) {
	return f.items, f.err
}

type fakePriceFetcher struct {
	resp map[int]*universalis.CurrentResponse
	err  error
}

func (f *fakePriceFetcher) FetchMulti(ctx context.Context, worldOrDC string, itemIDs []int) (map[int]*universalis.CurrentResponse, error) {
	return f.resp, f.err
}

// recordingPriceFetcher records each worldOrDC argument passed to FetchMulti.
type recordingPriceFetcher struct {
	resp      map[int]*universalis.CurrentResponse
	calledWith []string
}

func (f *recordingPriceFetcher) FetchMulti(ctx context.Context, worldOrDC string, itemIDs []int) (map[int]*universalis.CurrentResponse, error) {
	f.calledWith = append(f.calledWith, worldOrDC)
	return f.resp, nil
}

func newTestTranslationFetcher() *translation.Fetcher {
	hc := httpclient.New(httpclient.Config{
		UserAgent: "test/1.0",
		RateLimit: rate.Inf,
		Burst:     100,
	})
	return translation.NewFetcher(hc)
}

func latestJob(t *testing.T, q *db.Queries) db.ScrapeJob {
	t.Helper()
	jobs, err := q.ListRecentScrapeJobs(t.Context(), 1)
	if err != nil {
		t.Fatalf("list recent scrape jobs: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	return jobs[0]
}

func TestScrapeWiki_Success(t *testing.T) {
	q := setupScraperTestDB(t)
	wikiC := &fakeWikiScraper{items: []wiki.Item{
		{ItemID: 88101, NameZH: "測試木工品", Level: 50, Job: wiki.JobCRP, Category: wiki.CategoryCrafted},
		{ItemID: 88102, NameZH: "測試鍛造品", Level: 60, Job: wiki.JobBSM, Category: wiki.CategoryCrafted},
	}}
	svc := NewScraperService(q, wikiC, nil, nil, "", "", []string{universalis.DataCenterChocobo})

	result, err := svc.ScrapeWiki(t.Context())
	if err != nil {
		t.Fatalf("ScrapeWiki: %v", err)
	}
	if result.ItemsUpserted != 2 {
		t.Errorf("ItemsUpserted = %d, want 2", result.ItemsUpserted)
	}

	item, err := q.GetItem(t.Context(), 88101)
	if err != nil {
		t.Fatalf("get item: %v", err)
	}
	if item.NameCn != "測試木工品" {
		t.Errorf("NameCn = %q, want 測試木工品", item.NameCn)
	}

	job := latestJob(t, q)
	if job.Status != "success" {
		t.Errorf("job status = %q, want success", job.Status)
	}
	if job.JobType != "wiki_items" {
		t.Errorf("job_type = %q, want wiki_items", job.JobType)
	}
	if !job.ItemsCount.Valid || job.ItemsCount.Int32 != 2 {
		t.Errorf("items_count = %v, want 2", job.ItemsCount)
	}
	if !job.FinishedAt.Valid {
		t.Error("expected finished_at to be set")
	}
}

func TestScrapeWiki_Failure_MarksJobFailed(t *testing.T) {
	q := setupScraperTestDB(t)
	wikiC := &fakeWikiScraper{err: errors.New("wiki unreachable")}
	svc := NewScraperService(q, wikiC, nil, nil, "", "", []string{universalis.DataCenterChocobo})

	_, err := svc.ScrapeWiki(t.Context())
	if err == nil {
		t.Fatal("expected error from ScrapeWiki")
	}

	job := latestJob(t, q)
	if job.Status != "failed" {
		t.Errorf("job status = %q, want failed", job.Status)
	}
	if !job.Error.Valid || job.Error.String == "" {
		t.Error("expected non-empty error message on failed job")
	}
}

func TestScrapePrices_Success(t *testing.T) {
	q := setupScraperTestDB(t)
	if err := q.UpsertItem(t.Context(), db.UpsertItemParams{
		ID: 88103, NameCn: "測試物品", Level: 1, Job: wiki.JobCRP, Category: wiki.CategoryCrafted,
	}); err != nil {
		t.Fatalf("seed item: %v", err)
	}

	priceC := &fakePriceFetcher{resp: map[int]*universalis.CurrentResponse{
		88103: {
			MinPriceNQ:          100,
			MinPriceHQ:          200,
			CurrentAveragePrice: 150.5,
			RegularSaleVelocity: 5.5,
		},
	}}
	svc := NewScraperService(q, nil, priceC, nil, "", "", []string{universalis.DataCenterChocobo})

	result, err := svc.ScrapePrices(t.Context())
	if err != nil {
		t.Fatalf("ScrapePrices: %v", err)
	}
	if result.ItemsProcessed != 1 {
		t.Errorf("ItemsProcessed = %d, want 1", result.ItemsProcessed)
	}
	if result.SnapshotsInserted != 1 {
		t.Errorf("SnapshotsInserted = %d, want 1", result.SnapshotsInserted)
	}

	latest, err := q.GetLatestMarketForItem(t.Context(), db.GetLatestMarketForItemParams{
		ItemID:    88103,
		WorldOrDc: universalis.DataCenterChocobo,
	})
	if err != nil {
		t.Fatalf("get latest market: %v", err)
	}
	if !latest.MinPriceNq.Valid || latest.MinPriceNq.Int32 != 100 {
		t.Errorf("min_price_nq = %v, want 100", latest.MinPriceNq)
	}

	job := latestJob(t, q)
	if job.Status != "success" || job.JobType != "universalis_prices" {
		t.Errorf("job = %+v, want status=success job_type=universalis_prices", job)
	}
}

func TestScrapePrices_Failure_MarksJobFailed(t *testing.T) {
	q := setupScraperTestDB(t)
	priceC := &fakePriceFetcher{err: errors.New("universalis 503")}
	svc := NewScraperService(q, nil, priceC, nil, "", "", []string{universalis.DataCenterChocobo})

	_, err := svc.ScrapePrices(t.Context())
	if err == nil {
		t.Fatal("expected error from ScrapePrices")
	}

	job := latestJob(t, q)
	if job.Status != "failed" {
		t.Errorf("job status = %q, want failed", job.Status)
	}
	if !job.Error.Valid || job.Error.String == "" {
		t.Error("expected non-empty error message on failed job")
	}
}

func TestSyncTranslations_Success(t *testing.T) {
	q := setupScraperTestDB(t)
	if err := q.UpsertItem(t.Context(), db.UpsertItemParams{
		ID: 88104, NameCn: "礦石CN", Level: 1, Job: "MIN", Category: wiki.CategoryCrafted,
	}); err != nil {
		t.Fatalf("seed item: %v", err)
	}

	const tcCSV = "key,0,1,2,3,4,5,6,7,8,9,10,11,12,13\n" +
		"#,Singular,Plural,D1,D2,D3,StackSize,PriceMid,PriceLow,CanBeHq,Name,Sort,UT,ID,GL\n" +
		"int32,str,str,str,str,str,int32,int32,int32,bool,str,X,bit,bit,bit\n" +
		"88104,礦石,礦石之複,,,, 99,1,1,0,礦石,1,0,0,0\n"
	const enCSV = "#,Singular,Plural,Description,Name,StackSize\n" +
		"88104,Ore,Ores,,Ore,999\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tc" {
			_, _ = w.Write([]byte(tcCSV))
		} else {
			_, _ = w.Write([]byte(enCSV))
		}
	}))
	defer srv.Close()

	fetcher := newTestTranslationFetcher()
	svc := NewScraperService(q, nil, nil, fetcher, srv.URL+"/tc", srv.URL+"/en", []string{universalis.DataCenterChocobo})

	result, err := svc.SyncTranslations(t.Context())
	if err != nil {
		t.Fatalf("SyncTranslations: %v", err)
	}
	if result.ItemsUpdated != 1 {
		t.Errorf("ItemsUpdated = %d, want 1", result.ItemsUpdated)
	}
	if result.MissingTC != 0 || result.MissingEN != 0 {
		t.Errorf("missing TC/EN = %d/%d, want 0/0", result.MissingTC, result.MissingEN)
	}

	item, err := q.GetItem(t.Context(), 88104)
	if err != nil {
		t.Fatalf("get item: %v", err)
	}
	if !item.NameTc.Valid || item.NameTc.String != "礦石" {
		t.Errorf("NameTc = %v, want 礦石", item.NameTc)
	}
	if !item.NameEn.Valid || item.NameEn.String != "Ore" {
		t.Errorf("NameEn = %v, want Ore", item.NameEn)
	}

	job := latestJob(t, q)
	if job.Status != "success" || job.JobType != "translations" {
		t.Errorf("job = %+v, want status=success job_type=translations", job)
	}
}

func TestSyncTranslations_Failure_MarksJobFailed(t *testing.T) {
	q := setupScraperTestDB(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "server error", http.StatusInternalServerError)
	}))
	defer srv.Close()

	fetcher := newTestTranslationFetcher()
	svc := NewScraperService(q, nil, nil, fetcher, srv.URL, srv.URL, []string{universalis.DataCenterChocobo})

	_, err := svc.SyncTranslations(t.Context())
	if err == nil {
		t.Fatal("expected error from SyncTranslations")
	}

	job := latestJob(t, q)
	if job.Status != "failed" {
		t.Errorf("job status = %q, want failed", job.Status)
	}
	if !job.Error.Valid || job.Error.String == "" {
		t.Error("expected non-empty error message on failed job")
	}
}

func TestListJobs_RespectsLimit(t *testing.T) {
	q := setupScraperTestDB(t)
	for i := 0; i < 3; i++ {
		if _, err := q.CreateScrapeJob(t.Context(), "wiki_items"); err != nil {
			t.Fatalf("create scrape job %d: %v", i, err)
		}
	}

	svc := NewScraperService(q, nil, nil, nil, "", "", []string{universalis.DataCenterChocobo})
	jobs, err := svc.ListJobs(t.Context(), 2)
	if err != nil {
		t.Fatalf("ListJobs: %v", err)
	}
	if len(jobs) != 2 {
		t.Errorf("len(jobs) = %d, want 2", len(jobs))
	}
}

func TestScrapePrices_PerWorldSnapshots(t *testing.T) {
	q := setupScraperTestDB(t)
	if err := q.UpsertItem(t.Context(), db.UpsertItemParams{
		ID: 88200, NameCn: "多世界測試品", Level: 1, Job: wiki.JobCRP, Category: wiki.CategoryCrafted,
	}); err != nil {
		t.Fatalf("seed item: %v", err)
	}

	allWorlds := append([]string{universalis.DataCenterChocobo}, universalis.ChocoboWorlds...)

	priceC := &recordingPriceFetcher{
		resp: map[int]*universalis.CurrentResponse{
			88200: {MinPriceNQ: 500, RegularSaleVelocity: 2.0},
		},
	}
	svc := NewScraperService(q, nil, priceC, nil, "", "", allWorlds)

	result, err := svc.ScrapePrices(t.Context())
	if err != nil {
		t.Fatalf("ScrapePrices: %v", err)
	}

	// FetchMulti should have been called once per world (9 total).
	if len(priceC.calledWith) != len(allWorlds) {
		t.Errorf("FetchMulti called %d times, want %d", len(priceC.calledWith), len(allWorlds))
	}
	for i, w := range allWorlds {
		if priceC.calledWith[i] != w {
			t.Errorf("call[%d] world = %q, want %q", i, priceC.calledWith[i], w)
		}
	}

	// DC aggregate must be first.
	if priceC.calledWith[0] != universalis.DataCenterChocobo {
		t.Errorf("first call world = %q, want DC %q", priceC.calledWith[0], universalis.DataCenterChocobo)
	}

	// One snapshot per world.
	if result.SnapshotsInserted != len(allWorlds) {
		t.Errorf("SnapshotsInserted = %d, want %d", result.SnapshotsInserted, len(allWorlds))
	}
	if result.WorldsScraped != len(allWorlds) {
		t.Errorf("WorldsScraped = %d, want %d", result.WorldsScraped, len(allWorlds))
	}

	// Verify DC snapshot exists in DB.
	latest, err := q.GetLatestMarketForItem(t.Context(), db.GetLatestMarketForItemParams{
		ItemID:    88200,
		WorldOrDc: universalis.DataCenterChocobo,
	})
	if err != nil {
		t.Fatalf("get DC latest market: %v", err)
	}
	if !latest.MinPriceNq.Valid || latest.MinPriceNq.Int32 != 500 {
		t.Errorf("DC min_price_nq = %v, want 500", latest.MinPriceNq)
	}

	// Verify one individual world snapshot exists.
	latestWorld, err := q.GetLatestMarketForItem(t.Context(), db.GetLatestMarketForItemParams{
		ItemID:    88200,
		WorldOrDc: universalis.ChocoboWorlds[0],
	})
	if err != nil {
		t.Fatalf("get world latest market: %v", err)
	}
	if !latestWorld.MinPriceNq.Valid || latestWorld.MinPriceNq.Int32 != 500 {
		t.Errorf("world min_price_nq = %v, want 500", latestWorld.MinPriceNq)
	}
}
