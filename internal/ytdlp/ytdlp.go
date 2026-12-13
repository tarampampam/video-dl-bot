package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// Sentinel errors a caller can branch on with [errors.Is]. The wrapped [*ExitError] (exit code + full stderr)
// stays reachable via [errors.AsType] in every case.
var (
	// ErrUnavailable: yt-dlp could not fetch the video (removed/private/geo-blocked/age- or login-gated/no
	// matching format/unsupported URL/network).
	ErrUnavailable = errors.New("video unavailable")
	// ErrTooLarge: nothing was downloaded because the media exceeded DownloadOptions.MaxFileSizeKiB.
	ErrTooLarge = errors.New("file too large")
	// ErrConversion: the media downloaded but a requested OutputFormat remux/convert step failed - usually the
	// source codec does not fit the target container (e.g. H.264 into webm). Retry with another OutputFormat,
	// or none.
	ErrConversion = errors.New("format conversion failed")
)

// DownloadOptions configures a single Download call. The zero value is valid (no limits, best format,
// host config respected, no cookies).
type DownloadOptions struct {
	// MaxFileSizeKiB is a hard upper bound in KiB. yt-dlp aborts the download (it does not downscale)
	// when the size is known to exceed it; 0 = no limit. For DASH/HLS the size is often unknown up front,
	// so this cannot catch every oversized file.
	MaxFileSizeKiB uint

	// OutputFormat forces the output format. A format is a CONTAINER (a wrapper); inside it live separate
	// video/audio streams, each compressed with its own codec (H.264/AV1/VP9 for video, AAC/Opus/... for
	// audio). The value decides the mode:
	//   - video container (mp4, mkv, webm, mov, avi, flv): remux into that container - changes the WRAPPER
	//     ONLY, never the codecs. So forcing "mp4" can still yield AV1+Opus inside an .mp4. Remux fails
	//     (ErrConversion) when a stream's codec does not fit the target container (e.g. H.264 into webm). To
	//     also guarantee specific codecs you would have to re-encode or pre-select streams - not done here.
	//   - audio format (aac, alac, flac, m4a, mp3, opus, vorbis, wav): extract the audio and (re-)encode it to
	//     that format, dropping the video. Here the value is a codec, and the file extension need NOT equal
	//     it: aac->.m4a, alac->.m4a, vorbis->.ogg (the rest match).
	// Empty = best as selected by yt-dlp, no conversion. Either way, trust the returned path's extension, not
	// this value.
	//
	// Playback note: only MP4/H.264/AAC plays everywhere. Android and Telegram Desktop (Linux/Windows) also
	// handle AV1/VP9/Opus/webm, but Apple's native players (iOS/macOS, AVFoundation) often do not - no VP9, no
	// Opus-in-mp4, no .webm, and AV1 only on recent hardware.
	OutputFormat string

	// Cookies is the raw content of a Netscape/Mozilla cookie jar; it MUST start with the header line
	// "# HTTP Cookie File" or "# Netscape HTTP Cookie File" or yt-dlp rejects it. Passed as bytes (not a
	// path) because yt-dlp rewrites the jar on exit and crashes on a read-only file (e.g. a secret mounted
	// into a container), so we persist it to a private writable temp copy. Empty = no cookies.
	Cookies []byte

	// JSRuntimes enables an external JavaScript runtime, format "RUNTIME[:PATH]" (PATH = the binary or its
	// directory). Required for full YouTube support: yt-dlp runs the yt-dlp-ejs solver in it to beat
	// YouTube's JS (signature / n-sig) challenges. Supported, priority high->low: deno, node, quickjs,
	// bun; only "deno" is enabled by default and the highest enabled+available one wins. deno is
	// recommended (sandboxed); node/bun run untrusted JS with fewer restrictions. Empty = yt-dlp default
	// (deno if present on PATH). See https://github.com/yt-dlp/yt-dlp/wiki/EJS.
	JSRuntimes string

	// IgnoreConfig skips all yt-dlp config files (--ignore-config) for a reproducible run. Default false,
	// so a host/operator config file can tune behavior (proxy, rate limits, extractor-args, ...).
	IgnoreConfig bool
}

// DownloadedMeta holds metadata about a downloaded file (its path is returned separately).
type DownloadedMeta struct {
	Filesize int64         // size of the downloaded file on disk, in bytes
	Title    string        // human-readable title
	Duration time.Duration // media duration (zero if unknown)

	// Everything from yt-dlp's infodict is in the stdout dump - to expose more, add the field here with
	// its JSON tag (e.g. FullTitle string `json:"fulltitle"`, ...).
}

