package download

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // used for generating a hash, not for security purposes
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"time"

	tele "gopkg.in/telebot.v4"

	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/middleware"
	tt "gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/tools"
	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

// NewHandler builds the per-message handler - extract a link, download it under a concurrency cap, then
// deliver the video.
func NewHandler(
	pCtx context.Context,
	log *slog.Logger,
	maxConcurrent uint,
	yt *ytdlp.YtDlp,
	cookiesFile []byte,
	jsRuntimes string,
	maxVideoSizeKiB uint,
	ignoreConfig bool,
) tele.HandlerFunc {
	const wrongUsage = "Please provide a valid video link.\n\n" +
		"Examples:\n" +
		"- `https://www.youtube.com/watch?v=dQw4w9WgXcQ`\n" +
		"- `youtu.be/dQw4w9WgXcQ`\n\n" +
		"You can also share a link to an Instagram reel, TikTok video, or any other video you'd like to download. " +
		"Hundreds of sites are supported, so feel free to give it a try!"

	limiter := NewLimiter(maxConcurrent)

	return func(c tele.Context) error {
		ctx, cancel := context.WithCancel(pCtx)
		defer cancel()

		link, linkErr := ExtractLink(c.Text())
		if linkErr != nil {
			_ = tt.React(c, tt.ReactEmojiThumbsDown) //nolint:errcheck

			return tt.SendRichMarkdown(c, wrongUsage)
		}

		if err := limiter.Acquire(ctx); err != nil {
			return err
		}
		defer limiter.Release()

		defer func() { _ = tt.ClearReactions(c) }() //nolint:errcheck

		filePath, meta, dlErr := download(ctx, c, log, link, yt, ytdlp.DownloadOptions{
			MaxFileSizeKiB: maxVideoSizeKiB,
			OutputFormat:   ytdlp.FormatMP4,
			Cookies:        cookiesFile,
			JSRuntimes:     jsRuntimes,
			IgnoreConfig:   ignoreConfig,
		})
		if dlErr != nil {
			return dlErr
		}

		defer func() { _ = os.Remove(filePath) }() // clean up the downloaded file once we're done

		return upload(ctx, c, log, link, filePath, meta)
	}
}

// download fetches link into a temp file and returns its path plus metadata. On failure, it notifies the user in
// place (admins get the full yt-dlp stderr as an attachment, others a short message).
func download(
	ctx context.Context,
	c tele.Context,
	log *slog.Logger,
	link *url.URL,
	yt *ytdlp.YtDlp,
	opts ytdlp.DownloadOptions,
) (string, *ytdlp.DownloadedMeta, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Hour) // limit the download time to 1 hour
	defer cancel()

	// keep the chat action alive and ack the message while the download runs
	_ = tt.Notify(ctx, c, tele.RecordingVideo) //nolint:errcheck
	_ = tt.React(c, tt.ReactEmojiThumbsUp)     //nolint:errcheck

	filePath, meta, dlErr := yt.Download(ctx, link.String(), opts)
	if dlErr != nil {
		errStr := dlErr.Error()

		// stderr and exit code are populated only for real process failures (ExitError)
		var (
			stderr []byte
			code   = -1
		)
		if ee, ok := errors.AsType[*ytdlp.ExitError](dlErr); ok {
			stderr, code = ee.Stderr, ee.Code
		}

		log.Log(ctx, slog.LevelError, "Failed to download video",
			slog.String("url", link.String()),
			slog.String("error", errStr),
			slog.Int("exit_code", code),
			slog.String("stderr", string(stderr)),
		)

		// admins get full diagnostics as a file
		if middleware.IsAdminFromContext(c) {
			var md bytes.Buffer

			md.WriteString("URL: ")
			md.WriteString(link.String())
			md.WriteString("\n\n")

			md.WriteString("Error:\n```\n")
			md.WriteString(errStr)
			md.WriteString("\n```\n")

			if len(stderr) != 0 {
				md.WriteString("\nStderr:\n```\n")
				md.Write(stderr)
				md.WriteString("\n```\n")
			}

			return "", nil, c.Send(&tele.Document{
				File: tele.FromReader(&md),
				FileName: fmt.Sprintf("error_details_%d.md", func() int {
					// name the file after the triggering message id for correlation
					if msg := c.Message(); msg != nil {
						return msg.ID
					}

					return 0
				}()),
				MIME:                 "text/markdown; charset=utf-8",
				DisableTypeDetection: true,
				Caption:              "❌ Failed to download video (see the attached file for details)",
			})
		}

		// non-admins get a short, non-technical notice
		return "", nil, tt.SendRichMarkdown(c, "❌ Failed to download video")
	}

	log.Log(ctx, slog.LevelInfo, "Video downloaded successfully",
		slog.String("url", link.String()),
		slog.String("file_path", filePath),
		slog.String("title", meta.Title),
		slog.Duration("duration", meta.Duration),
		slog.Int64("file_size", meta.Filesize),
	)

	return filePath, meta, nil
}

