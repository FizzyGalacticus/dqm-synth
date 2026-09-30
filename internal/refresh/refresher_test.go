package refresh_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FizzyGalacticus/dqm-synth/internal/bestiary"
	"github.com/FizzyGalacticus/dqm-synth/internal/refresh"
)

func makeBestiary(t *testing.T, n int) *bestiary.Bestiary {
	t.Helper()
	monsters := make([]bestiary.Monster, n)
	for i := range monsters {
		monsters[i] = bestiary.Monster{Number: i + 1, Name: string(rune('A' + i))}
	}
	b, err := bestiary.New(monsters, nil)
	require.NoError(t, err)
	return b
}

type result struct {
	b   *bestiary.Bestiary
	err error
}

// fakeSource returns queued results in order, repeating the last one, and
// signals each call on calls.
type fakeSource struct {
	mu      sync.Mutex
	results []result
	calls   chan struct{}
}

func newFakeSource(results ...result) *fakeSource {
	return &fakeSource{results: results, calls: make(chan struct{}, 100)}
}

func (f *fakeSource) Fetch(ctx context.Context) (*bestiary.Bestiary, error) {
	f.mu.Lock()
	res := f.results[0]
	if len(f.results) > 1 {
		f.results = f.results[1:]
	}
	f.mu.Unlock()

	f.calls <- struct{}{}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return res.b, res.err
}

var _ refresh.Source = (*fakeSource)(nil)

func fixedClock(ts ...time.Time) func() time.Time {
	var mu sync.Mutex
	return func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		t := ts[0]
		if len(ts) > 1 {
			ts = ts[1:]
		}
		return t
	}
}

var (
	t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 = t0.Add(time.Hour)
	t2 = t0.Add(2 * time.Hour)
)

func TestInitialState(t *testing.T) {
	initial := makeBestiary(t, 3)
	r := refresh.New(newFakeSource(result{}), initial, refresh.WithClock(fixedClock(t0)))

	assert.Same(t, initial, r.Current())
	assert.Equal(t, refresh.Status{Origin: refresh.OriginInitial, Monsters: 3, LoadedAt: t0}, r.Status())
}

func TestRefreshSuccess(t *testing.T) {
	fresh := makeBestiary(t, 4)
	r := refresh.New(newFakeSource(result{b: fresh}), makeBestiary(t, 3), refresh.WithClock(fixedClock(t0, t1)))

	require.NoError(t, r.Refresh(t.Context()))
	assert.Same(t, fresh, r.Current())
	assert.Equal(t, refresh.Status{Origin: refresh.OriginSource, Monsters: 4, LoadedAt: t1, LastAttempt: t1}, r.Status())
}

func TestRefreshFailureKeepsData(t *testing.T) {
	initial := makeBestiary(t, 3)
	boom := errors.New("boom")
	r := refresh.New(newFakeSource(result{err: boom}), initial, refresh.WithClock(fixedClock(t0, t1)))

	assert.ErrorIs(t, r.Refresh(t.Context()), boom)
	assert.Same(t, initial, r.Current())
	assert.Equal(t, refresh.Status{
		Origin:      refresh.OriginInitial,
		Monsters:    3,
		LoadedAt:    t0,
		LastAttempt: t1,
		LastError:   "boom",
	}, r.Status())
}

func TestRefreshSuccessClearsError(t *testing.T) {
	fresh := makeBestiary(t, 3)
	src := newFakeSource(result{err: errors.New("boom")}, result{b: fresh})
	r := refresh.New(src, makeBestiary(t, 3), refresh.WithClock(fixedClock(t0, t1, t2)))

	require.Error(t, r.Refresh(t.Context()))
	require.NoError(t, r.Refresh(t.Context()))
	assert.Empty(t, r.Status().LastError)
	assert.Equal(t, t2, r.Status().LoadedAt)
}

func TestRefreshRejectsShrunkData(t *testing.T) {
	initial := makeBestiary(t, 10)
	r := refresh.New(newFakeSource(result{b: makeBestiary(t, 4)}), initial)

	assert.ErrorIs(t, r.Refresh(t.Context()), refresh.ErrShrunk)
	assert.Same(t, initial, r.Current())

	half := makeBestiary(t, 5)
	r = refresh.New(newFakeSource(result{b: half}), initial)
	require.NoError(t, r.Refresh(t.Context()), "exactly half is accepted")
	assert.Same(t, half, r.Current())
}

func TestRefreshTimeout(t *testing.T) {
	src := sourceFunc(func(ctx context.Context) (*bestiary.Bestiary, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	r := refresh.New(src, makeBestiary(t, 1), refresh.WithTimeout(10*time.Millisecond))

	assert.ErrorIs(t, r.Refresh(t.Context()), context.DeadlineExceeded)
}

type sourceFunc func(ctx context.Context) (*bestiary.Bestiary, error)

func (f sourceFunc) Fetch(ctx context.Context) (*bestiary.Bestiary, error) { return f(ctx) }

func waitCalls(t *testing.T, src *fakeSource, n int) {
	t.Helper()
	for i := range n {
		select {
		case <-src.calls:
		case <-time.After(2 * time.Second):
			t.Fatalf("source called %d times, want %d", i, n)
		}
	}
}

func TestRunRefreshesImmediatelyAndPeriodically(t *testing.T) {
	fresh := makeBestiary(t, 2)
	src := newFakeSource(result{b: fresh})
	r := refresh.New(src, makeBestiary(t, 1), refresh.WithInterval(5*time.Millisecond))

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()

	waitCalls(t, src, 3)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
	assert.Same(t, fresh, r.Current())
}

func TestRunRetriesSoonerAfterFailure(t *testing.T) {
	src := newFakeSource(result{err: errors.New("down")}, result{err: errors.New("down")}, result{b: makeBestiary(t, 1)})
	// The interval is far longer than the test; only the retry delay can
	// produce the follow-up calls.
	r := refresh.New(src, makeBestiary(t, 1),
		refresh.WithInterval(time.Hour),
		refresh.WithRetry(5*time.Millisecond),
	)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go r.Run(ctx)

	waitCalls(t, src, 3)
	require.Eventually(t, func() bool { return r.Status().Origin == refresh.OriginSource },
		2*time.Second, 5*time.Millisecond)
}

func TestRunStopsWhenCanceledBeforeStart(t *testing.T) {
	src := newFakeSource(result{b: makeBestiary(t, 1)})
	r := refresh.New(src, makeBestiary(t, 1))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}
