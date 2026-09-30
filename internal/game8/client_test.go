package game8_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/game8"
)

// server serves testdata files by path and records request headers.
type server struct {
	*httptest.Server
	headers []http.Header
}

func newServer(t *testing.T, routes map[string]string) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.headers = append(s.headers, r.Header.Clone())
		file, ok := routes[r.URL.Path]
		if !ok {
			http.Error(w, `{"header":{"code":403}}`, http.StatusForbidden)
			return
		}
		data, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}))
	t.Cleanup(s.Close)
	return s
}

func TestClientFetch(t *testing.T) {
	s := newServer(t, map[string]string{"/recipes.json": "by_name.json", "/families.json": "reverse.json"})

	c := game8.NewClient(
		game8.WithHTTPClient(s.Client()),
		game8.WithRecipesURL(s.URL+"/recipes.json"),
		game8.WithFamiliesURL(s.URL+"/families.json"),
		game8.WithReferer("https://game8.co/test"),
		game8.WithUserAgent("test-agent"),
	)

	b, err := c.Fetch(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 3, b.Len())
	m, ok := b.Monster(1)
	require.True(t, ok)
	assert.Equal(t, "Slime Family", m.Family)

	require.Len(t, s.headers, 2)
	for _, h := range s.headers {
		assert.Equal(t, "https://game8.co/test", h.Get("Referer"))
		assert.Equal(t, "test-agent", h.Get("User-Agent"))
		assert.Equal(t, "application/json", h.Get("Accept"))
	}
}

func TestClientFetchWithoutFamilies(t *testing.T) {
	s := newServer(t, map[string]string{"/recipes.json": "by_name.json"})

	c := game8.NewClient(
		game8.WithHTTPClient(s.Client()),
		game8.WithRecipesURL(s.URL+"/recipes.json"),
		game8.WithFamiliesURL(""),
		game8.WithReferer(""),
	)

	b, err := c.Fetch(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 3, b.Len())
	require.Len(t, s.headers, 1)
	assert.Empty(t, s.headers[0].Get("Referer"))
}

func TestClientFetchErrors(t *testing.T) {
	s := newServer(t, map[string]string{
		"/recipes.json": "by_name.json",
		"/garbage.json": "not_json.html",
	})

	tests := []struct {
		name     string
		recipes  string
		families string
		maxBytes int64
		want     string
	}{
		{name: "recipes forbidden", recipes: "/missing.json", want: "403 Forbidden"},
		{name: "families forbidden", recipes: "/recipes.json", families: "/missing.json", want: "403 Forbidden"},
		{name: "not json", recipes: "/garbage.json", want: "game8: decode"},
		{name: "too large", recipes: "/recipes.json", maxBytes: 100, want: "too large"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			families := ""
			if tt.families != "" {
				families = s.URL + tt.families
			}
			opts := []game8.ClientOption{
				game8.WithHTTPClient(s.Client()),
				game8.WithRecipesURL(s.URL + tt.recipes),
				game8.WithFamiliesURL(families),
			}
			if tt.maxBytes > 0 {
				opts = append(opts, game8.WithMaxBytes(tt.maxBytes))
			}

			_, err := game8.NewClient(opts...).Fetch(t.Context())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestClientTooLargeIsSentinel(t *testing.T) {
	s := newServer(t, map[string]string{"/recipes.json": "by_name.json"})
	c := game8.NewClient(
		game8.WithHTTPClient(s.Client()),
		game8.WithRecipesURL(s.URL+"/recipes.json"),
		game8.WithFamiliesURL(""),
		game8.WithMaxBytes(10),
	)
	_, err := c.Fetch(t.Context())
	assert.ErrorIs(t, err, game8.ErrTooLarge)
}

func TestClientFetchCanceled(t *testing.T) {
	s := newServer(t, map[string]string{"/recipes.json": "by_name.json"})
	c := game8.NewClient(game8.WithHTTPClient(s.Client()), game8.WithRecipesURL(s.URL+"/recipes.json"))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.Fetch(ctx)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestClientInvalidURL(t *testing.T) {
	c := game8.NewClient(game8.WithRecipesURL("://bad"))
	_, err := c.Fetch(t.Context())
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "game8: build request"))
}
