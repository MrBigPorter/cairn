package model

import "time"

// APIKey maps the api_keys table. Scopes is a JSON array text projection of
// the scopes column, because database/sql cannot scan PostgreSQL text arrays
// directly into a Go slice.
type APIKey struct {
	ID         string     `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID      string     `gorm:"column:app_id"`
	Name       string     `gorm:"column:name"`
	KeyPrefix  string     `gorm:"column:key_prefix"`
	KeyHash    []byte     `gorm:"column:key_hash"`
	Scopes     string     `gorm:"column:scopes"`
	Status     string     `gorm:"column:status;default:ACTIVE"`
	LastUsedAt *time.Time `gorm:"column:last_used_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	RevokedAt  *time.Time `gorm:"column:revoked_at"`
}

// TableName returns the api_keys table name.
func (APIKey) TableName() string { return "api_keys" }
