package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	strongProdSigningKey  = "prod-signing-key-0123456789abcdef0123456789abcdef"
	strongProdSigningKey2 = "prod-previous-key-0123456789abcdef0123456789abcde"
	strongProdSigningKey3 = "prod-signing-key-2-0123456789abcdef0123456789abcde"
)

func setValidProdAuthEnv(t *testing.T) {
	t.Helper()
	t.Setenv("AUTH_TOKEN_SIGNING_KEY", strongProdSigningKey)
	t.Setenv("AUTH_TOKEN_SIGNING_KEY_ID", "prod-1")
	t.Setenv("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS", "")
	t.Setenv("AUTH_TOKEN_TTL_SECONDS", "900")
	t.Setenv("AUTH_MOCK_IDENTITY_ENABLED", "false")
}

// Req: 平台访问令牌换发
// Type: positive
func TestLoad_AuthDefaults(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Auth.SigningKey) < 32 {
		t.Fatalf("Auth.SigningKey length = %d, want >= 32", len(cfg.Auth.SigningKey))
	}
	if cfg.Auth.SigningKeyID != defaultSigningKeyID {
		t.Fatalf("Auth.SigningKeyID = %q, want %q", cfg.Auth.SigningKeyID, defaultSigningKeyID)
	}
	if cfg.Auth.TokenTTL != 900*time.Second {
		t.Fatalf("Auth.TokenTTL = %v, want 15m", cfg.Auth.TokenTTL)
	}
	if cfg.Auth.MockIdentityEnabled {
		t.Fatal("Auth.MockIdentityEnabled = true, want false by default")
	}
	if len(cfg.Auth.PreviousVerifyKeys) != 0 {
		t.Fatalf("Auth.PreviousVerifyKeys = %v, want empty", cfg.Auth.PreviousVerifyKeys)
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestLoad_AuthParsesPreviousVerifyKeysAndTTL(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("AUTH_TOKEN_SIGNING_KEY", strongProdSigningKey)
	t.Setenv("AUTH_TOKEN_SIGNING_KEY_ID", "current-1")
	t.Setenv("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS", "old-1:"+strongProdSigningKey2+", old-2:"+strongProdSigningKey3)
	t.Setenv("AUTH_TOKEN_TTL_SECONDS", "3600")
	t.Setenv("AUTH_MOCK_IDENTITY_ENABLED", "true")

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Auth.TokenTTL != time.Hour {
		t.Fatalf("Auth.TokenTTL = %v, want 1h", cfg.Auth.TokenTTL)
	}
	if !cfg.Auth.MockIdentityEnabled {
		t.Fatal("Auth.MockIdentityEnabled = false, want true in dev/test")
	}
	if cfg.Auth.PreviousVerifyKeys["old-1"] != strongProdSigningKey2 || cfg.Auth.PreviousVerifyKeys["old-2"] != strongProdSigningKey3 {
		t.Fatalf("Auth.PreviousVerifyKeys = %v", cfg.Auth.PreviousVerifyKeys)
	}
	secrets := strings.Join(cfg.SecretValues(), "\n")
	for _, secret := range []string{strongProdSigningKey, strongProdSigningKey2, strongProdSigningKey3} {
		if !strings.Contains(secrets, secret) {
			t.Errorf("SecretValues() missing signing secret")
		}
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: negative
func TestLoad_AuthRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantKey     string
		mustNotLeak string
	}{
		{
			name:    "ttl below minimum",
			env:     map[string]string{"AUTH_TOKEN_TTL_SECONDS": "59"},
			wantKey: "AUTH_TOKEN_TTL_SECONDS",
		},
		{
			name:    "ttl above maximum",
			env:     map[string]string{"AUTH_TOKEN_TTL_SECONDS": "3601"},
			wantKey: "AUTH_TOKEN_TTL_SECONDS",
		},
		{
			name:    "ttl not integer",
			env:     map[string]string{"AUTH_TOKEN_TTL_SECONDS": "fifteen"},
			wantKey: "AUTH_TOKEN_TTL_SECONDS",
		},
		{
			name:        "short signing key",
			env:         map[string]string{"AUTH_TOKEN_SIGNING_KEY": "short-key"},
			wantKey:     "AUTH_TOKEN_SIGNING_KEY",
			mustNotLeak: "short-key",
		},
		{
			name:    "invalid signing key id",
			env:     map[string]string{"AUTH_TOKEN_SIGNING_KEY_ID": "bad kid"},
			wantKey: "AUTH_TOKEN_SIGNING_KEY_ID",
		},
		{
			name:    "invalid mock flag",
			env:     map[string]string{"AUTH_MOCK_IDENTITY_ENABLED": "sometimes"},
			wantKey: "AUTH_MOCK_IDENTITY_ENABLED",
		},
		{
			name:        "malformed previous key",
			env:         map[string]string{"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS": "no-colon"},
			wantKey:     "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
			mustNotLeak: "no-colon",
		},
		{
			name:    "short previous key",
			env:     map[string]string{"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS": "old-1:short"},
			wantKey: "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
		},
		{
			name:    "duplicate previous kid",
			env:     map[string]string{"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS": "old-1:" + strongProdSigningKey2 + ",old-1:" + strongProdSigningKey3},
			wantKey: "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
		},
		{
			name: "conflict with current kid",
			env: map[string]string{
				"AUTH_TOKEN_SIGNING_KEY_ID":       "current-1",
				"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS": "current-1:" + strongProdSigningKey2,
			},
			wantKey: "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			_, err := Load(Options{})
			if err == nil {
				t.Fatal("Load() succeeded, want error")
			}
			if !strings.Contains(err.Error(), tt.wantKey) {
				t.Errorf("error %q does not mention %s", err.Error(), tt.wantKey)
			}
			if tt.mustNotLeak != "" && strings.Contains(err.Error(), tt.mustNotLeak) {
				t.Errorf("error leaked %q: %s", tt.mustNotLeak, err.Error())
			}
		})
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: adversarial
func TestLoad_ProductionRejectsUnsafeAuthConfiguration(t *testing.T) {
	defaultKey := gatewayDefaults()["AUTH_TOKEN_SIGNING_KEY"].(string)
	tests := []struct {
		name        string
		env         map[string]string
		wantKey     string
		mustNotLeak string
	}{
		{
			name:    "mock identity enabled",
			env:     map[string]string{"AUTH_MOCK_IDENTITY_ENABLED": "true"},
			wantKey: "AUTH_MOCK_IDENTITY_ENABLED",
		},
		{
			name:    "missing signing key",
			env:     map[string]string{"AUTH_TOKEN_SIGNING_KEY": ""},
			wantKey: "AUTH_TOKEN_SIGNING_KEY",
		},
		{
			name:        "default signing key",
			env:         map[string]string{"AUTH_TOKEN_SIGNING_KEY": defaultKey},
			wantKey:     "AUTH_TOKEN_SIGNING_KEY",
			mustNotLeak: defaultKey,
		},
		{
			name:        "example signing key",
			env:         map[string]string{"AUTH_TOKEN_SIGNING_KEY": "example-token-signing-key-0123456789abcdef"},
			wantKey:     "AUTH_TOKEN_SIGNING_KEY",
			mustNotLeak: "example-token-signing-key",
		},
		{
			name:        "weak signing key",
			env:         map[string]string{"AUTH_TOKEN_SIGNING_KEY": "changeme-changeme-changeme-changeme"},
			wantKey:     "AUTH_TOKEN_SIGNING_KEY",
			mustNotLeak: "changeme",
		},
		{
			name:    "missing signing key id",
			env:     map[string]string{"AUTH_TOKEN_SIGNING_KEY_ID": ""},
			wantKey: "AUTH_TOKEN_SIGNING_KEY_ID",
		},
		{
			name:    "default signing key id",
			env:     map[string]string{"AUTH_TOKEN_SIGNING_KEY_ID": defaultSigningKeyID},
			wantKey: "AUTH_TOKEN_SIGNING_KEY_ID",
		},
		{
			name:    "invalid signing key id",
			env:     map[string]string{"AUTH_TOKEN_SIGNING_KEY_ID": "bad kid"},
			wantKey: "AUTH_TOKEN_SIGNING_KEY_ID",
		},
		{
			name:    "conflicting signing key id",
			env:     map[string]string{"AUTH_TOKEN_SIGNING_KEY_ID": "prod-1", "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS": "prod-1:" + strongProdSigningKey2},
			wantKey: "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
		},
		{
			name:        "weak previous key",
			env:         map[string]string{"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS": "old-1:example-previous-key-0123456789abcdef"},
			wantKey:     "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
			mustNotLeak: "example-previous-key",
		},
		{
			name:    "malformed previous key",
			env:     map[string]string{"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS": "old-1"},
			wantKey: "AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
		},
		{
			name:    "ttl out of range",
			env:     map[string]string{"AUTH_TOKEN_TTL_SECONDS": "30"},
			wantKey: "AUTH_TOKEN_TTL_SECONDS",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("APP_ENV", "prod")
			t.Setenv("LOG_LEVEL", "info")
			t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
			setValidProdAuthEnv(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			_, err := Load(Options{})
			if err == nil {
				t.Fatal("Load() succeeded, want production auth gate error")
			}
			if !strings.Contains(err.Error(), tt.wantKey) {
				t.Errorf("error %q does not mention %s", err.Error(), tt.wantKey)
			}
			if tt.mustNotLeak != "" && strings.Contains(err.Error(), tt.mustNotLeak) {
				t.Errorf("error leaked %q: %s", tt.mustNotLeak, err.Error())
			}
		})
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: adversarial
func TestLoad_StagingRequiresExplicitAuthConfiguration(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "staging")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")

	_, err := Load(Options{})
	if err == nil {
		t.Fatal("Load() succeeded in staging without explicit auth config")
	}
	for _, key := range []string{"AUTH_TOKEN_SIGNING_KEY", "AUTH_TOKEN_SIGNING_KEY_ID"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q does not mention %s", err.Error(), key)
		}
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestLoad_ProductionAcceptStrongAuthConfiguration(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "prod")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
	setValidProdAuthEnv(t)

	if _, err := Load(Options{}); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: adversarial
func TestLoad_TrimsAppEnvBeforeProductionDotEnvGate(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	dotEnvFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(dotEnvFile, []byte("LOG_LEVEL=debug\n"), 0o600); err != nil {
		t.Fatalf("write dotenv file: %v", err)
	}
	t.Setenv("APP_ENV", " prod ")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
	setValidProdAuthEnv(t)

	cfg, err := Load(Options{DotEnvFile: dotEnvFile})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("prod env with surrounding whitespace loaded dotenv LOG_LEVEL=%q, want info", cfg.LogLevel)
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: adversarial
func TestLoad_ProductionRejectsLowEntropySigningKeys(t *testing.T) {
	tests := []struct {
		name string
		key  string
	}{
		{name: "single repeated character", key: strings.Repeat("a", 40)},
		{name: "numeric sequence", key: strings.Repeat("0123456789", 4)},
		{name: "short repeated pattern", key: strings.Repeat("ab", 20)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("APP_ENV", "prod")
			t.Setenv("LOG_LEVEL", "info")
			t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
			setValidProdAuthEnv(t)
			t.Setenv("AUTH_TOKEN_SIGNING_KEY", tt.key)
			_, err := Load(Options{})
			if err == nil {
				t.Fatal("Load() succeeded with low-entropy signing key")
			}
			if !strings.Contains(err.Error(), "AUTH_TOKEN_SIGNING_KEY") {
				t.Fatalf("error %q does not mention AUTH_TOKEN_SIGNING_KEY", err.Error())
			}
			if strings.Contains(err.Error(), tt.key) {
				t.Fatalf("error leaked signing key: %s", err.Error())
			}
		})
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestLoad_ProductionAcceptsExplicitKeyIDContainingDevPrefix(t *testing.T) {
	for _, kid := range []string{"device-2026", "developer-1"} {
		t.Run(kid, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("APP_ENV", "prod")
			t.Setenv("LOG_LEVEL", "info")
			t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
			setValidProdAuthEnv(t)
			t.Setenv("AUTH_TOKEN_SIGNING_KEY_ID", kid)
			if _, err := Load(Options{}); err != nil {
				t.Fatalf("Load() rejected explicit production kid %q: %v", kid, err)
			}
		})
	}
}
