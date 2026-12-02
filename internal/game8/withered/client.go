package withered

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
	"github.com/FizzyGalacticus/dqm-synth/internal/game8"
)

const (
	// DefaultListURL serves the monster list tool's data.
	DefaultListURL = "https://game8.co/api/tool_structural_mappings/922.json"
	// DefaultReferer is the article hosting the monster list. The API
	// rejects requests without a game8 referer.
	DefaultReferer = "https://game8.co/games/Dragon-Quest-Monsters-The-Withered-World/archives/640523"

	defaultUserAgent   = "github.com/FizzyGalacticus/dqm-synth/1.0 (+https://game8.co/games/Dragon-Quest-Monsters-The-Withered-World)"
	defaultConcurrency = 4
	// maxUnrecognized is the share of pages allowed to have an unexpected
	// layout before a fetch is rejected as broken.
	maxUnrecognized = 0.1
)

// pageHost is the only host monster pages are fetched from, so the list
// can't point the client anywhere else.
const pageHost = "game8.co"

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithHTTPClient sets the HTTP client used for requests.
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *Client) { c.fetcher.HTTP = hc }
}

// WithListURL sets the URL of the monster list mapping.
func WithListURL(u string) ClientOption {
	return func(c *Client) { c.listURL = u }
}

// WithReferer sets the Referer header sent with each request.
func WithReferer(r string) ClientOption {
	return func(c *Client) { c.fetcher.Referer = r }
}

// WithConcurrency sets how many monster pages are fetched at once.
func WithConcurrency(n int) ClientOption {
	return func(c *Client) { c.concurrency = max(n, 1) }
}

// withPageHost allows pages from another host, for tests.
func withPageHost(host string) ClientOption {
	return func(c *Client) { c.pageHost = host }
}

// Client fetches the Withered World monster list and every monster's page.
type Client struct {
	fetcher     *game8.Fetcher
	listURL     string
	pageHost    string
	concurrency int
}

// NewClient returns a Client configured with game8's public endpoints unless
// overridden by options.
func NewClient(opts ...ClientOption) *Client {
	c := &Client{
		fetcher:     game8.NewFetcher(DefaultReferer, defaultUserAgent),
		listURL:     DefaultListURL,
		pageHost:    pageHost,
		concurrency: defaultConcurrency,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Fetch downloads the latest game8 data and merges it onto the baseline
// roster, so the served data always covers every monster even while game8 is
// still publishing them.
func (c *Client) Fetch(ctx context.Context) (*bestiary.Bestiary, error) {
	d, err := c.FetchData(ctx)
	if err != nil {
		return nil, err
	}
	live, err := Build(d)
	if err != nil {
		return nil, err
	}
	base, err := BaselineBestiary()
	if err != nil {
		return nil, err
	}
	return Merge(base, live)
}

// FetchData downloads the monster list and every monster's page. Any failed
// download fails the whole fetch, so a partial update never replaces good
// data. A few pages with an unexpected layout are tolerated; those monsters
// are left without recipes or scouting spots.
func (c *Client) FetchData(ctx context.Context) (*Data, error) {
	raw, err := c.fetcher.Get(ctx, c.listURL, "application/json")
	if err != nil {
		return nil, err
	}
	list, err := DecodeList(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.listURL, err)
	}

	pages, unrecognized, err := c.pages(ctx, list.Items())
	if err != nil {
		return nil, err
	}
	if float64(unrecognized) > maxUnrecognized*float64(len(list.Items())) {
		return nil, fmt.Errorf("%w: %d of %d pages", ErrUnrecognizedPage, unrecognized, len(list.Items()))
	}
	return &Data{List: *list, Pages: pages}, nil
}

type pageResult struct {
	id   string
	page Page
	err  error
}

func (c *Client) pages(ctx context.Context, items []Item) (map[string]Page, int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan Item)
	results := make(chan pageResult)
	var wg sync.WaitGroup
	for range c.concurrency {
		wg.Go(func() {
			for it := range jobs {
				id := archiveID(it.URL)
				page, err := c.page(ctx, it.URL)
				results <- pageResult{id: id, page: page, err: err}
			}
		})
	}
	go func() {
		defer close(jobs)
		for _, it := range items {
			if archiveID(it.URL) == "" {
				continue
			}
			select {
			case jobs <- it:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	pages := make(map[string]Page, len(items))
	unrecognized := 0
	var firstErr error
	for r := range results {
		switch {
		case r.err == nil:
			pages[r.id] = r.page
		case errors.Is(r.err, ErrUnrecognizedPage):
			unrecognized++
		case firstErr == nil:
			firstErr = r.err
			cancel()
		}
	}
	if firstErr != nil {
		return nil, 0, firstErr
	}
	return pages, unrecognized, nil
}

// page fetches and parses one monster page, retrying once on failure.
func (c *Client) page(ctx context.Context, pageURL string) (Page, error) {
	u, err := url.Parse(pageURL)
	if err != nil || u.Host != c.pageHost || (u.Scheme != "https" && u.Scheme != "http") {
		return Page{}, fmt.Errorf("withered: refusing to fetch monster page %q", pageURL)
	}

	var data []byte
	for range 2 {
		data, err = c.fetcher.Get(ctx, pageURL, "text/html")
		if err == nil || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return Page{}, err
	}

	page, err := ParsePage(data)
	if err != nil {
		return Page{}, fmt.Errorf("%s: %w", pageURL, err)
	}
	return page, nil
}
