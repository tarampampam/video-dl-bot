package fileshare_test

import (
	"io"
	"net/http"
	"strings"
)

// mockHTTPClient implements the package's httpClient interface via a plain function.
type mockHTTPClient func(*http.Request) (*http.Response, error)

func (m mockHTTPClient) Do(req *http.Request) (*http.Response, error) { return m(req) }

// newFakeResp builds a response with the given status code and body.
func newFakeResp(code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
