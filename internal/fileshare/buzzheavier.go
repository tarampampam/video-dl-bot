package fileshare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// BuzzHeavier uploads files to buzzheavier.com.
type BuzzHeavier struct {
	client httpClient
}

var _ Uploader = BuzzHeavier{}

// BuzzHeavierOption configures a BuzzHeavier in NewBuzzHeavier.
type BuzzHeavierOption func(*BuzzHeavier)

// WithBuzzHeavierHTTPClient overrides the default HTTP client. A nil client is ignored.
func WithBuzzHeavierHTTPClient(c httpClient) BuzzHeavierOption {
	return func(b *BuzzHeavier) {
		if c != nil {
			b.client = c
		}
	}
}

// NewBuzzHeavier creates a BuzzHeavier with a default HTTP/2 client, overridable via options.
func NewBuzzHeavier(opts ...BuzzHeavierOption) BuzzHeavier {
	b := BuzzHeavier{
		client: &http.Client{
			Transport: &http.Transport{
				ForceAttemptHTTP2:   true, // use HTTP/2 (why not?)
				TLSHandshakeTimeout: defaultTLSHandshakeTimeout,
				IdleConnTimeout:     defaultIdleConnTimeout,
			},
		},
	}
	for _, opt := range opts {
		opt(&b)
	}

	return b
}

// Upload streams src to buzzheavier.com via an anonymous PUT and returns the browser download URL.
func (b BuzzHeavier) Upload(ctx context.Context, src io.ReadSeeker, filename string) (_ *url.URL, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("buzzheavier.com: %w", outErr)
		}
	}()

	const maxFilenameLen = 500

	filename = strings.TrimSpace(filename)
	switch {
	case filename == "":
		return nil, errors.New("empty filename")
	case len(filename) > maxFilenameLen:
		return nil, fmt.Errorf("filename length %d exceeds the limit of %d", len(filename), maxFilenameLen)
	}

	size, sizeErr := b.getSize(src)
	if sizeErr != nil {
		return nil, sizeErr
	}

	ctx, cancel := context.WithTimeout(ctx, defaultUploadTimeout)
	defer cancel()

	req, reqErr := http.NewRequestWithContext(ctx,
		http.MethodPut,
		"https://w.buzzheavier.com/"+url.PathEscape(filename),
		src,
	)
	if reqErr != nil {
		return nil, reqErr
	}

	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Accept", "application/json")

	req.ContentLength = size // stream without chunked fallback

	resp, respErr := b.client.Do(req)
	if respErr != nil {
		return nil, respErr
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body) // drain so the connection can be reused
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusCreated {
		body := []byte("failed to read response body")
		if respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024)); readErr == nil {
			body = respBody
		}

		return nil, fmt.Errorf("status code %d (%s)", resp.StatusCode, string(body))
	}

	var parsed struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16_384)).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if parsed.Data.ID == "" {
		return nil, errors.New("empty id in response")
	}

	return &url.URL{
		Scheme: "https",
		Host:   "buzzheavier.com",
		Path:   parsed.Data.ID, // url.URL escapes it in String()
	}, nil
}

// getSize reports the byte size of rs by seeking to its end, then rewinds it to the start.
func (b BuzzHeavier) getSize(rs io.Seeker) (int64, error) {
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
