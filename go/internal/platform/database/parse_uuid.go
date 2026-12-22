package database

import "github.com/google/uuid"

// ParseUUID parses value only when it is a canonical hyphenated UUID string.
// The canonical check keeps the validation contract of IsUUID tighter than
// uuid.Parse's accepted non-canonical forms.
func ParseUUID(value string) (uuid.UUID, bool) {
	if !IsUUID(value) {
		return uuid.UUID{}, false
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		return uuid.UUID{}, false
	}
	return parsed, true
}
