package database

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

// Option configures database.Open.
type Option func(*openOptions)

type openOptions struct {
	logger        *slog.Logger
	slowThreshold time.Duration
}

// WithLogger enables request-aware GORM logging through logger. Without this
// option GORM logging stays silent.
func WithLogger(logger *slog.Logger) Option {
	return func(o *openOptions) { o.logger = logger }
}

// WithSlowThreshold overrides the slow-query threshold.
func WithSlowThreshold(threshold time.Duration) Option {
	return func(o *openOptions) { o.slowThreshold = threshold }
}

var (
	emailPattern  = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	bcryptPattern = regexp.MustCompile(`\$2[aby]\$\d{2}\$[./A-Za-z0-9]{53}`)
)

type ctxLogger struct {
	base *slog.Logger
	slow time.Duration
}

type gormLogger interface {
	gormlogger.Interface
	gorm.ParamsFilter
}

var (
	_ gormlogger.Interface = ctxLogger{}
	_ gorm.ParamsFilter    = ctxLogger{}
)

func newCtxLogger(base *slog.Logger, slow time.Duration) gormLogger {
	if slow <= 0 {
		slow = 200 * time.Millisecond
	}
	return ctxLogger{base: base, slow: slow}
}

func (l ctxLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }

func (l ctxLogger) Info(context.Context, string, ...interface{})  {}
func (l ctxLogger) Warn(context.Context, string, ...interface{})  {}
func (l ctxLogger) Error(context.Context, string, ...interface{}) {}

// ParamsFilter keeps placeholders and drops parameter values so GORM never
// interpolates them into logged SQL.
func (l ctxLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}

func (l ctxLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.base == nil || (err != nil && errors.Is(err, gorm.ErrRecordNotFound)) {
		return
	}
	logger := logging.FromContextOrDefault(ctx, l.base).With("component", "db")
	elapsed := time.Since(begin)
	debug := logger.Enabled(ctx, slog.LevelDebug)
	slow := elapsed > l.slow
	failed := err != nil

	if !debug && !slow && !failed {
		return
	}

	event := "db_query"
	level := slog.LevelDebug
	attrs := []any{"duration_ms", elapsed.Milliseconds()}
	switch {
	case failed:
		event = "db_query_failed"
		level = slog.LevelError
		attrs = append(attrs, "error_class", safeDBErrorClass(err))
		if state := SQLState(err); state != "" {
			attrs = append(attrs, "sqlstate", state)
		}
	case slow:
		event = "db_query_slow"
		level = slog.LevelWarn
	}
	attrs = append([]any{"event", event}, attrs...)
	if debug {
		sql, rows := fc()
		attrs = append(attrs, "sql", redactSQL(sql), "rows", rows)
	}
	logger.Log(ctx, level, event, attrs...)
}

func safeDBErrorClass(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "context_canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context_deadline_exceeded"
	case SQLState(err) != "":
		return "sqlstate"
	default:
		return "other"
	}
}

// redactSQL removes string literals and common sensitive patterns from SQL
// text used only for debug logging. It never mutates the executed statement.
func redactSQL(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))
	for i := 0; i < len(sql); {
		switch sql[i] {
		case '\'':
			b.WriteString("'?'")
			i++
			for i < len(sql) {
				if sql[i] == '\\' && i+1 < len(sql) {
					i += 2
					continue
				}
				if sql[i] == '\'' {
					if i+1 < len(sql) && sql[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case '$':
			// GORM's postgres ExplainSQL rewrites "$N" to "$N$" when
			// ParamsFilter dropped the variables; normalize it back and never
			// treat a digit-leading tag as a dollar-quote opener.
			if i+1 < len(sql) && isDigit(sql[i+1]) {
				tagEnd := i + 1
				for tagEnd < len(sql) && isDigit(sql[tagEnd]) {
					tagEnd++
				}
				if tagEnd < len(sql) && sql[tagEnd] == '$' {
					b.WriteString(sql[i:tagEnd])
					i = tagEnd + 1
					continue
				}
				b.WriteByte(sql[i])
				i++
				continue
			}
			tagEnd := i + 1
			if tagEnd < len(sql) && sql[tagEnd] != '$' {
				if !isTagStart(sql[tagEnd]) {
					b.WriteByte(sql[i])
					i++
					continue
				}
				for tagEnd < len(sql) && isTagByte(sql[tagEnd]) {
					tagEnd++
				}
			}
			if tagEnd >= len(sql) || sql[tagEnd] != '$' {
				b.WriteByte(sql[i])
				i++
				continue
			}
			tag := sql[i : tagEnd+1]
			closing := strings.Index(sql[tagEnd+1:], tag)
			if closing < 0 {
				b.WriteByte(sql[i])
				i++
				continue
			}
			b.WriteString(tag)
			b.WriteByte('?')
			b.WriteString(tag)
			i = tagEnd + 1 + closing + len(tag)
		default:
			b.WriteByte(sql[i])
			i++
		}
	}
	redacted := b.String()
	redacted = emailPattern.ReplaceAllStringFunc(redacted, func(email string) string {
		at := strings.IndexByte(email, '@')
		if at <= 0 {
			return "***"
		}
		return email[:1] + "***" + email[at:]
	})
	return bcryptPattern.ReplaceAllStringFunc(redacted, func(hash string) string {
		if len(hash) < 7 {
			return "***"
		}
		return hash[:7] + "***"
	})
}

func isTagStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isTagByte(c byte) bool {
	return isTagStart(c) || isDigit(c)
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
