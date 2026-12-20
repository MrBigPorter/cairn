// Package config loads and validates typed runtime configuration with
// aggregated fail-fast errors and secret redaction.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/subosito/gotenv"
)

const (
	defaultDatabaseURL = "postgres://cairn_runtime:cairn_dev_password@127.0.0.1:5432/cairn_gateway?sslmode=disable"
	defaultMigrateURL  = "postgres://cairn_migrator:cairn_dev_password@127.0.0.1:5432/cairn_gateway?sslmode=disable"
)

// Options selects optional lower-precedence configuration files. Process
// environment variables always have highest precedence.
type Options struct {
	ConfigFile string
	DotEnvFile string
}

// HTTPConfig holds server listening and timeout settings.
type HTTPConfig struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

// DatabaseConfig holds runtime connection pool and session timeouts.
type DatabaseConfig struct {
	URL                    string
	ConnectTimeout         time.Duration
	MaxConns               int32
	MinConns               int32
	ConnMaxLifetime        time.Duration
	StatementTimeout       time.Duration
	LockTimeout            time.Duration
	IdleTransactionTimeout time.Duration
}

// Config is the validated runtime configuration for the gateway process.
type Config struct {
	AppEnv             string
	ServiceName        string
	Version            string
	LogLevel           string
	HTTP               HTTPConfig
	Database           DatabaseConfig
	ReadinessTimeout   time.Duration
	ShutdownTimeout    time.Duration
	databasePassword   string
	databasePasswordOK bool
}

// MigrationConfig is the validated configuration for the migration process.
type MigrationConfig struct {
	AppEnv             string
	ServiceName        string
	LogLevel           string
	DatabaseURL        string
	databasePassword   string
	databasePasswordOK bool
}

// LogFormat returns text for local development and json otherwise.
func (c Config) LogFormat() string {
	if c.AppEnv == "dev" {
		return "text"
	}
	return "json"
}

// LogFormat returns text for local development and json otherwise.
func (c MigrationConfig) LogFormat() string {
	if c.AppEnv == "dev" {
		return "text"
	}
	return "json"
}

// SecretValues returns configured secret values for log redaction.
func (c Config) SecretValues() []string {
	return secretValues(c.Database.URL, c.databasePassword, c.databasePasswordOK)
}

// SecretValues returns configured secret values for log redaction.
func (c MigrationConfig) SecretValues() []string {
	return secretValues(c.DatabaseURL, c.databasePassword, c.databasePasswordOK)
}

func secretValues(dsn, password string, passwordOK bool) []string {
	values := make([]string, 0, 2)
	if dsn != "" {
		values = append(values, dsn)
	}
	if passwordOK && password != "" {
		values = append(values, password)
	}
	return values
}

type fieldError struct {
	key     string
	problem string
}

func (e fieldError) Error() string {
	return e.key + ": " + e.problem
}

func newFieldError(key, problem string) error {
	return fieldError{key: key, problem: problem}
}

func commonDefaults() map[string]any {
	return map[string]any{
		"APP_ENV":      "dev",
		"SERVICE_NAME": "gateway",
		"VERSION":      "0.1.0",
		"LOG_LEVEL":    "info",
	}
}

var gatewayKeys = []string{
	"APP_ENV",
	"SERVICE_NAME",
	"VERSION",
	"LOG_LEVEL",
	"GATEWAY_HTTP_ADDR",
	"GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_READ_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS",
	"GATEWAY_READINESS_TIMEOUT_SECONDS",
	"GATEWAY_DATABASE_URL",
	"GATEWAY_DB_CONNECT_TIMEOUT_SECONDS",
	"GATEWAY_DB_MAX_CONNS",
	"GATEWAY_DB_MIN_CONNS",
	"GATEWAY_DB_CONN_MAX_LIFETIME_SECONDS",
	"GATEWAY_DB_STATEMENT_TIMEOUT_MILLISECONDS",
	"GATEWAY_DB_LOCK_TIMEOUT_MILLISECONDS",
	"GATEWAY_DB_IDLE_TRANSACTION_TIMEOUT_MILLISECONDS",
	"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS",
}

