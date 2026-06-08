package universalis

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
)

const defaultBaseURL = "https://universalis.app"

// Client wraps httpclient.Client with Universalis-specific methods.
type Client struct {
	http    *httpclient.Client
	baseURL string
}

// New returns a Universalis client backed by the given HTTP client.
func New(httpClient *httpclient.Client) *Client {
	return NewWithBaseURL(httpClient, defaultBaseURL)
}

// NewWithBaseURL constructs a Client with an overridable base URL (used in tests).
func NewWithBaseURL(httpClient *httpclient.Client, baseURL string) *Client {
	return &Client{
		http:    httpClient,
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

// FetchSingle fetches current market data for a single item in the given world or DC.
func (c *Client) FetchSingle(ctx context.Context, worldOrDC string, itemID int) (*CurrentResponse, error) {
	url := fmt.Sprintf("%s/api/v2/%s/%d", c.baseURL, worldOrDC, itemID)
	var resp CurrentResponse
	if err := c.http.GetJSON(ctx, url, &resp); err != nil {
		return nil, fmt.Errorf("universalis FetchSingle itemID=%d world=%s: %w", itemID, worldOrDC, err)
	}
	return &resp, nil
}

// FetchMulti fetches current market data for multiple items, batching automatically at 100 IDs per request.
// Returns a map of itemID → *CurrentResponse; items that Universalis cannot resolve are omitted.
//
// When a batch contains only a single item, Universalis returns CurrentResponse (not MultiItemResponse),
// so we call FetchSingle for that case.
func (c *Client) FetchMulti(ctx context.Context, worldOrDC string, itemIDs []int) (map[int]*CurrentResponse, error) {
	const batchSize = 100
	result := make(map[int]*CurrentResponse, len(itemIDs))

	for start := 0; start < len(itemIDs); start += batchSize {
		end := start + batchSize
		if end > len(itemIDs) {
			end = len(itemIDs)
		}
		batch := itemIDs[start:end]

		if len(batch) == 1 {
			// Single-item path: Universalis returns CurrentResponse directly.
			resp, err := c.FetchSingle(ctx, worldOrDC, batch[0])
			if err != nil {
				return nil, fmt.Errorf("universalis FetchMulti single item %d: %w", batch[0], err)
			}
			result[batch[0]] = resp
			continue
		}

		idStrs := make([]string, len(batch))
		for i, id := range batch {
			idStrs[i] = strconv.Itoa(id)
		}
		url := fmt.Sprintf("%s/api/v2/%s/%s", c.baseURL, worldOrDC, strings.Join(idStrs, ","))

		var multi MultiItemResponse
		if err := c.http.GetJSON(ctx, url, &multi); err != nil {
			return nil, fmt.Errorf("universalis FetchMulti batch [%d..%d]: %w", start, end-1, err)
		}
		for key, item := range multi.Items {
			id, err := strconv.Atoi(key)
			if err != nil {
				continue
			}
			copy := item
			result[id] = &copy
		}
	}
	return result, nil
}

// FetchDataCenters returns all data centers known to Universalis.
func (c *Client) FetchDataCenters(ctx context.Context) ([]DataCenter, error) {
	url := fmt.Sprintf("%s/api/v2/data-centers", c.baseURL)
	var dcs []DataCenter
	if err := c.http.GetJSON(ctx, url, &dcs); err != nil {
		return nil, fmt.Errorf("universalis FetchDataCenters: %w", err)
	}
	return dcs, nil
}
