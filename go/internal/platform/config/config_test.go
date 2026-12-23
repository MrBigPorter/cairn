package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const devDatabaseURL = "postgres://cairn_runtime:cairn_dev_password@127.0.0.1:5432/cairn_gateway?sslmode=disable"

var configEnvKeys = []string{
	"APP_ENV",
	"SERVICE_NAME",
	"VERSION",
	"LOG_LEVEL",
	"GATEWAY_HTTP_ADDR",
	"GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_READ_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_MAX_BODY_BYTES",
	"GATEWAY_HTTP_RATE_LIMIT_RPS",
	"GATEWAY_HTTP_RATE_LIMIT_BURST",
	"GATEWAY_CORS_ALLOWED_ORIGINS",
	"GATEWAY_READINESS_TIMEOUT_SECONDS",
	"GATEWAY_DATABASE_URL",
	"GATEWAY_MIGRATION_DATABASE_URL",
	"GATEWAY_DB_CONNECT_TIMEOUT_SECONDS",
	"GATEWAY_DB_MAX_CONNS",
	"GATEWAY_DB_MIN_CONNS",
	"GATEWAY_DB_CONN_MAX_LIFETIME_SECONDS",
	"GATEWAY_DB_STATEMENT_TIMEOUT_MILLISECONDS",
	"GATEWAY_DB_LOCK_TIMEOUT_MILLISECONDS",
	"GATEWAY_DB_IDLE_TRANSACTION_TIMEOUT_MILLISECONDS",
	"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS",
	"AUTH_TOKEN_SIGNING_KEY",
	"AUTH_TOKEN_SIGNING_KEY_ID",
	"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
	"AUTH_TOKEN_TTL_SECONDS",
	"AUTH_MOCK_IDENTITY_ENABLED",
	"AGENT_BASE_URL",
	"TOOL_SERVICE_BASE_URL",
	"RAG_SERVICE_BASE_URL",
	"LLM_API_KEY",
	"AGENT_HTTP_ADDR",
}

