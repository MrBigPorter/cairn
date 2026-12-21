package transport

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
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
