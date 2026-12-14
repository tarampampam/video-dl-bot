package download

import "context"

// Limiter is a typed channel for limiting concurrency.
type Limiter chan struct{}

// NewLimiter creates a new Limiter with the specified maximum concurrency.
func NewLimiter(maxConcurrent uint) Limiter {
	if maxConcurrent == 0 {
		return Limiter(nil)
	}

	return make(chan struct{}, maxConcurrent)
}

// Release frees up a slot in the limiter.
func (lim Limiter) Release() {
	if cap(lim) == 0 {
		return
	}

	select {
	case <-lim: // free a slot
	default: // nothing to release, avoid blocking on a stray Release
	}
}

// Acquire attempts to occupy a limiter slot or returns if the context is canceled.
func (lim Limiter) Acquire(ctx context.Context) error {
	if cap(lim) == 0 {
		return ctx.Err()
	}

	select {
	case lim <- struct{}{}: // acquire a limiter slot
		if err := ctx.Err(); err != nil {
			<-lim // release the slot we just took, ctx is already canceled

			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}

	return nil
}
