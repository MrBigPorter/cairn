package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	auditrepo "github.com/MrBigPorter/cairn/go/internal/modules/audit/repository"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

type auditContextKey struct{}

type fakeAuditEventCreator struct {
	ctxs   []context.Context
	inputs []auditrepo.CreateAuditEventInput
	err    error
}

func (f *fakeAuditEventCreator) CreateAuditEvent(ctx context.Context, input auditrepo.CreateAuditEventInput) error {
	f.ctxs = append(f.ctxs, ctx)
	f.inputs = append(f.inputs, input)
	return f.err
}

func policyAuditEvent() imdomain.PolicyAuditEvent {
	var previousHash, snapshotHash [32]byte
	for i := range previousHash {
		previousHash[i] = 0xab
		snapshotHash[i] = 0xcd
	}
	return imdomain.PolicyAuditEvent{
		AppID:                "019a4d8e-0000-7000-8000-000000000001",
		ActorPrincipalID:     "019a4d8e-0000-7000-8000-000000000002",
		ActorPrincipalType:   imdomain.ParticipantTypeHuman,
		RequestID:            "req-policy-update-1",
		PreviousVersion:      2,
		Version:              3,
		PreviousSnapshotHash: previousHash,
		SnapshotHash:         snapshotHash,
		ChangedFeatures: []imdomain.CapabilityFeature{
			imdomain.CapabilityFeatureVoiceCall,
			imdomain.CapabilityFeatureMessageSend,
		},
		CreatedAt: time.Date(2030, 2, 3, 4, 5, 6, 123000000, time.UTC),
	}
}

