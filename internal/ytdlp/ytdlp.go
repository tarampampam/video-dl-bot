package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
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

type (
	// DownloadOptions configures a single Download call. The zero value is valid.
	DownloadOptions struct {
		// MaxFileSizeKiB is a hard upper bound in KiB. yt-dlp aborts the download (it does not downscale) when the size
		// is known to exceed it; 0 = no limit. For DASH/HLS the size is often unknown up front, so this cannot catch every
		// oversized file.
		MaxFileSizeKiB uint

		// OutputFormat forces the output format. A format is a CONTAINER (a wrapper) - inside it live separate video/audio
		// streams, each compressed with its own codec (H.264/AV1/VP9 for video, AAC/Opus/... for audio). Empty = best as
		// selected by yt-dlp, without conversion. The value decides the mode:
		//   - video container (mp4, mkv, webm, mov, avi, flv) - remux into that container - changes the WRAPPER ONLY,
		//     never the codecs (ffmpeg stream copy, no transcode). For mp4/mov the codec selection is nudged toward
		//     h264/aac, for webm toward vp9/opus, via --format-sort (a soft preference - it picks the closest
		//     available codec but never forces/fails/transcodes, and it outranks resolution; mp4 may take h264@1080p
		//     over an av01/vp9 4K source). If the preferred codec is absent (or for mkv/avi/flv, which get none),
		//     the best codec stays, so forcing "mp4" can still yield AV1+Opus inside an .mp4. Remux fails only when a
		//     stream's codec does not fit the target container (e.g. H.264 into webm).
		//   - audio format (aac, alac, flac, m4a, mp3, opus, vorbis, wav) - extract the audio, dropping the video.
		//     yt-dlp stream-copies it (lossless) when the source codec already matches the target (e.g. opus->opus,
		//     or aac->m4a) and re-encodes only when they differ. Here the value is a codec.
		//
		// Playback note - only MP4/H.264/AAC plays everywhere. Android and Telegram Desktop (Linux/Windows) also handle
		// AV1/VP9/Opus/webm, but Apple's native players (iOS/macOS) often do not - no VP9, no Opus-in-mp4, no .webm,
		// and AV1 only on recent hardware.
		OutputFormat string

		// Cookies is the raw content of a Netscape/Mozilla cookie jar. It MUST start with the header line
		// "# HTTP Cookie File" or "# Netscape HTTP Cookie File" or yt-dlp rejects it. Passed as bytes because yt-dlp
		// may rewrite the cookies file on exit. Empty = no cookies.
		//
		// See https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp
		Cookies []byte

		// JSRuntimes enables an external JavaScript runtime, format "RUNTIME[:PATH]" (PATH = the binary or its
		// directory). Required for full YouTube (at least) support (priority high->low; deno, node, quickjs,
		// bun; only "deno" is enabled by default).
		//
		// See https://github.com/yt-dlp/yt-dlp/wiki/EJS
		JSRuntimes string

		// IgnoreConfig skips all yt-dlp config files (--ignore-config) for a reproducible run. Default false,
		// so a host/operator config file can tune behavior (proxy, rate limits, extractor-args, ...).
		IgnoreConfig bool
	}

	// DownloadedMeta holds metadata about a downloaded file (its path is returned separately).
	DownloadedMeta struct {
		Filesize int64         // size of the downloaded file on disk, in bytes
		Title    string        // human-readable title
		ID       string        // unique video ID (e.g. YouTube's "dQw4w9WgXcQ")
		Duration time.Duration // media duration (zero if unknown)
	}
)

// FormatMP4 is a stable constant for the MP4 container (H.264/AAC preferred) - see DownloadOptions.OutputFormat.
const FormatMP4 = "mp4" // MP4 container (H.264/AAC preferred)

