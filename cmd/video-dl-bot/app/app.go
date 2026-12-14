package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gh.tarampamp.am/video-dl-bot/v2/cmd/video-dl-bot/app/telegram"
	"gh.tarampamp.am/video-dl-bot/v2/internal/bot"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

// App is the main CLI application struct.
type App struct{ name string }

// NewApp creates a new instance of the App with the given name.
func NewApp(name string) *App { return &App{name: name} }

const (
	envTgBotToken             evnVar = "TG_BOT_TOKEN" //nolint:gosec // it's just a name of an env :D
	envYtDlpBin               evnVar = "YTDLP_BIN_PATH"
	envCookiesFile            evnVar = "COOKIES_FILE"
	envJsRuntimes             evnVar = "JS_RUNTIMES"
	envMaxConcurrentDownloads evnVar = "MAX_CONCURRENT_DOWNLOADS"
	envIgnoreConfig           evnVar = "IGNORE_CONFIG"
	envAdminIDs               evnVar = "TG_ADMIN_IDS"
	envRespondAdminsOnly      evnVar = "TG_RESPOND_ADMINS_ONLY"
	envHttpAddr               evnVar = "HTTP_ADDR"
)

// Run executes the application with the provided context and command-line arguments.
func (a *App) Run(ctx context.Context, args []string) error { //nolint:funlen
	var (
		flags = flag.NewFlagSet(a.name, flag.ExitOnError)
		log   = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))

		botToken          string
		ytdlpBin          string
		cookiesFile       string
		jsRuntimes        string
		maxConcDownloads  uint
		ignoreConfig      bool
		adminIDsStr       string
		respondAdminsOnly bool
		httpAddr          string
	)

	flags.StringVar(
		&botToken,
		"bot-token",
		envOrStr(envTgBotToken, ""),
		"Telegram bot token [$"+envTgBotToken.String()+"]",
	)
	flags.StringVar(
		&ytdlpBin,
		"yt-dlp-bin",
		envOrStr(envYtDlpBin, ""),
		"Use specific yt-dlp binary (instead of searching in PATH) [$"+envYtDlpBin.String()+"]",
	)
	flags.StringVar(
		&cookiesFile,
		"cookies-file",
		envOrStr(envCookiesFile, ""),
		"Path to the file with cookies (netscape-formatted) for the bot [$"+envCookiesFile.String()+"]",
	)
	flags.StringVar(
		&jsRuntimes,
		"js-runtimes",
		envOrStr(envJsRuntimes, ""),
		"Comma-separated list of JavaScript runtimes to use for the bot [$"+envJsRuntimes.String()+"]",
	)
	flags.UintVar(
		&maxConcDownloads,
		"max-concurrent-downloads",
		envOrUint(envMaxConcurrentDownloads, 5), //nolint:mnd
		"Maximum number of concurrent downloads allowed for the bot (0 = no limit) [$"+envMaxConcurrentDownloads.String()+"]",
	)
	flags.BoolVar(
		&ignoreConfig,
		"ignore-config",
		envOrBool(envIgnoreConfig, false),
		"Ignore the yt-dlp configuration file (if it exists in the system) [$"+envIgnoreConfig.String()+"]",
	)
	flags.StringVar(
		&adminIDsStr,
		"tg-admin-ids",
		envOrStr(envAdminIDs, ""),
		"Comma-separated list of Telegram admin account IDs (e.g. '5551231234,5553213210') [$"+envAdminIDs.String()+"]",
	)
	flags.BoolVar(
		&respondAdminsOnly,
		"tg-respond-admins-only",
		envOrBool(envRespondAdminsOnly, false),
		"Whether the bot should respond only to admins [$"+envRespondAdminsOnly.String()+"]",
	)
	flags.StringVar(
		&httpAddr,
		"http-addr",
		envOrStr(envHttpAddr, "0.0.0.0:8080"),
		"HTTP server listening address in format 'host:port' "+
			"(for health checks; empty = disable) [$"+envHttpAddr.String()+"]",
	)

	// parse the command-line arguments
	if err := flags.Parse(args); err != nil {
		return err
	}

	// parse the Telegram admin IDs
	tgAdminIDs := make([]int64, 0)

	for id := range strings.SplitSeq(adminIDsStr, ",") {
		if s := strings.TrimSpace(id); s != "" {
			v, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid Telegram admin ID: %s", s)
			}

			tgAdminIDs = append(tgAdminIDs, v)
		}
	}

	if len(tgAdminIDs) == 0 {
		log.Warn("No Telegram admin IDs provided, make sure this isn't a mistake", slog.String("tg_admin_ids", adminIDsStr))
	}

	// validate the provided Telegram bot token
	if len(botToken) != 46 { //nolint:mnd
		return errors.New("empty or invalid Telegram bot token")
	}

	var httpHost, httpPort string

	// validate http address, if provided
	if httpAddr != "" {
		var err error

		if httpHost, httpPort, err = net.SplitHostPort(httpAddr); err != nil {
			return fmt.Errorf("invalid HTTP address: %w", err)
		}
	} else {
		log.Warn("HTTP server disabled (no health checks will be available)")
	}

	var cookiesFileContent []byte

	// read cookies file if provided
	if cookiesFile != "" {
		log.Info("Reading cookies file", slog.String("path", cookiesFile))

		data, err := os.ReadFile(cookiesFile)
		if err != nil {
			return err
		}

		cookiesFileContent = data
	}

	var ln net.Listener

	// open socket for HTTP server, if http addr was provided
	if httpPort != "" {
		log.Info("Starting HTTP server", slog.String("addr", httpAddr))

		var err error

		ln, err = (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(httpHost, httpPort))
		if err != nil {
			return fmt.Errorf("listening http port: %w", err)
		}
		defer func() { _ = ln.Close() }()
	}

	yt := ytdlp.New(ytdlp.WithBin(ytdlpBin))

	tgLog := log.With(slog.String("scope", "telegram-bot"))

	tgBot := bot.NewTelegram(botToken, tgLog)
	defer func() { _ = tgBot.Close() }()

	log.Info("Pinging Telegram API")

	if err := tgBot.Ping(); err != nil {
		return fmt.Errorf("pinging Telegram API: %w", err)
	}

	log.Info("Initialization complete",
		slog.String("ytdlp_bin", ytdlpBin),
		slog.String("cookies_file", cookiesFile),
		slog.String("js_runtimes", jsRuntimes),
		slog.Uint64("max_oncurrent_downloads", uint64(maxConcDownloads)),
		slog.Bool("ignore_ytdlp_config", ignoreConfig),
		slog.Any("tg_admin_ids", tgAdminIDs),
		slog.Bool("respond_admins_only", respondAdminsOnly),
	)

	if err := telegram.RegisterHandlers(
		ctx,
		tgLog,
		&yt,
		tgBot,
		maxConcDownloads,
		cookiesFileContent,
		jsRuntimes,
		ignoreConfig,
		tgAdminIDs,
		respondAdminsOnly,
	); err != nil {
		return fmt.Errorf("registering Telegram handlers: %w", err)
	}

	if err := tgBot.Start(); err != nil {
		return fmt.Errorf("starting Telegram bot: %w", err)
	}

	// TODO: implement a simple http server with /healthz endpoint for docker/k8s health checks

	defer func(t time.Time) { log.Info("Exiting", slog.String("uptime", time.Since(t).String())) }(time.Now())

	<-ctx.Done()

	return nil
}
