package download_test

import (
	"context"
	"testing"
	"time"

	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/handlers/download"
	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
)

func TestLimiter(t *testing.T) {
	t.Parallel()

	const settleWait = time.Second

	t.Run("zero capacity means unlimited: Acquire never blocks", func(t *testing.T) {
		t.Parallel()

		lim := download.NewLimiter(0)

		for range 100 { // far more than any real slot count; must all pass without blocking
			assert.NoError(t, lim.Acquire(t.Context()))
		}

		lim.Release() // no-op on an unlimited limiter; must not block
	})

	t.Run("canceled context is reported even when unlimited", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		assert.ErrorIs(t, download.NewLimiter(0).Acquire(ctx), context.Canceled)
	})

	t.Run("caps concurrency at the configured limit", func(t *testing.T) {
		t.Parallel()

		const shortWait = 50 * time.Millisecond

		lim := download.NewLimiter(2)

		assert.NoError(t, lim.Acquire(t.Context()))
		assert.NoError(t, lim.Acquire(t.Context()))

		// the third Acquire must block until a slot is released
		third := make(chan error, 1)
		go func() { third <- lim.Acquire(t.Context()) }()

		select {
		case <-third:
			t.Fatal("acquired a third slot while the limit is 2")
		case <-time.After(shortWait): // expected: blocked
		}

		lim.Release()

		select {
		case err := <-third:
			assert.NoError(t, err)
		case <-time.After(settleWait):
			t.Fatal("did not acquire after a slot was released")
		}
	})

	t.Run("Acquire unblocks with an error when the context is canceled while waiting", func(t *testing.T) {
		t.Parallel()

		lim := download.NewLimiter(1)
		assert.NoError(t, lim.Acquire(t.Context())) // fill the only slot

		ctx, cancel := context.WithCancel(t.Context())

		result := make(chan error, 1)
		go func() { result <- lim.Acquire(ctx) }()

		cancel()

		select {
		case err := <-result:
			assert.ErrorIs(t, err, context.Canceled)
		case <-time.After(settleWait):
			t.Fatal("Acquire did not return after the context was canceled")
		}
	})

	t.Run("a canceled Acquire must not leak the slot", func(t *testing.T) {
		t.Parallel()

		// with a canceled context and a free slot, Acquire's select may win the send branch and grab a slot;
		// it must hand that slot back before returning, otherwise the limiter drains to a permanent deadlock.
		const iterations = 1000 // enough to hit both select branches many times

		lim := download.NewLimiter(1)

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		for range iterations {
			assert.ErrorIs(t, lim.Acquire(ctx), context.Canceled)
		}

		// the single slot must still be free for a live context
		assert.NoError(t, lim.Acquire(t.Context()))
	})

	t.Run("Release without a matching Acquire must not block", func(t *testing.T) {
		t.Parallel()

		lim := download.NewLimiter(1) // enabled, nothing acquired

		done := make(chan struct{})

		go func() {
			lim.Release()
			close(done)
		}()

		select {
		case <-done: // expected: returns immediately instead of waiting for a slot to appear
		case <-time.After(settleWait):
			t.Fatal("stray Release blocked on an empty limiter")
		}

		assert.NoError(t, lim.Acquire(t.Context())) // limiter is still usable
	})
}
