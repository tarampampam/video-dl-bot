package ytdlp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type (
	// YtDlp is a wrapper around the yt-dlp command-line tool.
	YtDlp struct {
		runner Runner   // who runs the commands
		bin    string   // path to the binary
		env    []string // additional env vars for the child process
	}

	// Option is a function that configures options.
	Option func(*YtDlp)
)

// WithRunner injects a custom command runner (useful for testing).
func WithRunner(r Runner) Option {
	return func(o *YtDlp) {
		if r != nil {
			o.runner = r
		}
	}
}

// WithBin overrides the default binary name/path (default: "yt-dlp").
// Useful for testing or if the binary is not in PATH.
func WithBin(bin string) Option {
	return func(o *YtDlp) {
		if bin != "" {
			o.bin = bin
		}
	}
}

// New creates a new YtDlp instance with the given options.
func New(opts ...Option) YtDlp {
	y := YtDlp{
		runner: DefaultRunner{},
		bin:    "yt-dlp",
		env: []string{
			"TERM=dumb", "NO_COLOR=1", // disable ANSI escapes in output
			"COLUMNS=80", // fixed with for the output
		},
	}
	for _, opt := range opts {
		opt(&y)
	}

	return y
}

type (
	downloadOptions struct{}
	DownloadOption  func(*downloadOptions)
)

type DownloadedMeta struct {
	//ID          string        // Video ID (e.g., "daOyEt3nTnY")
	//Title       string        // Short title of the video
	//FullTitle   string        // Full title, often includes ID or extra info
	//Description string        // Description text of the video
	//WebpageURL  string        // Original video URL
	//MediaType   string        // Type of media (e.g., "short", "video")
	//Extractor   string        // Source site or extractor (e.g., "youtube")
	//Resolution  string        // e.g., "1080x1920"
	//Duration    time.Duration // Duration of the video
}

func (y YtDlp) Download(
	ctx context.Context,
	url string,
	dstPath string,
	opts ...DownloadOption,
) (_ *DownloadedMeta, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("yt-dlp: download: %w", outErr)
		}
	}()

	return nil, errors.New("not implemented yet")
}

// Version returns the version of yt-dlp installed on the system.
// Also, it's useful for checking if the binary is installed and working correctly.
func (y YtDlp) Version(ctx context.Context) (_ string, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("yt-dlp: version: %w", outErr)
		}
	}()

	var out bytes.Buffer

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second) //nolint:mnd
	defer cancel()

	if err := y.runner.Run(ctx, y.bin, []string{"--version"}, WithStdout(&out), WithEnv(y.env...)); err != nil {
		return "", err
	}

	str := strings.TrimSpace(out.String())
	if str == "" {
		return "", errors.New("no output")
	}

	return str, nil
}
