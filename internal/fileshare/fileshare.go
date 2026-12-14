package fileshare

import (
	"context"
	"io"
	"net/url"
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
