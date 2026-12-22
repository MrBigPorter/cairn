package architecture_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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

func TestScanInternalRejectsLayoutViolations(t *testing.T) {
	cases := []struct {
		name        string
		files       map[string]string
		wantMessage string
	}{
		{
			name: "generic domain file name",
			files: map[string]string{
				"modules/im/domain/types.go": "package domain\n",
			},
			wantMessage: "modules/im/domain/types.go: prohibits generic domain file name",
		},
		{
			name: "orphan domain test file",
			files: map[string]string{
				"modules/im/domain/orphan_test.go": "package domain\n",
			},
			wantMessage: "modules/im/domain/orphan_test.go: test file has no matching source file",
		},
		{
			name: "non-stdlib domain import",
			files: map[string]string{
				"modules/im/domain/bad.go": "package domain\n\nimport \"github.com/gin-gonic/gin\"\n",
			},
			wantMessage: "modules/im/domain/bad.go: domain may import only the standard library",
		},
		{
			name: "cross-domain import",
			files: map[string]string{
				"modules/im/domain/cross.go": "package domain\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\"\n",
			},
			wantMessage: "modules/im/domain/cross.go: domain may import only the standard library",
		},
		{
			name: "unlisted module layer directory",
			files: map[string]string{
				"modules/im/other/model.go": "package other\n",
			},
			wantMessage: "modules/im/other: directory is not allowed under internal/modules",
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
				"modules/im/common/helper.go": "package common\n",
			},
			wantMessage: "modules/im/common: prohibits directory segment",
		},
		{
			name: "new generic file in identity domain",
			files: map[string]string{
				"modules/identity/domain/constants.go": "package identity\n",
			},
			wantMessage: "modules/identity/domain/constants.go: prohibits generic domain file name",
		},
		{
			name: "generic test beside identity domain types",
			files: map[string]string{
				"modules/identity/domain/types.go":      "package identity\n",
				"modules/identity/domain/types_test.go": "package identity\n",
			},
			wantMessage: "modules/identity/domain/types_test.go: prohibits generic domain file name",
		},
		{
			name: "legacy gateway tree is rejected",
			files: map[string]string{
				"gateway/domain/im/message.go": "package im\n",
			},
			wantMessage: "gateway/domain/im: legacy gateway directory is not allowed",
		},
		{
			name: "legacy gateway top directory is rejected",
			files: map[string]string{
				"gateway/handler/health_handler.go": "package handler\n",
			},
			wantMessage: "gateway/handler: legacy gateway directory is not allowed",
		},
		{
			name: "banned directory without Go files",
			files: map[string]string{
				"common/README.md": "notes\n",
			},
			wantMessage: "common: prohibits directory segment",
		},
		{
			name: "Go file directly in module container",
			files: map[string]string{
				"modules/im/stray.go": "package im\n",
			},
			wantMessage: "modules/im: directory is not allowed under internal/modules",
		},
		{
			name: "Go file directly in app container",
			files: map[string]string{
				"apps/gateway/stray.go": "package gateway\n",
			},
			wantMessage: "apps/gateway: directory is not allowed under internal/apps",
		},
		{
			name: "unlisted repository subdirectory",
			files: map[string]string{
				"modules/im/repository/row/message.go": "package row\n",
			},
			wantMessage: "modules/im/repository/row: directory is not allowed under internal/modules",
		},
		{
			name: "module handler importing repository model",
			files: map[string]string{
				"modules/im/repository/model/message.go": "package model\n",
				"modules/im/handler/handler.go":          "package handler\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\"\n",
			},
			wantMessage: "modules/im/handler/handler.go: repository model \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\" may be imported only by im repository",
		},
		{
			name: "service importing repository model",
			files: map[string]string{
				"modules/im/repository/model/message.go": "package model\n",
				"modules/im/service/service.go":          "package service\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\"\n",
			},
			wantMessage: "modules/im/service/service.go: repository model \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\" may be imported only by im repository",
		},
		{
			name: "repository importing another module model",
			files: map[string]string{
				"modules/im/repository/model/message.go":    "package model\n",
				"modules/identity/repository/repository.go": "package identity\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\"\n",
			},
			wantMessage: "modules/identity/repository/repository.go: repository model \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\" may be imported only by im repository",
		},
		{
			name: "repository model importing another module model",
			files: map[string]string{
				"modules/im/repository/model/message.go":       "package model\n",
				"modules/identity/repository/model/account.go": "package model\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\"\n",
			},
			wantMessage: "modules/identity/repository/model/account.go: repository model \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\" may be imported only by im repository",
		},
		{
			name: "repository model importing its own module domain",
			files: map[string]string{
				"modules/im/domain/conversation.go":           "package domain\n",
				"modules/im/repository/model/conversation.go": "package model\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/im/domain\"\n",
			},
			wantMessage: "modules/im/repository/model/conversation.go: repository model must not import module package",
		},
		{
			name: "repository model importing another module domain",
			files: map[string]string{
				"modules/identity/domain/account.go":          "package domain\n",
				"modules/im/repository/model/conversation.go": "package model\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\"\n",
			},
			wantMessage: "modules/im/repository/model/conversation.go: cross-module import \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\" is forbidden",
		},
		{
			name: "module handler importing another module service",
			files: map[string]string{
				"modules/im/handler/handler.go": "package handler\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/service\"\n",
			},
			wantMessage: "modules/im/handler/handler.go: cross-module import \"github.com/MrBigPorter/cairn/go/internal/modules/identity/service\" is forbidden",
		},
		{
			name: "module service importing another module domain",
			files: map[string]string{
				"modules/im/service/service.go": "package service\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\"\n",
			},
			wantMessage: "modules/im/service/service.go: cross-module import \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\" is forbidden",
		},
		{
			name: "module repository importing another module domain",
			files: map[string]string{
				"modules/im/repository/participant.go": "package repository\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\"\n",
			},
			wantMessage: "modules/im/repository/participant.go: cross-module import \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\" is forbidden",
		},
		{
			name: "module adapter importing another module service",
			files: map[string]string{
				"modules/im/adapter/participant_adapter.go": "package adapter\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/service\"\n",
			},
			wantMessage: "modules/im/adapter/participant_adapter.go: cross-module import \"github.com/MrBigPorter/cairn/go/internal/modules/identity/service\" is forbidden",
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

func TestScanInternalAllowsTargetLayoutAndAdapters(t *testing.T) {
	root := t.TempDir()
	writeGoFile(t, root, "modules/im/domain/conversation.go", "package domain\n")
	writeGoFile(t, root, "modules/im/domain/conversation_test.go", "package domain\n")
	writeGoFile(t, root, "modules/im/repository/model/message.go", "package model\n")
	writeGoFile(t, root, "modules/im/repository/model/typed_message.go",
		"package model\n\nimport (\n\t\"github.com/google/uuid\"\n\t\"github.com/MrBigPorter/cairn/go/internal/platform/database\"\n)\n\nvar _ uuid.UUID\nvar _ database.JSONB\n")
	writeGoFile(t, root, "modules/im/repository/repository.go", "package repository\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model\"\n")
	writeGoFile(t, root, "modules/im/conversation/domain/message.go", "package domain\n")
	writeGoFile(t, root, "modules/im/conversation/repository/model/message.go", "package model\n")
	writeGoFile(t, root, "modules/im/adapter/participant_adapter.go", "package adapter\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\"\n")
	writeGoFile(t, root, "modules/audit/adapter/audit_adapter.go", "package adapter\n\nimport \"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain\"\n")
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
	writeGoFile(t, root, "modules/im/domain/broken.go", "package domain\n\nimport \"unterminated\n")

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

func TestGatewayRouterDoesNotImportRepositoriesOrDatabase(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve architecture test path")
	}
	routerPath := filepath.Join(filepath.Dir(file), "..", "..", "internal", "apps", "gateway", "router", "router.go")
	parsed, err := parser.ParseFile(token.NewFileSet(), routerPath, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse %s: %v", routerPath, err)
	}
	const modulesPrefix = "github.com/MrBigPorter/cairn/go/internal/modules/"
	disallowed := []string{
		"github.com/MrBigPorter/cairn/go/internal/platform/database",
		"gorm.io/gorm",
	}
	for _, imp := range parsed.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			t.Fatalf("unquote import in %s: %v", routerPath, err)
		}
		if strings.HasPrefix(importPath, modulesPrefix) {
			segments := strings.Split(strings.TrimPrefix(importPath, modulesPrefix), "/")
			if len(segments) >= 2 && segments[1] == "repository" {
				t.Fatalf("gateway router must not import repository package %q", importPath)
			}
		}
		for _, prefix := range disallowed {
			if importPath == prefix || strings.HasPrefix(importPath, prefix+"/") {
				t.Fatalf("gateway router must not import %q", importPath)
			}
		}
	}
}
