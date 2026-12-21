package model

import "time"

// ConversationSequence maps the conversation_sequences table.
type ConversationSequence struct {
	ConversationID string    `gorm:"column:conversation_id;primaryKey"`
	AppID          string    `gorm:"column:app_id"`
	LastSeq        int64     `gorm:"column:last_seq"`
	LastActivityAt time.Time `gorm:"column:last_activity_at"`
}

// TableName returns the conversation_sequences table name.
func (ConversationSequence) TableName() string { return "conversation_sequences" }
