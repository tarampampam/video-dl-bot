package fileshare

import (
	"context"
	"errors"
	"io"
	"net/url"
	"sync"
)

// Uploader uploads a file to some remote host and returns a URL to access it.
type Uploader interface {
	Upload(ctx context.Context, src io.ReadSeeker, filename string) (*url.URL, error)
}

// ReaderAtSeeker is the source requirement for UploadTo - [io.ReaderAt] lets every uploader read the same source
// concurrently, while Seek is used to measure its size up front.
type ReaderAtSeeker interface {
	io.ReaderAt
	io.Seeker
}

type (
	options struct {
		errHandler func(error)
	}

	// Option configures UploadTo.
	Option func(*options)
)

// WithErrorHandler sets a callback invoked for every failed upload. Without it, individual upload errors are dropped
// silently.
func WithErrorHandler(errHandler func(error)) Option {
	return func(o *options) {
		o.errHandler = errHandler
	}
}

// UploadTo uploads src to every uploader in dst concurrently and returns the resulting URLs keyed by uploader.
// Per-uploader failures are reported via the error handler (see WithErrorHandler), not returned.
func UploadTo(ctx context.Context, src ReaderAtSeeker, filename string, dst []Uploader, opts ...Option) (map[Uploader]url.URL, error) {
	if len(dst) == 0 {
		return nil, errors.New("no uploaders provided")
	}

	o := options{
		errHandler: func(error) {}, // no-op by default
	}
	for _, opt := range opts {
		opt(&o)
	}

	fileSize, sizeErr := getSize(src)
	switch {
	case sizeErr != nil:
		return nil, sizeErr
	case fileSize == 0:
		return nil, errors.New("source is empty")
	}

	var (
		wg  sync.WaitGroup
		res = make(map[Uploader]url.URL, len(dst))
		mu  sync.Mutex
	)

	for _, uploader := range dst {
		wg.Go(func() {
			// create a new SectionReader for each uploader to ensure they read from the same source independently
			u, err := uploader.Upload(ctx, io.NewSectionReader(src, 0, fileSize), filename)
			if err != nil {
				if o.errHandler != nil { // just in case
					mu.Lock()
					o.errHandler(err)
					mu.Unlock()
				}

				return
			}

			mu.Lock()
			res[uploader] = *u
			mu.Unlock()
		})
	}

	wg.Wait()

	if len(res) == 0 {
		return nil, errors.New("no successful uploads")
	}

	return res, nil
}

// getSize reports the byte size of rs by seeking to its end, then rewinds it to the start.
func getSize(rs io.Seeker) (int64, error) {
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}

	size, seekErr := rs.Seek(0, io.SeekEnd)
	if seekErr != nil {
		return 0, seekErr
	}

	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}

	return size, nil
}
