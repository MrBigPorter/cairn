package architecture_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repositoryInternalRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve architecture test path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "internal"))
}

func writeGoFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func TestInternalLayoutPasses(t *testing.T) {
	violations, err := scanInternal(repositoryInternalRoot(t))
	if err != nil {
		t.Fatalf("scanInternal() error = %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("repository layout violations:\n%s", strings.Join(violations, "\n"))
	}
}

func TestScanInternalRejectsDomainViolations(t *testing.T) {
	cases := []struct {
		name        string
		files       map[string]string
		wantMessage string
	}{
		{
			name: "generic domain file name",
			files: map[string]string{
				"gateway/domain/im/types.go": "package im\n",
			},
			wantMessage: "gateway/domain/im/types.go: prohibits generic domain file name",
		},
		{
			name: "orphan domain test file",
			files: map[string]string{
				"gateway/domain/im/orphan_test.go": "package im\n",
			},
			wantMessage: "gateway/domain/im/orphan_test.go: test file has no matching source file",
		},
		{
			name: "non-stdlib domain import",
			files: map[string]string{
				"gateway/domain/im/bad.go": "package im\n\nimport \"github.com/gin-gonic/gin\"\n",
			},
			wantMessage: "gateway/domain/im/bad.go: domain may import only the standard library",
		},
		{
			name: "cross-domain import",
			files: map[string]string{
				"gateway/domain/im/cross.go": "package im\n\nimport \"github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity\"\n",
			},
			wantMessage: "gateway/domain/im/cross.go: domain may import only the standard library",
		},
		{
			name: "unlisted legacy module directory",
			files: map[string]string{
				"gateway/domain/other/model.go": "package other\n",
			},
			wantMessage: "gateway/domain/other: directory is not allowed",
		},
		{
			name: "unlisted top-level directory",
			files: map[string]string{
				"random/model.go": "package random\n",
			},
			wantMessage: "random: directory is not allowed",
		},
		{
			name: "banned generic directory segment",
			files: map[string]string{
				"modules/im/domain/../common/helper.go": "package common\n",
			},
			wantMessage: "modules/im/common: prohibits directory segment",
		},
		{
			name: "new generic file in identity is not covered by baseline exception",
			files: map[string]string{
				"gateway/domain/identity/constants.go": "package identity\n",
			},
			wantMessage: "gateway/domain/identity/constants.go: prohibits generic domain file name",
		},
		{
			name: "generic test beside grandfather identity types is rejected",
			files: map[string]string{
				"gateway/domain/identity/types.go":      "package identity\n",
				"gateway/domain/identity/types_test.go": "package identity\n",
			},
			wantMessage: "gateway/domain/identity/types_test.go: prohibits generic domain file name",
		},
		{
			name: "generic test beside grandfather identity entities is rejected",
			files: map[string]string{
				"gateway/domain/identity/entities.go":      "package identity\n",
				"gateway/domain/identity/entities_test.go": "package identity\n",
			},
			wantMessage: "gateway/domain/identity/entities_test.go: prohibits generic domain file name",
		},
		{
			name: "target module coexisting with legacy gateway module",
			files: map[string]string{
				"gateway/domain/im/message.go": "package im\n",
				"modules/im/domain/message.go": "package domain\n",
			},
			wantMessage: "modules/im: module coexists in internal/modules and legacy gateway",
		},
		{
			name: "banned directory without Go files",
			files: map[string]string{
				"common/README.md": "notes\n",
			},
			wantMessage: "common: prohibits directory segment",
		},
		{
			name: "Go file directly in legacy gateway container",
			files: map[string]string{
				"gateway/domain/stray.go": "package domain\n",
			},
			wantMessage: "gateway/domain: directory is not allowed in the legacy gateway allowlist",
		},
		{
			name: "Go file directly in target module container",
			files: map[string]string{
				"modules/im/stray.go": "package im\n",
			},
			wantMessage: "modules/im: directory is not allowed under internal/modules",
		},
		{
			name: "Go file directly in target app container",
			files: map[string]string{
				"apps/gateway/stray.go": "package gateway\n",
			},
			wantMessage: "apps/gateway: directory is not allowed under internal/apps",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range tc.files {
				writeGoFile(t, root, rel, content)
			}
			violations, err := scanInternal(root)
			if err != nil {
				t.Fatalf("scanInternal() error = %v", err)
			}
			if !containsMessage(violations, tc.wantMessage) {
				t.Fatalf("violations = %q, want message containing %q", violations, tc.wantMessage)
			}
		})
	}
}

func TestScanInternalAllowsGrandfatheredIdentityBaselineOnly(t *testing.T) {
	root := t.TempDir()
	writeGoFile(t, root, "gateway/domain/identity/types.go", "package identity\n")
	writeGoFile(t, root, "gateway/domain/identity/entities.go", "package identity\n")
	writeGoFile(t, root, "gateway/domain/identity/identity_test.go", "package identity\n")
	writeGoFile(t, root, "gateway/domain/identity/architecture_test.go", "package identity\n")
	writeGoFile(t, root, "gateway/domain/identity/credential.go", "package identity\n")
	writeGoFile(t, root, "gateway/domain/identity/credential_test.go", "package identity\n")
	writeGoFile(t, root, "gateway/handler/health_handler.go", "package handler\n")

	violations, err := scanInternal(root)
	if err != nil {
		t.Fatalf("scanInternal() error = %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("unexpected violations for baseline fixture: %q", violations)
	}
}

func TestScanInternalAllowsTargetLayout(t *testing.T) {
	root := t.TempDir()
	writeGoFile(t, root, "modules/im/domain/conversation.go", "package domain\n")
	writeGoFile(t, root, "modules/im/domain/conversation_test.go", "package domain\n")
	writeGoFile(t, root, "modules/im/repository/model/message.go", "package model\n")
	writeGoFile(t, root, "modules/im/conversation/domain/message.go", "package domain\n")
	writeGoFile(t, root, "modules/im/conversation/repository/model/message.go", "package model\n")
	writeGoFile(t, root, "apps/gateway/router/router.go", "package router\n")
	writeGoFile(t, root, "platform/clock/clock.go", "package clock\n")

	violations, err := scanInternal(root)
	if err != nil {
		t.Fatalf("scanInternal() error = %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("unexpected violations for target layout fixture: %q", violations)
	}
}

func TestScanInternalMissingRootReturnsError(t *testing.T) {
	if _, err := scanInternal(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("scanInternal() error = nil, want missing root error")
	}
}

func TestScanInternalPropagatesParseError(t *testing.T) {
	root := t.TempDir()
	writeGoFile(t, root, "gateway/domain/im/broken.go", "package im\n\nimport \"unterminated\n")

	if _, err := scanInternal(root); err == nil || !strings.Contains(err.Error(), "parse") {
		t.Fatalf("scanInternal() error = %v, want parse error", err)
	}
}

func containsMessage(violations []string, want string) bool {
	for _, violation := range violations {
		if strings.Contains(violation, want) {
			return true
		}
	}
	return false
}