// Download fetches a single video (or its audio, see DownloadOptions.OutputFormat) from url and returns the path to
// the resulting file - a single file in [os.TempDir] with a unique name.
//
// THE CALLER OWNS THE FILE and must remove it when done.
//
// In case of error you can get the stderr output from yt-dlp using the following code:
//
//	_, _, err := ytdlp.Download(ctx, url, opts)
//	if err != nil {
//		if ee, ok := errors.AsType[*ytdlp.ExitError](err); ok {
//			_ = ee.Stderr // handle the stderr
//			_ = ee.Code   // and/or exit code
//		}
//
//		_ = err // handle the error
//	}
func (y YtDlp) Download( //nolint:funlen
	ctx context.Context,
	targetUrl string,
	opts DownloadOptions,
) (_ string, _ *DownloadedMeta, outErr error) {
	defer func() {
		if outErr != nil {
			outErr = fmt.Errorf("yt-dlp: download: %w", outErr)
		}
	}()

	if targetUrl == "" {
		return "", nil, errors.New("url is required")
	}

	if u, err := url.Parse(targetUrl); err != nil || u.Scheme == "" || u.Host == "" || u.Path == "" {
		return "", nil, errors.New("invalid URL")
	}

	tmpDir, tmpDirErr := os.MkdirTemp("", "video-dl-*")
	if tmpDirErr != nil {
		return "", nil, tmpDirErr
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	args := make([]string, 0, 18) //nolint:mnd // preallocate for the common case

	if opts.IgnoreConfig {
		args = append(args, "--ignore-config")
	}

	args = append(args,
		"--color", "never", // disable colored output
		"--no-playlist",                    // download only the video
		"--abort-on-unavailable-fragments", // never emit a truncated file
		"--paths", tmpDir,                  // download into the temp dir
		"--output", "result.%(ext)s", // yt-dlp picks the extension based on the final format
		"--no-simulate",            // force disabling simulation
		"--quiet", "--no-progress", // just in case
		"--print", `after_move:%(.{id,filepath,title,duration})j`, // print only needed fields as JSON after the file is moved
	)

	if opts.MaxFileSizeKiB > 0 {
		args = append(args, "--max-filesize", fmt.Sprintf("%dk", opts.MaxFileSizeKiB))
	}

	if opts.OutputFormat != "" {
		switch opts.OutputFormat {
		case "aac", "alac", "flac", "m4a", "mp3", "opus", "vorbis", "wav": // audio extract (copy or re-encode)
			args = append(args,
				"--extract-audio",
				"--audio-format", opts.OutputFormat,
			)
		case FormatMP4, "mov": // mp4-family (prefer h264/aac so the remux stays a stream copy, not transcode)
			args = append(args,
				"--format-sort", "vcodec:h264,res,acodec:aac",
				"--merge-output-format", opts.OutputFormat,
				"--remux-video", opts.OutputFormat,
			)
		case "webm": // prefer the native webm stack (vp9/opus)
			args = append(args,
				"--format-sort", "vcodec:vp9,res,acodec:opus",
				"--merge-output-format", "webm",
				"--remux-video", "webm",
			)
		default: // other containers (mkv/avi/flv) - no codec preference (use it when muxing DASH and/or remux)
			args = append(args,
				"--merge-output-format", opts.OutputFormat,
				"--remux-video", opts.OutputFormat,
			)
		}
	}

	if len(opts.Cookies) > 0 {
		cookiePath := filepath.Join(tmpDir, "cookies.txt")
		if err := os.WriteFile(cookiePath, opts.Cookies, 0o600); err != nil { //nolint:mnd
			return "", nil, fmt.Errorf("write cookies: %w", err)
		}

		args = append(args, "--cookies", cookiePath)
	}

	if opts.JSRuntimes != "" {
		args = append(args, "--js-runtimes", opts.JSRuntimes)
	}

	args = append(args, "--", targetUrl) // `--` stops option parsing

	var buf bytes.Buffer

	if runErr := y.runner.Run(ctx, y.bin, args, WithStdout(&buf), WithEnv(y.env...)); runErr != nil {
		return "", nil, runErr
	}

	if stdout := strings.TrimSpace(buf.String()); stdout == "" {
		return "", nil, errors.New("empty stdout")
	}

	var info struct {
		ID       string   `json:"id"`
		Filepath string   `json:"filepath"` // always absolute path to the final file
		Title    string   `json:"title"`
		Duration *float64 `json:"duration"`
	}

	if err := json.NewDecoder(&buf).Decode(&info); err != nil {
		return "", nil, fmt.Errorf("parse metadata: %w", err)
	}

	resFile, resFileErr := os.CreateTemp("", "video-dl-*"+filepath.Ext(info.Filepath))
	if resFileErr != nil {
		return "", nil, resFileErr
	}

	if err := resFile.Close(); err != nil {
		return "", nil, err
	}

	if err := os.Rename(info.Filepath, resFile.Name()); err != nil {
		_ = os.Remove(resFile.Name())

		return "", nil, err
	}

	stat, statErr := os.Stat(resFile.Name())
	if statErr != nil {
		_ = os.Remove(resFile.Name())

		return "", nil, fmt.Errorf("stat result file: %w", statErr)
	}

	meta := &DownloadedMeta{Filesize: stat.Size(), Title: info.Title, ID: info.ID}

	if info.Duration != nil {
		meta.Duration = time.Duration(*info.Duration * float64(time.Second))
	}

	return resFile.Name(), meta, nil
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
