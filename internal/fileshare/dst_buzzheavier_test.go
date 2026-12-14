package fileshare_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
)

func TestBuzzHeavier_Upload(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		const (
			content  = "buzzheavier payload"
			filename = "my cool video.mp4"
		)

		var captured *http.Request

		u, err := fileshare.
			NewBuzzHeavier(fileshare.WithBuzzHeavierHTTPClient(mockHTTPClient(func(req *http.Request) (*http.Response, error) {
				captured = req

				return newFakeResp(http.StatusCreated, `{"code":201,"data":{"id":"chsm15prm2gd","name":"x"}}`), nil
			}))).
			Upload(t.Context(), strings.NewReader(content), filename)

		assert.NoError(t, err)
		assert.NotNil(t, u)
		assert.Equal(t, "https://buzzheavier.com/chsm15prm2gd", u.String())

		// request shape: anonymous PUT of the raw body to w.buzzheavier.com/<escaped name>
		assert.Equal(t, http.MethodPut, captured.Method)
		assert.Equal(t, "https://w.buzzheavier.com/my%20cool%20video.mp4", captured.URL.String())

		// the declared Content-Length must match the bytes actually sent (no chunked fallback)
		raw, readErr := io.ReadAll(captured.Body)
		assert.NoError(t, readErr)
		assert.Equal(t, content, string(raw))
		assert.Equal(t, captured.ContentLength, int64(len(raw)))
	})

	// error cases
	for name, tc := range map[string]struct {
		giveFilename string
		giveSrc      io.ReadSeeker
		giveResp     *http.Response
		wantErr      string
	}{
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
		"overly long filename": {
			giveFilename: strings.Repeat("a", 501),
			giveSrc:      strings.NewReader("data"),
			wantErr:      "exceeds the limit",
		},
		"non-201 response": {
			giveFilename: "f.txt",
			giveSrc:      strings.NewReader("data"),
			giveResp:     newFakeResp(http.StatusInternalServerError, "boom"), //nolint:bodyclose
			wantErr:      "status code 500",
		},
		"201 with an empty id": {
			giveFilename: "f.txt",
			giveSrc:      strings.NewReader("data"),
			giveResp:     newFakeResp(http.StatusCreated, `{"code":201,"data":{"id":""}}`), //nolint:bodyclose
			wantErr:      "empty id in response",
		},
		"201 with a broken json body": {
			giveFilename: "f.txt",
			giveSrc:      strings.NewReader("data"),
			giveResp:     newFakeResp(http.StatusCreated, "not a json"), //nolint:bodyclose
			wantErr:      "decode response",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var called bool

			u, err := fileshare.
				NewBuzzHeavier(fileshare.WithBuzzHeavierHTTPClient(mockHTTPClient(func(*http.Request) (*http.Response, error) {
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
