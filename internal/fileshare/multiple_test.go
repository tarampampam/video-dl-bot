package fileshare_test

import (
	"context"
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
)

type fakeUploader struct {
	fn func(ctx context.Context, src io.ReadSeeker, filename string) (*url.URL, error)
}

func (f *fakeUploader) Upload(ctx context.Context, src io.ReadSeeker, filename string) (*url.URL, error) {
	return f.fn(ctx, src, filename)
}

func TestUploadToMultiple(t *testing.T) {
	t.Parallel()

	var (
		okUp = func() *fakeUploader {
			return &fakeUploader{fn: func(context.Context, io.ReadSeeker, string) (*url.URL, error) {
				return &url.URL{Scheme: "https", Host: "ok"}, nil
			}}
		}
		badUp = func() *fakeUploader {
			return &fakeUploader{fn: func(context.Context, io.ReadSeeker, string) (*url.URL, error) {
				return nil, errors.New("boom")
			}}
		}
	)

	t.Run("yields a result for every uploader", func(t *testing.T) {
		t.Parallel()

		seq, err := fileshare.UploadToMultiple(
			t.Context(),
			strings.NewReader("data"),
			"f.mp4",
			[]fileshare.Uploader{okUp(), badUp(), okUp()},
		)
		assert.NoError(t, err)

		var urls, fails int

		for u, e := range seq { // completion order is nondeterministic, so just count outcomes
			if e != nil {
				fails++

				assert.Nil(t, u)
			} else {
				urls++

				assert.Equal(t, "https://ok", u.String())
			}
		}

		assert.Equal(t, 2, urls)
		assert.Equal(t, 1, fails)
	})

	t.Run("breaking cancels the uploads still in flight", func(t *testing.T) {
		t.Parallel()

		// blocked waits for context cancellation, then closes canceled so the test can observe that the
		// in-flight upload was stopped when the caller broke out of the iteration
		canceled := make(chan struct{})
		blocked := &fakeUploader{fn: func(ctx context.Context, _ io.ReadSeeker, _ string) (*url.URL, error) {
			<-ctx.Done()
			close(canceled)

			return nil, ctx.Err()
		}}

		seq, err := fileshare.UploadToMultiple(
			t.Context(),
			strings.NewReader("data"),
			"f.mp4",
			[]fileshare.Uploader{okUp(), blocked},
		)
		assert.NoError(t, err)

		var count int

		for u, e := range seq {
			assert.NoError(t, e)
			assert.Equal(t, "https://ok", u.String()) // okUp finishes first, blocked is still in flight

			count++

			break // take the first result, abandon the rest
		}

		assert.Equal(t, 1, count)

		select {
		case <-canceled: // the in-flight uploader observed context cancellation
		case <-time.After(time.Second):
			t.Fatal("in-flight uploader was not canceled")
		}
	})

	// setup errors (returned directly, not through the iterator)
	for name, tc := range map[string]struct {
		giveSrc fileshare.ReaderAtSeeker
		giveDst []fileshare.Uploader
		wantErr string
	}{
		"no uploaders": {
			giveSrc: strings.NewReader("data"),
			giveDst: nil,
			wantErr: "no uploaders provided",
		},
		"empty source": {
			giveSrc: strings.NewReader(""),
			giveDst: []fileshare.Uploader{okUp()},
			wantErr: "source is empty",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			seq, err := fileshare.UploadToMultiple(t.Context(), tc.giveSrc, "f.mp4", tc.giveDst)

			assert.Nil(t, seq)
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}
