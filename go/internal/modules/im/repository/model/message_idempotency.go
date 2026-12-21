package model

import "time"

// MessageIdempotency maps the message_idempotency table.
type MessageIdempotency struct {
	AppID              string    `gorm:"column:app_id;primaryKey"`
	PrincipalID        string    `gorm:"column:principal_id;primaryKey"`
	Operation          string    `gorm:"column:operation;primaryKey"`
	IdempotencyKeyHash []byte    `gorm:"column:idempotency_key_hash"`
	RequestHash        []byte    `gorm:"column:request_hash"`
	MessageID          string    `gorm:"column:message_id"`
	CreatedAt          time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
}

// TableName returns the message_idempotency table name.
func (MessageIdempotency) TableName() string { return "message_idempotency" }
