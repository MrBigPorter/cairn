package im

import "time"

// MemberRole is a participant's role in a conversation.
type MemberRole string

const (
	MemberRoleOwner  MemberRole = "OWNER"
	MemberRoleAdmin  MemberRole = "ADMIN"
	MemberRoleMember MemberRole = "MEMBER"
)

// Valid reports whether r is a known member role.
func (r MemberRole) Valid() bool {
	switch r {
	case MemberRoleOwner, MemberRoleAdmin, MemberRoleMember:
		return true
	default:
		return false
	}
}

// ConversationMember is a participant's membership in one conversation.
type ConversationMember struct {
	ConversationID string
	ParticipantID  string
	AppID          string
	Role           MemberRole
	MutedUntil     *time.Time
	JoinedAt       time.Time
}

// MutedAt reports whether the member is personally muted at now. The mute is
// lifted exactly at muted_until, matching the strict muted_until > now rule.
func (m ConversationMember) MutedAt(now time.Time) bool {
	return m.MutedUntil != nil && m.MutedUntil.After(now)
}
