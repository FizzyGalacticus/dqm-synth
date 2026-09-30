// Package refresh keeps the served bestiary up to date by periodically
// pulling from a Source, falling back to the last good data on failure.
package refresh

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
)

// Origin describes where the current bestiary came from.
type Origin string

const (
	// OriginInitial is the data supplied at construction (e.g. the embedded
	// snapshot).
	OriginInitial Origin = "initial"
	// OriginSource is data fetched from the Source.
	OriginSource Origin = "source"
)

const (
	defaultInterval = 12 * time.Hour
	defaultRetry    = 5 * time.Minute
	defaultTimeout  = 2 * time.Minute
)

// ErrShrunk is returned when fetched data has far fewer monsters than the
// current data, which usually means the upstream data is broken.
var ErrShrunk = errors.New("refresh: fetched data lost too many monsters")

// Source fetches the latest bestiary.
type Source interface {
	Fetch(ctx context.Context) (*bestiary.Bestiary, error)
}

// Provider exposes the current bestiary and refresh status.
type Provider interface {
	Current() *bestiary.Bestiary
	Status() Status
}

// Status summarizes the refresher's state.
type Status struct {
	Origin      Origin    `json:"origin"`
	Monsters    int       `json:"monsters"`
	LoadedAt    time.Time `json:"loadedAt"`
	LastAttempt time.Time `json:"lastAttempt,omitzero"`
	LastError   string    `json:"lastError,omitempty"`
}

// Option configures a Refresher.
type Option func(*Refresher)

// WithInterval sets how often to refresh after a success.
func WithInterval(d time.Duration) Option {
	return func(r *Refresher) { r.interval = d }
}

// WithRetry sets how soon to retry after a failure. It never exceeds the
// refresh interval.
func WithRetry(d time.Duration) Option {
	return func(r *Refresher) { r.retry = d }
}

// WithTimeout bounds each fetch.
func WithTimeout(d time.Duration) Option {
	return func(r *Refresher) { r.timeout = d }
}

// WithLogger sets the logger.
func WithLogger(l *slog.Logger) Option {
	return func(r *Refresher) { r.logger = l }
}

// WithClock overrides the time source, for tests.
func WithClock(now func() time.Time) Option {
	return func(r *Refresher) { r.now = now }
}

// Refresher periodically replaces the current bestiary with fresh data.
type Refresher struct {
	source   Source
	interval time.Duration
	retry    time.Duration
	timeout  time.Duration
	logger   *slog.Logger
	now      func() time.Time

	mu     sync.RWMutex
	data   *bestiary.Bestiary
	status Status
}

var _ Provider = (*Refresher)(nil)

// New returns a Refresher serving initial until the first successful fetch.
func New(source Source, initial *bestiary.Bestiary, opts ...Option) *Refresher {
	r := &Refresher{
		source:   source,
		interval: defaultInterval,
		retry:    defaultRetry,
		timeout:  defaultTimeout,
		logger:   slog.New(slog.DiscardHandler),
		now:      time.Now,
	}
	for _, opt := range opts {
		opt(r)
	}
	r.retry = min(r.retry, r.interval)

	r.data = initial
	r.status = Status{Origin: OriginInitial, Monsters: initial.Len(), LoadedAt: r.now()}
	return r
}

// Current returns the bestiary currently being served.
func (r *Refresher) Current() *bestiary.Bestiary {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.data
}

// Status reports the current refresh state.
func (r *Refresher) Status() Status {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.status
}

// Refresh performs a single fetch, replacing the current data on success.
func (r *Refresher) Refresh(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	b, err := r.source.Fetch(ctx)
	if err == nil {
		err = r.validate(b)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.LastAttempt = r.now()
	if err != nil {
		r.status.LastError = err.Error()
		return err
	}
	r.data = b
	r.status = Status{
		Origin:      OriginSource,
		Monsters:    b.Len(),
		LoadedAt:    r.status.LastAttempt,
		LastAttempt: r.status.LastAttempt,
	}
	return nil
}

func (r *Refresher) validate(b *bestiary.Bestiary) error {
	current := r.Current().Len()
	if b.Len()*2 < current {
		return fmt.Errorf("%w: %d, previously %d", ErrShrunk, b.Len(), current)
	}
	return nil
}

// Run refreshes immediately and then on schedule until ctx is done.
func (r *Refresher) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		next := r.interval
		if err := r.Refresh(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			next = r.retry
			r.logger.Warn("refresh failed; serving previous data", "error", err, "retryIn", next)
		} else {
			r.logger.Info("refreshed bestiary", "monsters", r.Current().Len(), "nextIn", next)
		}
		timer.Reset(next)
	}
}
