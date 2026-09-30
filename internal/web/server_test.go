package web_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/web"
)

func TestHealthz(t *testing.T) {
	rec := get(t, newTestServer(t), "/healthz")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok\n", rec.Body.String())
}

func TestStaticUI(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/", "text/html; charset=utf-8", "<title>DQM: Synth</title>"},
		{"/js/app.js", "text/javascript; charset=utf-8", "import"},
		{"/css/app.css", "text/css; charset=utf-8", ":root"},
		{"/vendor/cytoscape.min.js", "text/javascript; charset=utf-8", "cytoscape"},
		{"/favicon.png", "image/png", "\x89PNG"},
		{"/favicon.ico", "image/png", "\x89PNG"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := get(t, s, tt.path)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tt.contentType, rec.Header().Get("Content-Type"))
			assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
			assert.Contains(t, rec.Body.String(), tt.contains)
		})
	}

	assert.Equal(t, http.StatusNotFound, get(t, s, "/nope.txt").Code)
}

func TestIndexLinksFavicon(t *testing.T) {
	body := get(t, newTestServer(t), "/").Body.String()
	assert.Contains(t, body, `<link rel="icon" type="image/png" href="/favicon.png">`)
	assert.Contains(t, body, `<link rel="apple-touch-icon" href="/favicon.png">`)
}

func TestSecurityHeaders(t *testing.T) {
	for _, path := range []string{"/", "/api/status", "/healthz"} {
		rec := get(t, newTestServer(t), path)
		assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "default-src 'self'", path)
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"), path)
		assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"), path)
	}
}

func TestRequestLogging(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	s := newTestServer(t, web.WithLogger(logger))

	get(t, s, "/api/monsters/99")

	line := buf.String()
	assert.True(t, strings.Contains(line, "path=/api/monsters/99") && strings.Contains(line, "status=404"), line)
}

func TestImageProxyCanBeDisabled(t *testing.T) {
	s := newTestServer(t, web.WithImageProxy(nil))
	rec := get(t, s, "/img?src=https://img.game8.jp/1.png")
	// Without the proxy route the request falls through to the static
	// file server, which has no such file.
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
