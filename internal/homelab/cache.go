package homelab

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Snapshot is a source's last good answer and when it was read.
type Snapshot[T any] struct {
	Value     T
	FetchedAt time.Time
	// Err is set when the last refresh failed and Value is the answer before it:
	// the page shows the old numbers and says they are old, rather than going blank
	// because one read timed out.
	Err error
}

// Stale reports whether Value is older than the source's last attempt.
func (s Snapshot[T]) Stale() bool { return s.Err != nil }

// cache holds one source's answer for ttl. Every page view and every overview
// tile reads through it, so a source is asked at most once per ttl however many
// tabs are open, and concurrent readers share one request.
type cache[T any] struct {
	ttl time.Duration
	// retry is how long a failure is remembered before the source is asked again,
	// so a dead source costs one timeout per retry window instead of one per view.
	retry   time.Duration
	timeout time.Duration
	load    func(context.Context) (T, error)
	now     func() time.Time

	mu       sync.Mutex
	snap     Snapshot[T]
	have     bool
	failedAt time.Time
	inflight *flight[T]
}

type flight[T any] struct {
	done chan struct{}
	snap Snapshot[T]
	err  error
}

func newCache[T any](ttl time.Duration, load func(context.Context) (T, error)) *cache[T] {
	return &cache[T]{
		ttl:     ttl,
		retry:   10 * time.Second,
		timeout: 15 * time.Second,
		load:    load,
		now:     time.Now,
	}
}

// Get returns the cached answer while it is fresh, and otherwise refreshes it.
// The refresh runs on its own context: a reader that gives up (a closed tab)
// does not cancel the read the next reader is waiting on. An error is returned
// only when there has never been an answer; after that a failure rides on the
// snapshot as Err.
func (c *cache[T]) Get(ctx context.Context) (Snapshot[T], error) {
	c.mu.Lock()
	now := c.now()
	if c.have && now.Sub(c.snap.FetchedAt) < c.ttl {
		s := c.snap
		c.mu.Unlock()
		return s, nil
	}
	if c.snap.Err != nil && now.Sub(c.failedAt) < c.retry {
		s, have := c.snap, c.have
		c.mu.Unlock()
		if !have {
			return s, s.Err
		}
		return s, nil
	}
	f := c.inflight
	if f == nil {
		f = &flight[T]{done: make(chan struct{})}
		c.inflight = f
		go c.refresh(f)
	}
	c.mu.Unlock()

	select {
	case <-f.done:
		return f.snap, f.err
	case <-ctx.Done():
		return Snapshot[T]{}, ctx.Err()
	}
}

func (c *cache[T]) refresh(f *flight[T]) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	v, err := c.safeLoad(ctx)

	c.mu.Lock()
	now := c.now()
	if err == nil {
		c.snap = Snapshot[T]{Value: v, FetchedAt: now}
		c.have = true
	} else {
		c.snap.Err = err
		c.failedAt = now
		if !c.have {
			f.err = err
		}
	}
	f.snap = c.snap
	c.inflight = nil
	c.mu.Unlock()
	close(f.done)
}

// safeLoad turns a panic in a parser into an error: one malformed answer must
// not take the whole server down with it.
func (c *cache[T]) safeLoad(ctx context.Context) (v T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("source panicked: %v", r)
		}
	}()
	return c.load(ctx)
}
