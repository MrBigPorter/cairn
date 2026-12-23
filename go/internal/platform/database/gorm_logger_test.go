package database

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

func newLoggerForTest(t *testing.T, level slog.Level, buf *bytes.Buffer) *slog.Logger {
	t.Helper()
	logger, err := logging.New(logging.Options{
		Level:   level.String(),
		Format:  "json",
		Service: "gateway",
		Output:  buf,
		Secrets: []string{"DB_SECRET_MARKER_42"},
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	return logger
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestGormLogger_RequestContextLogsSafeErrorWithoutSQLOrCause(t *testing.T) {
	const marker = "DB_SECRET_MARKER_42"
	var buf bytes.Buffer
	base := newLoggerForTest(t, slog.LevelInfo, &buf)
	reqLogger := base.With("req_id", "req-db-1")
	ctx := logging.WithLogger(context.Background(), reqLogger)
	logger := newCtxLogger(base, 200*time.Millisecond)

	logger.Trace(ctx, time.Now().Add(-10*time.Millisecond), func() (string, int64) {
		return "UPDATE messages SET body = '" + marker + "'", 0
	}, errors.New("driver failed with "+marker))

	out := buf.String()
	if !strings.Contains(out, `"req_id":"req-db-1"`) {
		t.Fatalf("log missing request id: %s", out)
	}
	if !strings.Contains(out, `"event":"db_query_failed"`) {
		t.Fatalf("log missing db_query_failed event: %s", out)
	}
	if strings.Contains(out, marker) || strings.Contains(out, "UPDATE messages") ||
		strings.Contains(out, "driver failed") {
		t.Fatalf("log leaked SQL or driver error: %s", out)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestGormLogger_SlowQueryWarnWithoutSQLAtInfo(t *testing.T) {
	const marker = "DB_SECRET_MARKER_42"
	var buf bytes.Buffer
	logger := newLoggerForTest(t, slog.LevelInfo, &buf)
	ctx := logging.WithLogger(context.Background(), logger.With("req_id", "req-slow"))
	ctxLogger := newCtxLogger(logger, 5*time.Millisecond)

	ctxLogger.Trace(ctx, time.Now().Add(-20*time.Millisecond), func() (string, int64) {
		return "SELECT body FROM messages WHERE body = '" + marker + "'", 1
	}, nil)

	out := buf.String()
	if !strings.Contains(out, `"event":"db_query_slow"`) {
		t.Fatalf("log missing db_query_slow event: %s", out)
	}
	if strings.Contains(out, marker) || strings.Contains(out, "SELECT body") {
		t.Fatalf("slow query log leaked SQL: %s", out)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestGormLogger_DebugLogsRedactedSQL(t *testing.T) {
	const marker = "DB_SECRET_MARKER_42"
	var buf bytes.Buffer
	logger := newLoggerForTest(t, slog.LevelDebug, &buf)
	ctx := logging.WithLogger(context.Background(), logger.With("req_id", "req-debug"))
	ctxLogger := newCtxLogger(logger, time.Second)

	ctxLogger.Trace(ctx, time.Now(), func() (string, int64) {
		return "SELECT * FROM accounts WHERE email = 'alice@example.com' AND password = '$2a$10$abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ012' AND token = $$" + marker + "$$", 1
	}, nil)

	out := buf.String()
	if !strings.Contains(out, `"event":"db_query"`) {
		t.Fatalf("log missing db_query event: %s", out)
	}
	for _, forbidden := range []string{"alice@example.com", "$2a$10$abcdefghijklmnopqrstuvwxyz", marker} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("debug SQL log leaked %q: %s", forbidden, out)
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestRedactSQL_RedactsEscapeStringsAndPatternsOutsideQuotes(t *testing.T) {
	const marker = "DB_SECRET_MARKER_42"
	hash := "$2a$10$" + strings.Repeat("a", 53)

	cases := []struct {
		name      string
		sql       string
		forbidden []string
		want      string
	}{
		{
			name:      "escape string with backslash-quoted quote",
			sql:       `SELECT E'a\'` + marker + `'`,
			forbidden: []string{marker},
		},
		{
			name:      "unquoted email and bcrypt hash",
			sql:       "SELECT alice@example.com, " + hash + " FROM accounts",
			forbidden: []string{"alice@example.com", hash},
		},
		{
			name:      "dollar-quoted string with tag",
			sql:       "SELECT $tag$" + marker + "$tag$",
			forbidden: []string{marker},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := redactSQL(tc.sql)
			for _, forbidden := range tc.forbidden {
				if strings.Contains(got, forbidden) {
					t.Fatalf("redactSQL(%q) = %q, leaked %q", tc.sql, got, forbidden)
				}
			}
			if tc.want != "" && got != tc.want {
				t.Fatalf("redactSQL(%q) = %q, want %q", tc.sql, got, tc.want)
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestRedactSQL_PreservesNumericPlaceholdersAndInexactDollarSigns(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		want string
	}{
		{name: "repeated placeholders", sql: "INSERT INTO t VALUES ($1, $8, $8)", want: "INSERT INTO t VALUES ($1, $8, $8)"},
		{name: "gorm explained trailing dollar", sql: "INSERT INTO t VALUES ($8$)", want: "INSERT INTO t VALUES ($8)"},
		{name: "unclosed dollar sign", sql: "SELECT $1 + 1", want: "SELECT $1 + 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSQL(tc.sql); got != tc.want {
				t.Fatalf("redactSQL(%q) = %q, want %q", tc.sql, got, tc.want)
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestGormLogger_IgnoresRecordNotFound(t *testing.T) {
	var buf bytes.Buffer
	logger := newLoggerForTest(t, slog.LevelDebug, &buf)
	ctxLogger := newCtxLogger(logger, time.Millisecond)

	ctxLogger.Trace(context.Background(), time.Now(), func() (string, int64) {
		return "SELECT * FROM apps WHERE id = 'missing'", 0
	}, gorm.ErrRecordNotFound)

	if buf.Len() != 0 {
		t.Fatalf("record-not-found produced log output: %s", buf.String())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestGormLogger_ParamsFilterDropsParameterValues(t *testing.T) {
	var filter gorm.ParamsFilter = newCtxLogger(nil, time.Second)
	sql, params := filter.ParamsFilter(context.Background(), "SELECT $1", "secret-param")
	if sql != "SELECT $1" || params != nil {
		t.Fatalf("ParamsFilter() = (%q, %v), want (%q, nil)", sql, params, "SELECT $1")
	}
}
