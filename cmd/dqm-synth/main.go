// Command dqm-synth serves DQM: Synth, a searchable synthesis graph for
// Dragon Quest Monsters: The Dark Prince and The Withered World, backed by
// data periodically pulled from game8.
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
	"sync"
	"syscall"
	"time"

	// Bundle CA roots so HTTPS works in a scratch container with no
	// system certificate store.
	_ "golang.org/x/crypto/x509roots/fallback"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
	"github.com/FizzyGalacticus/dqm-synth/internal/game8"
	"github.com/FizzyGalacticus/dqm-synth/internal/game8/withered"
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

// gameSource is everything needed to serve one game.
type gameSource struct {
	game     web.Game
	snapshot func() (*bestiary.Bestiary, error)
	source   refresh.Source
}

// gameSources lists the games served, the first being the default.
func gameSources(cfg config) []gameSource {
	return []gameSource{
		{
			game: web.Game{
				ID:          "dark-prince",
				Name:        "Dragon Quest Monsters: The Dark Prince",
				ShortName:   "The Dark Prince",
				Ranks:       []string{"G", "F", "E", "D", "C", "B", "A", "S", "X"},
				RecipeKinds: []string{"family", "special", "quadruple"},
			},
			snapshot: game8.Snapshot,
			source: game8.NewClient(
				game8.WithRecipesURL(cfg.recipesURL),
				game8.WithFamiliesURL(cfg.familiesURL),
				game8.WithReferer(cfg.referer),
			),
		},
		{
			game: web.Game{
				ID:          "withered-world",
				Name:        "Dragon Quest Monsters: The Withered World",
				ShortName:   "The Withered World",
				Ranks:       []string{"G", "F", "E", "D", "C", "B", "A", "S", "X"},
				RecipeKinds: []string{"family", "special"},
				// game8 is still publishing this game's monsters, recipes and
				// scouting spots.
				Beta: true,
			},
			snapshot: withered.Snapshot,
			source: withered.NewClient(
				withered.WithListURL(cfg.wwListURL),
				withered.WithReferer(cfg.wwReferer),
			),
		},
	}
}

// serve runs a refresher per game and the HTTP server until ctx is canceled.
func serve(ctx context.Context, cfg config, ln net.Listener, logger *slog.Logger) error {
	return serveGames(ctx, cfg, ln, logger, gameSources(cfg))
}

func serveGames(ctx context.Context, cfg config, ln net.Listener, logger *slog.Logger, sources []gameSource) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Load every game's built-in data before starting any refresher, so a
	// bad snapshot fails startup cleanly.
	games := make([]web.Game, 0, len(sources))
	refreshers := make([]*refresh.Refresher, 0, len(sources))
	for _, src := range sources {
		snapshot, err := src.snapshot()
		if err != nil {
			return fmt.Errorf("load built-in %s data: %w", src.game.ID, err)
		}
		gameLogger := logger.With("game", src.game.ID)
		refresher := refresh.New(src.source, snapshot,
			refresh.WithInterval(cfg.refreshInterval),
			refresh.WithRetry(cfg.retryInterval),
			refresh.WithLogger(gameLogger),
		)
		g := src.game
		g.Data = refresher
		games = append(games, g)
		refreshers = append(refreshers, refresher)
		gameLogger.Info("loaded built-in data", "monsters", snapshot.Len())
	}

	handler, err := web.NewServer(games, web.WithLogger(logger), web.WithVersion(version))
	if err != nil {
		return err
	}

	var running sync.WaitGroup
	if !cfg.offline {
		for _, r := range refreshers {
			running.Go(func() { r.Run(ctx) })
		}
	}
	done := make(chan struct{})
	go func() {
		running.Wait()
		close(done)
	}()

	srv := &http.Server{
		Handler:           handler,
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
		"games", len(games),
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
