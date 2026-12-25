package soloist

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// lock is a mutex whose taker gives up as its context ends.
type lock struct {
	once sync.Once
	held chan struct{}
}

func (l *lock) take(ctx context.Context) error {
	l.once.Do(func() { l.held = make(chan struct{}, 1) })
	select {
	case l.held <- struct{}{}:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// takeFrom takes the lock from the calls that hold it or wait for it, which it
// ends.
func (l *lock) takeFrom(c *calls) {
	for {
		c.stop()
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		err := l.take(ctx)
		cancel()
		if err == nil {
			return
		}
	}
}

func (l *lock) give() { <-l.held }

// calls are the calls of a kind under way, for stop to end.
type calls struct {
	mu   sync.Mutex
	ends map[int]context.CancelCauseFunc
	last int
}

// under returns ctx for a call, which stop ends too, with ErrStopped. The call
// ends with done, which adds to the error it returns why its context ended.
func (c *calls) under(ctx context.Context) (_ context.Context, done func(err *error)) {
	ctx, end := context.WithCancelCause(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ends == nil {
		c.ends = map[int]context.CancelCauseFunc{}
	}
	c.last++
	n := c.last
	c.ends[n] = end
	return ctx, func(err *error) {
		if why := context.Cause(ctx); why != nil && *err != nil && !errors.Is(*err, why) {
			*err = fmt.Errorf("%w: %w", why, *err)
		}
		c.mu.Lock()
		delete(c.ends, n)
		c.mu.Unlock()
		end(nil)
	}
}

// stop ends the calls under way.
func (c *calls) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, end := range c.ends {
		end(ErrStopped)
	}
}
