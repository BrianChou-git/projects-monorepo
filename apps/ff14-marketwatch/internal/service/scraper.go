package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
)

// WikiScraper is the subset of wiki.Client used by ScraperService.
// Accepting an interface allows unit tests to inject a fake without real network calls.
type WikiScraper interface {
	FetchAllItems(ctx context.Context) ([]wiki.Item, error)
}

// PriceFetcher is the subset of universalis.Client used by ScraperService.
type PriceFetcher interface {
	FetchMulti(ctx context.Context, worldOrDC string, itemIDs []int) (map[int]*universalis.CurrentResponse, error)
}

// ScraperService wraps the wiki, Universalis, and translation clients with
// scrape_jobs lifecycle tracking (create on start, finish on success/failure).
type ScraperService struct {
	q            *db.Queries
	wikiClient   WikiScraper
	uniClient    PriceFetcher
	transFetcher *translation.Fetcher
	tcURL        string
	enURL        string
	targetWorlds []string // [0]=DC 聚合, [1..]=individual worlds
}

// NewScraperService constructs a ScraperService. targetWorlds is the list of
// world-or-DC strings to scrape; index 0 must be the DC aggregate (陸行鳥)
// so that the Dashboard query (which filters by DC) continues to work.
func NewScraperService(
	q *db.Queries,
	wikiClient WikiScraper,
	uniClient PriceFetcher,
	transFetcher *translation.Fetcher,
	tcURL, enURL string,
	targetWorlds []string,
) *ScraperService {
	return &ScraperService{
		q:            q,
		wikiClient:   wikiClient,
		uniClient:    uniClient,
		transFetcher: transFetcher,
		tcURL:        tcURL,
		enURL:        enURL,
		targetWorlds: targetWorlds,
	}
}

type WikiScrapeResult struct {
	JobID         int64
	ItemsUpserted int
	Duration      time.Duration
}

// ScrapeWiki fetches all crafting-job sub-pages from the wiki and upserts them into items.
func (s *ScraperService) ScrapeWiki(ctx context.Context) (*WikiScrapeResult, error) {
	started := time.Now()
	jobID, err := s.q.CreateScrapeJob(ctx, "wiki_items")
	if err != nil {
		return nil, fmt.Errorf("create scrape job: %w", err)
	}

	var (
		upserted    int
		finalStatus = "success"
		finalErrMsg string
	)
	defer func() {
		finCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.q.FinishScrapeJob(finCtx, db.FinishScrapeJobParams{
			ID:         jobID,
			Status:     finalStatus,
			ItemsCount: int32Null(int32(upserted)),
			Error:      stringNull(finalErrMsg),
		})
	}()

	items, err := s.wikiClient.FetchAllItems(ctx)
	if err != nil {
		finalStatus, finalErrMsg = "failed", err.Error()
		return nil, fmt.Errorf("wiki fetch: %w", err)
	}

	for _, item := range items {
		if err := s.q.UpsertItem(ctx, db.UpsertItemParams{
			ID:       int64(item.ItemID),
			NameCn:   item.NameZH,
			Level:    int32(item.Level),
			Job:      item.Job,
			Category: item.Category,
		}); err != nil {
			finalStatus, finalErrMsg = "failed", err.Error()
			return nil, fmt.Errorf("upsert item %d: %w", item.ItemID, err)
		}
		upserted++
	}

	return &WikiScrapeResult{
		JobID:         jobID,
		ItemsUpserted: upserted,
		Duration:      time.Since(started),
	}, nil
}

type PriceScrapeResult struct {
	JobID             int64
	WorldsScraped     int
	ItemsProcessed    int
	SnapshotsInserted int
	Duration          time.Duration
}

