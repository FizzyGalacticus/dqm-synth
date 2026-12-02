package web

import (
	"container/list"
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	defaultImageEntries  = 1024
	defaultImageMaxBytes = 2 << 20
	imageFetchTimeout    = 15 * time.Second
	imageBrowserMaxAge   = 7 * 24 * time.Hour
)

// defaultImageHosts are the hosts the games serve monster icons from: game8
// for The Dark Prince, and GameWith's asset CDN for the Withered World
// baseline roster.
var defaultImageHosts = []string{"img.game8.jp", "img.game8.co", "assets.gamewith.ai"}

// ImageOption configures an ImageProxy.
type ImageOption func(*ImageProxy)

// WithImageClient sets the HTTP client used to fetch upstream images.
func WithImageClient(c *http.Client) ImageOption {
	return func(p *ImageProxy) { p.client = c }
}

// WithImageHosts replaces the hosts (host or host:port) images may be
// fetched from.
func WithImageHosts(hosts ...string) ImageOption {
	return func(p *ImageProxy) {
		p.hosts = make(map[string]bool, len(hosts))
		for _, h := range hosts {
			p.hosts[strings.ToLower(h)] = true
		}
	}
}

// WithImageCache sets how many images are cached and the largest image
// accepted.
func WithImageCache(entries int, maxBytes int64) ImageOption {
	return func(p *ImageProxy) {
		p.maxEntries = entries
		p.maxBytes = maxBytes
	}
}

// ImageProxy fetches monster icons from game8 and caches them in memory, so
// the UI stays same-origin and each image is downloaded upstream only once.
type ImageProxy struct {
	client     *http.Client
	hosts      map[string]bool
	maxEntries int
	maxBytes   int64

	mu      sync.Mutex
	entries map[string]*list.Element
	lru     *list.List // front is most recently used
}

var _ http.Handler = (*ImageProxy)(nil)

type image struct {
	key         string
	contentType string
	data        []byte
}

// NewImageProxy returns a proxy restricted to game8's image hosts.
func NewImageProxy(opts ...ImageOption) *ImageProxy {
	p := &ImageProxy{
		client:     &http.Client{Timeout: imageFetchTimeout},
		maxEntries: defaultImageEntries,
		maxBytes:   defaultImageMaxBytes,
		entries:    map[string]*list.Element{},
		lru:        list.New(),
	}
	p.client.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if !p.allowed(req.URL) {
			return fmt.Errorf("redirect to disallowed host %q", req.URL.Host)
		}
		return nil
	}
	WithImageHosts(defaultImageHosts...)(p)
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// ServeHTTP serves the image named by the "src" query parameter.
func (p *ImageProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	src, err := p.validate(r.URL.Query().Get("src"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	img, ok := p.cached(src)
	if !ok {
		img, err = p.fetch(r.Context(), src)
		if err != nil {
			http.Error(w, "image unavailable", http.StatusBadGateway)
			return
		}
		p.store(img)
	}

	w.Header().Set("Content-Type", img.contentType)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, immutable", int(imageBrowserMaxAge.Seconds())))
	_, _ = w.Write(img.data)
}

func (p *ImageProxy) validate(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("missing src")
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || !p.allowed(u) {
		return "", fmt.Errorf("src must be an https URL on an allowed image host")
	}
	u.Fragment = ""
	return u.String(), nil
}

func (p *ImageProxy) allowed(u *url.URL) bool {
	return u.Scheme == "https" && p.hosts[strings.ToLower(u.Host)]
}

func (p *ImageProxy) fetch(ctx context.Context, src string) (*image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream status %s", resp.Status)
	}
	// Custom clients may follow redirects anywhere; never serve the result.
	if !p.allowed(resp.Request.URL) {
		return nil, fmt.Errorf("upstream redirected to disallowed host %q", resp.Request.URL.Host)
	}
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(mediaType, "image/") || mediaType == "image/svg+xml" {
		return nil, fmt.Errorf("upstream returned non-image content %q", resp.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, p.maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > p.maxBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", p.maxBytes)
	}
	return &image{key: src, contentType: mediaType, data: data}, nil
}

func (p *ImageProxy) cached(key string) (*image, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	el, ok := p.entries[key]
	if !ok {
		return nil, false
	}
	p.lru.MoveToFront(el)
	return el.Value.(*image), true
}

func (p *ImageProxy) store(img *image) {
	if p.maxEntries <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if el, ok := p.entries[img.key]; ok {
		el.Value = img
		p.lru.MoveToFront(el)
		return
	}
	p.entries[img.key] = p.lru.PushFront(img)
	for p.lru.Len() > p.maxEntries {
		oldest := p.lru.Back()
		p.lru.Remove(oldest)
		delete(p.entries, oldest.Value.(*image).key)
	}
}
