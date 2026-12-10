package fileshare

import (
	"context"
	"errors"
	"io"
	"net/url"
	"sync"
)

type Uploader interface {
	Upload(ctx context.Context, src io.ReadSeeker, filename string) (*url.URL, error)
}

type ReaderAtSeeker interface {
	io.ReaderAt
	io.Seeker
}

type (
	options struct {
		errHandler func(error)
	}

	Option func(*options)
)

func WithErrorHandler(errHandler func(error)) Option {
	return func(o *options) {
		o.errHandler = errHandler
	}
}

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

	// seek to the very beginning of the reader
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	// calculate the size of the file
	fileSize, seekErr := src.Seek(0, io.SeekEnd)
	if seekErr != nil {
		return nil, seekErr
	}

	// move the cursor back to the very beginning
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, err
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
					o.errHandler(err)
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
