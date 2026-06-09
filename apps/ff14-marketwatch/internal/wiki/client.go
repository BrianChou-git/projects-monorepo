package wiki

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
)

// Client fetches rendered HTML from the ff14.huijiwiki.com MediaWiki API.
type Client struct {
	http    *httpclient.Client
	baseURL string
}

// New returns a wiki Client backed by the given HTTP client.
func New(httpClient *httpclient.Client, baseURL string) *Client {
	return &Client{
		http:    httpClient,
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

// apiResponse is the minimal envelope returned by action=parse&prop=text.
type apiResponse struct {
	Parse struct {
		Text struct {
			Content string `json:"*"`
		} `json:"text"`
	} `json:"parse"`
}

// FetchPage calls the MediaWiki parse API with prop=text and returns the rendered HTML.
//
// Discovery note: the wiki is behind Cloudflare; a browser-like User-Agent is required
// (configured via WIKI_USER_AGENT). Plain bot-style UAs are blocked with a JS challenge.
func (c *Client) FetchPage(ctx context.Context, page string) (string, error) {
	apiURL := fmt.Sprintf("%s/api.php?action=parse&page=%s&format=json&prop=text",
		c.baseURL, url.QueryEscape(page))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("wiki FetchPage build request: %w", err)
	}

	resp, err := c.http.Do(ctx, req)
	if err != nil {
		return "", fmt.Errorf("wiki FetchPage %q: %w", page, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("wiki FetchPage %q: unexpected status %d", page, resp.StatusCode)
	}

	var parsed apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("wiki FetchPage %q: decode JSON: %w", page, err)
	}
	if parsed.Parse.Text.Content == "" {
		return "", fmt.Errorf("wiki FetchPage %q: empty parse.text.*", page)
	}
	return parsed.Parse.Text.Content, nil
}

// FetchAllItems fetches all 8 crafting-job sub-pages and returns the combined item list.
func (c *Client) FetchAllItems(ctx context.Context) ([]Item, error) {
	var all []Item
	for _, job := range craftingJobs {
		page := subPageByJob[job]
		html, err := c.FetchPage(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("wiki FetchAllItems job=%s: %w", job, err)
		}
		items, err := ParseJobPage(html, job)
		if err != nil {
			return nil, fmt.Errorf("wiki FetchAllItems job=%s parse: %w", job, err)
		}
		all = append(all, items...)
	}
	return all, nil
}