var migrationKeys = []string{
	"APP_ENV",
	"SERVICE_NAME",
	"LOG_LEVEL",
	"GATEWAY_MIGRATION_DATABASE_URL",
}

func gatewayDefaults() map[string]any {
	defaults := commonDefaults()
	for key, value := range map[string]any{
		"GATEWAY_HTTP_ADDR":                                ":8080",
		"GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS":         5,
		"GATEWAY_HTTP_READ_TIMEOUT_SECONDS":                10,
		"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS":               10,
		"GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS":                30,
		"GATEWAY_READINESS_TIMEOUT_SECONDS":                2,
		"GATEWAY_DATABASE_URL":                             defaultDatabaseURL,
		"GATEWAY_DB_CONNECT_TIMEOUT_SECONDS":               5,
		"GATEWAY_DB_MAX_CONNS":                             10,
		"GATEWAY_DB_MIN_CONNS":                             1,
		"GATEWAY_DB_CONN_MAX_LIFETIME_SECONDS":             300,
		"GATEWAY_DB_STATEMENT_TIMEOUT_MILLISECONDS":        5000,
		"GATEWAY_DB_LOCK_TIMEOUT_MILLISECONDS":             2000,
		"GATEWAY_DB_IDLE_TRANSACTION_TIMEOUT_MILLISECONDS": 10000,
		"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS":                 10,
	} {
		defaults[key] = value
	}
	return defaults
}

func migrationDefaults() map[string]any {
	defaults := commonDefaults()
	defaults["SERVICE_NAME"] = "migrate"
	defaults["GATEWAY_MIGRATION_DATABASE_URL"] = defaultMigrateURL
	return defaults
}

func buildViper(keys []string, defaults map[string]any, opts Options) (*viper.Viper, error) {
	v := viper.New()
	v.AllowEmptyEnv(true)
	for key, value := range defaults {
		v.SetDefault(key, value)
	}
	for _, key := range keys {
		if err := v.BindEnv(key, key); err != nil {
			return nil, fmt.Errorf("bind env %s: %w", key, err)
		}
	}

	combined := map[string]any{}
	if opts.ConfigFile != "" {
		fileViper := viper.New()
		fileViper.SetConfigFile(opts.ConfigFile)
		if err := fileViper.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config file: %w", err)
		}
		for key, value := range fileViper.AllSettings() {
			combined[strings.ToLower(key)] = value
		}
	}

	effectiveAppEnv := "dev"
	if value, ok := combined["app_env"]; ok {
		effectiveAppEnv = fmt.Sprint(value)
	}
	if value, ok := os.LookupEnv("APP_ENV"); ok {
		effectiveAppEnv = value
	}

	if opts.DotEnvFile != "" && effectiveAppEnv != "prod" && effectiveAppEnv != "staging" {
		values, err := gotenv.Read(opts.DotEnvFile)
		if err != nil {
			return nil, fmt.Errorf("read dotenv file: %w", err)
		}
		for key, value := range values {
			combined[strings.ToLower(key)] = value
		}
	}

	if len(combined) > 0 {
		if err := v.MergeConfigMap(combined); err != nil {
			return nil, fmt.Errorf("merge configuration layers: %w", err)
		}
	}
	return v, nil
}

