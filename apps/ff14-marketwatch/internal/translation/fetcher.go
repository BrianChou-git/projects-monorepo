package translation

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
)

// Fetcher downloads a CSV from a URL using an httpclient.Client.
type Fetcher struct {
	http *httpclient.Client
}

// NewFetcher returns a Fetcher backed by the given httpclient.
func NewFetcher(hc *httpclient.Client) *Fetcher {
	return &Fetcher{http: hc}
}

// Fetch downloads the CSV at url, parses it with p, and returns the resulting map.
func (f *Fetcher) Fetch(ctx context.Context, url string, p Parser) (TranslationMap, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("translation fetcher build request %q: %w", url, err)
	}

	resp, err := f.http.Do(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("translation fetcher fetch %q: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("translation fetcher %q: status %d: %s", url, resp.StatusCode, body)
	}

	m, err := p.Parse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("translation fetcher parse %q: %w", url, err)
	}
	return m, nil
}
