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
	"gh.tarampamp.am/video-dl-bot/v2/internal/appmeta"
	"gh.tarampamp.am/video-dl-bot/v2/internal/bot"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

// App is the main CLI application struct.
type App struct {
	name string

	flags struct {
		botToken          string
		ytdlpBin          string
		cookiesFile       string
		jsRuntimes        string
		maxConcDownloads  uint
		ignoreConfig      bool
		adminIDs          []int64
		respondAdminsOnly bool
		httpAddr          string
		httpPort          string
	}
}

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
	envHttpPort               evnVar = "HTTP_PORT"
)

// initFlags parses, validates, and initializes the application flags from the provided command-line arguments.
func (a *App) initFlags(args []string) error { //nolint:funlen
	var (
		flags       = flag.NewFlagSet(a.name, flag.ExitOnError)
		adminIDsStr string
	)

	flags.Usage = func() {
		out := flags.Output()
		_, _ = fmt.Fprintf(out, "Telegram bot that downloads videos via yt-dlp.\n\n")
		_, _ = fmt.Fprintf(out, "Version: %s\n\n", appmeta.Version())
		_, _ = fmt.Fprintf(out, "Usage:\n  %s [options]\n\nOptions:\n", a.name)

		flags.PrintDefaults()
	}

	flags.StringVar(
		&a.flags.botToken,
		"bot-token",
		envOrStr(envTgBotToken, ""),
		"Telegram bot token [$"+envTgBotToken.String()+"]",
	)
	flags.StringVar(
		&a.flags.ytdlpBin,
		"yt-dlp-bin",
		envOrStr(envYtDlpBin, ""),
		"Use specific yt-dlp binary (instead of searching in PATH) [$"+envYtDlpBin.String()+"]",
	)
	flags.StringVar(
		&a.flags.cookiesFile,
		"cookies-file",
		envOrStr(envCookiesFile, ""),
		"Path to the file with cookies (netscape-formatted) for the bot [$"+envCookiesFile.String()+"]",
	)
	flags.StringVar(
		&a.flags.jsRuntimes,
		"js-runtimes",
		envOrStr(envJsRuntimes, ""),
		"Comma-separated list of JavaScript runtimes to use for the bot [$"+envJsRuntimes.String()+"]",
	)
	flags.UintVar(
		&a.flags.maxConcDownloads,
		"max-concurrent-downloads",
		envOrUint(envMaxConcurrentDownloads, 5), //nolint:mnd
		"Maximum number of concurrent downloads allowed for the bot (0 = no limit) [$"+envMaxConcurrentDownloads.String()+"]",
	)
	flags.BoolVar(
		&a.flags.ignoreConfig,
		"ignore-config",
		envOrBool(envIgnoreConfig),
		"Ignore the yt-dlp configuration file (if it exists in the system) [$"+envIgnoreConfig.String()+"]",
	)
	flags.StringVar(
		&adminIDsStr,
		"tg-admin-ids",
		envOrStr(envAdminIDs, ""),
		"Comma-separated list of Telegram admin account IDs (e.g. '5551231234,5553213210') [$"+envAdminIDs.String()+"]",
	)
	flags.BoolVar(
		&a.flags.respondAdminsOnly,
		"tg-respond-admins-only",
		envOrBool(envRespondAdminsOnly),
		"Whether the bot should respond only to admins [$"+envRespondAdminsOnly.String()+"]",
	)
	flags.StringVar(
		&a.flags.httpAddr,
		"http-addr",
		envOrStr(envHttpAddr, "0.0.0.0"),
		"HTTP server listening address (for health checks; empty = disable) [$"+envHttpAddr.String()+"]",
	)
	flags.StringVar(
		&a.flags.httpPort,
		"http-port",
		envOrStr(envHttpPort, "8080"),
		"HTTP server listening port [$"+envHttpPort.String()+"]",
	)

	// parse the command-line arguments
	if err := flags.Parse(args); err != nil {
		return err
	}

	// parse the Telegram admin IDs
	a.flags.adminIDs = make([]int64, 0, strings.Count(adminIDsStr, ",")+1)

	for id := range strings.SplitSeq(adminIDsStr, ",") {
		if s := strings.TrimSpace(id); s != "" {
			v, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid Telegram admin ID: %s", s)
			}

			a.flags.adminIDs = append(a.flags.adminIDs, v)
		}
	}

	// validate the Telegram bot token (format "<numeric bot id>:<secret>")
	botID, secret, _ := strings.Cut(a.flags.botToken, ":")
	if _, err := strconv.ParseUint(botID, 10, 64); err != nil || secret == "" {
		return errors.New("empty or invalid Telegram bot token")
	}

	// validate http address, if provided
	if a.flags.httpAddr != "" {
		p, v := strconv.ParseUint(a.flags.httpPort, 10, 16)
		if v != nil || p == 0 || p > 65535 {
			return fmt.Errorf("wrong TCP port number [%s]", a.flags.httpPort)
		}
	}

	// verify the cookies file if provided
	if a.flags.cookiesFile != "" {
		stat, err := os.Stat(a.flags.cookiesFile)
		if err != nil {
			return fmt.Errorf("cookies file error: %w", err)
		}

		if !stat.Mode().IsRegular() {
			return fmt.Errorf("cookies file is not a regular file: %s", a.flags.cookiesFile)
		}
	}

	return nil
}

