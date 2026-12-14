package start

import (
	"strings"

	tele "gopkg.in/telebot.v4"

	tt "gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/tools"
)

// NewHandler returns the /start command handler.
func NewHandler() tele.HandlerFunc {
	return func(c tele.Context) error {
		who := "mr. Incognito"

		if user := c.Sender(); user != nil {
			switch {
			case strings.TrimSpace(user.Username) != "":
				who = user.Username
			case strings.TrimSpace(user.FirstName) != "":
				who = user.FirstName
			}
		}

		var sb strings.Builder

		sb.WriteString("Hello, ")
		sb.WriteString(tt.EscapeMarkdown(who))
		sb.WriteString("! I can help you download videos from hundreds of websites.\n\n")
		sb.WriteString("Just send me or forward a video URL, and I'll do my best to download it for you!")

		return tt.SendRichMarkdown(c, sb.String())
	}
}
