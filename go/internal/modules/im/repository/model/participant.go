package model

import (
	"time"

	"github.com/google/uuid"
)

// Participant maps the participants table.
type Participant struct {
	ID              uuid.UUID `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID           uuid.UUID `gorm:"column:app_id"`
	PrincipalID     uuid.UUID `gorm:"column:principal_id"`
	ParticipantType string    `gorm:"column:participant_type"`
	Status          string    `gorm:"column:status;default:ACTIVE"`
	CreatedAt       time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	UpdatedAt       time.Time `gorm:"column:updated_at;autoUpdateTime:false;default:now()"`
}

// TableName returns the participants table name.
func (Participant) TableName() string { return "participants" }
