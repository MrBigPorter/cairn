// Package config loads and validates typed runtime configuration with
// aggregated fail-fast errors and secret redaction.
package config

import (
	"errors"
	"fmt"
	"math"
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
	defaultDatabaseURL     = "postgres://cairn_runtime:cairn_dev_password@127.0.0.1:5432/cairn_gateway?sslmode=disable"
	defaultMigrateURL      = "postgres://cairn_migrator:cairn_dev_password@127.0.0.1:5432/cairn_gateway?sslmode=disable"
	defaultSigningKey      = "cairn_dev_only_token_signing_key_not_for_production_2026"
	defaultSigningKeyID    = "dev-1"
	minSigningKeyBytes     = 32
	defaultTokenTTLSeconds = 900
	minTokenTTLSeconds     = 60
	maxTokenTTLSeconds     = 3600
)

// Options selects optional lower-precedence configuration files. Process
// environment variables always have highest precedence.
type Options struct {
	ConfigFile string
	DotEnvFile string
}

// HTTPConfig holds server listening and timeout settings.
type HTTPConfig struct {
	Addr               string
	ReadHeaderTimeout  time.Duration
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	RequestTimeout     time.Duration
	MaxBodyBytes       int64
	RateLimitRPS       float64
	RateLimitBurst     int
	CORSAllowedOrigins []string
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

// AuthConfig holds platform-level identity and access token settings.
type AuthConfig struct {
	SigningKey          string
	SigningKeyID        string
	PreviousVerifyKeys  map[string]string
	TokenTTL            time.Duration
	MockIdentityEnabled bool
}

// Config is the validated runtime configuration for the gateway process.
type Config struct {
	AppEnv             string
	ServiceName        string
	Version            string
	LogLevel           string
	HTTP               HTTPConfig
	Database           DatabaseConfig
	Auth               AuthConfig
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
	values := secretValues(c.Database.URL, c.databasePassword, c.databasePasswordOK)
	if c.Auth.SigningKey != "" {
		values = append(values, c.Auth.SigningKey)
	}
	for _, key := range c.Auth.PreviousVerifyKeys {
		if key != "" {
			values = append(values, key)
		}
	}
	return values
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
	"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS",
	"GATEWAY_HTTP_MAX_BODY_BYTES",
	"GATEWAY_HTTP_RATE_LIMIT_RPS",
	"GATEWAY_HTTP_RATE_LIMIT_BURST",
	"GATEWAY_CORS_ALLOWED_ORIGINS",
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
	"AUTH_TOKEN_SIGNING_KEY",
	"AUTH_TOKEN_SIGNING_KEY_ID",
	"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS",
	"AUTH_TOKEN_TTL_SECONDS",
	"AUTH_MOCK_IDENTITY_ENABLED",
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
		"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS":             5,
		"GATEWAY_HTTP_MAX_BODY_BYTES":                      1048576,
		"GATEWAY_HTTP_RATE_LIMIT_RPS":                      10,
		"GATEWAY_HTTP_RATE_LIMIT_BURST":                    20,
		"GATEWAY_CORS_ALLOWED_ORIGINS":                     "",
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
		"AUTH_TOKEN_SIGNING_KEY":                           defaultSigningKey,
		"AUTH_TOKEN_SIGNING_KEY_ID":                        defaultSigningKeyID,
		"AUTH_TOKEN_PREVIOUS_VERIFY_KEYS":                  "",
		"AUTH_TOKEN_TTL_SECONDS":                           defaultTokenTTLSeconds,
		"AUTH_MOCK_IDENTITY_ENABLED":                       false,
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
		effectiveAppEnv = strings.TrimSpace(fmt.Sprint(value))
	}
	if value, ok := os.LookupEnv("APP_ENV"); ok {
		effectiveAppEnv = strings.TrimSpace(value)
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
	cfg.Auth = parseAuthConfig(v)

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
	requestTimeout, requestTimeoutOK := parseIntKey(v, "GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS", &errs)
	maxBodyBytes, maxBodyOK := parseInt64Key(v, "GATEWAY_HTTP_MAX_BODY_BYTES", &errs)
	rateLimitRPS, rateLimitRPSOK := parseFloatKey(v, "GATEWAY_HTTP_RATE_LIMIT_RPS", &errs)
	rateLimitBurst, rateLimitBurstOK := parseIntKey(v, "GATEWAY_HTTP_RATE_LIMIT_BURST", &errs)
	corsOrigins, corsErr := parseCORSOrigins(v.GetString("GATEWAY_CORS_ALLOWED_ORIGINS"))
	if corsErr != nil {
		errs = append(errs, newFieldError("GATEWAY_CORS_ALLOWED_ORIGINS", corsErr.Error()))
	}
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
	cfg.HTTP.RequestTimeout = time.Duration(requestTimeout) * time.Second
	cfg.HTTP.MaxBodyBytes = maxBodyBytes
	cfg.HTTP.RateLimitRPS = rateLimitRPS
	cfg.HTTP.RateLimitBurst = rateLimitBurst
	cfg.HTTP.CORSAllowedOrigins = corsOrigins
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
		{"GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS", requestTimeoutOK, requestTimeout},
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
	if maxBodyOK && maxBodyBytes <= 0 {
		errs = append(errs, newFieldError("GATEWAY_HTTP_MAX_BODY_BYTES", "must be greater than zero"))
	}
	if rateLimitRPSOK && (rateLimitRPS <= 0 || math.IsNaN(rateLimitRPS) || math.IsInf(rateLimitRPS, 0)) {
		errs = append(errs, newFieldError("GATEWAY_HTTP_RATE_LIMIT_RPS", "must be greater than zero"))
	}
	if rateLimitBurstOK && rateLimitBurst <= 0 {
		errs = append(errs, newFieldError("GATEWAY_HTTP_RATE_LIMIT_BURST", "must be greater than zero"))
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
	if writeOK && requestTimeoutOK && writeTimeout > 0 && requestTimeout > 0 && requestTimeout > writeTimeout {
		errs = append(errs, newFieldError("GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS", "must be less than or equal to GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS"))
		errs = append(errs, newFieldError("GATEWAY_HTTP_WRITE_TIMEOUT_SECONDS", "must be greater than or equal to GATEWAY_HTTP_REQUEST_TIMEOUT_SECONDS"))
	}
	if maxOK && minOK {
		if minConns > maxConns {
			errs = append(errs, newFieldError("GATEWAY_DB_MIN_CONNS", "must be less than or equal to GATEWAY_DB_MAX_CONNS"))
			errs = append(errs, newFieldError("GATEWAY_DB_MAX_CONNS", "must be greater than or equal to GATEWAY_DB_MIN_CONNS"))
		}
	}

	authErrs := loadAuthConfig(v, cfg.AppEnv)
	errs = append(errs, authErrs...)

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

func parseInt64Key(v *viper.Viper, key string, errs *[]error) (int64, bool) {
	raw := strings.TrimSpace(v.GetString(key))
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		*errs = append(*errs, newFieldError(key, "must be an integer"))
		return 0, false
	}
	return value, true
}

func parseFloatKey(v *viper.Viper, key string, errs *[]error) (float64, bool) {
	raw := strings.TrimSpace(v.GetString(key))
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		*errs = append(*errs, newFieldError(key, "must be a number"))
		return 0, false
	}
	return value, true
}

func parseCORSOrigins(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	seen := make(map[string]struct{})
	origins := make([]string, 0)
	for _, entry := range strings.Split(raw, ",") {
		origin := strings.TrimSpace(entry)
		if origin == "" || !isValidOrigin(origin) {
			return nil, errors.New("must be a comma-separated list of http(s) origins without paths, userinfo, or wildcards")
		}
		if _, duplicate := seen[origin]; duplicate {
			continue
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	return origins, nil
}

func isValidOrigin(origin string) bool {
	if origin == "*" || strings.ContainsAny(origin, " \t\r\n") {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if parsed.Host == "" || parsed.User != nil || parsed.Opaque != "" ||
		parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.ForceQuery {
		return false
	}
	return true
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

func parseAuthConfig(v *viper.Viper) AuthConfig {
	return AuthConfig{
		SigningKey:          v.GetString("AUTH_TOKEN_SIGNING_KEY"),
		SigningKeyID:        strings.TrimSpace(v.GetString("AUTH_TOKEN_SIGNING_KEY_ID")),
		PreviousVerifyKeys:  parsePreviousVerifyKeys(v.GetString("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS")),
		TokenTTL:            time.Duration(atoiOrDefault(v.GetString("AUTH_TOKEN_TTL_SECONDS"), defaultTokenTTLSeconds)) * time.Second,
		MockIdentityEnabled: parseBoolOrDefault(v.GetString("AUTH_MOCK_IDENTITY_ENABLED"), false),
	}
}

// loadAuthConfig validates parsed auth values and returns aggregated field errors
// that name keys only, never secret values.
func loadAuthConfig(v *viper.Viper, appEnv string) []error {
	var errs []error
	strict := appEnv == "staging" || appEnv == "prod"

	signingKey := v.GetString("AUTH_TOKEN_SIGNING_KEY")
	if err := validateSigningKey("AUTH_TOKEN_SIGNING_KEY", signingKey); err != nil {
		errs = append(errs, err)
	} else if strict && isWeakSigningKey(signingKey) {
		errs = append(errs, newFieldError("AUTH_TOKEN_SIGNING_KEY", "must be a strong explicit key in staging/prod"))
	}

	keyID := strings.TrimSpace(v.GetString("AUTH_TOKEN_SIGNING_KEY_ID"))
	if keyID == "" {
		errs = append(errs, newFieldError("AUTH_TOKEN_SIGNING_KEY_ID", "must not be empty"))
	} else if !isValidSigningKeyID(keyID) {
		errs = append(errs, newFieldError("AUTH_TOKEN_SIGNING_KEY_ID", "must be a normalized identifier"))
	} else if strict && isWeakSigningKeyID(keyID) {
		errs = append(errs, newFieldError("AUTH_TOKEN_SIGNING_KEY_ID", "must be explicit and not a dev/example identifier in staging/prod"))
	}

	rawPrevious := v.GetString("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS")
	if strings.TrimSpace(rawPrevious) != "" {
		previous, err := parsePreviousVerifyKeysStrict(rawPrevious)
		if err != nil {
			errs = append(errs, newFieldError("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS", err.Error()))
		} else {
			if keyID != "" && isValidSigningKeyID(keyID) {
				if _, conflict := previous[keyID]; conflict {
					errs = append(errs, newFieldError("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS", "must not contain a key id that conflicts with AUTH_TOKEN_SIGNING_KEY_ID"))
				}
			}
			if strict {
				for _, key := range previous {
					if isWeakSigningKey(key) {
						errs = append(errs, newFieldError("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS", "must contain only strong explicit keys in staging/prod"))
						break
					}
				}
			}
		}
	}

	ttlRaw := strings.TrimSpace(v.GetString("AUTH_TOKEN_TTL_SECONDS"))
	ttl, err := strconv.Atoi(ttlRaw)
	if err != nil {
		errs = append(errs, newFieldError("AUTH_TOKEN_TTL_SECONDS", "must be an integer"))
	} else if ttl < minTokenTTLSeconds || ttl > maxTokenTTLSeconds {
		errs = append(errs, newFieldError("AUTH_TOKEN_TTL_SECONDS", "must be between 60 and 3600"))
	}

	mockRaw := strings.TrimSpace(v.GetString("AUTH_MOCK_IDENTITY_ENABLED"))
	mock, err := strconv.ParseBool(mockRaw)
	if err != nil {
		errs = append(errs, newFieldError("AUTH_MOCK_IDENTITY_ENABLED", "must be a boolean"))
	} else if strict && mock {
		errs = append(errs, newFieldError("AUTH_MOCK_IDENTITY_ENABLED", "must be false in staging/prod"))
	}
	return errs
}

func validateSigningKey(keyColumn, key string) error {
	if key == "" {
		return newFieldError(keyColumn, "must not be empty")
	}
	if strings.TrimSpace(key) != key {
		return newFieldError(keyColumn, "must not have leading or trailing whitespace")
	}
	if len(key) < minSigningKeyBytes {
		return newFieldError(keyColumn, "must be at least 32 bytes")
	}
	return nil
}

func isValidSigningKeyID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for i, r := range id {
		if i == 0 {
			if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') {
				return false
			}
			continue
		}
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '.' && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

func parsePreviousVerifyKeys(raw string) map[string]string {
	parsed, err := parsePreviousVerifyKeysStrict(raw)
	if err != nil {
		return nil
	}
	return parsed
}

func parsePreviousVerifyKeysStrict(raw string) (map[string]string, error) {
	result := map[string]string{}
	if strings.TrimSpace(raw) == "" {
		return result, nil
	}
	seen := map[string]bool{}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		kid, key, ok := strings.Cut(entry, ":")
		if !ok {
			return nil, errors.New("must be a comma-separated list of kid:key entries")
		}
		kid = strings.TrimSpace(kid)
		if !isValidSigningKeyID(kid) {
			return nil, errors.New("must contain a valid kid for each entry")
		}
		if err := validateSigningKey("AUTH_TOKEN_PREVIOUS_VERIFY_KEYS", key); err != nil {
			return nil, errors.New("must contain a key of at least 32 bytes for each entry")
		}
		if seen[kid] {
			return nil, errors.New("must not contain duplicate kid entries")
		}
		seen[kid] = true
		result[kid] = key
	}
	return result, nil
}

func isWeakSigningKey(key string) bool {
	if key == "" || key == defaultSigningKey {
		return true
	}
	lower := strings.ToLower(key)
	for _, fragment := range []string{"example", "changeme", "change-me", "default", "dev_only", "dev-only", "not_for_production", "cairn_dev"} {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	switch lower {
	case "password", "secret", "postgres", "cairn", "token-signing-key":
		return true
	}
	return isLowEntropyKey(key)
}

// isLowEntropyKey rejects keys that meet the byte-length floor but are built
// from a tiny alphabet, repeated single characters, or digits alone.
func isLowEntropyKey(key string) bool {
	counts := make(map[rune]int)
	runes := []rune(key)
	hasLetter := false
	for _, r := range runes {
		counts[r]++
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			hasLetter = true
		}
	}
	if !hasLetter || len(counts) < 8 {
		return true
	}
	total := float64(len(runes))
	entropy := 0.0
	for _, count := range counts {
		p := float64(count) / total
		entropy -= p * math.Log2(p)
	}
	return entropy < 3.0
}

func isWeakSigningKeyID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if lower == defaultSigningKeyID || lower == "" {
		return true
	}
	for _, fragment := range []string{"example", "changeme", "default", "not_for_production", "not-for-production"} {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	for _, token := range strings.FieldsFunc(lower, func(r rune) bool {
		return r == '-' || r == '_' || r == '.'
	}) {
		switch token {
		case "dev", "development":
			return true
		}
	}
	return false
}

func atoiOrDefault(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}

func parseBoolOrDefault(raw string, fallback bool) bool {
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}
