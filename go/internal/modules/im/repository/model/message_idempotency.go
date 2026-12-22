package model

import (
	"time"

	"github.com/google/uuid"
)

// MessageIdempotency maps the message_idempotency table.
type MessageIdempotency struct {
	AppID              uuid.UUID `gorm:"column:app_id;primaryKey"`
	PrincipalID        uuid.UUID `gorm:"column:principal_id;primaryKey"`
	Operation          string    `gorm:"column:operation;primaryKey"`
	IdempotencyKeyHash []byte    `gorm:"column:idempotency_key_hash"`
	RequestHash        []byte    `gorm:"column:request_hash"`
	MessageID          uuid.UUID `gorm:"column:message_id"`
	CreatedAt          time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
}

// TableName returns the message_idempotency table name.
func (MessageIdempotency) TableName() string { return "message_idempotency" }
