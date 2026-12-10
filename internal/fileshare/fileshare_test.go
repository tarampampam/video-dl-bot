package fileshare_test

import (
	"context"
	"errors"
	"io"
	"net/url"
	"strings"
	"sync"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
)

type fakeUploader struct {
	fn func(src io.ReadSeeker, filename string) (*url.URL, error)
}

func (f *fakeUploader) Upload(_ context.Context, src io.ReadSeeker, filename string) (*url.URL, error) {
	return f.fn(src, filename)
}

func TestUploadTo(t *testing.T) {
	t.Parallel()

	t.Run("each uploader gets the full content and filename", func(t *testing.T) {
		t.Parallel()

		const (
			content  = "payload bytes"
			filename = "clip.mp4"
		)

		var seen string
		up := &fakeUploader{fn: func(src io.ReadSeeker, name string) (*url.URL, error) {
			body, _ := io.ReadAll(src) // reads the full content via its own SectionReader
			seen = name + ":" + string(body)

			return &url.URL{Scheme: "https", Host: "ok"}, nil
		}}

		res, err := fileshare.UploadTo(t.Context(), strings.NewReader(content), filename, []fileshare.Uploader{up})

		got := res[up]
		assert.NoError(t, err)
		assert.Equal(t, "https://ok", got.String())
		assert.Equal(t, filename+":"+content, seen)
	})

	var (
		ok = func() *fakeUploader {
			return &fakeUploader{fn: func(io.ReadSeeker, string) (*url.URL, error) {
				return &url.URL{Scheme: "https", Host: "ok"}, nil
			}}
		}
		bad = func() *fakeUploader {
			return &fakeUploader{fn: func(io.ReadSeeker, string) (*url.URL, error) {
				return nil, errors.New("boom")
			}}
		}
	)

	// error / partial behavior
	for name, tc := range map[string]struct {
		give      []fileshare.Uploader
		wantURLs  int
		wantFails int
		wantErr   string
	}{
		"no uploaders":    {give: nil, wantErr: "no uploaders provided"},
		"partial failure": {give: []fileshare.Uploader{ok(), bad()}, wantURLs: 1, wantFails: 1},
		"all fail":        {give: []fileshare.Uploader{bad(), bad()}, wantFails: 2, wantErr: "no successful uploads"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var (
				mu    sync.Mutex
				fails int
			)

			res, err := fileshare.UploadTo(
				t.Context(),
				strings.NewReader("data"),
				"f.mp4",
				tc.give,
				fileshare.WithErrorHandler(func(error) { mu.Lock(); fails++; mu.Unlock() }),
			)

			if tc.wantErr != "" {
				assert.Nil(t, res)
				assert.ErrorContains(t, err, tc.wantErr)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.wantURLs, len(res))
			}

			assert.Equal(t, tc.wantFails, fails)
		})
	}
}
