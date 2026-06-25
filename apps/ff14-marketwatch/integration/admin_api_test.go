//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/handler"
	appMiddleware "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/middleware"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

const testAdminToken = "test-admin-token"

// fakeAdminWikiScraper and fakeAdminPriceFetcher avoid real network calls
// (real wiki.huijiwiki.com is Cloudflare-gated and Universalis batch
// fetches are slow), matching the mocked-dependency convention already used
// by storage_test.go's TestRefreshItemsEndToEnd.
type fakeAdminWikiScraper struct {
	items []wiki.Item
	err   error
}

func (f *fakeAdminWikiScraper) FetchAllItems(ctx context.Context) ([]wiki.Item, error) {
	return f.items, f.err
}

type fakeAdminPriceFetcher struct {
	resp map[int]*universalis.CurrentResponse
	err  error
}

func (f *fakeAdminPriceFetcher) FetchMulti(ctx context.Context, worldOrDC string, itemIDs []int) (map[int]*universalis.CurrentResponse, error) {
	return f.resp, f.err
}

func buildAdminTestRouter(t *testing.T, scraperSvc *service.ScraperService) http.Handler {
	t.Helper()
	adminH := handler.NewAdminHandler(scraperSvc)
	r := chi.NewRouter()
	r.Route("/api/v1/admin", func(r chi.Router) {
		r.Use(appMiddleware.RequireBearerToken(testAdminToken))
		r.Post("/scrape/wiki", adminH.ScrapeWiki)
		r.Post("/scrape/prices", adminH.ScrapePrices)
		r.Post("/sync/translations", adminH.SyncTranslations)
		r.Get("/jobs", adminH.ListJobs)
	})
	return r
}

func newAdminTestTranslationFetcher() *translation.Fetcher {
	hc := httpclient.New(httpclient.Config{
		UserAgent: "test/1.0",
		RateLimit: rate.Inf,
		Burst:     100,
	})
	return translation.NewFetcher(hc)
}

func authedRequest(method, url string) *http.Request {
	req, _ := http.NewRequest(method, url, nil)
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	return req
}

