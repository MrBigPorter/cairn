package identity

import (
	"unicode"
	"unicode/utf8"
)

// Profile is the minimal optional display profile stored on a principal.
type Profile struct {
	DisplayName *string
	AvatarURL   *string
}

// Valid reports whether all optional profile fields satisfy the minimal
// display profile contract.
func (p Profile) Valid() bool {
	if p.DisplayName != nil && !ValidDisplayName(*p.DisplayName) {
		return false
	}
	if p.AvatarURL != nil && !ValidAvatarURL(*p.AvatarURL) {
		return false
	}
	return true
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
