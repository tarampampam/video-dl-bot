package ytdlp_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

type recordingRunner struct {
	called bool
	args   []string
	ret    error
}

func (r *recordingRunner) Run(_ context.Context, _ string, args []string, _ ...ytdlp.RunOption) error {
	r.called, r.args = true, append([]string(nil), args...)

	return r.ret
}

func TestYtDlp_Download(t *testing.T) {
	t.Parallel()

	const dlURL = "https://example.com/v"

	errStub := errors.New("stub")
	baseArgs := []string{
		"--color", "never",
		"--no-playlist",
		"--abort-on-unavailable-fragments",
		"--paths", "<any>",
		"--output", "result.%(ext)s",
		"--no-simulate",
		"--quiet",
		"--no-progress",
		"--print", "after_move:%(.{id,filepath,title,duration})j",
	}

	for name, tt := range map[string]struct {
		giveURL  string
		giveOpts ytdlp.DownloadOptions
		giveRet  error
		wantArgs []string
		wantErr  string
		wantRun  bool
	}{
		"defaults": {
			giveURL:  dlURL,
			giveRet:  errStub,
			wantRun:  true,
			wantArgs: append(baseArgs, "--", dlURL),
		},
		"mp4 prefers h264/aac and remuxes": {
			giveURL:  dlURL,
			giveOpts: ytdlp.DownloadOptions{OutputFormat: "mp4"},
			giveRet:  errStub,
			wantRun:  true,
			wantArgs: append(baseArgs,
				"--format-sort", "vcodec:h264,res,acodec:aac",
				"--merge-output-format", "mp4",
				"--remux-video", "mp4",
				"--", dlURL,
			),
		},
		"webm prefers vp9/opus and remuxes": {
			giveURL:  dlURL,
			giveOpts: ytdlp.DownloadOptions{OutputFormat: "webm"},
			giveRet:  errStub,
			wantRun:  true,
			wantArgs: append(baseArgs,
				"--format-sort", "vcodec:vp9,res,acodec:opus",
				"--merge-output-format", "webm",
				"--remux-video", "webm",
				"--", dlURL,
			),
		},
		"mkv remuxes without a codec preference": {
			giveURL:  dlURL,
			giveOpts: ytdlp.DownloadOptions{OutputFormat: "mkv"},
			giveRet:  errStub,
			wantRun:  true,
			wantArgs: append(
				baseArgs,
				"--merge-output-format", "mkv",
				"--remux-video", "mkv",
				"--", dlURL,
			),
		},
		"audio extracts and converts, never remuxes": {
			giveURL:  dlURL,
			giveOpts: ytdlp.DownloadOptions{OutputFormat: "mp3"},
			giveRet:  errStub,
			wantRun:  true,
			wantArgs: append(
				baseArgs,
				"--extract-audio",
				"--audio-format", "mp3",
				"--", dlURL,
			),
		},
		"scalar options are forwarded in order": {
			giveURL:  dlURL,
			giveOpts: ytdlp.DownloadOptions{MaxFileSizeKiB: 50, JSRuntimes: "node", IgnoreConfig: true, Cookies: []byte("x")},
			giveRet:  errStub, wantRun: true,
			wantArgs: slices.Concat(
				[]string{"--ignore-config"},
				baseArgs, []string{
					"--max-filesize", "50k",
					"--cookies", "<any>",
					"--js-runtimes", "node",
					"--", dlURL,
				}),
		},
		"empty url is rejected without running": {
			giveURL: "",
			wantErr: "url is required",
			wantRun: false,
		},
		"malformed url is rejected without running": {
			giveURL: "notaurl",
			wantErr: "invalid URL",
			wantRun: false,
		},
		"exit 0 with no stdout is reported": {
			giveURL: dlURL,
			giveRet: nil,
			wantErr: "empty stdout",
			wantRun: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runner := &recordingRunner{ret: tt.giveRet}
			_, _, err := ytdlp.New(ytdlp.WithRunner(runner)).Download(t.Context(), tt.giveURL, tt.giveOpts)

			assert.Equal(t, tt.wantRun, runner.called)

			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			}

			if tt.giveRet != nil { // a runner error must be wrapped, not swallowed
				assert.ErrorContains(t, err, "yt-dlp: download:")
				assert.ErrorIs(t, err, tt.giveRet)
			}

			if tt.wantArgs != nil {
				assert.Equal(t, len(tt.wantArgs), len(runner.args))

				for i, want := range tt.wantArgs {
					if want == "<any>" {
						assert.NotEmpty(t, runner.args[i])
					} else {
						assert.Equal(t, want, runner.args[i])
					}
				}
			}
		})
	}
}

func TestYtDlp_Version(t *testing.T) {
	t.Parallel()

	errStub := errors.New("stub")

	t.Run("passes --version and wraps a runner error", func(t *testing.T) {
		t.Parallel()

		runner := &recordingRunner{ret: errStub}
		_, err := ytdlp.New(ytdlp.WithRunner(runner)).Version(t.Context())

		assert.DeepEqual(t, []string{"--version"}, runner.args)
		assert.ErrorContains(t, err, "yt-dlp: version:")
		assert.ErrorIs(t, err, errStub)
	})

	t.Run("empty output is reported", func(t *testing.T) {
		t.Parallel()

		runner := &recordingRunner{ret: nil} // succeeds but writes nothing to stdout
		_, err := ytdlp.New(ytdlp.WithRunner(runner)).Version(t.Context())

		assert.ErrorContains(t, err, "yt-dlp: version: no output")
	})
}
