package handler

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
)

var (
	credentialQueryKeys = map[string]struct{}{
		"api_key":       {},
		"apikey":        {},
		"api-key":       {},
		"x_api_key":     {},
		"x-api-key":     {},
		"access_token":  {},
		"access-token":  {},
		"accesstoken":   {},
		"id_token":      {},
		"refresh_token": {},
		"token":         {},
		"authorization": {},
		"auth":          {},
		"bearer":        {},
		"credential":    {},
		"credentials":   {},
		"key":           {},
		"secret":        {},
		"signature":     {},
		"sig":           {},
	}
	jwtLikePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
)

// HasQueryCredential reports whether the URL carries credentials in query
// parameters, either by a credential-like key or a credential-like value.
// Credentials are never read from query parameters.
func HasQueryCredential(u *url.URL) bool {
	if u == nil {
		return false
	}
	if strings.Contains(u.RawQuery, "cairn_ak_") {
		return true
	}
	for key, values := range u.Query() {
		if _, ok := credentialQueryKeys[strings.ToLower(key)]; ok {
			return true
		}
		for _, value := range values {
			if looksLikeCredential(value) {
				return true
			}
		}
	}
	return false
}

func looksLikeCredential(value string) bool {
	if strings.HasPrefix(value, "cairn_ak_") {
		return true
	}
	if strings.HasPrefix(strings.ToLower(value), "bearer ") {
		return true
	}
	if !jwtLikePattern.MatchString(value) {
		return false
	}
	// Only treat three dot-separated segments as a token when the first
	// segment is a JWT header; ordinary dotted values such as versions or
	// dates must not be rejected as credentials.
	headerSegment, _, _ := strings.Cut(value, ".")
	rawHeader, err := base64.RawURLEncoding.DecodeString(headerSegment)
	if err != nil {
		return false
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(rawHeader, &header); err != nil {
		return false
	}
	return header.Alg != "" || header.Typ == "JWT"
}

func extractAPIKey(r *http.Request) (string, error) {
	if HasQueryCredential(r.URL) {
		return "", fmt.Errorf("%w: credentials are not accepted in query", identitydomain.ErrInvalidCredential)
	}
	if len(r.Header.Values("Authorization")) > 0 {
		return "", fmt.Errorf("%w: Authorization header is not accepted for token exchange", identitydomain.ErrInvalidCredential)
	}
	values := r.Header.Values("X-API-Key")
	if len(values) != 1 || values[0] == "" {
		return "", fmt.Errorf("%w: X-API-Key header is required", identitydomain.ErrInvalidCredential)
	}
	return values[0], nil
}

func extractBearerToken(r *http.Request) (string, error) {
	if HasQueryCredential(r.URL) {
		return "", fmt.Errorf("%w: credentials are not accepted in query", identitydomain.ErrInvalidCredential)
	}
	if len(r.Header.Values("X-API-Key")) > 0 {
		return "", fmt.Errorf("%w: X-API-Key is not accepted for protected routes", identitydomain.ErrInvalidCredential)
	}
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", fmt.Errorf("%w: Authorization bearer credential is required", identitydomain.ErrInvalidCredential)
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", fmt.Errorf("%w: malformed Authorization bearer credential", identitydomain.ErrInvalidCredential)
	}
	return token, nil
}
