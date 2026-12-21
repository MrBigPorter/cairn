package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/gateway/service/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
)

type fakeProvisioner struct {
	app         identitydomain.App
	source      identitydomain.AppIdentitySource
	issued      serviceidentity.IssuedAPIKey
	revoked     identitydomain.APIKey
	err         error
	issueScopes []string
	issueApp    string
	issueName   string
	calls       []string
	closed      bool
}

func (f *fakeProvisioner) CreateApp(_ context.Context, code, name string) (identitydomain.App, error) {
	f.calls = append(f.calls, "CreateApp")
	if f.err != nil {
		return identitydomain.App{}, f.err
	}
	f.app = identitydomain.App{ID: "app-1", Code: code, Name: name, Status: identitydomain.StatusActive}
	return f.app, nil
}

func (f *fakeProvisioner) DisableApp(_ context.Context, code string) (identitydomain.App, error) {
	f.calls = append(f.calls, "DisableApp")
	if f.err != nil {
		return identitydomain.App{}, f.err
	}
	f.app = identitydomain.App{ID: "app-1", Code: code, Name: "JoyMini", Status: identitydomain.StatusDisabled}
	return f.app, nil
}

func (f *fakeProvisioner) AddIdentitySource(_ context.Context, appCode, provider, issuer string) (identitydomain.AppIdentitySource, error) {
	f.calls = append(f.calls, "AddIdentitySource")
	if f.err != nil {
		return identitydomain.AppIdentitySource{}, f.err
	}
	f.source = identitydomain.AppIdentitySource{AppID: "app-1", Provider: provider, Issuer: issuer}
	return f.source, nil
}

func (f *fakeProvisioner) IssueAPIKey(_ context.Context, appCode, name string, scopes []string) (serviceidentity.IssuedAPIKey, error) {
	f.calls = append(f.calls, "IssueAPIKey")
	f.issueApp = appCode
	f.issueName = name
	f.issueScopes = append([]string(nil), scopes...)
	if f.err != nil {
		return serviceidentity.IssuedAPIKey{}, f.err
	}
	return f.issued, nil
}

func (f *fakeProvisioner) RevokeAPIKey(_ context.Context, appCode, name string) (identitydomain.APIKey, error) {
	f.calls = append(f.calls, "RevokeAPIKey")
	if f.err != nil {
		return identitydomain.APIKey{}, f.err
	}
	f.revoked = identitydomain.APIKey{
		ID:        "key-1",
		AppID:     "app-1",
		Name:      name,
		KeyPrefix: "abcd1234",
		Scopes:    []string{identitydomain.ScopeIM},
		Status:    identitydomain.APIKeyStatusRevoked,
		RevokedAt: timePtr(time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)),
	}
	return f.revoked, nil
}

func timePtr(value time.Time) *time.Time { return &value }