// Download fetches a single video (or its audio, see DownloadOptions.OutputFormat) from url and returns
// the path to the resulting file - a single file in [os.TempDir] with a unique name - plus its metadata.
// THE CALLER OWNS THE FILE and must remove it when done. On failure nothing is left behind and an empty
// path is returned; [errors.Is] may report ErrTooLarge (size cap), ErrUnavailable (could not fetch) or
// ErrConversion (format conversion failed).
//
//nolint:funlen // single linear flow (temp dir -> args -> run -> parse -> move out); no reuse to extract
func (y YtDlp) Download(
	ctx context.Context,
	url string,
	opts DownloadOptions,
) (_ string, _ *DownloadedMeta, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("yt-dlp: download: %w", outErr)
		}
	}()

	if url == "" {
		return "", nil, errors.New("url is required")
	}

	// Scratch dir for yt-dlp to download into (and to hold a writable cookie copy). Always removed on
	// return - the successful result is moved out of it first.
	tmpDir, err := os.MkdirTemp("", "video-dl-*")
	if err != nil {
		return "", nil, fmt.Errorf("create temp dir: %w", err)
	}

	defer func() { _ = os.RemoveAll(tmpDir) }()

	var args []string

	if opts.IgnoreConfig {
		args = append(args, "--ignore-config")
	}

	args = append(args,
		"--color", "never", // clean, parseable output regardless of env/config
		"--no-playlist",                    // the user sent one video, not a playlist
		"--abort-on-unavailable-fragments", // never emit a truncated file
		"--paths", tmpDir,                  // download into the scratch dir (absolute -> filepath is absolute)
		"--output", "result.%(ext)s", // fixed stem; yt-dlp picks the real extension
		"--no-simulate", // --print would otherwise imply --simulate
		// Dump the whole infodict as one JSON line at the after_move stage (the only stage where the final
		// "filepath" is populated), then unmarshal just what we need and ignore the rest.
		"--print", `after_move:%()j`,
	)

	if opts.MaxFileSizeKiB > 0 {
		args = append(args, "--max-filesize", fmt.Sprintf("%dk", opts.MaxFileSizeKiB))
	}

	if opts.OutputFormat != "" {
		switch opts.OutputFormat {
		case "aac", "alac", "flac", "m4a", "mp3", "opus", "vorbis", "wav": // audio: extract + (re)encode
			args = append(args, "--extract-audio", "--audio-format", opts.OutputFormat)
		default: // video container: use it when muxing DASH (merge) and/or remux a single file into it
			args = append(args, "--merge-output-format", opts.OutputFormat, "--remux-video", opts.OutputFormat)
		}
	}

	if len(opts.Cookies) > 0 {
		cookiePath := filepath.Join(tmpDir, "cookies.txt")
		if wErr := os.WriteFile(cookiePath, opts.Cookies, 0o600); wErr != nil { //nolint:mnd
			return "", nil, fmt.Errorf("write cookies: %w", wErr)
		}

		args = append(args, "--cookies", cookiePath)
	}

	if opts.JSRuntimes != "" {
		args = append(args, "--js-runtimes", opts.JSRuntimes)
	}

	args = append(args, "--", url) // -- stops option parsing; the url can't be read as a flag

	var out bytes.Buffer

	if runErr := y.runner.Run(ctx, y.bin, args, WithStdout(&out), WithEnv(y.env...)); runErr != nil {
		if ee, ok := errors.AsType[*ExitError](runErr); ok {
			return "", nil, formatDownloadError(ee) // classify by stderr -> sentinel or cleaned reason
		}

		return "", nil, runErr // ctx cancel/timeout, kill, or failed to start - pass through
	}

	// Exit 0 with no printed line means nothing was downloaded. With this flag set the only skip reason
	// is the size cap, so report it precisely; otherwise it is an unexpected empty result.
	line := strings.TrimSpace(out.String())
	if line == "" {
		if opts.MaxFileSizeKiB > 0 {
			return "", nil, ErrTooLarge
		}

		return "", nil, errors.New("nothing was downloaded")
	}

	var info struct {
		Filepath string   `json:"filepath"`
		Title    string   `json:"title"`
		Duration *float64 `json:"duration"`
	}

	if jErr := json.Unmarshal([]byte(line), &info); jErr != nil {
		return "", nil, fmt.Errorf("parse metadata: %w", jErr)
	}

	// Lift the single result out of the scratch dir into os.TempDir() with a unique name, so the caller
	// gets one self-contained file and never learns about the scratch dir.
	result, err := os.CreateTemp("", "video-dl-*"+filepath.Ext(info.Filepath))
	if err != nil {
		return "", nil, fmt.Errorf("create result file: %w", err)
	}

	_ = result.Close()

	if mErr := os.Rename(info.Filepath, result.Name()); mErr != nil {
		_ = os.Remove(result.Name())

		return "", nil, fmt.Errorf("move result file: %w", mErr)
	}

	stat, err := os.Stat(result.Name())
	if err != nil {
		_ = os.Remove(result.Name())

		return "", nil, fmt.Errorf("stat result file: %w", err)
	}

	meta := &DownloadedMeta{Filesize: stat.Size(), Title: info.Title}

	if info.Duration != nil {
		meta.Duration = time.Duration(*info.Duration * float64(time.Second))
	}

	return result.Name(), meta, nil
}

// formatDownloadError turns a failed yt-dlp run into a caller-meaningful error (nil execErr stays nil). It
// wraps execErr either way, so [errors.Is] sees the sentinel and [errors.As] can still reach the full stderr.
// Matching is case-insensitive: a few recognizable stderr patterns map to sentinels, anything else keeps the
// cleaned reason text.
func formatDownloadError(execErr *ExitError) error {
	if execErr == nil {
		return nil
	}

	// yt-dlp prints the fatal reason on the last stderr line, labeled "ERROR:"; take it without the label.
	lines := strings.Split(strings.TrimSpace(string(execErr.Stderr)), "\n")
	reason := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[len(lines)-1]), "ERROR:"))

	switch low := strings.ToLower(reason); {
	case low == "":
		return execErr // nothing printed - surface the bare exit error
	case strings.Contains(low, "postprocessing"): // yt-dlp's post-download convert/remux stage
		return fmt.Errorf("%w: %w", ErrConversion, execErr)
	case strings.Contains(low, "unavailable"),
		strings.Contains(low, "private"),
		strings.Contains(low, "unsupported url"),
		strings.Contains(low, "requested format is not available"),
		strings.Contains(low, "no video formats"):
		return fmt.Errorf("%w: %w", ErrUnavailable, execErr)
	default:
		return fmt.Errorf("%s: %w", reason, execErr)
	}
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
