package fileshare_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
)

func TestFileBin_Upload(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		u, err := fileshare.
			NewFileBin(fileshare.WithFileBinHTTPClient(mockHTTPClient(func(req *http.Request) (*http.Response, error) {
				if req.Method == http.MethodPut {
					return newFakeResp(http.StatusOK, ""), nil
				}

				return newFakeResp(http.StatusCreated, `{"file":{"filename":"result.txt"}}`), nil
			}))).
			Upload(t.Context(), strings.NewReader("data"), "whatever.txt")

		assert.NoError(t, err)
		assert.NotNil(t, u)
		assert.Contains(t, u.String(), "https://filebin.net/", "/result.txt")
	})

	// preflight failures
	for name, tc := range map[string]struct {
		giveFilename string
		giveSrc      io.ReadSeeker
		wantErr      string
	}{
		"empty filename":           {"", strings.NewReader("data"), "empty filename"},
		"spaces-only filename":     {"   ", strings.NewReader("data"), "empty filename"},
		"whitespace-only filename": {"\t\n", strings.NewReader("data"), "empty filename"},
		"zero-byte file":           {"f.txt", strings.NewReader(""), "empty file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var called bool

			u, err := fileshare.
				NewFileBin(fileshare.WithFileBinHTTPClient(mockHTTPClient(func(*http.Request) (*http.Response, error) {
					called = true

					t.Error("HTTP client must not be called")

					return newFakeResp(http.StatusInternalServerError, ""), nil
				}))).
				Upload(t.Context(), tc.giveSrc, tc.giveFilename)

			assert.Nil(t, u)
			assert.ErrorContains(t, err, tc.wantErr)
			assert.False(t, called)
		})
	}

	// error cases
	for name, tc := range map[string]struct {
		giveUploadResp *http.Response
		giveLockResp   *http.Response
		wantErr        string
	}{
		"upload failure": {
			giveUploadResp: newFakeResp(http.StatusInternalServerError, "boom"), //nolint:bodyclose
			giveLockResp:   newFakeResp(http.StatusOK, ""),                      //nolint:bodyclose
			wantErr:        "status code 500",
		},
		"lock failure": {
			giveUploadResp: newFakeResp(http.StatusCreated, `{"file":{"filename":"f.txt"}}`), //nolint:bodyclose
			giveLockResp:   newFakeResp(http.StatusForbidden, ""),                            //nolint:bodyclose
			wantErr:        "status code 403",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			u, err := fileshare.
				NewFileBin(fileshare.WithFileBinHTTPClient(mockHTTPClient(func(req *http.Request) (*http.Response, error) {
					if req.Method == http.MethodPut {
						return tc.giveLockResp, nil
					}

					return tc.giveUploadResp, nil
				}))).
				Upload(t.Context(), strings.NewReader("data"), "f.txt")

			assert.Nil(t, u)
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}
