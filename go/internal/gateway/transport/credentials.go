package transport

import (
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
	return jwtLikePattern.MatchString(value)
}
