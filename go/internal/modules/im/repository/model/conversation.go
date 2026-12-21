// Package model contains PostgreSQL row models for the IM repository.
// Models hold database columns only: no associations, hooks, or business methods.
package model

import "time"

// Conversation maps the conversations table. Nullable text columns are
// projected with COALESCE where callers prefer empty strings.
type Conversation struct {
	ID                     string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID                  string    `gorm:"column:app_id"`
	Type                   string    `gorm:"column:type"`
	Status                 string    `gorm:"column:status;default:ACTIVE"`
	Name                   string    `gorm:"column:name"`
	ExternalRefType        string    `gorm:"column:external_ref_type"`
	ExternalRefID          string    `gorm:"column:external_ref_id"`
	DirectAParticipantID   string    `gorm:"column:direct_a_participant_id"`
	DirectBParticipantID   string    `gorm:"column:direct_b_participant_id"`
	IsMuteAll              bool      `gorm:"column:is_mute_all"`
	CreatedByParticipantID string    `gorm:"column:created_by_participant_id"`
	CreatedAt              time.Time `gorm:"column:created_at"`
	UpdatedAt              time.Time `gorm:"column:updated_at"`
}

// TableName returns the conversations table name.
func (Conversation) TableName() string { return "conversations" }
