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

func TestTempSh_Upload(t *testing.T) {
	t.Parallel()

	t.Run("success parses the url and sends a well-formed multipart body", func(t *testing.T) {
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

	t.Run("non-200 fails", func(t *testing.T) {
		t.Parallel()

		u, err := fileshare.
			NewTempSh(fileshare.WithTempShHTTPClient(mockHTTPClient(func(*http.Request) (*http.Response, error) {
				return newFakeResp(http.StatusRequestEntityTooLarge, "File too big"), nil
			}))).
			Upload(t.Context(), strings.NewReader("data"), "f.txt")

		assert.Nil(t, u)
		assert.ErrorContains(t, err, "status code 413")
	})

	t.Run("200 with a non-url body fails", func(t *testing.T) {
		t.Parallel()

		u, err := fileshare.
			NewTempSh(fileshare.WithTempShHTTPClient(mockHTTPClient(func(*http.Request) (*http.Response, error) {
				return newFakeResp(http.StatusOK, "No file supplied"), nil
			}))).
			Upload(t.Context(), strings.NewReader("data"), "f.txt")

		assert.Nil(t, u)
		assert.ErrorContains(t, err, "unexpected response body")
	})
}
