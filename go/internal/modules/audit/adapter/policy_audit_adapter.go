package adapter

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	auditrepo "github.com/MrBigPorter/cairn/go/internal/modules/audit/repository"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

const (
	policyAuditEventType    = "im_capability_policy_updated"
	policyAuditResourceType = "im_capability_policy"
)

// AuditEventCreator is the audit persistence boundary used by the policy audit
// adapter.
type AuditEventCreator interface {
	CreateAuditEvent(ctx context.Context, input auditrepo.CreateAuditEventInput) error
}

// policyAuditMetadata is the fixed audit summary payload. It carries versions,
// snapshot hashes, and changed feature names only, never full snapshots, rule
// contents, secrets, or PII.
type policyAuditMetadata struct {
	PreviousVersion      int64    `json:"previous_version"`
	Version              int64    `json:"version"`
	PreviousSnapshotHash string   `json:"previous_snapshot_hash"`
	SnapshotHash         string   `json:"snapshot_hash"`
	ChangedFeatures      []string `json:"changed_features"`
}

// PolicyAuditAdapter implements the IM PolicyAuditEventCreator by mapping neutral
// policy audit events to append-only audit_events rows.
type PolicyAuditAdapter struct {
	repo AuditEventCreator
}

var _ imdomain.PolicyAuditEventCreator = (*PolicyAuditAdapter)(nil)

// NewPolicyAuditAdapter creates a PolicyAuditEventCreator backed by the audit
// repository.
func NewPolicyAuditAdapter(repo AuditEventCreator) *PolicyAuditAdapter {
	return &PolicyAuditAdapter{repo: repo}
}

// CreatePolicyAuditEvent appends one policy-change audit event inside the
// caller's transaction. The mapping fixes event/resource types and writes only
// version, hash, and changed-feature metadata; errors propagate so the update
// rolls back.
func (a *PolicyAuditAdapter) CreatePolicyAuditEvent(ctx context.Context, event imdomain.PolicyAuditEvent) error {
	if a == nil || a.repo == nil {
		return imdomain.NewDomainError(
			imdomain.ErrorCodeServiceUnavailable,
			errors.New("policy audit adapter is not configured"),
		)
	}

	features := make([]string, 0, len(event.ChangedFeatures))
	for _, feature := range event.ChangedFeatures {
		features = append(features, string(feature))
	}
	sort.Strings(features)

	metadata, err := json.Marshal(policyAuditMetadata{
		PreviousVersion:      event.PreviousVersion,
		Version:              event.Version,
		PreviousSnapshotHash: hex.EncodeToString(event.PreviousSnapshotHash[:]),
		SnapshotHash:         hex.EncodeToString(event.SnapshotHash[:]),
		ChangedFeatures:      features,
	})
	if err != nil {
		return imdomain.NewDomainError(imdomain.ErrorCodeServiceUnavailable, err)
	}

	err = a.repo.CreateAuditEvent(ctx, auditrepo.CreateAuditEventInput{
		AppID:              event.AppID,
		EventType:          policyAuditEventType,
		ActorPrincipalID:   event.ActorPrincipalID,
		ActorPrincipalType: string(event.ActorPrincipalType),
		RequestID:          event.RequestID,
		ResourceType:       policyAuditResourceType,
		ResourceID:         event.AppID,
		Metadata:           metadata,
		CreatedAt:          event.CreatedAt,
	})
	if err != nil {
		return imdomain.NewDomainError(imdomain.ErrorCodeServiceUnavailable, err)
	}
	return nil
}
