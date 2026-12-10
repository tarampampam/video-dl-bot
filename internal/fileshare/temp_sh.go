package fileshare

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
)

type TempSh struct {
	client httpClient
}

var _ Uploader = TempSh{}

// TempShOption configures a TempSh in NewTempSh.
type TempShOption func(*TempSh)

// WithTempShHTTPClient overrides the default HTTP client. A nil client is ignored.
func WithTempShHTTPClient(c httpClient) TempShOption {
	return func(t *TempSh) {
		if c != nil {
			t.client = c
		}
	}
}

// NewTempSh creates a TempSh with a default HTTP/2 client, overridable via options.
func NewTempSh(opts ...TempShOption) TempSh {
	t := TempSh{
		client: &http.Client{
			Transport: &http.Transport{
				ForceAttemptHTTP2:   true, // use HTTP/2 (why not?)
				TLSHandshakeTimeout: defaultTLSHandshakeTimeout,
				IdleConnTimeout:     defaultIdleConnTimeout,
			},
		},
	}
	for _, opt := range opts {
		opt(&t)
	}

	return t
}

func (t TempSh) Upload(ctx context.Context, src io.ReadSeeker, filename string) (_ *url.URL, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("temp.sh: %w", outErr)
		}
	}()

	size, sizeErr := getSize(src)
	if sizeErr != nil {
		return nil, sizeErr
	}

	var (
		frame bytes.Buffer
		mw    = multipart.NewWriter(&frame)
	)

	if _, err := mw.CreateFormFile("file", filename); err != nil {
		return nil, err
	}

	framePrefixLen := frame.Len() // capture before Close writes the closing boundary

	if err := mw.Close(); err != nil {
		return nil, err
	}

	frameFullLen := frame.Len() // capture after Close writes the closing boundary

	ctx, cancel := context.WithTimeout(ctx, defaultUploadTimeout)
	defer cancel()

	frameBytes := frame.Bytes()

	req, reqErr := http.NewRequestWithContext(ctx,
		http.MethodPost,
		"https://temp.sh/upload",
		io.MultiReader(bytes.NewReader(frameBytes[:framePrefixLen]), src, bytes.NewReader(frameBytes[framePrefixLen:])),
	)
	if reqErr != nil {
		return nil, reqErr
	}

	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "text/plain")

	req.ContentLength = size + int64(frameFullLen)

	resp, respErr := t.client.Do(req)
	if respErr != nil {
		return nil, respErr
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body) // drain so the connection can be reused
		_ = resp.Body.Close()
	}()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if readErr != nil {
		return nil, readErr
	}

	bodyStr := string(bytes.TrimSpace(body))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status code %d (%s)", resp.StatusCode, bodyStr)
	}

	u, parseErr := url.Parse(bodyStr)
	if parseErr != nil {
		return nil, fmt.Errorf("parse response url: %w", parseErr)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("unexpected response body: %q", bodyStr)
	}

	return u, nil
}

// getSize reports the byte size of rs by seeking to its end, then rewinds it to the start.
func getSize(rs io.Seeker) (int64, error) {
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}

	size, seekErr := rs.Seek(0, io.SeekEnd)
	if seekErr != nil {
		return 0, seekErr
	}

	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}

	return size, nil
}
