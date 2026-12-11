package fileshare

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
)

// FileBin uploads files to filebin.net.
//
// https://github.com/espebra/filebin2
type FileBin struct {
	client httpClient
}

var _ Uploader = FileBin{}

// FileBinOption configures a FileBin in NewFileBin.
type FileBinOption func(*FileBin)

// WithFileBinHTTPClient overrides the default HTTP client. A nil client is ignored.
func WithFileBinHTTPClient(c httpClient) FileBinOption { //nolint:iface
	return func(f *FileBin) {
		if c != nil {
			f.client = c
		}
	}
}

// NewFileBin creates a FileBin with a default HTTP/2 client, overridable via options.
func NewFileBin(opts ...FileBinOption) FileBin {
	f := FileBin{
		client: newDefaultHttpClient(),
	}
	for _, opt := range opts {
		opt(&f)
	}

	return f
}

// Upload stores src on filebin.net under a random bin, locks the bin read-only, and returns the public URL. The
// server may rewrite filename (it sanitizes disallowed characters), so the returned URL reflects the stored name,
// not the requested one.
func (f FileBin) Upload(ctx context.Context, src io.ReadSeeker, filename string) (_ *url.URL, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("filebin.net: %w", outErr)
		}
	}()

	filename = strings.TrimSpace(filename)
	if filename == "" {
		return nil, errors.New("empty filename")
	}

	binID := f.randomString(16) //nolint:mnd

	storedName, uploadErr := f.upload(ctx, src, binID, filename)
	if uploadErr != nil {
		return nil, uploadErr
	}

	if err := f.lock(ctx, binID); err != nil {
		return nil, err
	}

	return &url.URL{
		Scheme: "https",
		Host:   "filebin.net",
		Path:   binID + "/" + storedName, // url.URL escapes it in String()
	}, nil
}

// upload POSTs src to a fresh bin/filename (the bin is created on first upload) and returns the filename as stored
// by the server, which may differ from the requested one.
func (f FileBin) upload(ctx context.Context, src io.ReadSeeker, binID, filename string) (_ string, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("upload: %w", outErr)
		}
	}()

	sha256hash, size, hashErr := f.hashAndSize(src)
	switch {
	case hashErr != nil:
		return "", hashErr
	case size <= 0:
		return "", errors.New("empty file")
	}

	ctx, cancel := context.WithTimeout(ctx, defaultUploadTimeout)
	defer cancel()

	req, reqErr := http.NewRequestWithContext(ctx,
		http.MethodPost,
		fmt.Sprintf("https://filebin.net/%s/%s", binID, url.PathEscape(filename)),
		src,
	)
	if reqErr != nil {
		return "", reqErr
	}

	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Sha256", hex.EncodeToString(sha256hash))

	req.ContentLength = size // important - filebin requires it

	resp, respErr := f.client.Do(req)
	if respErr != nil {
		return "", respErr
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body) //nolint:errcheck // drain so the connection can be reused
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusCreated {
		body := []byte("failed to read response body")

		if respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024)); readErr == nil { //nolint:mnd
			body = respBody
		}

		return "", fmt.Errorf("status code %d (%s)", resp.StatusCode, string(body))
	}

	// filebin sanitizes the filename server-side (read the stored name back so the returned URL actually resolves)
	var parsed struct {
		File struct {
			Filename string `json:"filename"`
		} `json:"file"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16_384)).Decode(&parsed); err != nil { //nolint:mnd
		return "", fmt.Errorf("decode response: %w", err)
	}

	if parsed.File.Filename == "" {
		return "", errors.New("empty filename in response")
	}

	return parsed.File.Filename, nil
}

// lock flips the bin to read-only, so its files can no longer be modified or added to.
func (f FileBin) lock(ctx context.Context, binID string) (outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("lock: %w", outErr)
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, defaultAPICallTimeout)
	defer cancel()

	req, reqErr := http.NewRequestWithContext(ctx,
		http.MethodPut,
		"https://filebin.net/"+binID,
		http.NoBody,
	)
	if reqErr != nil {
		return reqErr
	}

	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, respErr := f.client.Do(req)
	if respErr != nil {
		return respErr
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body) //nolint:errcheck
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status code %d", resp.StatusCode)
	}

	return nil
}

// hashAndSize computes the SHA256 and byte size of rs in a single pass, rewinding rs back to the start so it
// can be read again (e.g. as a request body).
func (f FileBin) hashAndSize(rs io.ReadSeeker) ([]byte, int64, error) {
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return nil, 0, err
	}

	h := sha256.New()

	size, copyErr := io.Copy(h, rs) // reads to EOF, counts bytes
	if copyErr != nil {
		return nil, 0, copyErr
	}

	if _, err := rs.Seek(0, io.SeekStart); err != nil { // rewind for the next reader
		return nil, 0, err
	}

	return h.Sum(nil), size, nil
}

// randomString returns a random [a-zA-Z0-9] string of length n.
func (f FileBin) randomString(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	b := make([]byte, n)
	for i := range b {
		b[i] = charset[rand.IntN(len(charset))] //nolint:gosec
	}

	return string(b)
}
