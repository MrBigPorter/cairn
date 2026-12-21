// Package redaction removes secrets and sensitive values from logs and errors.
package redaction

import (
	"regexp"
	"strings"
)

const marker = "[REDACTED]"

var (
	databaseURLPattern = regexp.MustCompile(`(?i)postgres(?:ql)?://[^\s"']+`)
	bearerPattern      = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	keyValuePattern    = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|token|api_key|apikey|authorization|dsn)\s*=\s*[^\s&,;]+`)
)

// Sanitize removes database URLs, bearer tokens, key/value credentials, and the
// provided secret values from input.
func Sanitize(input string, secrets ...string) string {
	out := databaseURLPattern.ReplaceAllString(input, "postgres://"+marker)
	out = bearerPattern.ReplaceAllString(out, "Bearer "+marker)
	out = keyValuePattern.ReplaceAllString(out, "${1}="+marker)
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		out = strings.ReplaceAll(out, secret, marker)
	}
	return out
}

// IsSensitiveKey reports whether a structured log field name may carry secrets.
func IsSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	// Safe audit identifiers contain "api_key" only as a prefix; they identify
	// the key record without carrying credential material.
	if lower == "api_key_id" {
		return false
	}
	for _, fragment := range []string{
		"password",
		"passwd",
		"secret",
		"token",
		"authorization",
		"credential",
		"api_key",
		"apikey",
		"private_key",
		"dsn",
		"database_url",
	} {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	return false
}
