package model

import (
	"time"

	"github.com/google/uuid"
)

// Principal maps the principals table. Nullable columns use pointer types so
// SQL NULL remains distinct from empty text.
type Principal struct {
	ID            uuid.UUID  `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID         uuid.UUID  `gorm:"column:app_id"`
	AccountID     *uuid.UUID `gorm:"column:account_id"`
	PrincipalType string     `gorm:"column:principal_type"`
	DisplayName   *string    `gorm:"column:display_name"`
	AvatarURL     *string    `gorm:"column:avatar_url"`
	Status        string     `gorm:"column:status;default:ACTIVE"`
	CreatedAt     time.Time  `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;autoUpdateTime:false;default:now()"`
}

// TableName returns the principals table name.
func (Principal) TableName() string { return "principals" }
