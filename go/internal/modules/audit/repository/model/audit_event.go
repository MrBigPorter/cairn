// Package model contains PostgreSQL row models for the audit repository.
// Models hold database columns only: no associations, hooks, or business methods.
package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

const auditEventsTable = "audit_events"

// AuditEvent maps the audit_events table. Rows are append-only. Actor and
// request fields are nullable so system-generated events remain distinct from
// operator actions.
type AuditEvent struct {
	ID                 uuid.UUID      `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID              uuid.UUID      `gorm:"column:app_id"`
	EventType          string         `gorm:"column:event_type"`
	ActorPrincipalID   *uuid.UUID     `gorm:"column:actor_principal_id"`
	ActorPrincipalType *string        `gorm:"column:actor_principal_type"`
	RequestID          *string        `gorm:"column:request_id"`
	ResourceType       string         `gorm:"column:resource_type"`
	ResourceID         *uuid.UUID     `gorm:"column:resource_id"`
	Metadata           database.JSONB `gorm:"column:metadata"`
	CreatedAt          time.Time      `gorm:"column:created_at;autoCreateTime:false"`
}

// TableName returns the audit_events table name.
func (AuditEvent) TableName() string { return auditEventsTable }
