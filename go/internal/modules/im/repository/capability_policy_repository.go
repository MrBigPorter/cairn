package imrepo

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/google/uuid"
)

// CapabilityPolicyRepository persists immutable capability policy versions and
// the per-app current version pointer within the caller-owned GORM transaction.
type CapabilityPolicyRepository struct {
	base
}

var _ imdomain.CapabilityPolicyRepository = (*CapabilityPolicyRepository)(nil)

// NewCapabilityPolicyRepository creates a GORM-backed capability policy
// repository.
func NewCapabilityPolicyRepository(db *gorm.DB) *CapabilityPolicyRepository {
	return &CapabilityPolicyRepository{base: base{db: db}}
}

// CreateBaselineIfAbsent inserts the immutable version 0 snapshot and head pointer
// when absent, converging safely under concurrent first callers.
func (r *CapabilityPolicyRepository) CreateBaselineIfAbsent(
	ctx context.Context,
	appID string,
	snapshot imdomain.CapabilityPolicySnapshot,
	hash [32]byte,
	createdAt time.Time,
) error {
	parseAppID, ok := database.ParseUUID(appID)
	if !ok {
		return imdomain.ErrInvalidRequest
	}
	db, err := r.resolve(ctx, "capability policy repository")
	if err != nil {
		return err
	}
	canonical, computedHash, err := imdomain.ValidateAndHashPolicySnapshot(snapshot)
	if err != nil {
		return err
	}
	if computedHash != hash {
		return imdomain.ErrInvalidRequest
	}
	version := &model.CapabilityPolicyVersion{
		AppID:        parseAppID,
		Version:      0,
		Snapshot:     database.JSONB(canonical),
		SnapshotHash: computedHash[:],
		CreatedAt:    createdAt,
	}
	if err := db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(version).Error; err != nil {
		return imPersistenceError("ensure capability policy baseline")
	}

	head := &model.CapabilityPolicyHead{
		AppID:          parseAppID,
		CurrentVersion: 0,
		UpdatedAt:      createdAt,
	}

	if err := db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(head).Error; err != nil {
		return imPersistenceError("ensure capability policy baseline")
	}
	return nil
}

// GetCurrentVersionForUpdate locks the app's head row and returns the current version.
func (r *CapabilityPolicyRepository) GetCurrentVersionForUpdate(ctx context.Context, appID string) (int64, bool, error) {
	parseAppID, ok := database.ParseUUID(appID)
	if !ok {
		return 0, false, imdomain.ErrInvalidRequest
	}
	db, err := r.resolve(ctx, "capability policy repository")
	if err != nil {
		return 0, false, err
	}

	row := &model.CapabilityPolicyHead{}
	result := db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ?", parseAppID).
		Take(row)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return 0, false, nil
		}
		return 0, false, imPersistenceError("lock capability policy head")
	}
	return row.CurrentVersion, true, nil
}

// GetCurrentVersion atomically reads the head version and immutable snapshot from
// the same version in one query.
func (r *CapabilityPolicyRepository) GetCurrentVersion(ctx context.Context, appID string) (imdomain.CapabilityPolicyVersionRecord, bool, error) {
	parseAppID, ok := database.ParseUUID(appID)
	if !ok {
		return imdomain.CapabilityPolicyVersionRecord{}, false, imdomain.ErrInvalidRequest
	}
	db, err := r.resolve(ctx, "find current capability policy")
	if err != nil {
		return imdomain.CapabilityPolicyVersionRecord{}, false, err
	}

	var row model.CapabilityPolicyVersion
	result := db.WithContext(ctx).Raw(`
		SELECT v.app_id, v.version, v.snapshot, v.snapshot_hash,
		       v.created_by_principal_id, v.created_by_principal_type,
		       v.request_id, v.created_at
		FROM im_capability_policy_heads h
		JOIN im_capability_policy_versions v
		  ON v.app_id = h.app_id
		 AND v.version = h.current_version
		WHERE h.app_id = $1
	`, parseAppID).Scan(&row)
	if result.Error != nil {
		return imdomain.CapabilityPolicyVersionRecord{}, false, imPersistenceError("find current capability policy")
	}
	if result.RowsAffected == 0 {
		return imdomain.CapabilityPolicyVersionRecord{}, false, nil
	}
	record, err := capabilityPolicyVersionFromModel(row)
	if err != nil {
		return imdomain.CapabilityPolicyVersionRecord{}, false, err
	}
	return record, true, nil
}

// CreateVersionAndUpdateHead inserts one immutable policy version and updates
// the app's head row (current_version and updated_at) from expectedVersion.
func (r *CapabilityPolicyRepository) CreateVersionAndUpdateHead(ctx context.Context, record imdomain.CapabilityPolicyVersionRecord, expectedVersion int64, updatedAt time.Time) error {
	parseAppID, ok := database.ParseUUID(record.AppID)
	if !ok {
		return imdomain.ErrInvalidRequest
	}

	canonical, computedHash, err := imdomain.ValidateAndHashPolicySnapshot(record.Snapshot)
	if err != nil {
		return err
	}
	if record.SnapshotHash != computedHash {
		return imdomain.ErrInvalidRequest
	}
	if record.Version != expectedVersion+1 {
		return imdomain.ErrInvalidRequest
	}
	var principalID *uuid.UUID
	if record.CreatedByPrincipalID != nil {
		parsed, ok := database.ParseUUID(*record.CreatedByPrincipalID)
		if !ok {
			return imdomain.ErrInvalidRequest
		}
		principalID = &parsed
	}

	var principalType *string
	if record.CreatedByPrincipalType != nil {
		value := string(*record.CreatedByPrincipalType)
		principalType = &value
	}
	db, err := r.resolve(ctx, "create capability policy version and update head")
	if err != nil {
		return err
	}

	row := model.CapabilityPolicyVersion{
		AppID:                  parseAppID,
		Version:                record.Version,
		Snapshot:               database.JSONB(canonical),
		SnapshotHash:           record.SnapshotHash[:],
		CreatedByPrincipalID:   principalID,
		CreatedByPrincipalType: principalType,
		RequestID:              record.RequestID,
		CreatedAt:              record.CreatedAt,
	}
	if err := db.WithContext(ctx).Create(&row).Error; err != nil {
		return imPersistenceError("insert capability policy version")
	}

	result := db.WithContext(ctx).Model(&model.CapabilityPolicyHead{}).
		Where("app_id = ? AND current_version = ?", parseAppID, expectedVersion).
		Updates(map[string]any{
			"current_version": record.Version,
			"updated_at":      updatedAt,
		})
	if result.Error != nil {
		return imPersistenceError("update capability policy current version")
	}
	if result.RowsAffected == 0 {
		return imdomain.ErrConflict
	}
	return nil
}
