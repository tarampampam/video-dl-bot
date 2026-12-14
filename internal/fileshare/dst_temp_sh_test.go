package fileshare_test

import (
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
)

// fakeSeeker is an io.ReadSeeker that reports the given size via Seek(0, SeekEnd) without holding
// any data, so size-limit checks can be exercised without allocating gigabytes.
type fakeSeeker int64

func (s fakeSeeker) Read([]byte) (int, error) { return 0, io.EOF }

func (s fakeSeeker) Seek(_ int64, whence int) (int64, error) {
	if whence == io.SeekEnd {
		return int64(s), nil
	}

	return 0, nil
}

func TestTempSh_Upload(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		const (
			content  = "hello temp.sh payload"
			filename = "video.mp4"
		)

		var captured *http.Request

		u, err := fileshare.
			NewTempSh(fileshare.WithTempShHTTPClient(mockHTTPClient(func(req *http.Request) (*http.Response, error) {
				captured = req

				return newFakeResp(http.StatusOK, "https://temp.sh/abcDE/"+filename+"\n"), nil
			}))).
			Upload(t.Context(), strings.NewReader(content), filename)

		assert.NoError(t, err)
		assert.NotNil(t, u)
		assert.Equal(t, "https://temp.sh/abcDE/"+filename, u.String())

		// request shape
		assert.Equal(t, http.MethodPost, captured.Method)
		assert.Equal(t, "https://temp.sh/upload", captured.URL.String())

		// body must be a valid multipart form with a single "file" part carrying the content verbatim,
		// and the declared Content-Length must match the bytes actually sent (no chunked fallback)
		raw, readErr := io.ReadAll(captured.Body)
		assert.NoError(t, readErr)
		assert.Equal(t, captured.ContentLength, int64(len(raw)))

		mediaType, params, mtErr := mime.ParseMediaType(captured.Header.Get("Content-Type"))
		assert.NoError(t, mtErr)
		assert.Equal(t, "multipart/form-data", mediaType)

		mr := multipart.NewReader(strings.NewReader(string(raw)), params["boundary"])
		part, partErr := mr.NextPart()
		assert.NoError(t, partErr)
		assert.Equal(t, "file", part.FormName())
		assert.Equal(t, filename, part.FileName())

		got, _ := io.ReadAll(part)
		assert.Equal(t, content, string(got))

		_, nextErr := mr.NextPart()
		assert.ErrorIs(t, nextErr, io.EOF) // exactly one part
	})

	// error cases
	for name, tc := range map[string]struct {
		giveFilename string
		giveSrc      io.ReadSeeker
		giveResp     *http.Response
		wantErr      string
	}{
		"file over the size limit": {
			giveFilename: "big.mp4",
			giveSrc:      fakeSeeker(5 * 1024 * 1024 * 1024), // 5 GiB, reported via Seek without allocating
			wantErr:      "exceeds the limit",
		},
		"empty filename": {
			giveFilename: "",
			giveSrc:      strings.NewReader("data"),
			wantErr:      "empty filename",
		},
		"spaces-only filename": {
			giveFilename: "   ",
			giveSrc:      strings.NewReader("data"),
			wantErr:      "empty filename",
		},
		"whitespace-only filename": {
			giveFilename: "\t\n",
			giveSrc:      strings.NewReader("data"),
			wantErr:      "empty filename",
		},
		"overly long filename": {
			giveFilename: strings.Repeat("a", 256) + ".mp4",
			giveSrc:      strings.NewReader("data"),
			wantErr:      "exceeds the limit",
		},
		"non-200 response": {
			giveFilename: "f.txt",
			giveSrc:      strings.NewReader("data"),
			giveResp:     newFakeResp(http.StatusRequestEntityTooLarge, "File too big"), //nolint:bodyclose
			wantErr:      "status code 413",
		},
		"200 with a non-url body": {
			giveFilename: "f.txt",
			giveSrc:      strings.NewReader("data"),
			giveResp:     newFakeResp(http.StatusOK, "No file supplied"), //nolint:bodyclose
			wantErr:      "unexpected response body",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var called bool

			u, err := fileshare.
				NewTempSh(fileshare.WithTempShHTTPClient(mockHTTPClient(func(*http.Request) (*http.Response, error) {
					called = true

					if tc.giveResp == nil {
						t.Error("HTTP client must not be called")

						return newFakeResp(http.StatusInternalServerError, ""), nil
					}

					return tc.giveResp, nil
				}))).
				Upload(t.Context(), tc.giveSrc, tc.giveFilename)

			assert.Nil(t, u)
			assert.ErrorContains(t, err, tc.wantErr)
			assert.Equal(t, tc.giveResp != nil, called) // the server is contacted only when a response is expected
		})
	}
}
