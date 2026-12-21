package identity

import "regexp"

// ScopeIM is the IM capability domain scope in B1.
const ScopeIM = "im"

var scopePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// ValidScope reports whether scope has valid capability-domain syntax.
func ValidScope(scope string) bool {
	return scopePattern.MatchString(scope)
}
