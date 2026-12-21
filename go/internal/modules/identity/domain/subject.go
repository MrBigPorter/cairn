package identity

import (
	"strings"
	"unicode/utf8"
)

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
