package refresher

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/caarlos0/domain_exporter/internal/safeconfig"
	cache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

var expiry = time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)

type fakeOk struct{}

func (fakeOk) ExpireTime(context.Context, string, string) (time.Time, error) {
	return expiry, nil
}

type fakeFail struct{}

func (fakeFail) ExpireTime(context.Context, string, string) (time.Time, error) {
	return time.Time{}, errors.New("foo")
}

// fakeSlow blocks on slow.com until its context ends and answers other
// domains only while their own context is still live.
type fakeSlow struct{}

func (fakeSlow) ExpireTime(ctx context.Context, domain string, _ string) (time.Time, error) {
	if domain == "slow.com" {
		<-ctx.Done()
		return time.Time{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	return expiry, nil
}

// fakeCounter reports every call on calls.
type fakeCounter struct{ calls chan struct{} }

func (f fakeCounter) ExpireTime(context.Context, string, string) (time.Time, error) {
	f.calls <- struct{}{}
	return expiry, nil
}

func TestRefreshStoresLiveResult(t *testing.T) {
	store := cache.New(time.Hour, time.Hour)
	store.Set("foo.com", time.Time{}, cache.DefaultExpiration)
	r := New(time.Hour, fakeOk{}, store, time.Second, safeconfig.Domain{Name: "foo.com"})
	defer r.Stop()

	r.Refresh(context.Background())

	got, ok := store.Get("foo.com")
	require.True(t, ok)
	require.Equal(t, expiry, got)
}

func TestRefreshKeepsCachedValueOnError(t *testing.T) {
	store := cache.New(time.Hour, time.Hour)
	store.Set("foo.com", expiry, cache.DefaultExpiration)
	r := New(time.Hour, fakeFail{}, store, time.Second, safeconfig.Domain{Name: "foo.com"})
	defer r.Stop()

	r.Refresh(context.Background())

	got, ok := store.Get("foo.com")
	require.True(t, ok)
	require.Equal(t, expiry, got)
}

func TestRefreshTimeoutIsPerDomain(t *testing.T) {
	store := cache.New(time.Hour, time.Hour)
	r := New(time.Hour, fakeSlow{}, store, 50*time.Millisecond,
		safeconfig.Domain{Name: "slow.com"},
		safeconfig.Domain{Name: "fast.com"},
	)
	defer r.Stop()

	r.Refresh(context.Background())

	_, ok := store.Get("slow.com")
	require.False(t, ok)
	got, ok := store.Get("fast.com")
	require.True(t, ok, "a slow domain must not use up the timeout of the next one")
	require.Equal(t, expiry, got)
}

func TestRunRefreshesOnEveryTick(t *testing.T) {
	calls := make(chan struct{})
	r := New(10*time.Millisecond, fakeCounter{calls: calls}, cache.New(time.Hour, time.Hour), time.Second,
		safeconfig.Domain{Name: "foo.com"})
	defer r.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()

	// One refresh at start, then one per tick: three calls prove Run loops.
	for range 3 {
		select {
		case <-calls:
		case <-time.After(5 * time.Second):
			t.Fatal("refresher stopped refreshing")
		}
	}

	cancel()
	// Drain a refresh that may be running while the context ends.
	for {
		select {
		case <-calls:
		case <-done:
			return
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not return after the context ended")
		}
	}
}