// upload delivers the downloaded file to the user.
func upload(
	ctx context.Context,
	c tele.Context,
	log *slog.Logger,
	link *url.URL,
	filePath string,
	meta *ytdlp.DownloadedMeta,
) error {
	f, fErr := os.Open(filePath)
	if fErr != nil {
		return fErr
	}
	defer func() { _ = f.Close() }()

	ctx, cancel := context.WithTimeout(ctx, time.Hour) // limit the upload time to 1 hour
	defer cancel()

	_ = tt.Notify(ctx, c, tele.UploadingVideo) //nolint:errcheck // switch the chat action to "uploading video"

	videoSizeMiB := float64(meta.Filesize) / 1024 / 1024 //nolint:mnd // convert bytes to MiB

	if videoSizeMiB <= 50 { //nolint:mnd // telegram bot upload limit, treated as 50 MiB here
		if err := c.Send(&tele.Video{File: tele.FromReader(f)}); err != nil {
			return tt.SendRichMarkdown(c,
				fmt.Sprintf("❌ Failed to send video (%.2f MB): %s", videoSizeMiB, err.Error()),
			)
		}

		return nil
	}

	// mirror the file to multiple temp hosts concurrently
	upIter, upIterErr := fileshare.UploadToMultiple(
		ctx,
		f,
		strToMD5(meta.ID)+filepath.Ext(filePath),
		[]fileshare.Uploader{
			fileshare.NewFileBin(),
			fileshare.NewBuzzHeavier(),
			fileshare.NewTempSh(),
		},
	)
	if upIterErr != nil {
		log.Error("Failed to setup uploaders for video",
			slog.String("url", link.String()),
			slog.String("error", upIterErr.Error()),
		)

		return tt.SendRichMarkdown(c, "❌ Failed to upload video (uploader setup error)")
	}

	// keep every successful link, skip hosts that failed
	links := make([]*url.URL, 0, 3) //nolint:mnd // 3 is a fixed number of uploaders we use

	for uploadedUrl, err := range upIter {
		if err != nil {
			log.Warn("Failed to upload video to one of the file-share services",
				slog.String("url", link.String()),
				slog.String("error", err.Error()),
			)

			continue
		}

		links = append(links, uploadedUrl)
	}

	if len(links) == 0 {
		return tt.SendRichMarkdown(c, "❌ Failed to upload video (all uploaders failed)")
	}

	// one button per host so the user can pick a working mirror
	buttons := make([]tele.InlineButton, 0, len(links))
	for _, linkUrl := range links {
		if linkUrl == nil {
			continue // just in case
		}

		buttons = append(buttons, tele.InlineButton{
			Text: linkUrl.Hostname(),
			URL:  linkUrl.String(),
		})
	}

	return tt.SendRichMarkdown(c,
		fmt.Sprintf(
			"✅ [Your video](%s) (%.2f MiB) is ready for download _(the link will expire in a couple of hours/days)_:",
			tt.EscapeMarkdown(link.String()),
			videoSizeMiB,
		),
		&tele.ReplyMarkup{
			ResizeKeyboard: true,
			InlineKeyboard: [][]tele.InlineButton{buttons},
		},
	)
}

// strToMD5 returns the hex-encoded MD5 of s.
func strToMD5(s string) string {
	hash := md5.Sum([]byte(s)) //nolint:gosec // used for generating a hash, not for security purposes

	return hex.EncodeToString(hash[:])
}
