package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	tele "gopkg.in/telebot.v4"
	mw "gopkg.in/telebot.v4/middleware"
)

// NewLoggerMiddleware returns a middleware that logs incoming messages with structured logging.
func NewLoggerMiddleware(ctx context.Context, log *slog.Logger) tele.MiddlewareFunc {
	return func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			act := func() string {
				switch {
				case c.Callback() != nil:
					return "callback"
				case c.Message() != nil:
					return "message"
				default:
					return "action"
				}
			}()

			log.LogAttrs(ctx, slog.LevelDebug, fmt.Sprintf("Incoming %s received", act), loggerFieldsFromCtx(c)...)

			return next(c)
		}
	}
}

// NewAuthMiddleware returns a middleware that checks if the sender is in the list of admin IDs, and rejects the
// request if not.
func NewAuthMiddleware(ctx context.Context, log *slog.Logger, adminIDs []int64) tele.MiddlewareFunc {
	if len(adminIDs) == 0 {
		return func(next tele.HandlerFunc) tele.HandlerFunc { return func(c tele.Context) error { return next(c) } }
	}

	return func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			sender := c.Sender()
			if sender == nil {
				log.LogAttrs(ctx, slog.LevelWarn, "AuthMiddleware: no sender information", loggerFieldsFromCtx(c)...)

				return nil
			}

			if !slices.Contains(adminIDs, sender.ID) {
				log.LogAttrs(ctx, slog.LevelWarn, "AuthMiddleware: Unauthorized access attempt", loggerFieldsFromCtx(c)...)

				return c.Send(&tele.InputRichMessage{
					Markdown: "Access denied",
				})
			}

			return next(c)
		}
	}
}

const isAdminCtxKey = "__middleware_is_admin__"

// IsAdminFromContext returns true if the sender is an admin, false otherwise.
func IsAdminFromContext(c tele.Context) bool {
	if v := c.Get(isAdminCtxKey); v != nil {
		if isAdmin, ok := v.(bool); ok {
			return isAdmin
		}
	}

	return false
}

// NewInjectIsAdminIntoContextMiddleware returns a middleware that injects a boolean value into the context indicating
// whether the sender is an admin or not. This can be used by handlers to check if the sender is an admin without
// having to check the list of admin IDs again.
//
// Use IsAdminFromContext to retrieve the value from the context.
func NewInjectIsAdminIntoContextMiddleware(adminIDs []int64) tele.MiddlewareFunc {
	if len(adminIDs) == 0 {
		return func(next tele.HandlerFunc) tele.HandlerFunc { return func(c tele.Context) error { return next(c) } }
	}

	return func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			if sender := c.Sender(); sender != nil {
				c.Set(isAdminCtxKey, slices.Contains(adminIDs, sender.ID))
			}

			return next(c)
		}
	}
}

// NewRecoverMiddleware returns a middleware that recovers from panics in handlers and logs the error with
// structured logging.
func NewRecoverMiddleware(ctx context.Context, log *slog.Logger) tele.MiddlewareFunc {
	return mw.Recover(func(err error, c tele.Context) {
		log.LogAttrs(ctx, slog.LevelError, "RecoverMiddleware: Telegram handler panic recovered",
			append(loggerFieldsFromCtx(c), slog.String("error", err.Error()))...,
		)
	})
}

// NewAutoCallbackRespondMiddleware returns a middleware that automatically responds to every callback.
func NewAutoCallbackRespondMiddleware() tele.MiddlewareFunc { return mw.AutoRespond() }

// loggerFieldsFromCtx extracts structured logging fields from a [tele.Context].
func loggerFieldsFromCtx(c tele.Context) []slog.Attr {
	var fields []slog.Attr

	if sender := c.Sender(); sender != nil {
		fields = append(fields,
			slog.String("from_user", fmt.Sprintf("%d:%s", sender.ID, sender.Username)),
		)
	}

	if msg := c.Message(); msg != nil {
		fields = append(fields,
			slog.Any("message_id", msg.ID),
			slog.Any("message_text", msg.Text),
		)
	}

	if cb := c.Callback(); cb != nil {
		fields = append(fields,
			slog.String("callback_unique", cb.Unique),
			slog.String("callback_data", cb.Data),
		)
	}

	return fields
}
