// Package identity defines the platform identity domain model, ports, and errors.
package identity

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Status is the shared ACTIVE/DISABLED lifecycle status for apps, accounts,
// principals, and participant projections.
type Status string

const (
	StatusActive   Status = "ACTIVE"
	StatusDisabled Status = "DISABLED"
)

// Valid reports whether s is a known lifecycle status.
func (s Status) Valid() bool {
	return s == StatusActive || s == StatusDisabled
}

// Active reports whether s is the enabled lifecycle status.
func (s Status) Active() bool {
	return s == StatusActive
}

// APIKeyStatus is the lifecycle status of an app API key.
type APIKeyStatus string

const (
	APIKeyStatusActive  APIKeyStatus = "ACTIVE"
	APIKeyStatusRevoked APIKeyStatus = "REVOKED"
)

// Valid reports whether s is a known API key status.
func (s APIKeyStatus) Valid() bool {
	return s == APIKeyStatusActive || s == APIKeyStatusRevoked
}

// Active reports whether s is the enabled API key status.
func (s APIKeyStatus) Active() bool {
	return s == APIKeyStatusActive
}

// PrincipalType is the explicit identity type of a principal or participant.
type PrincipalType string

const (
	PrincipalTypeHuman    PrincipalType = "HUMAN"
	PrincipalTypeBot      PrincipalType = "BOT"
	PrincipalTypeAgent    PrincipalType = "AGENT"
	PrincipalTypeOperator PrincipalType = "OPERATOR"
	PrincipalTypeService  PrincipalType = "SERVICE"
)

// Valid reports whether t is a known principal type.
func (t PrincipalType) Valid() bool {
	switch t {
	case PrincipalTypeHuman, PrincipalTypeBot, PrincipalTypeAgent, PrincipalTypeOperator, PrincipalTypeService:
		return true
	default:
		return false
	}
}

// ScopeIM is the IM capability domain scope in B1.
const ScopeIM = "im"

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	scopePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// ValidSlug reports whether value is a normalized lowercase provider, issuer,
// or app code slug.
func ValidSlug(value string) bool {
	return slugPattern.MatchString(value)
}

// ValidScope reports whether scope has valid capability-domain syntax.
func ValidScope(scope string) bool {
	return scopePattern.MatchString(scope)
}

// ValidSubject reports whether subject satisfies the external identity
// contract: 1-255 characters, no edge whitespace, and no control characters.
// Case is preserved.
func ValidSubject(subject string) bool {
	if subject == "" || utf8.RuneCountInString(subject) > 255 {
		return false
	}
	if strings.TrimSpace(subject) != subject {
		return false
	}
	return !containsControl(subject)
}

// ValidDisplayName reports whether name satisfies the minimal profile contract.
func ValidDisplayName(name string) bool {
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return false
	}
	return !containsControl(name)
}

// ValidAvatarURL reports whether url satisfies the minimal profile contract.
func ValidAvatarURL(url string) bool {
	if url == "" || utf8.RuneCountInString(url) > 2048 {
		return false
	}
	return !containsControl(url)
}

func containsControl(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