// Req: 策略变更审计
// Type: positive
func TestPolicyAuditAdapter_CreatesPolicyAuditEvent(t *testing.T) {
	repo := &fakeAuditEventCreator{}
	adapter := NewPolicyAuditAdapter(repo)
	ctx := context.WithValue(context.Background(), auditContextKey{}, "caller-transaction")
	record := policyAuditEvent()

	if err := adapter.CreatePolicyAuditEvent(ctx, record); err != nil {
		t.Fatalf("CreatePolicyAuditEvent() error = %v", err)
	}
	if len(repo.inputs) != 1 {
		t.Fatalf("CreateAuditEvent calls = %d, want 1", len(repo.inputs))
	}
	if repo.ctxs[0] != ctx {
		t.Fatalf("CreateAuditEvent context was not the caller context")
	}

	input := repo.inputs[0]
	if input.AppID != record.AppID {
		t.Errorf("AppID = %q, want %q", input.AppID, record.AppID)
	}
	if input.EventType != "im_capability_policy_updated" {
		t.Errorf("EventType = %q, want %q", input.EventType, "im_capability_policy_updated")
	}
	if input.ActorPrincipalID != record.ActorPrincipalID {
		t.Errorf("ActorPrincipalID = %q, want %q", input.ActorPrincipalID, record.ActorPrincipalID)
	}
	if input.ActorPrincipalType != "HUMAN" {
		t.Errorf("ActorPrincipalType = %q, want %q", input.ActorPrincipalType, "HUMAN")
	}
	if input.RequestID != record.RequestID {
		t.Errorf("RequestID = %q, want %q", input.RequestID, record.RequestID)
	}
	if input.ResourceType != "im_capability_policy" {
		t.Errorf("ResourceType = %q, want %q", input.ResourceType, "im_capability_policy")
	}
	if input.ResourceID != record.AppID {
		t.Errorf("ResourceID = %q, want %q", input.ResourceID, record.AppID)
	}
	if !input.CreatedAt.Equal(record.CreatedAt) {
		t.Errorf("CreatedAt = %v, want %v", input.CreatedAt, record.CreatedAt)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input.Metadata, &raw); err != nil {
		t.Fatalf("metadata is not valid JSON: %v (metadata=%s)", err, input.Metadata)
	}
	wantKeys := []string{
		"previous_version",
		"version",
		"previous_snapshot_hash",
		"snapshot_hash",
		"changed_features",
	}
	if len(raw) != len(wantKeys) {
		t.Errorf("metadata keys = %v, want exactly %v", raw, wantKeys)
	}
	for _, key := range wantKeys {
		if _, ok := raw[key]; !ok {
			t.Errorf("metadata missing key %q: %s", key, input.Metadata)
		}
	}

	var metadata struct {
		PreviousVersion      int64    `json:"previous_version"`
		Version              int64    `json:"version"`
		PreviousSnapshotHash string   `json:"previous_snapshot_hash"`
		SnapshotHash         string   `json:"snapshot_hash"`
		ChangedFeatures      []string `json:"changed_features"`
	}
	if err := json.Unmarshal(input.Metadata, &metadata); err != nil {
		t.Fatalf("decode metadata: %v", err)
	}
	if metadata.PreviousVersion != 2 || metadata.Version != 3 {
		t.Errorf("versions = %d -> %d, want 2 -> 3", metadata.PreviousVersion, metadata.Version)
	}
	if metadata.PreviousSnapshotHash != strings.Repeat("ab", 32) {
		t.Errorf("previous_snapshot_hash = %q, want lowercase %q", metadata.PreviousSnapshotHash, strings.Repeat("ab", 32))
	}
	if metadata.SnapshotHash != strings.Repeat("cd", 32) {
		t.Errorf("snapshot_hash = %q, want lowercase %q", metadata.SnapshotHash, strings.Repeat("cd", 32))
	}
	wantFeatures := []string{"im.message.send", "im.voice.call"}
	if len(metadata.ChangedFeatures) != len(wantFeatures) {
		t.Fatalf("changed_features = %v, want %v", metadata.ChangedFeatures, wantFeatures)
	}
	for i, want := range wantFeatures {
		if metadata.ChangedFeatures[i] != want {
			t.Errorf("changed_features[%d] = %q, want %q", i, metadata.ChangedFeatures[i], want)
		}
	}
	if record.ChangedFeatures[0] != imdomain.CapabilityFeatureVoiceCall {
		t.Errorf("CreatePolicyAuditEvent mutated caller feature slice: %v", record.ChangedFeatures)
	}
	for _, forbidden := range []string{"snapshot\"", "rules", "default_effect", "secret"} {
		if strings.Contains(string(input.Metadata), forbidden) {
			t.Errorf("metadata must not contain %q: %s", forbidden, input.Metadata)
		}
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestPolicyAuditAdapter_CreatesEmptyChangedFeaturesAsJSONArray(t *testing.T) {
	repo := &fakeAuditEventCreator{}
	adapter := NewPolicyAuditAdapter(repo)
	record := policyAuditEvent()
	record.ChangedFeatures = nil

	if err := adapter.CreatePolicyAuditEvent(context.Background(), record); err != nil {
		t.Fatalf("CreatePolicyAuditEvent() error = %v", err)
	}
	if len(repo.inputs) != 1 {
		t.Fatalf("CreateAuditEvent calls = %d, want 1", len(repo.inputs))
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(repo.inputs[0].Metadata, &raw); err != nil {
		t.Fatalf("metadata is not valid JSON: %v", err)
	}
	if string(raw["changed_features"]) != "[]" {
		t.Fatalf("changed_features = %s, want []", raw["changed_features"])
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestPolicyAuditAdapter_WrapsRepositoryFailureAsServiceUnavailable(t *testing.T) {
	repoErr := errors.New("SQLSTATE 23503 audit_events_app_fk secret detail")
	adapter := NewPolicyAuditAdapter(&fakeAuditEventCreator{err: repoErr})

	err := adapter.CreatePolicyAuditEvent(context.Background(), policyAuditEvent())
	if err == nil {
		t.Fatal("CreatePolicyAuditEvent() error = nil, want service unavailable")
	}
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Errorf("CreatePolicyAuditEvent() error = %v, want ErrServiceUnavailable", err)
	}
	code, ok := imdomain.CodeOf(err)
	if !ok || code != imdomain.ErrorCodeServiceUnavailable {
		t.Errorf("CodeOf(err) = %q, %v, want SERVICE_UNAVAILABLE", code, ok)
	}
	for _, leaked := range []string{"SQLSTATE", "23503", "audit_events_app_fk", "secret"} {
		if strings.Contains(err.Error(), leaked) {
			t.Errorf("error leaks %q: %v", leaked, err)
		}
	}
}

// Req: 策略变更审计
// Type: security
func TestCapabilityPolicy_AuditMetadataHasNoSecretsOrSnapshot(t *testing.T) {
	repo := &fakeAuditEventCreator{}
	adapter := NewPolicyAuditAdapter(repo)
	record := policyAuditEvent()
	record.RequestID = "req-audit-metadata-whitelist-1"
	if err := adapter.CreatePolicyAuditEvent(context.Background(), record); err != nil {
		t.Fatalf("CreatePolicyAuditEvent() error = %v", err)
	}
	if len(repo.inputs) != 1 {
		t.Fatalf("CreateAuditEvent calls = %d, want 1", len(repo.inputs))
	}
	input := repo.inputs[0]
	if input.EventType != "im_capability_policy_updated" || input.ResourceType != "im_capability_policy" {
		t.Fatalf("audit event/resource type = %q/%q", input.EventType, input.ResourceType)
	}
	raw := string(input.Metadata)
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(input.Metadata, &metadata); err != nil {
		t.Fatalf("metadata is not valid JSON: %v (metadata=%s)", err, raw)
	}
	wantKeys := []string{
		"previous_version",
		"version",
		"previous_snapshot_hash",
		"snapshot_hash",
		"changed_features",
	}
	if len(metadata) != len(wantKeys) {
		t.Fatalf("metadata keys = %v, want exactly %v", metadata, wantKeys)
	}
	for _, key := range wantKeys {
		if _, ok := metadata[key]; !ok {
			t.Errorf("metadata missing key %q: %s", key, raw)
		}
	}
	if string(metadata["previous_version"]) != "2" || string(metadata["version"]) != "3" {
		t.Errorf("metadata versions = %s -> %s, want 2 -> 3", metadata["previous_version"], metadata["version"])
	}
	for _, rawHash := range []json.RawMessage{metadata["previous_snapshot_hash"], metadata["snapshot_hash"]} {
		var hash string
		if err := json.Unmarshal(rawHash, &hash); err != nil {
			t.Fatalf("decode hash: %v", err)
		}
		if len(hash) != 64 {
			t.Errorf("snapshot hash length = %d, want 64 hex chars: %q", len(hash), hash)
		}
	}
	for _, forbidden := range []string{
		"SECRET",
		"PASSWORD",
		"TOKEN",
		"snapshot\":",
		"\"rules\"",
		"default_effect",
		"allowed_actor_types",
		record.AppID,
		record.ActorPrincipalID,
		record.RequestID,
	} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("audit metadata must not contain %q: %s", forbidden, raw)
		}
	}
}
