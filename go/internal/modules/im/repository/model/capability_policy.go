package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

const (
	capabilityPolicyVersionsTable = "im_capability_policy_versions"
	capabilityPolicyHeadsTable    = "im_capability_policy_heads"
)

// CapabilityPolicyVersion maps the im_capability_policy_versions table.
// Rows are immutable snapshots; actor and request fields are all null for the
// system baseline and all non-null for operator updates.
type CapabilityPolicyVersion struct {
	AppID                  uuid.UUID      `gorm:"column:app_id;primaryKey"`
	Version                int64          `gorm:"column:version;primaryKey"`
	Snapshot               database.JSONB `gorm:"column:snapshot"`
	SnapshotHash           []byte         `gorm:"column:snapshot_hash"`
	CreatedByPrincipalID   *uuid.UUID     `gorm:"column:created_by_principal_id"`
	CreatedByPrincipalType *string        `gorm:"column:created_by_principal_type"`
	RequestID              *string        `gorm:"column:request_id"`
	CreatedAt              time.Time      `gorm:"column:created_at;autoCreateTime:false"`
}

// TableName returns the im_capability_policy_versions table name.
func (CapabilityPolicyVersion) TableName() string { return capabilityPolicyVersionsTable }

// CapabilityPolicyHead maps the im_capability_policy_heads table. Each app has
// exactly one current version pointer.
type CapabilityPolicyHead struct {
	AppID          uuid.UUID `gorm:"column:app_id;primaryKey"`
	CurrentVersion int64     `gorm:"column:current_version"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime:false"`
}

// TableName returns the im_capability_policy_heads table name.
func (CapabilityPolicyHead) TableName() string { return capabilityPolicyHeadsTable }