// Load loads and validates the gateway runtime configuration.
func Load(opts Options) (Config, error) {
	v, err := buildViper(gatewayKeys, gatewayDefaults(), opts)
	if err != nil {
		return Config{}, err
	}

	var errs []error
	cfg := Config{
		AppEnv:      strings.TrimSpace(v.GetString("APP_ENV")),
		ServiceName: strings.TrimSpace(v.GetString("SERVICE_NAME")),
		Version:     strings.TrimSpace(v.GetString("VERSION")),
		LogLevel:    strings.ToLower(strings.TrimSpace(v.GetString("LOG_LEVEL"))),
	}

	if !isValidAppEnv(cfg.AppEnv) {
		errs = append(errs, newFieldError("APP_ENV", "must be one of dev, test, staging, prod"))
	}
	if cfg.ServiceName == "" {
		errs = append(errs, newFieldError("SERVICE_NAME", "must not be empty"))
	}
	if cfg.Version == "" {
		errs = append(errs, newFieldError("VERSION", "must not be empty"))
	}
	if !isValidLogLevel(cfg.LogLevel) {
		errs = append(errs, newFieldError("LOG_LEVEL", "must be one of debug, info, warn, error"))
	}

	cfg.HTTP.Addr = strings.TrimSpace(v.GetString("GATEWAY_HTTP_ADDR"))
	if !isValidListenAddr(cfg.HTTP.Addr) {
		errs = append(errs, newFieldError("GATEWAY_HTTP_ADDR", "must be a host:port listen address"))
	}

	readHeader, readHeaderOK := parseIntKey(v, "GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS", &errs)
	readTimeout, readOK := parseIntKey(v, "GATEWAY_HTTP_READ_TIMEOUT_SECONDS", &errs)
	writeTimeout, writeOK := parseIntKey(v, "GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS", &errs)
	idleTimeout, idleOK := parseIntKey(v, "GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS", &errs)
	readiness, readinessOK := parseIntKey(v, "GATEWAY_READINESS_TIMEOUT_SECONDS", &errs)
	shutdown, shutdownOK := parseIntKey(v, "GATEWAY_SHUTDOWN_TIMEOUT_SECONDS", &errs)
	connectTimeout, connectOK := parseIntKey(v, "GATEWAY_DB_CONNECT_TIMEOUT_SECONDS", &errs)
	connLifetime, lifetimeOK := parseIntKey(v, "GATEWAY_DB_CONN_MAX_LIFETIME_SECONDS", &errs)
	statementTimeout, statementOK := parseIntKey(v, "GATEWAY_DB_STATEMENT_TIMEOUT_MILLISECONDS", &errs)
	lockTimeout, lockOK := parseIntKey(v, "GATEWAY_DB_LOCK_TIMEOUT_MILLISECONDS", &errs)
	idleTxTimeout, idleTxOK := parseIntKey(v, "GATEWAY_DB_IDLE_TRANSACTION_TIMEOUT_MILLISECONDS", &errs)

	maxConns, maxOK := parseIntKey(v, "GATEWAY_DB_MAX_CONNS", &errs)
	minConns, minOK := parseIntKey(v, "GATEWAY_DB_MIN_CONNS", &errs)

	cfg.HTTP.ReadHeaderTimeout = time.Duration(readHeader) * time.Second
	cfg.HTTP.ReadTimeout = time.Duration(readTimeout) * time.Second
	cfg.HTTP.WriteTimeout = time.Duration(writeTimeout) * time.Second
	cfg.HTTP.IdleTimeout = time.Duration(idleTimeout) * time.Second
	cfg.ReadinessTimeout = time.Duration(readiness) * time.Second
	cfg.ShutdownTimeout = time.Duration(shutdown) * time.Second
	cfg.Database.ConnectTimeout = time.Duration(connectTimeout) * time.Second
	cfg.Database.ConnMaxLifetime = time.Duration(connLifetime) * time.Second
	cfg.Database.StatementTimeout = time.Duration(statementTimeout) * time.Millisecond
	cfg.Database.LockTimeout = time.Duration(lockTimeout) * time.Millisecond
	cfg.Database.IdleTransactionTimeout = time.Duration(idleTxTimeout) * time.Millisecond
	cfg.Database.MaxConns = int32(maxConns)
	cfg.Database.MinConns = int32(minConns)

	positiveDurations := []struct {
		key string
		ok  bool
		val int
	}{
		{"GATEWAY_HTTP_READ_HEADER_TIMEOUT_SECONDS", readHeaderOK, readHeader},
		{"GATEWAY_HTTP_READ_TIMEOUT_SECONDS", readOK, readTimeout},
		{"GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS", writeOK, writeTimeout},
		{"GATEWAY_HTTP_IDLE_TIMEOUT_SECONDS", idleOK, idleTimeout},
		{"GATEWAY_READINESS_TIMEOUT_SECONDS", readinessOK, readiness},
		{"GATEWAY_SHUTDOWN_TIMEOUT_SECONDS", shutdownOK, shutdown},
		{"GATEWAY_DB_CONNECT_TIMEOUT_SECONDS", connectOK, connectTimeout},
		{"GATEWAY_DB_CONN_MAX_LIFETIME_SECONDS", lifetimeOK, connLifetime},
		{"GATEWAY_DB_STATEMENT_TIMEOUT_MILLISECONDS", statementOK, statementTimeout},
		{"GATEWAY_DB_LOCK_TIMEOUT_MILLISECONDS", lockOK, lockTimeout},
		{"GATEWAY_DB_IDLE_TRANSACTION_TIMEOUT_MILLISECONDS", idleTxOK, idleTxTimeout},
	}
	for _, item := range positiveDurations {
		if item.ok && item.val <= 0 {
			errs = append(errs, newFieldError(item.key, "must be greater than zero"))
		}
	}
	if maxOK && maxConns <= 0 {
		errs = append(errs, newFieldError("GATEWAY_DB_MAX_CONNS", "must be greater than zero"))
	}
	if minOK && minConns < 1 {
		errs = append(errs, newFieldError("GATEWAY_DB_MIN_CONNS", "must be at least 1"))
	}
	if writeOK && shutdownOK && shutdown > 0 && writeTimeout > 0 && shutdown < writeTimeout {
		errs = append(errs, newFieldError("GATEWAY_SHUTDOWN_TIMEOUT_SECONDS", "must be greater than or equal to GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS"))
		errs = append(errs, newFieldError("GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS", "must be less than or equal to GATEWAY_SHUTDOWN_TIMEOUT_SECONDS"))
	}
	if writeOK && readinessOK && writeTimeout > 0 && readiness > 0 && readiness > writeTimeout {
		errs = append(errs, newFieldError("GATEWAY_READINESS_TIMEOUT_SECONDS", "must be less than or equal to GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS"))
		errs = append(errs, newFieldError("GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS", "must be greater than or equal to GATEWAY_READINESS_TIMEOUT_SECONDS"))
	}
	if maxOK && minOK {
		if minConns > maxConns {
			errs = append(errs, newFieldError("GATEWAY_DB_MIN_CONNS", "must be less than or equal to GATEWAY_DB_MAX_CONNS"))
			errs = append(errs, newFieldError("GATEWAY_DB_MAX_CONNS", "must be greater than or equal to GATEWAY_DB_MIN_CONNS"))
		}
	}

	cfg.Database.URL = strings.TrimSpace(v.GetString("GATEWAY_DATABASE_URL"))
	password, passwordOK, urlErr := validateDatabaseURL("GATEWAY_DATABASE_URL", cfg.Database.URL)
	if urlErr != nil {
		errs = append(errs, urlErr)
	} else {
		cfg.databasePassword = password
		cfg.databasePasswordOK = passwordOK
		if cfg.AppEnv == "prod" {
			if isWeakPassword(password) {
				errs = append(errs, newFieldError("GATEWAY_DATABASE_URL", "must use a strong non-default password in prod"))
			}
		}
	}
	if cfg.AppEnv == "prod" && cfg.LogLevel == "debug" {
		errs = append(errs, newFieldError("LOG_LEVEL", "debug is not allowed in prod"))
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

// LoadMigration loads and validates the migration process configuration.
func LoadMigration(opts Options) (MigrationConfig, error) {
	v, err := buildViper(migrationKeys, migrationDefaults(), opts)
	if err != nil {
		return MigrationConfig{}, err
	}
	var errs []error
	cfg := MigrationConfig{
		AppEnv:      strings.TrimSpace(v.GetString("APP_ENV")),
		ServiceName: strings.TrimSpace(v.GetString("SERVICE_NAME")),
		LogLevel:    strings.ToLower(strings.TrimSpace(v.GetString("LOG_LEVEL"))),
		DatabaseURL: strings.TrimSpace(v.GetString("GATEWAY_MIGRATION_DATABASE_URL")),
	}
	if !isValidAppEnv(cfg.AppEnv) {
		errs = append(errs, newFieldError("APP_ENV", "must be one of dev, test, staging, prod"))
	}
	if cfg.ServiceName == "" {
		errs = append(errs, newFieldError("SERVICE_NAME", "must not be empty"))
	}
	if !isValidLogLevel(cfg.LogLevel) {
		errs = append(errs, newFieldError("LOG_LEVEL", "must be one of debug, info, warn, error"))
	}
	password, passwordOK, urlErr := validateDatabaseURL("GATEWAY_MIGRATION_DATABASE_URL", cfg.DatabaseURL)
	if urlErr != nil {
		errs = append(errs, urlErr)
	} else {
		cfg.databasePassword = password
		cfg.databasePasswordOK = passwordOK
		if cfg.AppEnv == "prod" && isWeakPassword(password) {
			errs = append(errs, newFieldError("GATEWAY_MIGRATION_DATABASE_URL", "must use a strong non-default password in prod"))
		}
	}
	if cfg.AppEnv == "prod" && cfg.LogLevel == "debug" {
		errs = append(errs, newFieldError("LOG_LEVEL", "debug is not allowed in prod"))
	}
	if len(errs) > 0 {
		return MigrationConfig{}, errors.Join(errs...)
	}
	return cfg, nil
}

func parseIntKey(v *viper.Viper, key string, errs *[]error) (int, bool) {
	raw := strings.TrimSpace(v.GetString(key))
	value, err := strconv.Atoi(raw)
	if err != nil {
		*errs = append(*errs, newFieldError(key, "must be an integer"))
		return 0, false
	}
	return value, true
}

func isValidAppEnv(value string) bool {
	switch value {
	case "dev", "test", "staging", "prod":
		return true
	default:
		return false
	}
}

func isValidLogLevel(value string) bool {
	switch value {
	case "debug", "info", "warn", "error":
		return true
	default:
		return false
	}
}

func isValidListenAddr(addr string) bool {
	if addr == "" {
		return false
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return false
	}
	return true
}

func validateDatabaseURL(key, raw string) (string, bool, error) {
	if raw == "" {
		return "", false, newFieldError(key, "must not be empty")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false, newFieldError(key, "must be a valid PostgreSQL connection URL with user, password, host, and database")
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return "", false, newFieldError(key, "must be a valid PostgreSQL connection URL with user, password, host, and database")
	}
	if parsed.User == nil || parsed.User.Username() == "" {
		return "", false, newFieldError(key, "must be a valid PostgreSQL connection URL with user, password, host, and database")
	}
	password, hasPassword := parsed.User.Password()
	if !hasPassword || password == "" {
		return "", false, newFieldError(key, "must be a valid PostgreSQL connection URL with user, password, host, and database")
	}
	if parsed.Hostname() == "" {
		return "", false, newFieldError(key, "must be a valid PostgreSQL connection URL with user, password, host, and database")
	}
	if strings.Trim(strings.TrimPrefix(parsed.Path, "/"), "/") == "" {
		return "", false, newFieldError(key, "must be a valid PostgreSQL connection URL with user, password, host, and database")
	}
	return password, true, nil
}

func isWeakPassword(password string) bool {
	if len(password) < 12 {
		return true
	}
	switch strings.ToLower(password) {
	case "cairn_dev_password", "password", "postgres", "changeme", "123456", "cairn", "secret":
		return true
	default:
		return false
	}
}
