package game8

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

const (
	// DefaultRecipesURL serves the synthesis calculator's data, including
	// family-based recipes referenced by name.
	DefaultRecipesURL = "https://game8.co/api/tool_structural_mappings/172.json"
	// DefaultFamiliesURL serves the reverse-search tool's data, which records
	// each monster's family.
	DefaultFamiliesURL = "https://game8.co/api/tool_structural_mappings/174.json"
	// DefaultReferer is the article hosting the tools. The API rejects
	// requests without a game8 referer.
	DefaultReferer = "https://game8.co/games/DQM-Dark-Prince/archives/435994"

	defaultUserAgent = "github.com/FizzyGalacticus/dqm-synth/1.0 (+https://game8.co/games/DQM-Dark-Prince/archives/435994)"
	defaultMaxBytes  = 32 << 20
	defaultTimeout   = 30 * time.Second
)

// ErrTooLarge is returned when a response exceeds the configured size limit.
var ErrTooLarge = errors.New("game8: response too large")

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithHTTPClient sets the HTTP client used for requests.
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *Client) { c.http = hc }
}

// WithRecipesURL sets the URL of the recipe mapping.
func WithRecipesURL(u string) ClientOption {
	return func(c *Client) { c.recipesURL = u }
}

// WithFamiliesURL sets the URL of the family mapping. An empty URL disables
// fetching families.
func WithFamiliesURL(u string) ClientOption {
	return func(c *Client) { c.familiesURL = u }
}

// WithReferer sets the Referer header sent with each request.
func WithReferer(r string) ClientOption {
	return func(c *Client) { c.referer = r }
}

// WithUserAgent sets the User-Agent header sent with each request.
func WithUserAgent(ua string) ClientOption {
	return func(c *Client) { c.userAgent = ua }
}

// WithMaxBytes caps the size of each response body.
func WithMaxBytes(n int64) ClientOption {
	return func(c *Client) { c.maxBytes = n }
}

// Client fetches the latest monster data from game8.
type Client struct {
	http        *http.Client
	recipesURL  string
	familiesURL string
	referer     string
	userAgent   string
	maxBytes    int64
}

// NewClient returns a Client configured with game8's public endpoints unless
// overridden by options.
func NewClient(opts ...ClientOption) *Client {
	c := &Client{
		http:        &http.Client{Timeout: defaultTimeout},
		recipesURL:  DefaultRecipesURL,
		familiesURL: DefaultFamiliesURL,
		referer:     DefaultReferer,
		userAgent:   defaultUserAgent,
		maxBytes:    defaultMaxBytes,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Fetch downloads and converts the latest data. Both mappings must be
// retrieved successfully so a partial update never replaces good data.
func (c *Client) Fetch(ctx context.Context) (*bestiary.Bestiary, error) {
	recipes, err := c.document(ctx, c.recipesURL)
	if err != nil {
		return nil, err
	}

	var extras []*Document
	if c.familiesURL != "" {
		families, err := c.document(ctx, c.familiesURL)
		if err != nil {
			return nil, err
		}
		extras = append(extras, families)
	}

	return Build(recipes, extras...)
}

func (c *Client) document(ctx context.Context, url string) (*Document, error) {
	data, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	doc, err := Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	return doc, nil
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("game8: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if c.referer != "" {
		req.Header.Set("Referer", c.referer)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("game8: get %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("game8: get %s: unexpected status %s", url, resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("game8: read %s: %w", url, err)
	}
	if int64(len(data)) > c.maxBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrTooLarge, url, c.maxBytes)
	}
	return data, nil
}