func TestAdminScrapeWiki_Unauthorized(t *testing.T) {
	_, q := setupTestDB(t)
	svc := service.NewScraperService(q, &fakeAdminWikiScraper{}, nil, nil, "", "", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/admin/scrape/wiki", "application/json", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAdminScrapePrices_Unauthorized(t *testing.T) {
	_, q := setupTestDB(t)
	svc := service.NewScraperService(q, nil, &fakeAdminPriceFetcher{}, nil, "", "", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/admin/scrape/prices", "application/json", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAdminSyncTranslations_Unauthorized(t *testing.T) {
	_, q := setupTestDB(t)
	svc := service.NewScraperService(q, nil, nil, newAdminTestTranslationFetcher(), "http://example.invalid/tc", "http://example.invalid/en", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/admin/sync/translations", "application/json", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAdminListJobs_Unauthorized(t *testing.T) {
	_, q := setupTestDB(t)
	svc := service.NewScraperService(q, nil, nil, nil, "", "", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/admin/jobs")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

// TestAdminFlow_ScrapeThenSyncThenListJobs exercises the primary admin
// happy path: scrape wiki items, sync their translations, then confirm
// both runs show up in the jobs list. Wiki and CSV sources are faked
// (see fakeAdminWikiScraper) to keep this deterministic and fast.
func TestAdminFlow_ScrapeThenSyncThenListJobs(t *testing.T) {
	_, q := setupTestDB(t)

	wikiC := &fakeAdminWikiScraper{items: []wiki.Item{
		{ItemID: 88201, NameZH: "流程木工品", Level: 70, Job: wiki.JobCRP, Category: wiki.CategoryCrafted},
		{ItemID: 88202, NameZH: "流程鍛造品", Level: 75, Job: wiki.JobBSM, Category: wiki.CategoryCrafted},
		{ItemID: 88203, NameZH: "流程烹調品", Level: 80, Job: wiki.JobCUL, Category: wiki.CategoryCrafted},
	}}

	const tcCSV = "key,0,1,2,3,4,5,6,7,8,9,10,11,12,13\n" +
		"#,Singular,Plural,D1,D2,D3,StackSize,PriceMid,PriceLow,CanBeHq,Name,Sort,UT,ID,GL\n" +
		"int32,str,str,str,str,str,int32,int32,int32,bool,str,X,bit,bit,bit\n" +
		"88201,流程木工品TC,流程木工品TC之複,,,, 99,1,1,0,流程木工品TC,1,0,0,0\n" +
		"88202,流程鍛造品TC,流程鍛造品TC之複,,,, 99,1,1,0,流程鍛造品TC,1,0,0,0\n" +
		"88203,流程烹調品TC,流程烹調品TC之複,,,, 99,1,1,0,流程烹調品TC,1,0,0,0\n"
	const enCSV = "#,Singular,Plural,Description,Name,StackSize\n" +
		"88201,Flow Carpentry,Flow Carpentries,,Flow Carpentry,99\n" +
		"88202,Flow Smithing,Flow Smithings,,Flow Smithing,99\n" +
		"88203,Flow Cooking,Flow Cookings,,Flow Cooking,99\n"

	csvSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tc" {
			_, _ = w.Write([]byte(tcCSV))
		} else {
			_, _ = w.Write([]byte(enCSV))
		}
	}))
	defer csvSrv.Close()

	svc := service.NewScraperService(q, wikiC, nil, newAdminTestTranslationFetcher(), csvSrv.URL+"/tc", csvSrv.URL+"/en", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	// 1. scrape wiki
	scrapeResp, err := httpClient().Do(authedRequest(http.MethodPost, srv.URL+"/api/v1/admin/scrape/wiki"))
	if err != nil {
		t.Fatalf("scrape/wiki: %v", err)
	}
	defer scrapeResp.Body.Close()
	if scrapeResp.StatusCode != http.StatusOK {
		t.Fatalf("scrape/wiki status = %d, want 200", scrapeResp.StatusCode)
	}
	var scrapeBody struct {
		ItemsUpserted int `json:"items_upserted"`
	}
	if err := json.NewDecoder(scrapeResp.Body).Decode(&scrapeBody); err != nil {
		t.Fatalf("decode scrape/wiki body: %v", err)
	}
	if scrapeBody.ItemsUpserted != 3 {
		t.Errorf("items_upserted = %d, want 3", scrapeBody.ItemsUpserted)
	}

	// 2. sync translations
	syncResp, err := httpClient().Do(authedRequest(http.MethodPost, srv.URL+"/api/v1/admin/sync/translations"))
	if err != nil {
		t.Fatalf("sync/translations: %v", err)
	}
	defer syncResp.Body.Close()
	if syncResp.StatusCode != http.StatusOK {
		t.Fatalf("sync/translations status = %d, want 200", syncResp.StatusCode)
	}
	var syncBody struct {
		ItemsUpdated int `json:"items_updated"`
		MissingTC    int `json:"missing_tc"`
		MissingEN    int `json:"missing_en"`
	}
	if err := json.NewDecoder(syncResp.Body).Decode(&syncBody); err != nil {
		t.Fatalf("decode sync/translations body: %v", err)
	}
	if syncBody.ItemsUpdated != 3 {
		t.Errorf("items_updated = %d, want 3", syncBody.ItemsUpdated)
	}
	if syncBody.MissingTC != 0 || syncBody.MissingEN != 0 {
		t.Errorf("missing TC/EN = %d/%d, want 0/0", syncBody.MissingTC, syncBody.MissingEN)
	}

	// 3. list jobs: newest first, most recent should be the translations job
	jobsResp, err := httpClient().Do(authedRequest(http.MethodGet, srv.URL+"/api/v1/admin/jobs?limit=5"))
	if err != nil {
		t.Fatalf("jobs: %v", err)
	}
	defer jobsResp.Body.Close()
	if jobsResp.StatusCode != http.StatusOK {
		t.Fatalf("jobs status = %d, want 200", jobsResp.StatusCode)
	}
	type jobDTO struct {
		ID         int64   `json:"id"`
		JobType    string  `json:"job_type"`
		Status     string  `json:"status"`
		ItemsCount *int32  `json:"items_count"`
		StartedAt  string  `json:"started_at"`
		FinishedAt *string `json:"finished_at"`
		Error      *string `json:"error"`
	}
	var jobsBody struct {
		Jobs  []jobDTO `json:"jobs"`
		Total int      `json:"total"`
	}
	if err := json.NewDecoder(jobsResp.Body).Decode(&jobsBody); err != nil {
		t.Fatalf("decode jobs body: %v", err)
	}
	if jobsBody.Total != 2 {
		t.Fatalf("total = %d, want 2", jobsBody.Total)
	}
	if jobsBody.Jobs[0].JobType != "translations" {
		t.Errorf("jobs[0].job_type = %q, want translations", jobsBody.Jobs[0].JobType)
	}
	if jobsBody.Jobs[1].JobType != "wiki_items" {
		t.Errorf("jobs[1].job_type = %q, want wiki_items", jobsBody.Jobs[1].JobType)
	}
}

// TestAdminScrapePrices_HappyPath seeds one item directly (simulating a prior
// wiki scrape) and fakes the Universalis response, then verifies the
// snapshot lands in the DB via the admin endpoint.
func TestAdminScrapePrices_HappyPath(t *testing.T) {
	_, q := setupTestDB(t)

	if err := q.UpsertItem(context.Background(), db.UpsertItemParams{
		ID: 88204, NameCn: "流程價格品", Level: 1, Job: wiki.JobCRP, Category: wiki.CategoryCrafted,
	}); err != nil {
		t.Fatalf("seed item: %v", err)
	}

	priceC := &fakeAdminPriceFetcher{resp: map[int]*universalis.CurrentResponse{
		88204: {MinPriceNQ: 321, MinPriceHQ: 654, RegularSaleVelocity: 2.5},
	}}
	svc := service.NewScraperService(q, nil, priceC, nil, "", "", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	resp, err := httpClient().Do(authedRequest(http.MethodPost, srv.URL+"/api/v1/admin/scrape/prices"))
	if err != nil {
		t.Fatalf("scrape/prices: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		SnapshotsInserted int `json:"snapshots_inserted"`
		ItemsProcessed    int `json:"items_processed"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.SnapshotsInserted != 1 || body.ItemsProcessed != 1 {
		t.Errorf("body = %+v, want SnapshotsInserted=1 ItemsProcessed=1", body)
	}

	latest, err := q.GetLatestMarketForItem(context.Background(), db.GetLatestMarketForItemParams{
		ItemID:    88204,
		WorldOrDc: universalis.DataCenterChocobo,
	})
	if err != nil {
		t.Fatalf("get latest market: %v", err)
	}
	if !latest.MinPriceNq.Valid || latest.MinPriceNq.Int32 != 321 {
		t.Errorf("min_price_nq = %v, want 321", latest.MinPriceNq)
	}
}

func TestAdminListJobs_InvalidLimit(t *testing.T) {
	_, q := setupTestDB(t)
	svc := service.NewScraperService(q, nil, nil, nil, "", "", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	for _, limit := range []string{"0", "101", "abc"} {
		resp, err := httpClient().Do(authedRequest(http.MethodGet, srv.URL+"/api/v1/admin/jobs?limit="+limit))
		if err != nil {
			t.Fatalf("GET limit=%s: %v", limit, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("limit=%s: status = %d, want 400", limit, resp.StatusCode)
		}
	}
}

func TestAdminListJobs_RespectsLimit(t *testing.T) {
	_, q := setupTestDB(t)
	for i := 0; i < 3; i++ {
		if _, err := q.CreateScrapeJob(context.Background(), "wiki_items"); err != nil {
			t.Fatalf("create scrape job %d: %v", i, err)
		}
	}

	svc := service.NewScraperService(q, nil, nil, nil, "", "", []string{universalis.DataCenterChocobo})
	srv := httptest.NewServer(buildAdminTestRouter(t, svc))
	defer srv.Close()

	resp, err := httpClient().Do(authedRequest(http.MethodGet, srv.URL+"/api/v1/admin/jobs?limit=2"))
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Jobs  []struct {
			ID      int64  `json:"id"`
			JobType string `json:"job_type"`
			Status  string `json:"status"`
		} `json:"jobs"`
		Total int `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Total != 2 {
		t.Errorf("total = %d, want 2", body.Total)
	}
}

func httpClient() *http.Client {
	return &http.Client{}
}
