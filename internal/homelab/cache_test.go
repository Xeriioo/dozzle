package homelab

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func TestCacheServesFreshAnswerWithoutAskingAgain(t *testing.T) {
	var calls atomic.Int32
	c := newCache(time.Minute, func(context.Context) (int, error) { return int(calls.Add(1)), nil })
	clk := &clock{t: time.Unix(1000, 0)}
	c.now = clk.now

	s, err := c.Get(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, s.Value)

	clk.add(30 * time.Second)
	s, _ = c.Get(t.Context())
	assert.Equal(t, 1, s.Value)
	assert.EqualValues(t, 1, calls.Load())

	clk.add(31 * time.Second)
	s, _ = c.Get(t.Context())
	assert.Equal(t, 2, s.Value)
}

func TestCacheSharesOneReadBetweenConcurrentCallers(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	c := newCache(time.Minute, func(context.Context) (int, error) {
		calls.Add(1)
		<-release
		return 7, nil
	})

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			s, err := c.Get(t.Context())
			assert.NoError(t, err)
			assert.Equal(t, 7, s.Value)
		})
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	assert.EqualValues(t, 1, calls.Load())
}

func TestCacheKeepsLastAnswerWhenRefreshFails(t *testing.T) {
	fail := atomic.Bool{}
	c := newCache(time.Minute, func(context.Context) (string, error) {
		if fail.Load() {
			return "", errors.New("down")
		}
		return "ok", nil
	})
	clk := &clock{t: time.Unix(1000, 0)}
	c.now = clk.now

	_, err := c.Get(t.Context())
	require.NoError(t, err)

	fail.Store(true)
	clk.add(2 * time.Minute)
	s, err := c.Get(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "ok", s.Value)
	assert.True(t, s.Stale())
	assert.EqualError(t, s.Err, "down")
	assert.Equal(t, time.Unix(1000, 0), s.FetchedAt)

	fail.Store(false)
	clk.add(11 * time.Second)
	s, _ = c.Get(t.Context())
	assert.False(t, s.Stale())
}

func TestCacheRemembersAFailureForTheRetryWindow(t *testing.T) {
	var calls atomic.Int32
	c := newCache(time.Minute, func(context.Context) (int, error) {
		calls.Add(1)
		return 0, errors.New("down")
	})
	clk := &clock{t: time.Unix(1000, 0)}
	c.now = clk.now

	_, err := c.Get(t.Context())
	require.Error(t, err)
	_, err = c.Get(t.Context())
	require.Error(t, err)
	assert.EqualValues(t, 1, calls.Load())

	clk.add(11 * time.Second)
	_, _ = c.Get(t.Context())
	assert.EqualValues(t, 2, calls.Load())
}

func TestCacheReaderGivingUpDoesNotCancelTheRead(t *testing.T) {
	release := make(chan struct{})
	var sawCancel atomic.Bool
	c := newCache(time.Minute, func(ctx context.Context) (int, error) {
		<-release
		sawCancel.Store(ctx.Err() != nil)
		return 3, nil
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.Get(ctx)
	require.ErrorIs(t, err, context.Canceled)

	close(release)
	s, err := c.Get(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 3, s.Value)
	assert.False(t, sawCancel.Load())
}

func TestCacheTurnsAPanicIntoAnError(t *testing.T) {
	c := newCache(time.Minute, func(context.Context) (int, error) { panic("bad parse") })
	_, err := c.Get(t.Context())
	require.ErrorContains(t, err, "bad parse")
}