func fakeFactory(fake *fakeProvisioner, captured *config.Options) provisionerFactory {
	return func(opts config.Options) (provisionerSession, error) {
		if captured != nil {
			*captured = opts
		}
		return provisionerSession{
			Provisioner: fake,
			Close:       func() { fake.closed = true },
		}, nil
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestRun_IssueKeyPrintsPlaintextOnceToStdoutOnly(t *testing.T) {
	fake := &fakeProvisioner{
		issued: serviceidentity.IssuedAPIKey{
			APIKey: identitydomain.APIKey{
				ID:        "key-1",
				AppID:     "app-1",
				Name:      "joymini-client",
				KeyPrefix: "abcd1234",
				Scopes:    []string{identitydomain.ScopeIM},
				Status:    identitydomain.APIKeyStatusActive,
			},
			RawKey: "cairn_ak_abcd1234_MARKER_PLAINTEXT_ONCE",
		},
	}
	var captured config.Options
	var stdout, stderr bytes.Buffer
	code := runWithFactory([]string{
		"issue-key",
		"--config", "/tmp/config.yaml",
		"--dotenv", "/tmp/.env",
		"--app", "joymini",
		"--name", "joymini-client",
		"--scopes", "im",
	}, &stdout, &stderr, fakeFactory(fake, &captured))
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !fake.closed {
		t.Fatal("provisioner was not closed")
	}
	if captured.ConfigFile != "/tmp/config.yaml" || captured.DotEnvFile != "/tmp/.env" {
		t.Fatalf("config options = %+v", captured)
	}
	if fake.issueApp != "joymini" || fake.issueName != "joymini-client" ||
		len(fake.issueScopes) != 1 || fake.issueScopes[0] != "im" {
		t.Fatalf("IssueAPIKey call = app:%q name:%q scopes:%v", fake.issueApp, fake.issueName, fake.issueScopes)
	}
	if strings.Count(stdout.String(), "MARKER_PLAINTEXT_ONCE") != 1 {
		t.Fatalf("plaintext key must appear exactly once on stdout: %s", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr must be empty on success: %s", stderr.String())
	}
	var output map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
		t.Fatalf("stdout is not JSON: %v (%s)", err, stdout.String())
	}
	if output["api_key"] != "cairn_ak_abcd1234_MARKER_PLAINTEXT_ONCE" ||
		output["key_prefix"] != "abcd1234" ||
		output["app_id"] != "app-1" ||
		output["name"] != "joymini-client" ||
		output["status"] != "ACTIVE" {
		t.Fatalf("unexpected issue-key output: %v", output)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestRun_AppSourceAndRevokeCommands(t *testing.T) {
	t.Run("create-app", func(t *testing.T) {
		fake := &fakeProvisioner{}
		var stdout, stderr bytes.Buffer
		code := runWithFactory([]string{"create-app", "--code", "joymini", "--name", "JoyMini"},
			&stdout, &stderr, fakeFactory(fake, nil))
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		if len(fake.calls) != 1 || fake.calls[0] != "CreateApp" {
			t.Fatalf("calls = %v", fake.calls)
		}
		var output map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatalf("stdout JSON: %v", err)
		}
		if output["code"] != "joymini" || output["name"] != "JoyMini" || output["status"] != "ACTIVE" {
			t.Fatalf("output = %v", output)
		}
	})

	t.Run("disable-app", func(t *testing.T) {
		fake := &fakeProvisioner{}
		var stdout, stderr bytes.Buffer
		code := runWithFactory([]string{"disable-app", "--code", "joymini"},
			&stdout, &stderr, fakeFactory(fake, nil))
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		var output map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatalf("stdout JSON: %v", err)
		}
		if output["status"] != "DISABLED" {
			t.Fatalf("output = %v", output)
		}
	})

	t.Run("add-source", func(t *testing.T) {
		fake := &fakeProvisioner{}
		var stdout, stderr bytes.Buffer
		code := runWithFactory([]string{"add-source", "--app", "joymini", "--provider", "joymini", "--issuer", "admin"},
			&stdout, &stderr, fakeFactory(fake, nil))
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		var output map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatalf("stdout JSON: %v", err)
		}
		if output["app_id"] != "app-1" || output["provider"] != "joymini" || output["issuer"] != "admin" {
			t.Fatalf("output = %v", output)
		}
	})

	t.Run("revoke-key", func(t *testing.T) {
		fake := &fakeProvisioner{}
		var stdout, stderr bytes.Buffer
		code := runWithFactory([]string{"revoke-key", "--app", "joymini", "--name", "joymini-client"},
			&stdout, &stderr, fakeFactory(fake, nil))
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		var output map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatalf("stdout JSON: %v", err)
		}
		if output["status"] != "REVOKED" || output["revoked_at"] != "2026-12-21T10:30:00Z" {
			t.Fatalf("output = %v", output)
		}
	})
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestRun_ServiceErrorPrintsOnlySanitizedErrorAndClosesProvisioner(t *testing.T) {
	fake := &fakeProvisioner{err: errors.New("identity: persistence unavailable: create api key")}
	var stdout, stderr bytes.Buffer
	code := runWithFactory([]string{"issue-key", "--app", "joymini", "--name", "key", "--scopes", "im"},
		&stdout, &stderr, fakeFactory(fake, nil))
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout must be empty on failure: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "persistence unavailable") {
		t.Fatalf("stderr missing error: %s", stderr.String())
	}
	if !fake.closed {
		t.Fatal("provisioner was not closed after error")
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: negative
func TestRun_RejectsInvalidArgumentsWithoutCallingProvisioner(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "no command", args: nil},
		{name: "unknown command", args: []string{"drop-all"}},
		{name: "create-app missing code", args: []string{"create-app", "--name", "JoyMini"}},
		{name: "create-app missing name", args: []string{"create-app", "--code", "joymini"}},
		{name: "create-app extra arg", args: []string{"create-app", "--code", "joymini", "--name", "JoyMini", "extra"}},
		{name: "disable-app missing code", args: []string{"disable-app"}},
		{name: "add-source missing issuer", args: []string{"add-source", "--app", "joymini", "--provider", "joymini"}},
		{name: "issue-key missing scopes", args: []string{"issue-key", "--app", "joymini", "--name", "key"}},
		{name: "issue-key empty scope item", args: []string{"issue-key", "--app", "joymini", "--name", "key", "--scopes", "im,"}},
		{name: "issue-key blank scope", args: []string{"issue-key", "--app", "joymini", "--name", "key", "--scopes", "  "}},
		{name: "revoke-key missing name", args: []string{"revoke-key", "--app", "joymini"}},
		{name: "unknown flag", args: []string{"create-app", "--code", "joymini", "--name", "JoyMini", "--force"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeProvisioner{}
			var stdout, stderr bytes.Buffer
			code := runWithFactory(tc.args, &stdout, &stderr, fakeFactory(fake, nil))
			if code != 2 {
				t.Fatalf("exit code = %d, want 2", code)
			}
			if len(fake.calls) != 0 {
				t.Fatalf("invalid args called provisioner: %v", fake.calls)
			}
			if stderr.Len() == 0 {
				t.Fatal("stderr must explain invalid arguments")
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestRun_RejectsInvalidConfigurationWithoutLeakingSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("LOG_LEVEL", "verbose")
	t.Setenv("GATEWAY_MIGRATION_DATABASE_URL", "postgres://cairn_migrator:TEST_SECRET_MARKER_42@127.0.0.1:5432/cairn_gateway?sslmode=disable")

	var stdout, stderr bytes.Buffer
	code := run([]string{"create-app", "--code", "joymini", "--name", "JoyMini"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "LOG_LEVEL") {
		t.Fatalf("stderr missing failing key: %s", stderr.String())
	}
	if strings.Contains(stderr.String(), "TEST_SECRET_MARKER_42") || strings.Contains(stderr.String(), "postgres://") {
		t.Fatalf("stderr leaked secret: %s", stderr.String())
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestOpenProvisionerLoadsMigrationDatabaseConfig(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	content := "APP_ENV=test\nGATEWAY_MIGRATION_DATABASE_URL=postgres://cairn_migrator:Strong_Test_Password_123@127.0.0.1:55432/cairn_gateway?sslmode=disable\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatalf("write dotenv: %v", err)
	}
	previous, hadPrevious := os.LookupEnv("GATEWAY_MIGRATION_DATABASE_URL")
	if err := os.Unsetenv("GATEWAY_MIGRATION_DATABASE_URL"); err != nil {
		t.Fatalf("unset env: %v", err)
	}
	t.Cleanup(func() {
		if hadPrevious {
			_ = os.Setenv("GATEWAY_MIGRATION_DATABASE_URL", previous)
		}
	})

	session, err := openProvisioner(config.Options{DotEnvFile: envFile})
	if err != nil {
		t.Fatalf("openProvisioner() error = %v", err)
	}
	if session.Provisioner == nil || session.Close == nil {
		t.Fatalf("openProvisioner() returned incomplete session: %+v", session)
	}
	if len(session.Secrets) == 0 {
		t.Fatal("openProvisioner() must expose secrets for error redaction")
	}
	session.Close()
}