// Run executes the application with the provided context and command-line arguments.
func (a *App) Run(ctx context.Context, args []string) error { //nolint:funlen
	if err := a.initFlags(args); err != nil {
		return err
	}

	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))

	if len(a.flags.adminIDs) == 0 {
		log.Warn("No Telegram admin IDs provided, make sure this isn't a mistake")
	}

	if a.flags.httpAddr == "" {
		log.Warn("HTTP server disabled (no health checks will be available)")
	}

	var cookiesFileContent []byte

	// read cookies file if provided
	if a.flags.cookiesFile != "" {
		log.Info("Reading cookies file", slog.String("path", a.flags.cookiesFile))

		data, err := os.ReadFile(a.flags.cookiesFile)
		if err != nil {
			return err
		}

		cookiesFileContent = data
	}

	var ln net.Listener

	// open socket for HTTP server, if http addr was provided
	if a.flags.httpAddr != "" {
		log.Info("Opening TCP socket for HTTP server",
			slog.String("addr", a.flags.httpAddr),
			slog.String("port", a.flags.httpPort),
		)

		var err error

		ln, err = (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(a.flags.httpAddr, a.flags.httpPort))
		if err != nil {
			return fmt.Errorf("listening http port: %w", err)
		}
		defer func() { _ = ln.Close() }()
	}

	yt := ytdlp.New(ytdlp.WithBin(a.flags.ytdlpBin))

	ytVersion, ytErr := yt.Version(ctx)
	if ytErr != nil {
		return fmt.Errorf("yt-dlp version check: %w", ytErr)
	}

	tgLog := log.With(slog.String("scope", "telegram-bot"))

	tgBot := bot.NewTelegram(a.flags.botToken, tgLog)
	defer func() { _ = tgBot.Close() }()

	log.Info("Pinging Telegram API")

	if err := tgBot.Ping(); err != nil {
		return fmt.Errorf("pinging Telegram API: %w", err)
	}

	log.Info("Initialization complete",
		slog.String("ytdlp_version", ytVersion),
		slog.String("ytdlp_bin", a.flags.ytdlpBin),
		slog.String("cookies_file", a.flags.cookiesFile),
		slog.String("js_runtimes", a.flags.jsRuntimes),
		slog.Uint64("max_concurrent_downloads", uint64(a.flags.maxConcDownloads)),
		slog.Bool("ignore_ytdlp_config", a.flags.ignoreConfig),
		slog.Any("tg_admin_ids", a.flags.adminIDs),
		slog.Bool("respond_admins_only", a.flags.respondAdminsOnly),
		slog.String("http_addr", a.flags.httpAddr),
		slog.String("http_port", a.flags.httpPort),
	)

	if err := telegram.RegisterHandlers(
		ctx,
		tgLog,
		&yt,
		tgBot,
		a.flags.maxConcDownloads,
		cookiesFileContent,
		a.flags.jsRuntimes,
		a.flags.ignoreConfig,
		a.flags.adminIDs,
		a.flags.respondAdminsOnly,
	); err != nil {
		return fmt.Errorf("registering Telegram handlers: %w", err)
	}

	tgLog.Info("Starting Telegram bot")

	if err := tgBot.Start(); err != nil {
		return fmt.Errorf("starting Telegram bot: %w", err)
	}

	var httpDone chan struct{}

	// run the HTTP health check server in the background, if the socket was opened
	if ln != nil {
		httpDone = make(chan struct{})

		go func() {
			defer close(httpDone)

			httpLog := log.With(slog.String("scope", "http-server"))

			httpLog.Info("Starting HTTP server")

			if err := runHealthServer(ctx, httpLog, ln); err != nil {
				httpLog.Error("HTTP health server failed", slog.String("error", err.Error()))
			}
		}()
	}

	defer func(t time.Time) { log.Info("Exiting", slog.String("uptime", time.Since(t).String())) }(time.Now())

	<-ctx.Done()

	// wait for the background HTTP server to finish graceful shutdown before returning
	if httpDone != nil {
		<-httpDone
	}

	return nil
}