// ScrapePrices fetches current market data for every known item from Universalis
// for each world in targetWorlds (DC aggregate first, then individual worlds),
// and inserts one snapshot row per item per world.
func (s *ScraperService) ScrapePrices(ctx context.Context) (*PriceScrapeResult, error) {
	started := time.Now()
	jobID, err := s.q.CreateScrapeJob(ctx, "universalis_prices")
	if err != nil {
		return nil, fmt.Errorf("create scrape job: %w", err)
	}

	var (
		inserted    int
		finalStatus = "success"
		finalErrMsg string
	)
	defer func() {
		finCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.q.FinishScrapeJob(finCtx, db.FinishScrapeJobParams{
			ID:         jobID,
			Status:     finalStatus,
			ItemsCount: int32Null(int32(inserted)),
			Error:      stringNull(finalErrMsg),
		})
	}()

	items, err := s.q.ListAllItems(ctx)
	if err != nil {
		finalStatus, finalErrMsg = "failed", err.Error()
		return nil, fmt.Errorf("list items: %w", err)
	}

	itemIDs := make([]int, len(items))
	for i, item := range items {
		itemIDs[i] = int(item.ID)
	}

	for _, world := range s.targetWorlds {
		results, err := s.uniClient.FetchMulti(ctx, world, itemIDs)
		if err != nil {
			finalStatus, finalErrMsg = "failed", err.Error()
			return nil, fmt.Errorf("universalis fetch world=%s: %w", world, err)
		}

		for itemID, resp := range results {
			lastUpload := sql.NullTime{}
			if resp.LastUploadTime > 0 {
				lastUpload = sql.NullTime{Time: time.UnixMilli(resp.LastUploadTime), Valid: true}
			}
			if err := s.q.InsertMarketSnapshot(ctx, db.InsertMarketSnapshotParams{
				ItemID:              int64(itemID),
				WorldOrDc:           world,
				MinPriceNq:          int32Null(int32(resp.MinPriceNQ)),
				MinPriceHq:          int32Null(int32(resp.MinPriceHQ)),
				CurrentAvgPrice:     stringNull(fmt.Sprintf("%.2f", resp.CurrentAveragePrice)),
				RegularSaleVelocity: stringNull(fmt.Sprintf("%.4f", resp.RegularSaleVelocity)),
				NqSaleVelocity:      stringNull(fmt.Sprintf("%.4f", resp.NqSaleVelocity)),
				HqSaleVelocity:      stringNull(fmt.Sprintf("%.4f", resp.HqSaleVelocity)),
				UnitsForSale:        int32Null(int32(resp.UnitsForSale)),
				UnitsSold:           int32Null(int32(resp.UnitsSold)),
				LastUploadTime:      lastUpload,
			}); err != nil {
				finalStatus, finalErrMsg = "failed", err.Error()
				return nil, fmt.Errorf("insert market snapshot item %d world=%s: %w", itemID, world, err)
			}
			inserted++
		}
	}

	return &PriceScrapeResult{
		JobID:             jobID,
		WorldsScraped:     len(s.targetWorlds),
		ItemsProcessed:    len(items),
		SnapshotsInserted: inserted,
		Duration:          time.Since(started),
	}, nil
}

type TranslationSyncResult struct {
	JobID        int64
	ItemsUpdated int
	MissingTC    int
	MissingEN    int
	Duration     time.Duration
}

// SyncTranslations concurrently fetches the TC and EN datamining CSVs and
// updates items.name_tc / items.name_en for every known item.
func (s *ScraperService) SyncTranslations(ctx context.Context) (*TranslationSyncResult, error) {
	started := time.Now()
	jobID, err := s.q.CreateScrapeJob(ctx, "translations")
	if err != nil {
		return nil, fmt.Errorf("create scrape job: %w", err)
	}

	var (
		updated, missingTC, missingEN int
		finalStatus                   = "success"
		finalErrMsg                   string
	)
	defer func() {
		finCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.q.FinishScrapeJob(finCtx, db.FinishScrapeJobParams{
			ID:         jobID,
			Status:     finalStatus,
			ItemsCount: int32Null(int32(updated)),
			Error:      stringNull(finalErrMsg),
		})
	}()

	updated, missingTC, missingEN, err = translation.FetchAndSync(ctx, s.q, s.transFetcher, s.tcURL, s.enURL)
	if err != nil {
		finalStatus, finalErrMsg = "failed", err.Error()
		return nil, fmt.Errorf("translation sync: %w", err)
	}

	return &TranslationSyncResult{
		JobID:        jobID,
		ItemsUpdated: updated,
		MissingTC:    missingTC,
		MissingEN:    missingEN,
		Duration:     time.Since(started),
	}, nil
}

// ListJobs returns the most recent scrape_jobs rows, newest first.
func (s *ScraperService) ListJobs(ctx context.Context, limit int32) ([]db.ScrapeJob, error) {
	return s.q.ListRecentScrapeJobs(ctx, limit)
}
