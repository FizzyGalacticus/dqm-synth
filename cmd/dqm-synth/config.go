package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/FizzyGalacticus/dqm-synth/internal/game8"
	"github.com/FizzyGalacticus/dqm-synth/internal/game8/withered"
)

// envPrefix namespaces the environment variables that mirror each flag,
// e.g. -refresh-interval is DQM_SYNTH_REFRESH_INTERVAL.
const envPrefix = "DQM_SYNTH_"

type config struct {
	addr            string
	refreshInterval time.Duration
	retryInterval   time.Duration
	recipesURL      string
	familiesURL     string
	referer         string
	wwListURL       string
	wwReferer       string
	offline         bool
	logLevel        slog.Level
	logFormat       string
	healthcheck     bool
	showVersion     bool
}

// parseConfig reads flags, falling back to DQM_SYNTH_* environment
// variables and then to defaults. Flags win over the environment.
func parseConfig(args []string, getenv func(string) string, output io.Writer) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("dqm-synth", flag.ContinueOnError)
	fs.SetOutput(output)

	fs.StringVar(&cfg.addr, "addr", ":8080", "address to listen on")
	fs.DurationVar(&cfg.refreshInterval, "refresh-interval", 12*time.Hour, "how often to pull the latest data from game8")
	fs.DurationVar(&cfg.retryInterval, "retry-interval", 10*time.Minute, "how soon to retry after a failed pull")
	fs.StringVar(&cfg.recipesURL, "recipes-url", game8.DefaultRecipesURL, "game8 mapping with synthesis recipes")
	fs.StringVar(&cfg.familiesURL, "families-url", game8.DefaultFamiliesURL, "game8 mapping with monster families (empty to skip)")
	fs.StringVar(&cfg.referer, "referer", game8.DefaultReferer, "Referer header game8 requires on API requests")
	fs.StringVar(&cfg.wwListURL, "ww-list-url", withered.DefaultListURL, "game8 mapping with The Withered World's monster list")
	fs.StringVar(&cfg.wwReferer, "ww-referer", withered.DefaultReferer, "Referer header sent with The Withered World's requests")
	fs.BoolVar(&cfg.offline, "offline", false, "serve only the data built into the binary")
	fs.TextVar(&cfg.logLevel, "log-level", slog.LevelInfo, "log level: debug, info, warn or error")
	fs.StringVar(&cfg.logFormat, "log-format", "text", "log format: text or json")
	fs.BoolVar(&cfg.healthcheck, "healthcheck", false, "check that a server on -addr is healthy, then exit")
	fs.BoolVar(&cfg.showVersion, "version", false, "print the version and exit")

	if err := applyEnv(fs, getenv); err != nil {
		return config{}, err
	}
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if fs.NArg() > 0 {
		return config{}, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	return cfg, cfg.validate()
}

// applyEnv sets each flag from its environment variable, if present.
func applyEnv(fs *flag.FlagSet, getenv func(string) string) error {
	var errs []error
	fs.VisitAll(func(f *flag.Flag) {
		name := envName(f.Name)
		value := getenv(name)
		if value == "" {
			return
		}
		if err := f.Value.Set(value); err != nil {
			errs = append(errs, fmt.Errorf("invalid %s=%q: %w", name, value, err))
		}
	})
	return errors.Join(errs...)
}

func envName(flagName string) string {
	return envPrefix + strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}

func (c config) validate() error {
	var errs []error
	if c.refreshInterval < time.Minute {
		errs = append(errs, fmt.Errorf("-refresh-interval must be at least 1m, got %s", c.refreshInterval))
	}
	if c.retryInterval < time.Second {
		errs = append(errs, fmt.Errorf("-retry-interval must be at least 1s, got %s", c.retryInterval))
	}
	if c.recipesURL == "" && !c.offline {
		errs = append(errs, errors.New("-recipes-url is required unless -offline is set"))
	}
	if c.wwListURL == "" && !c.offline {
		errs = append(errs, errors.New("-ww-list-url is required unless -offline is set"))
	}
	if c.logFormat != "text" && c.logFormat != "json" {
		errs = append(errs, fmt.Errorf("-log-format must be text or json, got %q", c.logFormat))
	}
	return errors.Join(errs...)
}

// healthURL turns a listen address into a URL on the loopback interface.
func (c config) healthURL() string {
	host, port := splitAddr(c.addr)
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return "http://" + host + ":" + port + "/healthz"
}

func splitAddr(addr string) (host, port string) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return addr, "80"
	}
	host = strings.Trim(addr[:i], "[]")
	port = addr[i+1:]
	if _, err := strconv.Atoi(port); err != nil || port == "" {
		port = "80"
	}
	return host, port
}

func (c config) logger(w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: c.logLevel}
	if c.logFormat == "json" {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}
