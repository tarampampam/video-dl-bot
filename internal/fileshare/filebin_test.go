package fileshare_test

import (
	"net/http"
	"strings"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
)

func TestFileBin_Upload(t *testing.T) {
	t.Parallel()

	// client that answers the lock (PUT) with 200 and delegates the upload (POST) to the given handler
	newClient := func(upload func() *http.Response) mockHTTPClient {
		return func(req *http.Request) (*http.Response, error) {
			if req.Method == http.MethodPut {
				return newFakeResp(http.StatusOK, ""), nil
			}

			return upload(), nil
		}
	}

	t.Run("success returns url with the server-reported filename", func(t *testing.T) {
		t.Parallel()

		u, err := fileshare.
			NewFileBin(fileshare.WithFileBinHTTPClient(newClient(func() *http.Response {
				return newFakeResp(http.StatusCreated, `{"file":{"filename":"result.txt"}}`)
			}))).
			Upload(t.Context(), strings.NewReader("data"), "whatever.txt")

		assert.NoError(t, err)
		assert.NotNil(t, u)
		assert.Contains(t, u.String(), "https://filebin.net/", "/result.txt")
	})

	t.Run("upload failure fails", func(t *testing.T) {
		t.Parallel()

		u, err := fileshare.
			NewFileBin(fileshare.WithFileBinHTTPClient(newClient(func() *http.Response {
				return newFakeResp(http.StatusInternalServerError, "boom")
			}))).
			Upload(t.Context(), strings.NewReader("data"), "f.txt")

		assert.Nil(t, u)
		assert.ErrorContains(t, err, "status code 500")
	})

	t.Run("lock failure fails", func(t *testing.T) {
		t.Parallel()

		u, err := fileshare.
			NewFileBin(fileshare.WithFileBinHTTPClient(mockHTTPClient(func(req *http.Request) (*http.Response, error) {
				if req.Method == http.MethodPut {
					return newFakeResp(http.StatusForbidden, ""), nil
				}

				return newFakeResp(http.StatusCreated, `{"file":{"filename":"f.txt"}}`), nil
			}))).
			Upload(t.Context(), strings.NewReader("data"), "f.txt")

		assert.Nil(t, u)
		assert.ErrorContains(t, err, "status code 403")
	})
}
