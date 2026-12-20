// Package logging builds structured, redacting slog loggers.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/MrBigPorter/cairn/go/internal/platform/redaction"
)

// Options configures logger construction.
type Options struct {
	Level   string
	Format  string
	Service string
	Output  io.Writer
	Secrets []string
}

type loggerContextKey struct{}

// New validates options and returns a redacting structured logger.
func New(opts Options) (*slog.Logger, error) {
	var level slog.Level
	switch strings.ToLower(strings.TrimSpace(opts.Level)) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		return nil, fmt.Errorf("logging: invalid level %q", opts.Level)
	}

	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format != "json" && format != "text" {
		return nil, fmt.Errorf("logging: invalid format %q", opts.Format)
	}
	output := opts.Output
	if output == nil {
		output = os.Stdout
	}
	secrets := make([]string, 0, len(opts.Secrets))
	for _, secret := range opts.Secrets {
		if secret != "" {
			secrets = append(secrets, secret)
		}
	}

	handlerOpts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				attr.Key = "ts"
				return attr
			}
			if redaction.IsSensitiveKey(attr.Key) {
				return slog.String(attr.Key, "[REDACTED]")
			}
			if attr.Value.Kind() == slog.KindString {
				return slog.String(attr.Key, redaction.Sanitize(attr.Value.String(), secrets...))
			}
			if attr.Value.Kind() == slog.KindAny {
				if err, ok := attr.Value.Any().(error); ok {
					return slog.String(attr.Key, redaction.Sanitize(err.Error(), secrets...))
				}
			}
			return attr
		},
	}

	var handler slog.Handler
	if format == "json" {
		handler = slog.NewJSONHandler(output, handlerOpts)
	} else {
		handler = slog.NewTextHandler(output, handlerOpts)
	}
	logger := slog.New(handler)
	if opts.Service != "" {
		logger = logger.With("service", opts.Service)
	}
	return logger, nil
}

// WithLogger stores a logger in ctx.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerContextKey{}, logger)
}

// FromContext returns the logger stored in ctx, or the slog default.
func FromContext(ctx context.Context) *slog.Logger {
	return FromContextOrDefault(ctx, slog.Default())
}

// FromContextOrDefault returns the logger stored in ctx, or fallback when ctx
// has no logger (falling back to slog.Default if fallback is nil).
func FromContextOrDefault(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	if logger, ok := ctx.Value(loggerContextKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}
	if fallback != nil {
		return fallback
	}
	return slog.Default()
}
