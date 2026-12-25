// Package auditrepo owns PostgreSQL persistence for the audit module.
package auditrepo

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/modules/audit/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// CreateAuditEventInput carries one append-only audit_events row. Optional
// actor and request fields are empty when absent; CreatedAt comes from the
// caller's injected clock.
type CreateAuditEventInput struct {
	AppID              string
	EventType          string
	ActorPrincipalID   string
	ActorPrincipalType string
	RequestID          string
	ResourceType       string
	ResourceID         string
	Metadata           []byte
	CreatedAt          time.Time
}

// AuditEventRepository appends rows to audit_events. The table is append-only,
// so the repository exposes create only and never updates or deletes rows.
type AuditEventRepository struct {
	db *gorm.DB
}

// NewAuditEventRepository constructs an AuditEventRepository over a GORM handle.
func NewAuditEventRepository(db *gorm.DB) *AuditEventRepository {
	return &AuditEventRepository{db: db}
}

// CreateAuditEvent inserts one audit event into audit_events using the
// transaction bound to ctx when present, otherwise the repository handle.
// Persistence failures are returned so the caller's transaction rolls back.
func (r *AuditEventRepository) CreateAuditEvent(ctx context.Context, input CreateAuditEventInput) error {
	appID, ok := database.ParseUUID(input.AppID)
	if !ok {
		return fmt.Errorf("%w: app id", ErrInvalidAuditEvent)
	}
	actorPrincipalID, actorPrincipalType, err := parseAuditActor(input.ActorPrincipalID, input.ActorPrincipalType)
	if err != nil {
		return err
	}
	resourceID, err := parseAuditOptionalUUID(input.ResourceID)
	if err != nil {
		return fmt.Errorf("%w: resource id", ErrInvalidAuditEvent)
	}

	db, err := database.Resolve(ctx, r.db)
	if err != nil {
		return fmt.Errorf("%w: append audit event", ErrAuditPersistenceUnavailable)
	}

	var requestID *string
	if input.RequestID != "" {
		value := input.RequestID
		requestID = &value
	}

	row := model.AuditEvent{
		AppID:              appID,
		EventType:          input.EventType,
		ActorPrincipalID:   actorPrincipalID,
		ActorPrincipalType: actorPrincipalType,
		RequestID:          requestID,
		ResourceType:       input.ResourceType,
		ResourceID:         resourceID,
		Metadata:           database.JSONB(input.Metadata),
		CreatedAt:          input.CreatedAt,
	}
	if err := db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("%w: append audit event", ErrAuditPersistenceUnavailable)
	}
	return nil
}

func parseAuditActor(principalID, principalType string) (*uuid.UUID, *string, error) {
	if principalID == "" && principalType == "" {
		return nil, nil, nil
	}
	if principalID == "" || principalType == "" {
		return nil, nil, fmt.Errorf("%w: actor principal pair", ErrInvalidAuditEvent)
	}
	parsed, ok := database.ParseUUID(principalID)
	if !ok {
		return nil, nil, fmt.Errorf("%w: actor principal id", ErrInvalidAuditEvent)
	}
	value := principalType
	return &parsed, &value, nil
}

func parseAuditOptionalUUID(value string) (*uuid.UUID, error) {
	if value == "" {
		return nil, nil
	}
	parsed, ok := database.ParseUUID(value)
	if !ok {
		return nil, fmt.Errorf("%w: uuid", ErrInvalidAuditEvent)
	}
	return &parsed, nil
}
