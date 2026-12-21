package im

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Fixed B2 limits and defaults live in the domain rather than runtime
// configuration so behavior cannot drift between deployments.

// Conversation limits.
const (
	MaxInitialMembers              = 50
	MaxConversationNameLength      = 128
	MaxExternalReferenceTypeLength = 64
	MaxExternalReferenceIDLength   = 255
)

// Conversation pagination defaults and bounds.
const (
	MinConversationListLimit     = 1
	DefaultConversationListLimit = 20
	MaxConversationListLimit     = 100
)

// ConversationType is the string type of an IM conversation.
type ConversationType string

const (
	ConversationTypeDirect   ConversationType = "DIRECT"
	ConversationTypeGroup    ConversationType = "GROUP"
	ConversationTypeSupport  ConversationType = "SUPPORT"
	ConversationTypeBusiness ConversationType = "BUSINESS"
)

// Valid reports whether t is a known conversation type.
func (t ConversationType) Valid() bool {
	switch t {
	case ConversationTypeDirect, ConversationTypeGroup, ConversationTypeSupport, ConversationTypeBusiness:
		return true
	default:
		return false
	}
}

// AllowsGeneralCreation reports whether t may be created through the general
// conversation creation path. DIRECT has a dedicated get-or-create path.
func (t ConversationType) AllowsGeneralCreation() bool {
	switch t {
	case ConversationTypeGroup, ConversationTypeSupport, ConversationTypeBusiness:
		return true
	default:
		return false
	}
}

// AllowsExternalReference reports whether t must carry an external reference.
func (t ConversationType) AllowsExternalReference() bool {
	return t == ConversationTypeBusiness
}

// ConversationStatus is the lifecycle status of an IM conversation.
type ConversationStatus string

const (
	ConversationStatusActive   ConversationStatus = "ACTIVE"
	ConversationStatusArchived ConversationStatus = "ARCHIVED"
)

// Valid reports whether s is a known conversation status.
func (s ConversationStatus) Valid() bool {
	return s == ConversationStatusActive || s == ConversationStatusArchived
}

// Active reports whether s is the enabled conversation status.
func (s ConversationStatus) Active() bool {
	return s == ConversationStatusActive
}

// ExternalReference is the generic external namespace pair carried only by
// BUSINESS conversations. It intentionally avoids business-specific fields.
type ExternalReference struct {
	Type string
	ID   string
}

// Valid reports whether both parts of the external reference satisfy the
// trimmed, control-free, rune-length contract.
func (r ExternalReference) Valid() bool {
	return validTrimmedText(r.Type, MaxExternalReferenceTypeLength) &&
		validTrimmedText(r.ID, MaxExternalReferenceIDLength)
}

// Conversation is an IM conversation without snapshots, unread counters, or
// business-specific attributes.
type Conversation struct {
	ID                     string
	AppID                  string
	Type                   ConversationType
	Status                 ConversationStatus
	Name                   *string
	ExternalRef            *ExternalReference
	DirectAParticipantID   *string
	DirectBParticipantID   *string
	IsMuteAll              bool
	CreatedByParticipantID string
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

// Active reports whether the conversation accepts new activity.
func (c Conversation) Active() bool {
	return c.Status.Active()
}

// ValidateConversationExternalReference enforces the pairing and type rule:
// BUSINESS requires a valid external reference and every other type forbids it.
func ValidateConversationExternalReference(conversationType ConversationType, ref *ExternalReference) error {
	if !conversationType.Valid() {
		return ErrInvalidRequest
	}
	if conversationType.AllowsExternalReference() {
		if ref == nil || !ref.Valid() {
			return ErrInvalidRequest
		}
		return nil
	}
	if ref != nil {
		return ErrInvalidRequest
	}
	return nil
}

// ValidConversationName reports whether a conversation name is non-empty,
// trimmed, control-free, and within the rune limit.
func ValidConversationName(name string) bool {
	return validTrimmedText(name, MaxConversationNameLength)
}

func validTrimmedText(value string, maxRunes int) bool {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxRunes {
		return false
	}
	if strings.TrimSpace(value) != value {
		return false
	}
	return !containsControl(value)
}
