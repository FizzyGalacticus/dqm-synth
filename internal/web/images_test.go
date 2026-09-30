package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/web"
)

var png = []byte("\x89PNG\r\n\x1a\nfake")

// upstream is a TLS image host that counts requests per path.
type upstream struct {
	*httptest.Server
	hits atomic.Int32
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{}
	u.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.hits.Add(1)
		switch r.URL.Path {
		case "/a.png", "/b.png", "/c.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/big.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(make([]byte, 64))
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>"))
		case "/svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte("<svg/>"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(u.Close)
	return u
}

func (u *upstream) host(t *testing.T) string {
	t.Helper()
	parsed, err := url.Parse(u.URL)
	require.NoError(t, err)
	return parsed.Host
}

func (u *upstream) proxy(t *testing.T, opts ...web.ImageOption) *web.ImageProxy {
	t.Helper()
	return web.NewImageProxy(append([]web.ImageOption{
		web.WithImageClient(u.Client()),
		web.WithImageHosts(u.host(t)),
	}, opts...)...)
}

func imgPath(src string) string {
	return "/img?src=" + url.QueryEscape(src)
}

func TestImageProxyServesAndCaches(t *testing.T) {
	up := newUpstream(t)
	p := up.proxy(t)

	for range 3 {
		rec := get(t, p, imgPath(up.URL+"/a.png#frag"))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
		assert.Contains(t, rec.Header().Get("Cache-Control"), "max-age=604800")
		assert.Equal(t, png, rec.Body.Bytes())
	}
	assert.Equal(t, int32(1), up.hits.Load(), "subsequent requests are served from cache")
}

func TestImageProxyEvictsLeastRecentlyUsed(t *testing.T) {
	up := newUpstream(t)
	p := up.proxy(t, web.WithImageCache(2, 1<<20))

	get(t, p, imgPath(up.URL+"/a.png"))
	get(t, p, imgPath(up.URL+"/b.png"))
	get(t, p, imgPath(up.URL+"/a.png")) // a is now most recent
	get(t, p, imgPath(up.URL+"/c.png")) // evicts b
	require.Equal(t, int32(3), up.hits.Load())

	get(t, p, imgPath(up.URL+"/a.png"))
	assert.Equal(t, int32(3), up.hits.Load(), "a stayed cached")
	get(t, p, imgPath(up.URL+"/b.png"))
	assert.Equal(t, int32(4), up.hits.Load(), "b was evicted")
}

func TestImageProxyCacheDisabled(t *testing.T) {
	up := newUpstream(t)
	p := up.proxy(t, web.WithImageCache(0, 1<<20))
	get(t, p, imgPath(up.URL+"/a.png"))
	get(t, p, imgPath(up.URL+"/a.png"))
	assert.Equal(t, int32(2), up.hits.Load())
}

func TestImageProxyRejectsBadSources(t *testing.T) {
	up := newUpstream(t)
	p := up.proxy(t)
	httpURL := strings.Replace(up.URL, "https://", "http://", 1)

	for _, src := range []string{
		"",
		"https://evil.example.com/a.png",
		httpURL + "/a.png",
		"https://user:pass@" + up.host(t) + "/a.png",
		"::not a url",
	} {
		rec := get(t, p, imgPath(src))
		assert.Equal(t, http.StatusBadRequest, rec.Code, src)
	}
	assert.Zero(t, up.hits.Load(), "rejected sources never reach upstream")
}

func TestImageProxyUpstreamFailures(t *testing.T) {
	up := newUpstream(t)
	p := up.proxy(t, web.WithImageCache(10, 32))

	for _, path := range []string{"/missing.png", "/page", "/svg", "/big.png"} {
		rec := get(t, p, imgPath(up.URL+path))
		assert.Equal(t, http.StatusBadGateway, rec.Code, path)
	}
}

func TestImageProxyDefaultHosts(t *testing.T) {
	p := web.NewImageProxy(web.WithImageClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"image/png"}},
			Body:       http.NoBody,
			Request:    r,
		}, nil
	})}))

	assert.Equal(t, http.StatusOK, get(t, p, imgPath("https://img.game8.jp/1/a.png/show")).Code)
	assert.Equal(t, http.StatusOK, get(t, p, imgPath("https://IMG.game8.co/1/a.png")).Code)
	assert.Equal(t, http.StatusBadRequest, get(t, p, imgPath("https://game8.co/a.png")).Code)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestImageProxyRejectsRedirectedResponses(t *testing.T) {
	// A custom client that follows redirects anywhere must not have the
	// final off-list response served.
	p := web.NewImageProxy(web.WithImageClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		final, err := url.Parse("https://evil.example.com/x.png")
		if err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"image/png"}},
			Body:       http.NoBody,
			Request:    &http.Request{URL: final},
		}, nil
	})}))

	assert.Equal(t, http.StatusBadGateway, get(t, p, imgPath("https://img.game8.jp/a.png")).Code)
}
