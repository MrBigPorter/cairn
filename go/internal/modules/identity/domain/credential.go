package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
)

const apiKeyTokenPrefix = "cairn_ak_"

var (
	apiKeyPrefixPattern = regexp.MustCompile(`^[a-z0-9]{4,32}$`)
	apiKeySecretPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)
)

// ParseAPIKey validates the cairn_ak_<prefix>_<secret> format and returns the
// lookup prefix. It never logs or returns the secret portion.
func ParseAPIKey(raw string) (string, bool) {
	if !strings.HasPrefix(raw, apiKeyTokenPrefix) {
		return "", false
	}
	remainder := strings.TrimPrefix(raw, apiKeyTokenPrefix)
	separator := strings.IndexByte(remainder, '_')
	if separator <= 0 || separator >= len(remainder)-1 {
		return "", false
	}
	keyPrefix := remainder[:separator]
	secret := remainder[separator+1:]
	if !apiKeyPrefixPattern.MatchString(keyPrefix) || !apiKeySecretPattern.MatchString(secret) {
		return "", false
	}
	return keyPrefix, true
}

// APIKeyMaterial is freshly generated API key material. Raw is returned to the
// caller exactly once and must never be persisted or logged.
type APIKeyMaterial struct {
	Raw    string
	Prefix string
	Hash   []byte
}

// GenerateAPIKeyMaterial creates a high-entropy key in the
// cairn_ak_<prefix>_<secret> format: a 64-bit lowercase base32 prefix for
// lookup and a 256-bit base64url secret.
func GenerateAPIKeyMaterial() (APIKeyMaterial, error) {
	prefixBytes := make([]byte, 8)
	if _, err := rand.Read(prefixBytes); err != nil {
		return APIKeyMaterial{}, fmt.Errorf("identity: generate api key prefix: %w", err)
	}
	prefix := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(prefixBytes))
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return APIKeyMaterial{}, fmt.Errorf("identity: generate api key secret: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	raw := apiKeyTokenPrefix + prefix + "_" + secret
	return APIKeyMaterial{Raw: raw, Prefix: prefix, Hash: HashAPIKey(raw)}, nil
}

// HashAPIKey returns the SHA-256 digest stored for a raw API key.
func HashAPIKey(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// APIKeyMatchesHash compares the stored SHA-256 hash with the raw key in
// constant time. Malformed stored hashes never match.
func APIKeyMatchesHash(key APIKey, raw string) bool {
	if len(key.KeyHash) != sha256.Size {
		return false
	}
	computed := HashAPIKey(raw)
	return subtle.ConstantTimeCompare(key.KeyHash, computed) == 1
}
