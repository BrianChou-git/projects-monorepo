package translation

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
)

// ItemUpdater is the subset of db.Queries used by FetchAndSync.
// Accepting an interface allows unit testing without a real database.
type ItemUpdater interface {
	ListAllItems(ctx context.Context) ([]db.Item, error)
	UpdateItemTranslation(ctx context.Context, arg db.UpdateItemTranslationParams) error
}

// FetchAndSync concurrently fetches TC and EN CSVs, then batch-updates the items table.
//
// Returns:
//   - updated:   number of items successfully updated
//   - missingTC: items in DB with no entry in TC CSV
//   - missingEN: items in DB with no entry in EN CSV
//   - err:       non-nil if any fetch, parse, or DB write fails
func FetchAndSync(
	ctx context.Context,
	q ItemUpdater,
	fetcher *Fetcher,
	tcURL, enURL string,
) (updated, missingTC, missingEN int, err error) {
	var tcMap, enMap TranslationMap

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		m, e := fetcher.Fetch(gctx, tcURL, TCParser{})
		if e != nil {
			return fmt.Errorf("fetch TC: %w", e)
		}
		tcMap = m
		return nil
	})
	g.Go(func() error {
		m, e := fetcher.Fetch(gctx, enURL, ENParser{})
		if e != nil {
			return fmt.Errorf("fetch EN: %w", e)
		}
		enMap = m
		return nil
	})
	if err = g.Wait(); err != nil {
		return
	}

	items, err := q.ListAllItems(ctx)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("list items: %w", err)
	}

	for _, item := range items {
		id := int(item.ID)
		tc, okTC := tcMap[id]
		en, okEN := enMap[id]

		if !okTC {
			missingTC++
		}
		if !okEN {
			missingEN++
		}

		if err = q.UpdateItemTranslation(ctx, db.UpdateItemTranslationParams{
			ID:     item.ID,
			NameTc: nullString(tc),
			NameEn: nullString(en),
		}); err != nil {
			return updated, missingTC, missingEN, fmt.Errorf("update item %d: %w", id, err)
		}
		updated++
	}
	return updated, missingTC, missingEN, nil
}
