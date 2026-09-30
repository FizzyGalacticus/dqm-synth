// Command dqm-synth serves DQM: Synth, a searchable synthesis graph for
// Dragon Quest Monsters: The Dark Prince, backed by data periodically pulled
// from game8.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	// Bundle CA roots so HTTPS works in a scratch container with no
	// system certificate store.
	_ "golang.org/x/crypto/x509roots/fallback"

	"github.com/FizzyGalacticus/dqm-synth/internal/game8"
	"github.com/FizzyGalacticus/dqm-synth/internal/refresh"
	"github.com/FizzyGalacticus/dqm-synth/internal/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const shutdownTimeout = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "dqm-synth:", err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	cfg, err := parseConfig(args, getenv, stderr)
	if err != nil {
		return err
	}

	switch {
	case cfg.showVersion:
		_, err := fmt.Fprintln(stdout, version)
		return err
	case cfg.healthcheck:
		return healthcheck(ctx, cfg.healthURL())
	}

	logger := cfg.logger(stderr)
	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}
	return serve(ctx, cfg, ln, logger)
}

// serve runs the refresher and HTTP server until ctx is canceled.
func serve(ctx context.Context, cfg config, ln net.Listener, logger *slog.Logger) error {
	snapshot, err := game8.Snapshot()
	if err != nil {
		return fmt.Errorf("load built-in data: %w", err)
	}

	client := game8.NewClient(
		game8.WithRecipesURL(cfg.recipesURL),
		game8.WithFamiliesURL(cfg.familiesURL),
		game8.WithReferer(cfg.referer),
	)
	refresher := refresh.New(client, snapshot,
		refresh.WithInterval(cfg.refreshInterval),
		refresh.WithRetry(cfg.retryInterval),
		refresh.WithLogger(logger),
	)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan struct{})
	if cfg.offline {
		close(done)
	} else {
		go func() {
			defer close(done)
			refresher.Run(ctx)
		}()
	}

	srv := &http.Server{
		Handler:           web.NewServer(refresher, web.WithLogger(logger), web.WithVersion(version)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	logger.Info("serving DQM: Synth",
		"addr", ln.Addr().String(),
		"version", version,
		"monsters", snapshot.Len(),
		"offline", cfg.offline,
	)

	select {
	case err := <-serveErr:
		cancel()
		<-done
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer shutdownCancel()
	shutdownErr := srv.Shutdown(shutdownCtx)
	<-done
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return shutdownErr
}

// healthcheck exits non-zero unless the server answers /healthz. It lets a
// scratch container define a HEALTHCHECK without shipping curl.
func healthcheck(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: %s returned %s", url, resp.Status)
	}
	return nil
}
