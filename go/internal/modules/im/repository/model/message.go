package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// Message maps the messages table. SenderParticipantID is nullable for system
// messages; Meta maps the jsonb column directly.
type Message struct {
	ID                  uuid.UUID      `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID               uuid.UUID      `gorm:"column:app_id"`
	ConversationID      uuid.UUID      `gorm:"column:conversation_id"`
	Seq                 int64          `gorm:"column:seq"`
	SenderParticipantID *uuid.UUID     `gorm:"column:sender_participant_id"`
	Type                string         `gorm:"column:type"`
	Content             string         `gorm:"column:content"`
	Meta                database.JSONB `gorm:"column:meta"`
	CreatedAt           time.Time      `gorm:"column:created_at;autoCreateTime:false;default:now()"`
}

// TableName returns the messages table name.
func (Message) TableName() string { return "messages" }
