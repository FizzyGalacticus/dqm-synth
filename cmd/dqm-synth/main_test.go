package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/game8"
	"github.com/FizzyGalacticus/dqm-synth/internal/game8/withered"
)

func env(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func TestParseConfigDefaults(t *testing.T) {
	cfg, err := parseConfig(nil, env(nil), io.Discard)
	require.NoError(t, err)

	assert.Equal(t, ":8080", cfg.addr)
	assert.Equal(t, 12*time.Hour, cfg.refreshInterval)
	assert.Equal(t, 10*time.Minute, cfg.retryInterval)
	assert.Equal(t, game8.DefaultRecipesURL, cfg.recipesURL)
	assert.Equal(t, game8.DefaultFamiliesURL, cfg.familiesURL)
	assert.Equal(t, game8.DefaultReferer, cfg.referer)
	assert.Equal(t, withered.DefaultListURL, cfg.wwListURL)
	assert.Equal(t, withered.DefaultReferer, cfg.wwReferer)
	assert.False(t, cfg.offline)
	assert.Equal(t, slog.LevelInfo, cfg.logLevel)
	assert.Equal(t, "text", cfg.logFormat)
}

func TestParseConfigEnvAndFlags(t *testing.T) {
	cfg, err := parseConfig(
		[]string{"-addr", ":9000", "-log-level", "debug"},
		env(map[string]string{
			"DQM_SYNTH_ADDR":             ":7000",
			"DQM_SYNTH_REFRESH_INTERVAL": "1h",
			"DQM_SYNTH_OFFLINE":          "true",
			"DQM_SYNTH_FAMILIES_URL":     "https://example.com/f.json",
			"DQM_SYNTH_LOG_FORMAT":       "json",
		}),
		io.Discard,
	)
	require.NoError(t, err)

	assert.Equal(t, ":9000", cfg.addr, "flags override the environment")
	assert.Equal(t, time.Hour, cfg.refreshInterval)
	assert.True(t, cfg.offline)
	assert.Equal(t, "https://example.com/f.json", cfg.familiesURL)
	assert.Equal(t, slog.LevelDebug, cfg.logLevel)
	assert.Equal(t, "json", cfg.logFormat)
}

func TestParseConfigErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{name: "bad env duration", env: map[string]string{"DQM_SYNTH_REFRESH_INTERVAL": "soon"}, want: "invalid DQM_SYNTH_REFRESH_INTERVAL"},
		{name: "interval too short", args: []string{"-refresh-interval", "5s"}, want: "at least 1m"},
		{name: "retry too short", args: []string{"-retry-interval", "1ms"}, want: "at least 1s"},
		{name: "missing recipes url", args: []string{"-recipes-url", ""}, want: "-recipes-url is required"},
		{name: "missing withered world list url", args: []string{"-ww-list-url", ""}, want: "-ww-list-url is required"},
		{name: "bad log format", args: []string{"-log-format", "xml"}, want: "text or json"},
		{name: "bad log level", args: []string{"-log-level", "loud"}, want: "log-level"},
		{name: "stray args", args: []string{"serve"}, want: "unexpected arguments: serve"},
		{name: "unknown flag", args: []string{"-nope"}, want: "not defined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseConfig(tt.args, env(tt.env), io.Discard)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}

	_, err := parseConfig([]string{"-recipes-url", "", "-ww-list-url", "", "-offline"}, env(nil), io.Discard)
	assert.NoError(t, err, "offline mode needs no recipes URL")
}

func TestHealthURL(t *testing.T) {
	tests := map[string]string{
		":8080":          "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/healthz",
		"localhost:3000": "http://localhost:3000/healthz",
		"[::1]:8080":     "http://[::1]:8080/healthz",
		"[::]:8080":      "http://127.0.0.1:8080/healthz",
		"example":        "http://example:80/healthz",
	}
	for addr, want := range tests {
		assert.Equal(t, want, config{addr: addr}.healthURL(), addr)
	}
}

func TestLogger(t *testing.T) {
	var buf bytes.Buffer
	config{logFormat: "json", logLevel: slog.LevelWarn}.logger(&buf).Info("hidden")
	assert.Empty(t, buf.String())

	config{logFormat: "json", logLevel: slog.LevelInfo}.logger(&buf).Info("shown")
	assert.Contains(t, buf.String(), `"msg":"shown"`)
}

func TestRunVersion(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-version"}, env(nil), &out, io.Discard))
	assert.Equal(t, "dev\n", out.String())
}

func TestRunHelp(t *testing.T) {
	var stderr bytes.Buffer
	err := run(t.Context(), []string{"-h"}, env(nil), io.Discard, &stderr)
	assert.ErrorIs(t, err, flag.ErrHelp)
	assert.Contains(t, stderr.String(), "-refresh-interval")
}

func TestRunListenError(t *testing.T) {
	err := run(t.Context(), []string{"-addr", "256.0.0.1:0", "-offline"}, env(nil), io.Discard, io.Discard)
	assert.Error(t, err)
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer ok.Close()
	assert.NoError(t, healthcheck(t.Context(), ok.URL))

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer bad.Close()
	assert.ErrorContains(t, healthcheck(t.Context(), bad.URL), "503")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	assert.Error(t, healthcheck(t.Context(), "http://"+addr+"/healthz"))
}

// startServe runs serve on a random port and returns its base URL.
func startServe(t *testing.T, cfg config) (string, context.CancelFunc, <-chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() { errc <- serve(ctx, cfg, ln, slog.New(slog.DiscardHandler)) }()
	return "http://" + ln.Addr().String(), cancel, errc
}

func waitStopped(t *testing.T, errc <-chan error) {
	t.Helper()
	select {
	case err := <-errc:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop")
	}
}

func TestServeOffline(t *testing.T) {
	base, cancel, errc := startServe(t, config{offline: true, refreshInterval: time.Hour, retryInterval: time.Minute})

	require.NoError(t, healthcheck(t.Context(), base+"/healthz"))

	resp, err := http.Get(base + "/api/status")
	require.NoError(t, err)
	defer func() { assert.NoError(t, resp.Body.Close()) }()
	var status struct {
		Origin   string `json:"origin"`
		Monsters int    `json:"monsters"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&status))
	assert.Equal(t, "initial", status.Origin)
	assert.Greater(t, status.Monsters, 500)

	resp, err = http.Get(base + "/api/games/withered-world/status")
	require.NoError(t, err)
	defer func() { assert.NoError(t, resp.Body.Close()) }()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&status))
	assert.Equal(t, "initial", status.Origin)
	assert.Greater(t, status.Monsters, 100)

	cancel()
	waitStopped(t, errc)
}

func TestServeRefreshesFromGame8(t *testing.T) {
	recipes, err := game8Fixture("by_name.json")
	require.NoError(t, err)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "https://game8.co/x" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write(recipes)
	}))
	defer upstream.Close()

	// The fixture has 3 monsters, fewer than half the built-in data, so the
	// refresher must reject it and keep serving the snapshot.
	base, cancel, errc := startServe(t, config{
		recipesURL:      upstream.URL,
		referer:         "https://game8.co/x",
		wwListURL:       upstream.URL,
		wwReferer:       "https://game8.co/x",
		refreshInterval: time.Hour,
		retryInterval:   time.Hour,
	})

	require.Eventually(t, func() bool {
		resp, err := http.Get(base + "/api/status")
		if err != nil {
			return false
		}
		defer func() { assert.NoError(t, resp.Body.Close()) }()
		var status struct {
			LastError string `json:"lastError"`
		}
		return json.NewDecoder(resp.Body).Decode(&status) == nil && status.LastError != ""
	}, 5*time.Second, 20*time.Millisecond)

	cancel()
	waitStopped(t, errc)
}
