// Package push delivers device notifications. The API never sends directly
// during a request; it writes to the notifications outbox and the worker
// drains it through one of the senders here.
package push

import (
	"context"
	"fmt"
	"log/slog"
)

// Message is the platform-neutral content of a notification.
type Message struct {
	Title string
	Body  string
	Data  map[string]string
}

// Sender delivers a message to one or more device tokens.
type Sender interface {
	Send(ctx context.Context, tokens []string, msg Message) error
}

// LogSender writes deliveries to the log. It is the default when no push
// credentials are configured, and it keeps the rest of the pipeline honest:
// the outbox still drains, and the in-app inbox still has the row.
type LogSender struct {
	Logger *slog.Logger
}

func (s *LogSender) Send(ctx context.Context, tokens []string, msg Message) error {
	if s.Logger == nil {
		return nil
	}
	s.Logger.InfoContext(ctx, "push delivery (log sender)",
		"tokens", len(tokens),
		"title", msg.Title,
		"body", msg.Body,
	)
	return nil
}

// NoopSender discards messages. Used in tests that assert on the outbox rather
// than on delivery.
type NoopSender struct{}

func (NoopSender) Send(context.Context, []string, Message) error { return nil }

// ErrNoTokens is returned when a delivery was attempted with no registered
// device.
var ErrNoTokens = fmt.Errorf("no device tokens")
