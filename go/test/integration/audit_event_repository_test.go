package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	auditadapter "github.com/MrBigPorter/cairn/go/internal/modules/audit/adapter"
	auditrepo "github.com/MrBigPorter/cairn/go/internal/modules/audit/repository"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

func auditTestHash(fill byte) [32]byte {
	var hash [32]byte
	for i := range hash {
		hash[i] = fill
	}
	return hash
}

func auditTestMetadataJSON(t *testing.T) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"previous_version":       0,
		"version":                1,
		"previous_snapshot_hash": strings.Repeat("ab", 32),
		"snapshot_hash":          strings.Repeat("cd", 32),
		"changed_features":       []string{"im.message.send"},
	})
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}
	return payload
}

// Req: 策略变更审计
// Type: positive
func TestAuditEventRepository_CreateAuditEventPersistsRow(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := context.Background()
	appID := insertTestApp(t, pool, "audit-repo-persist")
	actorID := uuid.NewString()
	createdAt := time.Date(2030, 2, 3, 4, 5, 6, 123000000, time.UTC)
	repo := auditrepo.NewAuditEventRepository(pool.gorm)

	err := repo.CreateAuditEvent(ctx, auditrepo.CreateAuditEventInput{
		AppID:              appID,
		EventType:          "im_capability_policy_updated",
		ActorPrincipalID:   actorID,
		ActorPrincipalType: "HUMAN",
		RequestID:          "req-audit-persist",
		ResourceType:       "im_capability_policy",
		ResourceID:         appID,
		Metadata:           auditTestMetadataJSON(t),
		CreatedAt:          createdAt,
	})
	if err != nil {
		t.Fatalf("CreateAuditEvent() error = %v", err)
	}

	var (
		id                 string
		eventType          string
		actorPrincipalID   string
		actorPrincipalType string
		requestID          string
		resourceType       string
		resourceID         string
		metadataJSON       string
		gotCreatedAt       time.Time
	)
	err = pool.QueryRow(ctx, `
		SELECT id::text, event_type,
		       COALESCE(actor_principal_id::text, ''), COALESCE(actor_principal_type, ''),
		       COALESCE(request_id, ''), resource_type,
		       COALESCE(resource_id::text, ''), metadata::text, created_at
		FROM audit_events
		WHERE app_id = $1::uuid
	`, appID).Scan(
		&id, &eventType, &actorPrincipalID, &actorPrincipalType,
		&requestID, &resourceType, &resourceID, &metadataJSON, &gotCreatedAt,
	)
	if err != nil {
		t.Fatalf("query audit_events: %v", err)
	}
	if !database.IsUUID(id) {
		t.Errorf("id = %q, want server-generated UUID", id)
	}
	if eventType != "im_capability_policy_updated" {
		t.Errorf("event_type = %q", eventType)
	}
	if actorPrincipalID != actorID || actorPrincipalType != "HUMAN" {
		t.Errorf("actor = %q/%q, want %q/HUMAN", actorPrincipalID, actorPrincipalType, actorID)
	}
	if requestID != "req-audit-persist" {
		t.Errorf("request_id = %q", requestID)
	}
	if resourceType != "im_capability_policy" || resourceID != appID {
		t.Errorf("resource = %q/%q, want im_capability_policy/%q", resourceType, resourceID, appID)
	}
	if !gotCreatedAt.Equal(createdAt) {
		t.Errorf("created_at = %v, want %v", gotCreatedAt, createdAt)
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
		t.Fatalf("decode metadata %q: %v", metadataJSON, err)
	}
	if len(metadata) != 5 {
		t.Errorf("metadata = %v, want exactly 5 keys", metadata)
	}
	if metadata["previous_snapshot_hash"] != strings.Repeat("ab", 32) ||
		metadata["snapshot_hash"] != strings.Repeat("cd", 32) {
		t.Errorf("metadata hashes = %v", metadata)
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestAuditEventRepository_CreateAuditEventPersistsNullOptionalFields(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := context.Background()
	appID := insertTestApp(t, pool, "audit-repo-null-optional")
	repo := auditrepo.NewAuditEventRepository(pool.gorm)

	err := repo.CreateAuditEvent(ctx, auditrepo.CreateAuditEventInput{
		AppID:        appID,
		EventType:    "im_capability_policy_updated",
		ResourceType: "im_capability_policy",
		Metadata:     []byte(`{}`),
		CreatedAt:    time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("CreateAuditEvent() error = %v", err)
	}
	var optionalNull bool
	err = pool.QueryRow(ctx, `
		SELECT (actor_principal_id IS NULL)
		   AND (actor_principal_type IS NULL)
		   AND (request_id IS NULL)
		   AND (resource_id IS NULL)
		FROM audit_events
		WHERE app_id = $1::uuid
	`, appID).Scan(&optionalNull)
	if err != nil {
		t.Fatalf("query audit_events: %v", err)
	}
	if !optionalNull {
		t.Fatal("optional audit columns must be NULL when input is empty")
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestAuditEventRepository_CreateAuditEventUsesCallerTransaction(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := context.Background()
	appID := insertTestApp(t, pool, "audit-repo-tx")
	repo := auditrepo.NewAuditEventRepository(pool.gorm)
	sentinel := errors.New("rollback sentinel")
	before := countRows(t, pool, "audit_events")

	err := database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
		tx := database.FromContext(txCtx, pool.gorm)
		if tx == nil {
			return errors.New("transaction not bound to context")
		}
		if err := tx.WithContext(txCtx).Exec(
			`INSERT INTO apps (code, name) VALUES ($1, $1)`, "audit-repo-tx-marker",
		).Error; err != nil {
			return err
		}
		if err := repo.CreateAuditEvent(txCtx, auditrepo.CreateAuditEventInput{
			AppID:        appID,
			EventType:    "im_capability_policy_updated",
			ResourceType: "im_capability_policy",
			Metadata:     []byte(`{}`),
			CreatedAt:    time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC),
		}); err != nil {
			return err
		}
		var inTxCount int
		if err := tx.WithContext(txCtx).Raw(
			`SELECT count(*) FROM audit_events WHERE app_id = $1::uuid`, appID,
		).Scan(&inTxCount).Error; err != nil {
			return err
		}
		if inTxCount != 1 {
			return fmt.Errorf("audit row count inside transaction = %d, want 1", inTxCount)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithinTransaction() error = %v, want sentinel", err)
	}
	if got := countRows(t, pool, "audit_events"); got != before {
		t.Fatalf("audit_events rows after rollback = %d, want %d", got, before)
	}
	var markerCount int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM apps WHERE code = $1`, "audit-repo-tx-marker",
	).Scan(&markerCount); err != nil {
		t.Fatalf("count marker app: %v", err)
	}
	if markerCount != 0 {
		t.Fatalf("marker app persisted after rollback: count = %d", markerCount)
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestAuditEventRepository_CreateAuditEventMapsDatabaseFailureWithoutLeakingDetails(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := context.Background()
	missingAppID := uuid.NewString()
	repo := auditrepo.NewAuditEventRepository(pool.gorm)

	err := repo.CreateAuditEvent(ctx, auditrepo.CreateAuditEventInput{
		AppID:        missingAppID,
		EventType:    "im_capability_policy_updated",
		ResourceType: "im_capability_policy",
		Metadata:     []byte(`{}`),
		CreatedAt:    time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC),
	})
	if err == nil {
		t.Fatal("CreateAuditEvent() error = nil, want persistence failure")
	}
	if !errors.Is(err, auditrepo.ErrAuditPersistenceUnavailable) {
		t.Fatalf("CreateAuditEvent() error = %v, want ErrAuditPersistenceUnavailable", err)
	}
	for _, leaked := range []string{"SQLSTATE", "23503", "audit_events_app_fk", "foreign key", missingAppID} {
		if strings.Contains(err.Error(), leaked) {
			t.Errorf("error leaks %q: %v", leaked, err)
		}
	}
	if got := countRows(t, pool, "audit_events"); got != 0 {
		t.Fatalf("audit_events rows = %d, want 0", got)
	}
}

// Req: 策略变更审计
// Type: positive
func TestPolicyAuditAdapter_WritesAuditInSameTransaction(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := context.Background()
	appID := insertTestApp(t, pool, "audit-adapter-write")
	repo := auditrepo.NewAuditEventRepository(pool.gorm)
	adapter := auditadapter.NewPolicyAuditAdapter(repo)
	createdAt := time.Date(2030, 2, 3, 4, 5, 6, 123000000, time.UTC)
	record := imdomain.PolicyAuditEvent{
		AppID:                appID,
		ActorPrincipalID:     uuid.NewString(),
		ActorPrincipalType:   imdomain.ParticipantTypeHuman,
		RequestID:            "req-audit-adapter",
		PreviousVersion:      0,
		Version:              1,
		PreviousSnapshotHash: auditTestHash(0xab),
		SnapshotHash:         auditTestHash(0xcd),
		ChangedFeatures: []imdomain.CapabilityFeature{
			imdomain.CapabilityFeatureVoiceCall,
			imdomain.CapabilityFeatureMessageSend,
		},
		CreatedAt: createdAt,
	}

	sentinel := errors.New("rollback sentinel")
	err := database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
		if err := adapter.CreatePolicyAuditEvent(txCtx, record); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithinTransaction() error = %v, want sentinel", err)
	}
	if got := countRows(t, pool, "audit_events"); got != 0 {
		t.Fatalf("audit row persisted after rollback: count = %d; adapter must reuse caller transaction", got)
	}

	err = database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
		return adapter.CreatePolicyAuditEvent(txCtx, record)
	})
	if err != nil {
		t.Fatalf("CreatePolicyAuditEvent() error = %v", err)
	}

	var (
		id                 string
		eventType          string
		resourceType       string
		resourceID         string
		actorPrincipalID   string
		actorPrincipalType string
		requestID          string
		metadataJSON       string
		gotCreatedAt       time.Time
	)
	err = pool.QueryRow(ctx, `
		SELECT id::text, event_type, resource_type, resource_id::text,
		       actor_principal_id::text, actor_principal_type, request_id,
		       metadata::text, created_at
		FROM audit_events
		WHERE app_id = $1::uuid
	`, appID).Scan(
		&id, &eventType, &resourceType, &resourceID,
		&actorPrincipalID, &actorPrincipalType, &requestID,
		&metadataJSON, &gotCreatedAt,
	)
	if err != nil {
		t.Fatalf("query audit_events: %v", err)
	}
	if !database.IsUUID(id) {
		t.Errorf("id = %q, want server-generated UUID", id)
	}
	if eventType != "im_capability_policy_updated" || resourceType != "im_capability_policy" {
		t.Errorf("event/resource = %q/%q", eventType, resourceType)
	}
	if resourceID != appID {
		t.Errorf("resource_id = %q, want app id %q", resourceID, appID)
	}
	if actorPrincipalID != record.ActorPrincipalID || actorPrincipalType != "HUMAN" {
		t.Errorf("actor = %q/%q, want %q/HUMAN", actorPrincipalID, actorPrincipalType, record.ActorPrincipalID)
	}
	if requestID != record.RequestID {
		t.Errorf("request_id = %q, want %q", requestID, record.RequestID)
	}
	if !gotCreatedAt.Equal(createdAt) {
		t.Errorf("created_at = %v, want %v", gotCreatedAt, createdAt)
	}

	var metadata map[string]json.RawMessage
	if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
		t.Fatalf("decode metadata %q: %v", metadataJSON, err)
	}
	wantKeys := []string{
		"previous_version",
		"version",
		"previous_snapshot_hash",
		"snapshot_hash",
		"changed_features",
	}
	if len(metadata) != len(wantKeys) {
		t.Errorf("metadata keys = %v, want exactly %v", metadata, wantKeys)
	}
	for _, key := range wantKeys {
		if _, ok := metadata[key]; !ok {
			t.Errorf("metadata missing key %q: %s", key, metadataJSON)
		}
	}
	if string(metadata["previous_snapshot_hash"]) != `"`+strings.Repeat("ab", 32)+`"` {
		t.Errorf("previous_snapshot_hash = %s", metadata["previous_snapshot_hash"])
	}
	if string(metadata["snapshot_hash"]) != `"`+strings.Repeat("cd", 32)+`"` {
		t.Errorf("snapshot_hash = %s", metadata["snapshot_hash"])
	}
	if string(metadata["changed_features"]) != `["im.message.send", "im.voice.call"]` &&
		string(metadata["changed_features"]) != `["im.message.send","im.voice.call"]` {
		t.Errorf("changed_features = %s, want sorted feature names", metadata["changed_features"])
	}
	for _, forbidden := range []string{"snapshot\"", "rules", "default_effect", "secret"} {
		if strings.Contains(metadataJSON, forbidden) {
			t.Errorf("metadata must not contain %q: %s", forbidden, metadataJSON)
		}
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestPolicyAuditAdapter_RollsBackOnAuditFailure(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := context.Background()
	repo := auditrepo.NewAuditEventRepository(pool.gorm)
	adapter := auditadapter.NewPolicyAuditAdapter(repo)
	const markerCode = "audit-adapter-rollback-marker"

	err := database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
		tx := database.FromContext(txCtx, pool.gorm)
		if tx == nil {
			return errors.New("transaction not bound to context")
		}
		if err := tx.WithContext(txCtx).Exec(
			`INSERT INTO apps (code, name) VALUES ($1, $1)`, markerCode,
		).Error; err != nil {
			return err
		}
		return adapter.CreatePolicyAuditEvent(txCtx, imdomain.PolicyAuditEvent{
			AppID:                uuid.NewString(),
			ActorPrincipalID:     uuid.NewString(),
			ActorPrincipalType:   imdomain.ParticipantTypeHuman,
			RequestID:            "req-audit-rollback",
			PreviousVersion:      0,
			Version:              1,
			PreviousSnapshotHash: auditTestHash(0xab),
			SnapshotHash:         auditTestHash(0xcd),
			ChangedFeatures:      []imdomain.CapabilityFeature{imdomain.CapabilityFeatureMessageSend},
			CreatedAt:            time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC),
		})
	})
	if err == nil {
		t.Fatal("WithinTransaction() error = nil, want audit failure")
	}
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("WithinTransaction() error = %v, want ErrServiceUnavailable", err)
	}
	code, ok := imdomain.CodeOf(err)
	if !ok || code != imdomain.ErrorCodeServiceUnavailable {
		t.Fatalf("CodeOf(err) = %q, %v, want SERVICE_UNAVAILABLE", code, ok)
	}
	for _, leaked := range []string{"SQLSTATE", "23503", "audit_events_app_fk", "foreign key"} {
		if strings.Contains(err.Error(), leaked) {
			t.Errorf("error leaks %q: %v", leaked, err)
		}
	}
	var markerCount int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM apps WHERE code = $1`, markerCode,
	).Scan(&markerCount); err != nil {
		t.Fatalf("count marker app: %v", err)
	}
	if markerCount != 0 {
		t.Fatalf("marker app persisted after audit failure: count = %d", markerCount)
	}
	if got := countRows(t, pool, "audit_events"); got != 0 {
		t.Fatalf("audit_events rows = %d, want 0", got)
	}
}
