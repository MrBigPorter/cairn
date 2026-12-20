package middleware

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

type testLogBuffer struct {
	buf    *bytes.Buffer
	logger *slog.Logger
}

func newTestLogBuffer(t *testing.T, secrets ...string) testLogBuffer {
	t.Helper()
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  &buf,
		Secrets: secrets,
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	return testLogBuffer{buf: &buf, logger: logger}
}