func clearConfigEnv(t *testing.T) {
	t.Helper()
	type previous struct {
		value string
		set   bool
	}
	saved := make(map[string]previous, len(configEnvKeys))
	for _, key := range configEnvKeys {
		value, ok := os.LookupEnv(key)
		saved[key] = previous{value: value, set: ok}
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}
	t.Cleanup(func() {
		for key, state := range saved {
			if state.set {
				_ = os.Setenv(key, state.value)
				continue
			}
			_ = os.Unsetenv(key)
		}
	})
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoad_Defaults(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.AppEnv != "dev" || cfg.ServiceName != "gateway" || cfg.Version != "0.1.0" || cfg.LogLevel != "info" {
		t.Fatalf("unexpected common config: %+v", cfg)
	}
	if cfg.HTTP.Addr != ":8080" {
		t.Fatalf("HTTP.Addr = %q, want :8080", cfg.HTTP.Addr)
	}
	if cfg.HTTP.ReadHeaderTimeout != 5*time.Second ||
		cfg.HTTP.ReadTimeout != 10*time.Second ||
		cfg.HTTP.WriteTimeout != 10*time.Second ||
		cfg.HTTP.IdleTimeout != 30*time.Second ||
		cfg.HTTP.RequestTimeout != 5*time.Second ||
		cfg.HTTP.MaxBodyBytes != 1048576 ||
		cfg.HTTP.RateLimitRPS != 10 ||
		cfg.HTTP.RateLimitBurst != 20 ||
		len(cfg.HTTP.CORSAllowedOrigins) != 0 ||
		cfg.ReadinessTimeout != 2*time.Second ||
		cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected timeout defaults: %+v", cfg)
	}
	if cfg.Database.URL != devDatabaseURL {
		t.Fatalf("Database.URL = %q, want %q", cfg.Database.URL, devDatabaseURL)
	}
	if cfg.Database.ConnectTimeout != 5*time.Second ||
		cfg.Database.MaxConns != 10 ||
		cfg.Database.MinConns != 1 ||
		cfg.Database.ConnMaxLifetime != 300*time.Second ||
		cfg.Database.StatementTimeout != 5*time.Second ||
		cfg.Database.LockTimeout != 2*time.Second ||
		cfg.Database.IdleTransactionTimeout != 10*time.Second {
		t.Fatalf("unexpected database defaults: %+v", cfg.Database)
	}
	if cfg.LogFormat() != "text" {
		t.Fatalf("LogFormat() = %q, want text", cfg.LogFormat())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestLoad_AggregatesConfigurationErrors(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "dev")
	t.Setenv("LOG_LEVEL", "verbose")
	t.Setenv("GATEWAY_DATABASE_URL", "")
	t.Setenv("GATEWAY_SHUTDOWN_TIMEOUT_SECONDS", "not-a-number")
	t.Setenv("GATEWAY_DB_MAX_CONNS", "0")
	t.Setenv("GATEWAY_DB_MIN_CONNS", "2")

	cfg, err := Load(Options{})
	if err == nil {
		t.Fatalf("Load() succeeded with invalid configuration: %+v", cfg)
	}
	message := err.Error()
	for _, key := range []string{"LOG_LEVEL", "GATEWAY_DATABASE_URL", "GATEWAY_SHUTDOWN_TIMEOUT_SECONDS", "GATEWAY_DB_MAX_CONNS", "GATEWAY_DB_MIN_CONNS"} {
		if !strings.Contains(message, key) {
			t.Errorf("error %q does not mention %s", message, key)
		}
	}
	for _, secret := range []string{"cairn_dev_password", "postgres://"} {
		if strings.Contains(message, secret) {
			t.Errorf("error leaked sensitive value %q: %s", secret, message)
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoad_IgnoresFutureAIProfileVariables(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("AGENT_BASE_URL", "://not-a-valid-url")
	t.Setenv("TOOL_SERVICE_BASE_URL", "")
	t.Setenv("RAG_SERVICE_BASE_URL", "")
	t.Setenv("LLM_API_KEY", "TEST_SECRET_MARKER_LLM_KEY")

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	for _, secret := range cfg.SecretValues() {
		if strings.Contains(secret, "TEST_SECRET_MARKER_LLM_KEY") {
			t.Fatalf("AI secret was read into gateway config")
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoad_GatewayDoesNotReadMigrationDatabaseURL(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("GATEWAY_MIGRATION_DATABASE_URL", "")

	if _, err := Load(Options{}); err != nil {
		t.Fatalf("Load() must not require GATEWAY_MIGRATION_DATABASE_URL: %v", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoad_LayerPrecedence(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config.yaml")
	dotEnvFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(configFile, []byte(strings.Join([]string{
		"APP_ENV: dev",
		"SERVICE_NAME: from-file",
		"GATEWAY_HTTP_ADDR: \":18080\"",
		"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS: 9",
		"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS: 9",
	}, "\n")), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	if err := os.WriteFile(dotEnvFile, []byte(strings.Join([]string{
		"GATEWAY_HTTP_ADDR=:18081",
		"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS=11",
		"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS=11",
		"LOG_LEVEL=warn",
	}, "\n")), 0o600); err != nil {
		t.Fatalf("write dotenv file: %v", err)
	}
	t.Setenv("GATEWAY_HTTP_ADDR", ":18082")
	t.Setenv("LOG_LEVEL", "error")

	cfg, err := Load(Options{ConfigFile: configFile, DotEnvFile: dotEnvFile})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.ServiceName != "from-file" {
		t.Errorf("ServiceName = %q, want config-file value", cfg.ServiceName)
	}
	if cfg.HTTP.WriteTimeout != 11*time.Second || cfg.ShutdownTimeout != 11*time.Second {
		t.Errorf("dotenv did not override config file: %+v", cfg)
	}
	if cfg.HTTP.Addr != ":18082" || cfg.LogLevel != "error" {
		t.Errorf("process env did not override dotenv: addr=%q level=%q", cfg.HTTP.Addr, cfg.LogLevel)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoad_BundledGatewayConfigFile(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "prod")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
	setValidProdAuthEnv(t)
	if err := os.Unsetenv("AUTH_TOKEN_TTL_SECONDS"); err != nil {
		t.Fatalf("unset AUTH_TOKEN_TTL_SECONDS: %v", err)
	}

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	configFile := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "deploy", "docker", "gateway.yaml")
	content, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatalf("read bundled gateway config: %v", err)
	}
	for _, forbidden := range []string{
		"GATEWAY_DATABASE_URL:",
		"GATEWAY_MIGRATION_DATABASE_URL:",
		"AUTH_TOKEN_SIGNING_KEY:",
		"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS:",
		"POSTGRES_PASSWORD:",
		"POSTGRES_RUNTIME_PASSWORD:",
	} {
		if strings.Contains(string(content), forbidden) {
			t.Errorf("bundled gateway config must not contain secret key %q", forbidden)
		}
	}

	cfg, err := Load(Options{ConfigFile: configFile})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTP.Addr != ":8080" ||
		cfg.HTTP.ReadHeaderTimeout != 5*time.Second ||
		cfg.HTTP.ReadTimeout != 10*time.Second ||
		cfg.HTTP.WriteTimeout != 10*time.Second ||
		cfg.HTTP.IdleTimeout != 30*time.Second ||
		cfg.HTTP.RequestTimeout != 5*time.Second ||
		cfg.HTTP.MaxBodyBytes != 1048576 ||
		cfg.HTTP.RateLimitRPS != 10 ||
		cfg.HTTP.RateLimitBurst != 20 ||
		cfg.ReadinessTimeout != 2*time.Second ||
		cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected HTTP config from bundled gateway.yaml: %+v", cfg.HTTP)
	}
	if cfg.Database.ConnectTimeout != 5*time.Second ||
		cfg.Database.MaxConns != 10 ||
		cfg.Database.MinConns != 1 ||
		cfg.Database.ConnMaxLifetime != 300*time.Second ||
		cfg.Database.StatementTimeout != 5*time.Second ||
		cfg.Database.LockTimeout != 2*time.Second ||
		cfg.Database.IdleTransactionTimeout != 10*time.Second {
		t.Fatalf("unexpected database config from bundled gateway.yaml: %+v", cfg.Database)
	}
	if cfg.Auth.TokenTTL != 900*time.Second {
		t.Fatalf("Auth.TokenTTL = %v, want 900s from bundled gateway.yaml", cfg.Auth.TokenTTL)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestLoad_ProductionSkipsDotEnvLayer(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	dotEnvFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(dotEnvFile, []byte("LOG_LEVEL=debug\nGATEWAY_DATABASE_URL=postgres://cairn_runtime:weak@127.0.0.1:5432/cairn_gateway\n"), 0o600); err != nil {
		t.Fatalf("write dotenv file: %v", err)
	}
	t.Setenv("APP_ENV", "prod")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
	setValidProdAuthEnv(t)

	cfg, err := Load(Options{DotEnvFile: dotEnvFile})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("prod loaded LOG_LEVEL from dotenv: %q", cfg.LogLevel)
	}
	if cfg.Database.URL != "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require" {
		t.Fatalf("prod loaded database URL from dotenv")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestLoad_ProductionRejectsUnsafeConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantKeys    []string
		mustNotLeak string
	}{
		{
			name: "debug logging",
			env: map[string]string{
				"APP_ENV":              "prod",
				"LOG_LEVEL":            "debug",
				"GATEWAY_DATABASE_URL": "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require",
			},
			wantKeys: []string{"LOG_LEVEL"},
		},
		{
			name: "default dev database password",
			env: map[string]string{
				"APP_ENV":              "prod",
				"LOG_LEVEL":            "info",
				"GATEWAY_DATABASE_URL": devDatabaseURL,
			},
			wantKeys:    []string{"GATEWAY_DATABASE_URL"},
			mustNotLeak: "cairn_dev_password",
		},
		{
			name: "weak database password",
			env: map[string]string{
				"APP_ENV":              "prod",
				"LOG_LEVEL":            "info",
				"GATEWAY_DATABASE_URL": "postgres://cairn_runtime:short@db.internal:5432/cairn_gateway?sslmode=require",
			},
			wantKeys:    []string{"GATEWAY_DATABASE_URL"},
			mustNotLeak: "short",
		},
		{
			name: "missing database url",
			env: map[string]string{
				"APP_ENV":              "prod",
				"LOG_LEVEL":            "info",
				"GATEWAY_DATABASE_URL": "",
			},
			wantKeys: []string{"GATEWAY_DATABASE_URL"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			setValidProdAuthEnv(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			_, err := Load(Options{})
			if err == nil {
				t.Fatal("Load() succeeded, want production safety error")
			}
			for _, key := range tt.wantKeys {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("error %q does not mention %s", err.Error(), key)
				}
			}
			if tt.mustNotLeak != "" && strings.Contains(err.Error(), tt.mustNotLeak) {
				t.Errorf("error leaked %q: %s", tt.mustNotLeak, err.Error())
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoad_ProductionAcceptsStrongConfiguration(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "prod")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("GATEWAY_DATABASE_URL", "postgres://cairn_runtime:StrongProdPassw0rd_2026@db.internal:5432/cairn_gateway?sslmode=require")
	setValidProdAuthEnv(t)

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LogFormat() != "json" {
		t.Fatalf("prod LogFormat() = %q, want json", cfg.LogFormat())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestLoad_RejectsInvalidDatabaseURLWithoutLeakingValue(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "empty", url: ""},
		{name: "wrong scheme", url: "mysql://cairn_runtime:TEST_SECRET_MARKER@127.0.0.1:3306/cairn_gateway"},
		{name: "missing host", url: "postgres://cairn_runtime:TEST_SECRET_MARKER@/cairn_gateway"},
		{name: "missing database", url: "postgres://cairn_runtime:TEST_SECRET_MARKER@127.0.0.1:5432/"},
		{name: "missing user", url: "postgres://:TEST_SECRET_MARKER@127.0.0.1:5432/cairn_gateway"},
		{name: "missing password", url: "postgres://cairn_runtime@127.0.0.1:5432/cairn_gateway"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("GATEWAY_DATABASE_URL", tt.url)
			_, err := Load(Options{})
			if err == nil {
				t.Fatal("Load() succeeded, want invalid database URL error")
			}
			if !strings.Contains(err.Error(), "GATEWAY_DATABASE_URL") {
				t.Errorf("error does not name key: %v", err)
			}
			if strings.Contains(err.Error(), "TEST_SECRET_MARKER") || strings.Contains(err.Error(), "postgres://") {
				t.Errorf("error leaked DSN: %v", err)
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestLoad_EnforcesTimeoutAndPoolInvariants(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		wantKeys []string
	}{
		{
			name: "shutdown shorter than write timeout",
			env: map[string]string{
				"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS": "10",
				"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS":   "5",
			},
			wantKeys: []string{"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS", "GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS"},
		},
		{
			name: "readiness longer than write timeout",
			env: map[string]string{
				"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS": "3",
				"GATEWAY_READINESS_TIMEOUT_SECONDS":  "4",
				"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS":   "10",
			},
			wantKeys: []string{"GATEWAY_READINESS_TIMEOUT_SECONDS", "GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS"},
		},
		{
			name: "negative timeout and zero idle",
			env: map[string]string{
				"GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS": "-1",
				"GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS":        "0",
			},
			wantKeys: []string{"GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS", "GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS"},
		},
		{
			name: "min connections greater than max",
			env: map[string]string{
				"GATEWAY_DB_MAX_CONNS": "2",
				"GATEWAY_DB_MIN_CONNS": "3",
			},
			wantKeys: []string{"GATEWAY_DB_MIN_CONNS", "GATEWAY_DB_MAX_CONNS"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			setValidProdAuthEnv(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			_, err := Load(Options{})
			if err == nil {
				t.Fatal("Load() succeeded, want invariant error")
			}
			for _, key := range tt.wantKeys {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("error %q does not mention %s", err.Error(), key)
				}
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestLoad_ValidatesMiddlewareBudgetRateLimitAndCORS(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		wantKeys []string
	}{
		{
			name:     "zero request timeout",
			env:      map[string]string{"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS": "0"},
			wantKeys: []string{"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS"},
		},
		{
			name: "request timeout exceeds write timeout",
			env: map[string]string{
				"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS": "6",
				"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS":   "5",
				"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS":     "10",
			},
			wantKeys: []string{"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS", "GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS"},
		},
		{
			name:     "zero body limit",
			env:      map[string]string{"GATEWAY_HTTP_MAX_BODY_BYTES": "0"},
			wantKeys: []string{"GATEWAY_HTTP_MAX_BODY_BYTES"},
		},
		{
			name:     "non-integer body limit",
			env:      map[string]string{"GATEWAY_HTTP_MAX_BODY_BYTES": "1MB"},
			wantKeys: []string{"GATEWAY_HTTP_MAX_BODY_BYTES"},
		},
		{
			name:     "zero rate limit rps",
			env:      map[string]string{"GATEWAY_HTTP_RATE_LIMIT_RPS": "0"},
			wantKeys: []string{"GATEWAY_HTTP_RATE_LIMIT_RPS"},
		},
		{
			name:     "negative rate limit rps",
			env:      map[string]string{"GATEWAY_HTTP_RATE_LIMIT_RPS": "-1"},
			wantKeys: []string{"GATEWAY_HTTP_RATE_LIMIT_RPS"},
		},
		{
			name:     "non-numeric rate limit rps",
			env:      map[string]string{"GATEWAY_HTTP_RATE_LIMIT_RPS": "fast"},
			wantKeys: []string{"GATEWAY_HTTP_RATE_LIMIT_RPS"},
		},
		{
			name:     "zero rate limit burst",
			env:      map[string]string{"GATEWAY_HTTP_RATE_LIMIT_BURST": "0"},
			wantKeys: []string{"GATEWAY_HTTP_RATE_LIMIT_BURST"},
		},
		{
			name:     "non-integer burst",
			env:      map[string]string{"GATEWAY_HTTP_RATE_LIMIT_BURST": "many"},
			wantKeys: []string{"GATEWAY_HTTP_RATE_LIMIT_BURST"},
		},
		{
			name:     "invalid cors wildcard",
			env:      map[string]string{"GATEWAY_CORS_ALLOWED_ORIGINS": "*"},
			wantKeys: []string{"GATEWAY_CORS_ALLOWED_ORIGINS"},
		},
		{
			name:     "invalid cors path",
			env:      map[string]string{"GATEWAY_CORS_ALLOWED_ORIGINS": "https://app.example.com/path"},
			wantKeys: []string{"GATEWAY_CORS_ALLOWED_ORIGINS"},
		},
		{
			name:     "invalid cors trailing slash",
			env:      map[string]string{"GATEWAY_CORS_ALLOWED_ORIGINS": "https://app.example.com/"},
			wantKeys: []string{"GATEWAY_CORS_ALLOWED_ORIGINS"},
		},
		{
			name:     "invalid cors scheme",
			env:      map[string]string{"GATEWAY_CORS_ALLOWED_ORIGINS": "ftp://app.example.com"},
			wantKeys: []string{"GATEWAY_CORS_ALLOWED_ORIGINS"},
		},
		{
			name:     "invalid cors userinfo",
			env:      map[string]string{"GATEWAY_CORS_ALLOWED_ORIGINS": "https://user@app.example.com"},
			wantKeys: []string{"GATEWAY_CORS_ALLOWED_ORIGINS"},
		},
		{
			name:     "one invalid cors origin in list",
			env:      map[string]string{"GATEWAY_CORS_ALLOWED_ORIGINS": "https://app.example.com,not-an-origin"},
			wantKeys: []string{"GATEWAY_CORS_ALLOWED_ORIGINS"},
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
				t.Fatal("Load() succeeded, want validation error")
			}
			for _, key := range tt.wantKeys {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("error %q does not mention %s", err.Error(), key)
				}
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoad_ParsesRateLimitAndCORSOrigins(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS", "3")
	t.Setenv("GATEWAY_HTTP_MAX_BODY_BYTES", "2048")
	t.Setenv("GATEWAY_HTTP_RATE_LIMIT_RPS", "2.5")
	t.Setenv("GATEWAY_HTTP_RATE_LIMIT_BURST", "7")
	t.Setenv("GATEWAY_CORS_ALLOWED_ORIGINS", "https://app.example.com, http://localhost:3000,https://app.example.com")

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTP.RequestTimeout != 3*time.Second ||
		cfg.HTTP.MaxBodyBytes != 2048 ||
		cfg.HTTP.RateLimitRPS != 2.5 ||
		cfg.HTTP.RateLimitBurst != 7 {
		t.Fatalf("unexpected middleware config: %+v", cfg.HTTP)
	}
	wantOrigins := []string{"https://app.example.com", "http://localhost:3000"}
	if len(cfg.HTTP.CORSAllowedOrigins) != len(wantOrigins) {
		t.Fatalf("CORSAllowedOrigins = %v, want %v", cfg.HTTP.CORSAllowedOrigins, wantOrigins)
	}
	for i, want := range wantOrigins {
		if cfg.HTTP.CORSAllowedOrigins[i] != want {
			t.Fatalf("CORSAllowedOrigins = %v, want %v", cfg.HTTP.CORSAllowedOrigins, wantOrigins)
		}
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestLoad_RejectsInvalidHTTPAddress(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("GATEWAY_HTTP_ADDR", "8080")

	_, err := Load(Options{})
	if err == nil || !strings.Contains(err.Error(), "GATEWAY_HTTP_ADDR") {
		t.Fatalf("Load() error = %v, want GATEWAY_HTTP_ADDR validation error", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLoadMigration_DefaultsAndIsolation(t *testing.T) {
	clearConfigEnv(t)
	cfg, err := LoadMigration(Options{})
	if err != nil {
		t.Fatalf("LoadMigration() error = %v", err)
	}
	if !strings.Contains(cfg.DatabaseURL, "cairn_migrator") {
		t.Fatalf("DatabaseURL = %q, want migration role URL", cfg.DatabaseURL)
	}
	if cfg.LogFormat() != "text" {
		t.Fatalf("LogFormat() = %q, want text", cfg.LogFormat())
	}

	t.Setenv("GATEWAY_DATABASE_URL", "")
	t.Setenv("GATEWAY_MIGRATION_DATABASE_URL", "")
	if _, err := LoadMigration(Options{}); err == nil {
		t.Fatal("LoadMigration() succeeded with empty GATEWAY_MIGRATION_DATABASE_URL")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestLoadMigration_ProductionRejectsDefaultPassword(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "prod")
	t.Setenv("GATEWAY_MIGRATION_DATABASE_URL", "postgres://cairn_migrator:cairn_dev_password@db.internal:5432/cairn_gateway?sslmode=require")

	_, err := LoadMigration(Options{})
	if err == nil {
		t.Fatal("LoadMigration() succeeded with default password in prod")
	}
	if strings.Contains(err.Error(), "cairn_dev_password") {
		t.Fatalf("error leaked password: %v", err)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestSecretValues_IncludesDSNAndPassword(t *testing.T) {
	clearConfigEnv(t)
	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	secrets := cfg.SecretValues()
	if !containsString(secrets, devDatabaseURL) || !containsString(secrets, "cairn_dev_password") {
		t.Fatalf("SecretValues() = %v, want DSN and password", secrets)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
