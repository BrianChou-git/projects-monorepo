package httpclient

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sethvargo/go-retry"
	"golang.org/x/time/rate"
)

var (
	ErrServer5xx   = errors.New("server 5xx error")
	ErrRateLimited = errors.New("rate limited")
)

type Config struct {
	UserAgent      string
	Timeout        time.Duration
	RateLimit      rate.Limit
	Burst          int
	MaxRetries     int
	InitialBackoff time.Duration
	// DisableHTTP2 forces HTTP/1.1 by stripping h2 from TLS ALPN.
	// Required for hosts behind Cloudflare that reject Go's default HTTP/2 TLS fingerprint.
	DisableHTTP2 bool
}

type Client struct {
	http           *http.Client
	limiter        *rate.Limiter
	userAgent      string
	maxRetries     int
	initialBackoff time.Duration
}

func New(cfg Config) *Client {
	if cfg.Timeout == 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.RateLimit == 0 {
		cfg.RateLimit = 20
	}
	if cfg.Burst == 0 {
		cfg.Burst = 5
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 3
	}
	if cfg.InitialBackoff == 0 {
		cfg.InitialBackoff = 500 * time.Millisecond
	}
	var transport http.RoundTripper
	if cfg.DisableHTTP2 {
		t := &http.Transport{TLSClientConfig: &tls.Config{}}
		t.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		transport = t
	}
	return &Client{
		http:           &http.Client{Timeout: cfg.Timeout, Transport: transport},
		limiter:        rate.NewLimiter(cfg.RateLimit, cfg.Burst),
		userAgent:      cfg.UserAgent,
		maxRetries:     cfg.MaxRetries,
		initialBackoff: cfg.InitialBackoff,
	}
}

// Do executes an HTTP request with rate limiting and 5xx retry with exponential backoff.
// The rate limiter is applied on every attempt. 4xx responses are returned immediately.
func (c *Client) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", c.userAgent)

	var resp *http.Response

	b := retry.WithMaxRetries(uint64(c.maxRetries), retry.NewExponential(c.initialBackoff))

	err := retry.Do(ctx, b, func(ctx context.Context) error {
		if waitErr := c.limiter.Wait(ctx); waitErr != nil {
			// Context cancelled during rate-limit wait — not retryable.
			return fmt.Errorf("%w: %w", ErrRateLimited, waitErr)
		}

		cloned := req.Clone(ctx)
		var doErr error
		resp, doErr = c.http.Do(cloned)
		if doErr != nil {
			return retry.RetryableError(doErr)
		}
		if resp.StatusCode >= 500 {
			code := resp.StatusCode
			resp.Body.Close()
			resp = nil
			return retry.RetryableError(fmt.Errorf("%w: status %d", ErrServer5xx, code))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// GetJSON performs a GET, applies rate limiting/retry, and decodes the JSON response body into out.
func (c *Client) GetJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	resp, err := c.Do(ctx, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}
