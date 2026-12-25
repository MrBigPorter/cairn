package im

import (
	"context"
	"errors"
	"sort"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// CapabilityPolicyService owns capability policy evaluation, reads, and
// versioned updates within service-owned transaction boundaries.
type CapabilityPolicyService struct {
	policies   imdomain.CapabilityPolicyRepository
	transactor imdomain.Transactor
	audit      imdomain.PolicyAuditEventCreator
	admin      imdomain.PolicyAdminAuthorizer
	clock      imdomain.Clock
}

var (
	_ imdomain.CapabilityPolicy        = (*CapabilityPolicyService)(nil)
	_ imdomain.CapabilityPolicyManager = (*CapabilityPolicyService)(nil)
)

// NewCapabilityPolicyService constructs the capability policy service from its
// domain ports.
func NewCapabilityPolicyService(
	policies imdomain.CapabilityPolicyRepository,
	transactor imdomain.Transactor,
	audit imdomain.PolicyAuditEventCreator,
	admin imdomain.PolicyAdminAuthorizer,
	clock imdomain.Clock,
) *CapabilityPolicyService {
	return &CapabilityPolicyService{
		policies:   policies,
		transactor: transactor,
		audit:      audit,
		admin:      admin,
		clock:      clock,
	}
}

// Authorize reads the current policy and evaluates one capability request,
// creating the baseline version 0 only when the app has no policy yet.
func (s *CapabilityPolicyService) Authorize(ctx context.Context, input imdomain.CapabilityPolicyInput) (imdomain.CapabilityPolicyDecision, error) {
	var decision imdomain.CapabilityPolicyDecision
	err := s.transactor.WithinTransaction(ctx, func(txtx context.Context) error {
		record, err := s.getOrCreateCurrentPolicyVersion(txtx, input.AppID)
		if err != nil {
			return err
		}

		decision, err = imdomain.AuthorizeByPolicy(record.Snapshot, record.Version, input)
		return err
	})
	if err != nil {
		return imdomain.CapabilityPolicyDecision{}, err
	}
	return decision, nil
}

// GetCurrentPolicy ensures the app baseline exists and returns the current policy version.
func (s *CapabilityPolicyService) GetCurrentPolicy(ctx context.Context, appID string) (imdomain.CapabilityPolicyCurrent, error) {
	var current imdomain.CapabilityPolicyCurrent
	err := s.transactor.WithinTransaction(ctx, func(txtx context.Context) error {
		record, err := s.getOrCreateCurrentPolicyVersion(txtx, appID)
		if err != nil {
			return err
		}

		current = imdomain.CapabilityPolicyCurrent{
			AppID:        record.AppID,
			Version:      record.Version,
			Snapshot:     record.Snapshot,
			SnapshotHash: record.SnapshotHash,
		}
		return nil
	})
	if err != nil {
		return imdomain.CapabilityPolicyCurrent{}, err
	}
	return current, nil
}

// getOrCreateCurrentPolicyVersion returns the current policy version inside an
// active transaction, creating and rereading the baseline when the app has none.
func (s *CapabilityPolicyService) getOrCreateCurrentPolicyVersion(ctx context.Context, appID string) (imdomain.CapabilityPolicyVersionRecord, error) {
	record, found, err := s.policies.GetCurrentVersion(ctx, appID)
	if err != nil {
		return imdomain.CapabilityPolicyVersionRecord{}, policyUnavailable(err)
	}
	if !found {
		baseline := imdomain.NewDefaultPolicySnapshot()
		_, hash, hashErr := imdomain.ValidateAndHashPolicySnapshot(baseline)
		if hashErr != nil {
			return imdomain.CapabilityPolicyVersionRecord{}, policyUnavailable(hashErr)
		}
		if createErr := s.policies.CreateBaselineIfAbsent(ctx, appID, baseline, hash, s.clock.Now()); createErr != nil {
			return imdomain.CapabilityPolicyVersionRecord{}, policyUnavailable(createErr)
		}
		record, found, err = s.policies.GetCurrentVersion(ctx, appID)
		if err != nil {
			return imdomain.CapabilityPolicyVersionRecord{}, policyUnavailable(err)
		}
		if !found {
			return imdomain.CapabilityPolicyVersionRecord{}, policyUnavailable(errors.New("capability policy baseline missing"))
		}
	}

	_, computedHash, err := imdomain.ValidateAndHashPolicySnapshot(record.Snapshot)
	if err != nil || computedHash != record.SnapshotHash {
		return imdomain.CapabilityPolicyVersionRecord{}, policyUnavailable(errors.New("capability policy snapshot corrupt"))
	}
	return record, nil
}

// UpdatePolicy validates and persists one policy update with its audit event in
// a single transaction.
func (s *CapabilityPolicyService) UpdatePolicy(ctx context.Context, input imdomain.CapabilityPolicyUpdateInput) (imdomain.CapabilityPolicyUpdateResult, error) {
	var result imdomain.CapabilityPolicyUpdateResult
	err := s.transactor.WithinTransaction(ctx, func(txtx context.Context) error {
		if err := s.admin.AuthorizePolicyAdmin(txtx, imdomain.PolicyAdminInput{
			AppID:         input.AppID,
			PrincipalID:   input.PrincipalID,
			PrincipalType: input.PrincipalType,
			Scopes:        input.Scopes,
		}); err != nil {
			return err
		}

		_, snapshotHash, err := imdomain.ValidateAndHashPolicySnapshot(input.Snapshot)
		if err != nil {
			return err
		}

		now := s.clock.Now()
		baseline := imdomain.NewDefaultPolicySnapshot()
		_, baselineHash, err := imdomain.ValidateAndHashPolicySnapshot(baseline)
		if err != nil {
			return policyUnavailable(err)
		}
		if err := s.policies.CreateBaselineIfAbsent(txtx, input.AppID, baseline, baselineHash, now); err != nil {
			return policyUpdateError(err)
		}

		currentVersion, found, err := s.policies.GetCurrentVersionForUpdate(txtx, input.AppID)
		if err != nil {
			return policyUpdateError(err)
		}
		if !found {
			return policyUnavailable(errors.New("capability policy baseline missing"))
		}
		if currentVersion != input.ExpectedVersion {
			return imdomain.ErrConflict
		}

		record, found, err := s.policies.GetCurrentVersion(txtx, input.AppID)
		if err != nil {
			return policyUpdateError(err)
		}
		if !found || record.Version != currentVersion {
			return policyUnavailable(errors.New("capability policy current version mismatch"))
		}
		_, storedHash, err := imdomain.ValidateAndHashPolicySnapshot(record.Snapshot)
		if err != nil || storedHash != record.SnapshotHash {
			return policyUnavailable(errors.New("capability policy snapshot corrupt"))
		}
		if snapshotHash == record.SnapshotHash {
			return imdomain.ErrInvalidRequest
		}

		nextVersion := currentVersion + 1
		principalID := input.PrincipalID
		principalType := input.PrincipalType
		requestID := input.RequestID
		versionRecord := imdomain.CapabilityPolicyVersionRecord{
			AppID:                  input.AppID,
			Version:                nextVersion,
			Snapshot:               input.Snapshot,
			SnapshotHash:           snapshotHash,
			CreatedByPrincipalID:   &principalID,
			CreatedByPrincipalType: &principalType,
			RequestID:              &requestID,
			CreatedAt:              now,
		}
		if err := s.policies.CreateVersionAndUpdateHead(txtx, versionRecord, currentVersion, now); err != nil {
			return policyUpdateError(err)
		}

		if err := s.audit.CreatePolicyAuditEvent(txtx, imdomain.PolicyAuditEvent{
			AppID:                input.AppID,
			ActorPrincipalID:     input.PrincipalID,
			ActorPrincipalType:   input.PrincipalType,
			RequestID:            input.RequestID,
			PreviousVersion:      currentVersion,
			Version:              nextVersion,
			PreviousSnapshotHash: record.SnapshotHash,
			SnapshotHash:         snapshotHash,
			ChangedFeatures:      listChangedCapabilityFeatures(record.Snapshot, input.Snapshot),
			CreatedAt:            now,
		}); err != nil {
			return policyUnavailable(err)
		}

		result = imdomain.CapabilityPolicyUpdateResult{
			Version:      nextVersion,
			Snapshot:     input.Snapshot,
			SnapshotHash: snapshotHash,
		}
		return nil
	})
	if err != nil {
		return imdomain.CapabilityPolicyUpdateResult{}, err
	}
	return result, nil
}

func policyUpdateError(err error) error {
	if errors.Is(err, imdomain.ErrInvalidRequest) ||
		errors.Is(err, imdomain.ErrConflict) ||
		errors.Is(err, imdomain.ErrForbidden) {
		return err
	}
	return policyUnavailable(err)
}

func listChangedCapabilityFeatures(previous, next imdomain.CapabilityPolicySnapshot) []imdomain.CapabilityFeature {
	features := []imdomain.CapabilityFeature{
		imdomain.CapabilityFeatureMessageSend,
		imdomain.CapabilityFeatureConversationCreate,
		imdomain.CapabilityFeatureVoiceCall,
	}
	changed := make([]imdomain.CapabilityFeature, 0, len(features))
	for _, feature := range features {
		previousPolicy, previousFound := previous.Features[string(feature)]
		nextPolicy, nextFound := next.Features[string(feature)]
		if !previousFound || !nextFound || !capabilityPolicyFeatureEqual(previousPolicy, nextPolicy) {
			changed = append(changed, feature)
		}
	}
	return changed
}

func capabilityPolicyFeatureEqual(left, right imdomain.CapabilityPolicyFeature) bool {
	if left.DefaultEffect != right.DefaultEffect {
		return false
	}
	if len(left.AllowedActorTypes) != len(right.AllowedActorTypes) ||
		len(left.Rules) != len(right.Rules) {
		return false
	}

	leftActors := append([]imdomain.ParticipantType(nil), left.AllowedActorTypes...)
	rightActors := append([]imdomain.ParticipantType(nil), right.AllowedActorTypes...)
	sort.Slice(leftActors, func(i, j int) bool { return leftActors[i] < leftActors[j] })
	sort.Slice(rightActors, func(i, j int) bool { return rightActors[i] < rightActors[j] })
	for i := range leftActors {
		if leftActors[i] != rightActors[i] {
			return false
		}
	}

	leftRules := append([]imdomain.CapabilityPolicyRule(nil), left.Rules...)
	rightRules := append([]imdomain.CapabilityPolicyRule(nil), right.Rules...)
	sort.SliceStable(leftRules, func(i, j int) bool {
		return capabilityPolicyRuleKey(leftRules[i]) < capabilityPolicyRuleKey(leftRules[j])
	})
	sort.SliceStable(rightRules, func(i, j int) bool {
		return capabilityPolicyRuleKey(rightRules[i]) < capabilityPolicyRuleKey(rightRules[j])
	})
	for i := range leftRules {
		if !capabilityPolicyRuleEqual(leftRules[i], rightRules[i]) {
			return false
		}
	}
	return true
}

func capabilityPolicyRuleKey(rule imdomain.CapabilityPolicyRule) string {
	role := ""
	if rule.Role != nil {
		role = string(*rule.Role)
	}
	conversationType := ""
	if rule.ConversationType != nil {
		conversationType = string(*rule.ConversationType)
	}
	return role + "\x00" + conversationType + "\x00" + string(rule.Effect)
}

func capabilityPolicyRuleEqual(left, right imdomain.CapabilityPolicyRule) bool {
	if left.Effect != right.Effect {
		return false
	}
	if (left.Role == nil) != (right.Role == nil) {
		return false
	}
	if left.Role != nil && *left.Role != *right.Role {
		return false
	}
	if (left.ConversationType == nil) != (right.ConversationType == nil) {
		return false
	}
	if left.ConversationType != nil && *left.ConversationType != *right.ConversationType {
		return false
	}
	return true
}

func policyUnavailable(err error) error {
	if errors.Is(err, imdomain.ErrServiceUnavailable) {
		return err
	}
	return imdomain.NewDomainError(imdomain.ErrorCodeServiceUnavailable, err)
}
