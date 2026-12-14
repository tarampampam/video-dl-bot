package fileshare

import (
	"context"
	"errors"
	"io"
	"iter"
	"net/url"
	"sync"
)

// UploadToMultiple fans src out to every uploader in dst and returns a lazy iterator yielding each upload's
// result (URL or error) as it completes, in completion order. Uploads start on the first iteration, not here.
//
// The returned error covers setup failures only (no uploaders, unreadable or empty source), per-uploader
// failures are delivered through the iterator. Breaking out of the iteration cancels the remaining uploads.
// The iterator is single-pass.
func UploadToMultiple(
	ctx context.Context,
	src ReaderAtSeeker,
	filename string,
	dst []Uploader,
) (iter.Seq2[*url.URL, error], error) {
	if len(dst) == 0 {
		return nil, errors.New("no uploaders provided")
	}

	fileSize, sizeErr := getSize(src)
	switch {
	case sizeErr != nil:
		return nil, sizeErr
	case fileSize <= 0:
		return nil, errors.New("source is empty")
	}

	type result struct {
		url *url.URL
		err error
	}

	return func(yield func(*url.URL, error) bool) {
		iterCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		channel := make(chan result, len(dst)) // buffered so abandoned senders never block

		var wg sync.WaitGroup

		for _, uploader := range dst {
			wg.Go(func() {
				// each uploader reads the same source independently via its own SectionReader
				u, err := uploader.Upload(iterCtx, io.NewSectionReader(src, 0, fileSize), filename)
				channel <- result{url: u, err: err}
			})
		}

		go func() {
			wg.Wait()
			close(channel)
		}()

		for res := range channel {
			if !yield(res.url, res.err) {
				cancel() // stop the uploads still in flight

				return
			}
		}
	}, nil
}
