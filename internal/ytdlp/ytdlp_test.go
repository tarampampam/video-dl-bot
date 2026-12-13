package ytdlp_test

import (
	"context"
	"errors"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

// stubRunner makes Download fail with a preset error (no real yt-dlp / network), so we can feed captured
// stderr through the whole Download -> formatDownloadError path and inspect the returned error.
type stubRunner struct{ err error }

func (s stubRunner) Run(context.Context, string, []string, ...ytdlp.RunOption) error { return s.err }

// TestDownload_errorFormatting feeds real yt-dlp stderr (exit code 1) and records what Download returns.
//
// wantErrStr / wantErrorAs below describe CURRENT behavior (a green baseline). Cases tagged "BUG" show where
// it is wrong - edit those to the desired output, then we fix formatDownloadError to match.
func TestDownload_errorFormatting(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		giveStderr  string  // raw stderr yt-dlp wrote
		wantErrStr  string  // err.Error() Download returns
		wantErrorAs []error // sentinels the result must match via errors.Is (nil = plain/generic)
	}{
		"unavailable_youtube": {
			giveStderr:  "ERROR: [youtube] 00000000000: This video is unavailable",
			wantErrStr:  "yt-dlp: download: video unavailable: process exited with code 1",
			wantErrorAs: []error{ytdlp.ErrUnavailable},
		},
		"unsupported_url": {
			giveStderr:  "WARNING: [generic] Falling back on generic information extractor\nERROR: Unsupported URL: https://example.com/",
			wantErrStr:  "yt-dlp: download: video unavailable: process exited with code 1",
			wantErrorAs: []error{ytdlp.ErrUnavailable},
		},
		"requested_format_unavailable": {
			giveStderr:  "ERROR: [youtube] dQw4w9WgXcQ: Requested format is not available. Use --list-formats for a list of available formats",
			wantErrStr:  "yt-dlp: download: video unavailable: process exited with code 1",
			wantErrorAs: []error{ytdlp.ErrUnavailable},
		},
		"conversion_postprocessing": {
			giveStderr:  "ERROR: Postprocessing: Conversion failed!",
			wantErrStr:  "yt-dlp: download: format conversion failed: process exited with code 1",
			wantErrorAs: []error{ytdlp.ErrConversion},
		},
		"not_a_url_generic": {
			giveStderr:  "ERROR: [generic] 'just some text' is not a valid URL",
			wantErrStr:  "yt-dlp: download: [generic] 'just some text' is not a valid URL: process exited with code 1",
			wantErrorAs: nil,
		},
		"usage_error_generic": {
			giveStderr:  "Usage: yt-dlp [OPTIONS] URL [URL...]\n\nyt-dlp: error: invalid merge output format \"xyz\" given",
			wantErrStr:  "yt-dlp: download: yt-dlp: error: invalid merge output format \"xyz\" given: process exited with code 1",
			wantErrorAs: nil,
		},
		"bad_cookies_generic": {
			giveStderr:  "ERROR: './badck.txt' does not look like a Netscape format cookies file\nWARNING: skipping cookie file entry due to invalid length 1: 'this is not a cookie jar'\nERROR: './badck.txt' does not look like a Netscape format cookies file",
			wantErrStr:  "yt-dlp: download: './badck.txt' does not look like a Netscape format cookies file: process exited with code 1",
			wantErrorAs: nil,
		},
		"http_403_generic": {
			giveStderr:  "ERROR: [generic] does-not-exist-404: Unable to download webpage: HTTP Error 403: Forbidden (caused by <HTTPError 403: Forbidden>)",
			wantErrStr:  "yt-dlp: download: [generic] does-not-exist-404: Unable to download webpage: HTTP Error 403: Forbidden (caused by <HTTPError 403: Forbidden>): process exited with code 1",
			wantErrorAs: nil,
		},
		"dns_failure_generic": {
			giveStderr:  "ERROR: [generic] video: Unable to download webpage: HTTPSConnection(host='nope.invalid', port=443): Failed to resolve 'nope.invalid' ([Errno -2] Name or service not known) (caused by TransportError(\"HTTPSConnection(host='nope.invalid', port=443): Failed to resolve 'nope.invalid' ([Errno -2] Name or service not known)\"))",
			wantErrStr:  "yt-dlp: download: [generic] video: Unable to download webpage: HTTPSConnection(host='nope.invalid', port=443): Failed to resolve 'nope.invalid' ([Errno -2] Name or service not known) (caused by TransportError(\"HTTPSConnection(host='nope.invalid', port=443): Failed to resolve 'nope.invalid' ([Errno -2] Name or service not known)\")): process exited with code 1",
			wantErrorAs: nil,
		},
		"empty_stderr": {
			giveStderr:  "",
			wantErrStr:  "yt-dlp: download: process exited with code 1",
			wantErrorAs: nil,
		},
		"whitespace_only_stderr": {
			giveStderr:  "\n   \n\t\n",
			wantErrStr:  "yt-dlp: download: process exited with code 1",
			wantErrorAs: nil,
		},

		// --- verbose (-v) dumps: the "ERROR:" line is NOT last; a traceback follows it ------------------------

		"verbose_unavailable_WRONG": {
			// WRONG: should be "video unavailable" / ErrUnavailable; the verbose traceback tail hijacks the reason.
			giveStderr: `[debug] Command-line config: ['-v', '--color', 'never', '--no-playlist', '--js-runtimes', 'deno', '-o', 'x', '--', 'https://www.youtube.com/watch?v=00000000000']
[debug] Encodings: locale UTF-8, fs utf-8, pref UTF-8, out utf-8 (No ANSI), error utf-8 (No ANSI), screen utf-8 (No ANSI)
[debug] yt-dlp version stable@2026.12.06 from yt-dlp/yt-dlp (linux_exe)
[debug] Python 3.14.10 (CPython x86_64 64bit) - Linux-6.17.0-42-generic-x86_64-with-glibc2.39 (OpenSSL 3.5.10 1 Dec 2026, glibc 2.39)
[debug] exe versions: ffmpeg 8.1-2026-04-20 (fdk,setts), ffprobe 8.1-2026-04-20
[debug] Optional libraries: Cryptodome-3.24.2, brotli-1.2.1, certifi-2026.11.20, curl_cffi-0.17.0, mutagen-1.48.1, requests-2.34.2, secretstorage-3.5.0, sqlite3-3.54.1, urllib3-2.8.0, websockets-17.4, yt_dlp_ejs-0.9.0
[debug] JS runtimes: deno-2.9.9
[debug] Proxy map: {}
[debug] Request Handlers: urllib, requests, websockets, curl_cffi
[debug] Plugin directories: none
[debug] Loaded 1746 extractors
[debug] [youtube] [pot] PO Token Providers: none
[debug] [youtube] [pot] PO Token Cache Providers: memory
[debug] [youtube] [pot] PO Token Cache Spec Providers: webpo
[debug] [youtube] [jsc] JS Challenge Providers: bun (unavailable), deno, node (unavailable), quickjs (unavailable)
[debug] [youtube] Forcing "tv" player JS variant for player b6fad11a
        original url = /s/player/b6fad11a/tv-player-ias.vflset/tv-player-ias.js
[debug] [youtube] 00000000000: tv_samsung player response playability status: ERROR
[debug] [youtube] 00000000000: visionos player response playability status: ERROR
ERROR: [youtube] 00000000000: This video is unavailable
  File "yt_dlp/extractor/common.py", line 760, in extract
  File "yt_dlp/extractor/youtube/_video.py", line 4168, in _real_extract
  File "yt_dlp/extractor/common.py", line 1267, in raise_no_formats

`,
			wantErrStr:  "yt-dlp: download: File \"yt_dlp/extractor/common.py\", line 1267, in raise_no_formats: process exited with code 1",
			wantErrorAs: nil,
		},
		"verbose_conversion_WRONG": {
			// WRONG: should be "format conversion failed" / ErrConversion; the verbose traceback tail hijacks it.
			giveStderr: `[debug] Command-line config: ['-v', '--color', 'never', '--no-playlist', '--remux-video', 'webm', '--merge-output-format', 'webm', '-P', '.', '-o', 'cv.%(ext)s', '--', 'https://download.samplelib.com/mp4/sample-5s.mp4']
[debug] Encodings: locale UTF-8, fs utf-8, pref UTF-8, out utf-8 (No ANSI), error utf-8 (No ANSI), screen utf-8 (No ANSI)
[debug] yt-dlp version stable@2026.12.06 from yt-dlp/yt-dlp (linux_exe)
[debug] Python 3.14.10 (CPython x86_64 64bit) - Linux-6.17.0-42-generic-x86_64-with-glibc2.39 (OpenSSL 3.5.10 1 Dec 2026, glibc 2.39)
[debug] exe versions: ffmpeg 8.1-2026-04-20 (fdk,setts), ffprobe 8.1-2026-04-20
[debug] Optional libraries: Cryptodome-3.24.2, brotli-1.2.1, certifi-2026.11.20, curl_cffi-0.17.0, mutagen-1.48.1, requests-2.34.2, secretstorage-3.5.0, sqlite3-3.54.1, urllib3-2.8.0, websockets-17.4, yt_dlp_ejs-0.9.0
[debug] JS runtimes: deno-2.9.9
[debug] Proxy map: {}
[debug] Request Handlers: urllib, requests, websockets, curl_cffi
[debug] Plugin directories: none
[debug] Loaded 1746 extractors
[debug] Identified a direct video link
[debug] Formats sorted by: hasvid, ie_pref, lang, quality, res, fps, hdr:12(7), vcodec, channels, acodec, size, br, asr, proto, vext, aext, hasaud, source, id
[debug] Default format spec: bestvideo*+bestaudio/best
[debug] Invoking http downloader on "https://samplelib.com/mp4/sample-5s.mp4"
[debug] ffmpeg command line: ffmpeg -y -loglevel repeat+info -i file:./cv.mp4 -map 0 -dn -ignore_unknown -c copy -movflags +faststart file:./cv.webm
[debug] ffmpeg version 8.1-2026-04-20 Copyright (c) 2000-2026 the FFmpeg developers
  built with gcc 13.2.1 (Alpine 13.2.1_git20240309) 20240309
  configuration: --pkg-config-flags=--static --extra-cflags=-fopenmp --extra-ldflags='-fopenmp -Wl,--allow-multiple-definition -Wl,-z,stack-size=2097152' --extra-version=2026-04-20 --toolchain=hardened --disable-debug --disable-shared --disable-ffplay --disable-indev=sndio --disable-outdev=sndio --enable-static --enable-gpl --enable-version3 --enable-nonfree --enable-fontconfig --enable-gray --enable-iconv --enable-lcms2 --enable-libaom --enable-libaribb24 --enable-libass --enable-libbluray --enable-libdav1d --enable-libdavs2 --enable-libfdk-aac --enable-libfreetype --enable-libfribidi --enable-libgme --enable-libgsm --enable-libkvazaar --enable-libmodplug --enable-libmp3lame --enable-libmysofa --enable-libopencore-amrnb --enable-libopencore-amrwb --enable-libopenjpeg --enable-frei0r --enable-libopus --enable-librav1e --enable-librtmp --enable-librubberband --enable-libshine --enable-libsnappy --enable-libsoxr --enable-libspeex --enable-libsrt --enable-libsvtav1 --enable-libtheora --enable-libtwolame --enable-libuavs3d --enable-libvidstab --enable-libvmaf --enable-libvo-amrwbenc --enable-libvorbis --enable-libvpx --enable-libwebp --enable-libx264 --enable-libx265 --enable-libxavs2 --enable-libxml2 --enable-libxvid --enable-libzimg --enable-openssl
  libavutil      60. 26.100 / 60. 26.100
  libavcodec     62. 28.100 / 62. 28.100
  libavformat    62. 12.100 / 62. 12.100
  libavdevice    62.  3.100 / 62.  3.100
  libavfilter    11. 14.100 / 11. 14.100
  libswscale      9.  5.100 /  9.  5.100
  libswresample   6.  3.100 /  6.  3.100
Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'file:./cv.mp4':
  Metadata:
    major_brand     : isom
    minor_version   : 512
    compatible_brands: isomiso2avc1mp41
    encoder         : Lavf58.44.100
  Duration: 00:00:05.76, start: 0.000000, bitrate: 3956 kb/s
  Stream #0:0[0x1](und): Video: h264 (High) (avc1 / 0x31637661), yuv420p(progressive), 1920x1080 [SAR 1:1 DAR 16:9], 3857 kb/s, 30 fps, 30 tbr, 15360 tbn (default)
    Metadata:
      handler_name    : ISO Media file produced by Google Inc. Created on: 08/17/2020.
  Stream #0:1[0x2](eng): Audio: aac (LC) (mp4a / 0x6134706D), 44100 Hz, stereo, fltp, 127 kb/s (default)
    Metadata:
      handler_name    : ISO Media file produced by Google Inc. Created on: 08/17/2020.
Stream mapping:
  Stream #0:0 -> #0:0 (copy)
  Stream #0:1 -> #0:1 (copy)
[webm @ 0x7643f8616040] Only VP8 or VP9 or AV1 video and Vorbis or Opus audio and WebVTT subtitles are supported for WebM.
[out#0/webm @ 0x7643f86311c0] Could not write header (incorrect codec parameters ?): Invalid argument
Conversion failed!

ERROR: Postprocessing: Conversion failed!
Traceback (most recent call last):
  File "yt_dlp/YoutubeDL.py", line 3662, in process_info
  File "yt_dlp/YoutubeDL.py", line 3848, in post_process
  File "yt_dlp/YoutubeDL.py", line 3830, in run_all_pps
  File "yt_dlp/YoutubeDL.py", line 3808, in run_pp
  File "yt_dlp/postprocessor/common.py", line 23, in run
  File "yt_dlp/postprocessor/common.py", line 128, in wrapper
  File "yt_dlp/postprocessor/ffmpeg.py", line 564, in run
  File "yt_dlp/postprocessor/ffmpeg.py", line 363, in run_ffmpeg
  File "yt_dlp/postprocessor/ffmpeg.py", line 320, in run_ffmpeg_multiple_files
  File "yt_dlp/postprocessor/ffmpeg.py", line 356, in real_run_ffmpeg
yt_dlp.postprocessor.ffmpeg.FFmpegPostProcessorError: Conversion failed!

`,
			wantErrStr:  "yt-dlp: download: yt_dlp.postprocessor.ffmpeg.FFmpegPostProcessorError: Conversion failed!: process exited with code 1",
			wantErrorAs: nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			y := ytdlp.New(ytdlp.WithRunner(stubRunner{
				err: &ytdlp.ExitError{Code: 1, Stderr: []byte(tt.giveStderr)},
			}))

			_, _, err := y.Download(t.Context(), "https://example.test/video", ytdlp.DownloadOptions{})
			if err == nil {
				t.Fatal("want error, got nil")
			}

			if got := err.Error(); got != tt.wantErrStr {
				t.Errorf("err string mismatch:\n  got:  %q\n  want: %q", got, tt.wantErrStr)
			}

			for _, target := range tt.wantErrorAs {
				if !errors.Is(err, target) {
					t.Errorf("errors.Is(err, %v) = false, want true", target)
				}
			}

			if _, ok := errors.AsType[*ytdlp.ExitError](err); !ok {
				t.Error("the underlying *ExitError must stay reachable via errors.AsType")
			}
		})
	}
}
