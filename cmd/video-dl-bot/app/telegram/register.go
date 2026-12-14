package telegram

import (
	"context"
	"log/slog"

	tele "gopkg.in/telebot.v4"

	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/handlers/download"
	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/handlers/start"
	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/middleware"
	"gh.tarampamp.am/video-dl-bot/v2/internal/bot"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

// RegisterHandlers registers the bot commands and message handlers with the provided Telegram bot instance.
func RegisterHandlers(
	ctx context.Context,
	log *slog.Logger,
	yt *ytdlp.YtDlp,
	b *bot.Telegram,
	maxConcurrent uint,
	cookiesFile []byte,
	jsRuntimes string,
	ignoreConfig bool,
	adminIDs []int64,
	respondAdminsOnly bool,
) error {
	mw := []tele.MiddlewareFunc{
		middleware.NewRecoverMiddleware(ctx, log),
		middleware.NewLoggerMiddleware(ctx, log),
		middleware.NewInjectIsAdminIntoContextMiddleware(adminIDs),
	}

	if respondAdminsOnly {
		mw = append(mw, middleware.NewAuthMiddleware(ctx, log, adminIDs))
	}

	downloadHandler := download.NewHandler(
		ctx,
		log,
		maxConcurrent,
		yt,
		cookiesFile,
		jsRuntimes,
		2*1024*1024, //nolint:mnd // 2 GiB
		ignoreConfig,
	)

	if err := b.RegisterCommands([]bot.Command{
		{
			Text:        "start",
			Description: "Start the bot and get help information",
			Handler:     start.NewHandler(),
			Middleware:  mw,
		},
		{
			Text:        "dl",
			Description: "Download a video (or audio) from a given URL",
			Handler:     downloadHandler,
			Middleware:  mw,
			AllChats:    true,
		},
	}); err != nil {
		return err
	}

	if err := b.RegisterMessageHandler(downloadHandler, mw...); err != nil {
		return err
	}

	return nil
}
