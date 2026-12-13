package version

import (
	"context"
	"strings"

	tele "gopkg.in/telebot.v4"

	tt "gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/tools"
	"gh.tarampamp.am/video-dl-bot/v2/internal/appmeta"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

// NewHandler returns the /version command handler.
func NewHandler(ctx context.Context, yt *ytdlp.YtDlp) tele.HandlerFunc {
	return func(c tele.Context) error {
		appVer := appmeta.Version()
		ytVer, ytErr := yt.Version(ctx)

		var sb strings.Builder

		sb.WriteString("App version: ")
		sb.WriteString(tt.EscapeMarkdown(appVer))
		sb.WriteString("\n\n---\n\n")
		sb.WriteString("yt-dlp version: ")

		if ytErr == nil {
			sb.WriteString(tt.EscapeMarkdown(ytVer))
		} else {
			sb.WriteString(tt.EscapeMarkdown(ytErr.Error()))
		}

		return tt.SendRichMarkdown(c, sb.String())
	}
}
