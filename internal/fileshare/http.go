package fileshare

import (
	"net/http"
	"time"
)

const (
	defaultUploadTimeout       = 60 * time.Minute
	defaultAPICallTimeout      = 10 * time.Second
	defaultTLSHandshakeTimeout = 10 * time.Second
	defaultIdleConnTimeout     = 90 * time.Second
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) " +
	"Chrome/158.0.0.0 Safari/537.36"

type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// newDefaultHttpClient creates a new HTTP client with default settings.
func newDefaultHttpClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			ForceAttemptHTTP2:   true, // use HTTP/2 (why not?)
			TLSHandshakeTimeout: defaultTLSHandshakeTimeout,
			IdleConnTimeout:     defaultIdleConnTimeout,
		},
	}
}
