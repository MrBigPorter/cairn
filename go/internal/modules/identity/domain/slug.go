package identity

import "regexp"

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ValidSlug reports whether value is a normalized lowercase provider, issuer,
// or app code slug.
func ValidSlug(value string) bool {
	return slugPattern.MatchString(value)
}
