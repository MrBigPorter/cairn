// Package model contains PostgreSQL row models for the IM repository.
// Models hold database columns only: no associations, hooks, or business methods.
package model

import (
	"time"

	"github.com/google/uuid"
)

// Conversation maps the conversations table. Nullable columns use pointer types
// so SQL NULL remains distinct from empty text.
type Conversation struct {
	ID                     uuid.UUID  `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID                  uuid.UUID  `gorm:"column:app_id"`
	Type                   string     `gorm:"column:type"`
	Status                 string     `gorm:"column:status;default:ACTIVE"`
	Name                   *string    `gorm:"column:name"`
	ExternalRefType        *string    `gorm:"column:external_ref_type"`
	ExternalRefID          *string    `gorm:"column:external_ref_id"`
	DirectAParticipantID   *uuid.UUID `gorm:"column:direct_a_participant_id"`
	DirectBParticipantID   *uuid.UUID `gorm:"column:direct_b_participant_id"`
	IsMuteAll              bool       `gorm:"column:is_mute_all"`
	CreatedByParticipantID uuid.UUID  `gorm:"column:created_by_participant_id"`
	CreatedAt              time.Time  `gorm:"column:created_at"`
	UpdatedAt              time.Time  `gorm:"column:updated_at"`
}

// TableName returns the conversations table name.
func (Conversation) TableName() string { return "conversations" }
