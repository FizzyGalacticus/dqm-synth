package game8

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	defaultMaxBytes = 32 << 20
	defaultTimeout  = 30 * time.Second
)

// ErrTooLarge is returned when a response exceeds the configured size limit.
var ErrTooLarge = errors.New("game8: response too large")

// Fetcher downloads documents from game8 with the headers its API expects
// and a cap on response size. The zero value is not usable; see NewFetcher.
type Fetcher struct {
	HTTP      *http.Client
	Referer   string
	UserAgent string
	MaxBytes  int64
}

// NewFetcher returns a Fetcher with default limits.
func NewFetcher(referer, userAgent string) *Fetcher {
	return &Fetcher{
		HTTP:      &http.Client{Timeout: defaultTimeout},
		Referer:   referer,
		UserAgent: userAgent,
		MaxBytes:  defaultMaxBytes,
	}
}

// Get fetches url and returns its body. accept is sent as the Accept header.
func (f *Fetcher) Get(ctx context.Context, url, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("game8: build request: %w", err)
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", f.UserAgent)
	if f.Referer != "" {
		req.Header.Set("Referer", f.Referer)
	}

	resp, err := f.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("game8: get %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("game8: get %s: unexpected status %s", url, resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, f.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("game8: read %s: %w", url, err)
	}
	if int64(len(data)) > f.MaxBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrTooLarge, url, f.MaxBytes)
	}
	return data, nil
}
