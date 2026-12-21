package model

import "time"

// Principal maps the principals table. Nullable text columns are projected
// with COALESCE where callers prefer empty strings.
type Principal struct {
	ID            string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID         string    `gorm:"column:app_id"`
	AccountID     string    `gorm:"column:account_id"`
	PrincipalType string    `gorm:"column:principal_type"`
	DisplayName   string    `gorm:"column:display_name"`
	AvatarURL     string    `gorm:"column:avatar_url"`
	Status        string    `gorm:"column:status;default:ACTIVE"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime:false;default:now()"`
}

// TableName returns the principals table name.
func (Principal) TableName() string { return "principals" }
