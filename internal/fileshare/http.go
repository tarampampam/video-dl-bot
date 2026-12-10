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

const defaultUserAgent = "Mozilla/5.0 (compatible; MSIE 9.0; Windows NT 6.1; Trident/5.0)"

type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}
