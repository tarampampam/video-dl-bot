package bot

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"gopkg.in/telebot.v4"
)

// ErrBotClosed is returned by Telegram methods after it has been closed.
var ErrBotClosed = errors.New("bot is closed")

// Telegram wraps a single [telebot.Bot] with a concurrency-safe lifecycle.
type Telegram struct {
	botToken string
	log      *slog.Logger

	client  *telebot.Bot
	started bool
	closed  bool

	mu sync.Mutex
}

// NewTelegram returns a Telegram for the given bot token. The bot is not connected until the first method that
// needs it.
func NewTelegram(botToken string, log *slog.Logger) *Telegram {
	return &Telegram{
		botToken: botToken,
		log:      log,
	}
}

// bot returns the [telebot.Bot] instance, initializing it if necessary.
// The caller is responsible for locking the mutex before calling this function.
func (t *Telegram) bot() (*telebot.Bot, error) {
	if t.closed {
		return nil, ErrBotClosed
	}

	if t.client != nil {
		return t.client, nil
	}

	onError := func() func(err error, _ telebot.Context) {
		if t.log != nil {
			return func(err error, _ telebot.Context) {
				if err == nil {
					return
				}

				t.log.Error(err.Error())
			}
		}

		return nil
	}()

	bot, err := telebot.NewBot(telebot.Settings{
		Token:   t.botToken,
		Poller:  &telebot.LongPoller{Timeout: 10 * time.Second}, //nolint:mnd
		OnError: onError,
	})
	if err != nil {
		return nil, err
	}

	t.client = bot

	return t.client, nil
}

// botWithLock returns the [telebot.Bot] instance, initializing it if necessary.
// It locks the mutex for the duration of the call.
func (t *Telegram) botWithLock() (*telebot.Bot, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.bot()
}

// Bot returns the [telebot.Bot] instance, initializing it if necessary.
// Do not store the returned pointer for later use, as it may be replaced on a restart.
func (t *Telegram) Bot() (*telebot.Bot, error) { return t.botWithLock() }

// Command is a Telegram command with its handler, name, description, and optional middleware.
type Command struct {
	Text        string
	Description string
	Handler     telebot.HandlerFunc
	Middleware  []telebot.MiddlewareFunc
	AllChats    bool // when true the handler fires in every chat type, not just private chats
}

// RegisterCommands wires each command's handler and advertises the set, so clients show them under the
// "Menu" button.
//
// Commands with a nil handler are skipped, handlers fire only in private chats.
//
// The variadic m is applied to every command as outermost middleware (before per-command Middleware).
//
// NOTE: You need to call Start to start the polling loop after registering commands.
func (t *Telegram) RegisterCommands(commands []Command, globMw ...telebot.MiddlewareFunc) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	bot, bErr := t.bot()
	if bErr != nil {
		return bErr
	}

	cmds := make([]telebot.Command, 0, len(commands))
	for _, cmd := range commands {
		if cmd.Handler == nil {
			continue
		}

		trigger := strings.TrimSpace(strings.TrimLeft(cmd.Text, "/ ")) // bare text, no leading slash
		if trigger == "" {
			continue
		}

		cmds = append(cmds, telebot.Command{
			Text:        trigger,
			Description: cmd.Description,
		})

		handler := cmd.Handler
		if !cmd.AllChats {
			handler = func(c telebot.Context) error {
				if chat := c.Chat(); chat != nil && chat.Type == telebot.ChatPrivate {
					return cmd.Handler(c)
				}

				return nil
			}
		}

		bot.Handle(
			"/"+trigger, // telebot routes on "/cmd"; text is bare, so prepend slash
			handler,
			append(slices.Clone(globMw), cmd.Middleware...)...,
		)
	}

	// clear any existing commands in default scope
	if err := bot.DeleteCommands(); err != nil {
		return err
	}

	if err := bot.SetCommands(cmds, telebot.CommandScope{Type: telebot.CommandScopeAllPrivateChats}); err != nil {
		return err
	}

	return nil
}

// RegisterMessageHandler wires handler as the catch-all for text messages in PRIVATE chats. It fires once per text
// message, forwarded ones included.
//
// Group chats are intentionally ignored here - there the bot reacts only to commands addressed to it (register them
// via RegisterCommands with AllChats), which Telegram delivers regardless of the bot's privacy-mode setting. A plain
// message or bare @mention in a group never reaches this handler.
//
// NOTE: Call Start to begin polling after registering.
func (t *Telegram) RegisterMessageHandler(handler telebot.HandlerFunc, mw ...telebot.MiddlewareFunc) error {
	if handler == nil {
		return errors.New("nil message handler")
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	bot, err := t.bot()
	if err != nil {
		return err
	}

	bot.Handle(telebot.OnText, func(c telebot.Context) error {
		if chat := c.Chat(); chat == nil || chat.Type != telebot.ChatPrivate {
			return nil // groups are served via commands addressed to the bot
		}

		return handler(c)
	}, mw...)

	return nil
}

// Start starts the polling loop if it is not already running, or restarts otherwise. Safe to call more than once.
func (t *Telegram) Start() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	bot, err := t.bot()
	if err != nil {
		return err
	}

	if t.started {
		bot.Stop()
	}

	go bot.Start()

	t.started = true

	return nil
}

// Ping verifies Telegram API reachability and bot token.
func (t *Telegram) Ping() error {
	bot, err := t.botWithLock()
	if err != nil {
		if errors.Is(err, telebot.ErrNotFound) || errors.Is(err, telebot.ErrUnauthorized) {
			return errors.New("invalid Telegram bot token")
		}

		return err
	}

	// raw surfaces network errors (wrapError) and API errors like 401 on a bad token (extractOk)
	_, err = bot.Raw("getMe", nil)

	return err
}

// Close stops the polling loop and releases the bot. Safe to call more than once.
func (t *Telegram) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.client != nil {
		if t.started {
			t.client.Stop()

			t.started = false
		}

		t.client = nil
	}

	t.closed = true

	return nil
}
