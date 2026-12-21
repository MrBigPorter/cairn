package model

import "time"

// Message maps the messages table. SenderParticipantID is projected with
// COALESCE to an empty string for nullable system messages.
type Message struct {
	ID                  string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID               string    `gorm:"column:app_id"`
	ConversationID      string    `gorm:"column:conversation_id"`
	Seq                 int64     `gorm:"column:seq"`
	SenderParticipantID string    `gorm:"column:sender_participant_id"`
	Type                string    `gorm:"column:type"`
	Content             string    `gorm:"column:content"`
	Meta                string    `gorm:"column:meta"`
	CreatedAt           time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
}

// TableName returns the messages table name.
func (Message) TableName() string { return "messages" }
