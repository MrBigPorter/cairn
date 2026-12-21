package model

import "time"

// ConversationMember maps the conversation_members table.
type ConversationMember struct {
	ConversationID string     `gorm:"column:conversation_id"`
	ParticipantID  string     `gorm:"column:participant_id"`
	AppID          string     `gorm:"column:app_id"`
	Role           string     `gorm:"column:role"`
	MutedUntil     *time.Time `gorm:"column:muted_until"`
	JoinedAt       time.Time  `gorm:"column:joined_at"`
}

// TableName returns the conversation_members table name.
func (ConversationMember) TableName() string { return "conversation_members" }
