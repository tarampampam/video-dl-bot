package telegram

import (
	"context"
	"log/slog"

	tele "gopkg.in/telebot.v4"

	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/handlers/download"
	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/handlers/start"
	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/handlers/version"
	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram/middleware"
	"gh.tarampamp.am/video-dl-bot/v2/internal/bot"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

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
	onlyForAdmins bool,
) error {
	mw := []tele.MiddlewareFunc{
		middleware.NewRecoverMiddleware(ctx, log),
		middleware.NewLoggerMiddleware(ctx, log),
		middleware.NewInjectIsAdminIntoContextMiddleware(adminIDs),
	}

	if onlyForAdmins {
		mw = append(mw, middleware.NewAuthMiddleware(ctx, log, adminIDs))
	}

	if err := b.RegisterCommands([]bot.Command{
		{
			Text:        "start",
			Description: "Start the bot and get help information",
			Handler:     start.NewHandler(),
			Middleware:  mw,
		},
		{
			Text:        "version",
			Description: "Get the current version of the bot and the most important dependencies",
			Handler:     version.NewHandler(ctx, yt),
			Middleware:  mw,
		},
	}); err != nil {
		return err
	}

	if err := b.RegisterMessageHandler(
		download.NewHandler(
			ctx,
			log,
			maxConcurrent,
			yt,
			cookiesFile,
			jsRuntimes,
			2*1024*1024, // 2 GiB
			ignoreConfig,
		),
		mw...,
	); err != nil {
		return err
	}

	return nil
}
