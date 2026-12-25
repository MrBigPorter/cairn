package im

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// CapabilityPolicyEffect is the effect applied by a capability policy rule or default.
type CapabilityPolicyEffect string

const (
	// CapabilityPolicyEffectAllow allows the capability.
	CapabilityPolicyEffectAllow CapabilityPolicyEffect = "ALLOW"
	// CapabilityPolicyEffectDeny denies the capability.
	CapabilityPolicyEffectDeny CapabilityPolicyEffect = "DENY"
)

// CapabilityPolicyRule matches an optional member role and conversation type.
// A nil Role or ConversationType matches any value.
type CapabilityPolicyRule struct {
	Role             *MemberRole            `json:"role,omitempty"`
	ConversationType *ConversationType      `json:"conversation_type,omitempty"`
	Effect           CapabilityPolicyEffect `json:"effect"`
}

// CapabilityFeature is a capability controlled by an app-level policy.
type CapabilityFeature string

const (
	// CapabilityFeatureMessageSend is the IM message send capability.
	CapabilityFeatureMessageSend CapabilityFeature = "im.message.send"
	// CapabilityFeatureConversationCreate is the IM conversation creation capability.
	CapabilityFeatureConversationCreate CapabilityFeature = "im.conversation.create"
	// CapabilityFeatureVoiceCall is the IM voice call capability.
	CapabilityFeatureVoiceCall CapabilityFeature = "im.voice.call"
)

// Capability policy snapshot constants.
const (
	// CapabilityPolicySchemaVersion is the supported snapshot JSON schema version.
	CapabilityPolicySchemaVersion = 1
	// CapabilityPolicyBaselineVersion is the initial system-generated policy version.
	CapabilityPolicyBaselineVersion = 0
	// MaxCapabilityPolicySnapshotBytes is the maximum canonical snapshot size in bytes.
	MaxCapabilityPolicySnapshotBytes = 65536
)

// CapabilityPolicyFeature configures one capability for an app.
type CapabilityPolicyFeature struct {
	DefaultEffect     CapabilityPolicyEffect `json:"default_effect"`
	AllowedActorTypes []ParticipantType      `json:"allowed_actor_types"`
	Rules             []CapabilityPolicyRule `json:"rules"`
}

// CapabilityPolicySnapshot is the full capability policy for one app at one version.
type CapabilityPolicySnapshot struct {
	SchemaVersion int                                `json:"schema_version"`
	Features      map[string]CapabilityPolicyFeature `json:"features"`
}

// CapabilityPolicyInput is the request context used to evaluate one capability policy.
type CapabilityPolicyInput struct {
	AppID            string
	PrincipalID      string
	ParticipantID    string
	PrincipalType    ParticipantType
	ConversationID   string
	ConversationRole MemberRole
	ConversationType ConversationType
	Feature          CapabilityFeature
	MessageType      MessageType
}

// CapabilityPolicyDecision is the result of evaluating one capability request.
type CapabilityPolicyDecision struct {
	Allowed       bool
	PolicyVersion int64
}

// NewDefaultPolicySnapshot returns the default baseline (version 0) policy
// snapshot for registered features. Each call returns a fresh copy so callers
// cannot mutate shared default data.
func NewDefaultPolicySnapshot() CapabilityPolicySnapshot {
	return CapabilityPolicySnapshot{
		SchemaVersion: CapabilityPolicySchemaVersion,
		Features: map[string]CapabilityPolicyFeature{
			string(CapabilityFeatureMessageSend): {
				DefaultEffect: CapabilityPolicyEffectAllow,
				AllowedActorTypes: []ParticipantType{
					ParticipantTypeHuman,
					ParticipantTypeBot,
					ParticipantTypeAgent,
					ParticipantTypeOperator,
					ParticipantTypeService,
				},
				Rules: []CapabilityPolicyRule{},
			},
			string(CapabilityFeatureConversationCreate): {
				DefaultEffect: CapabilityPolicyEffectAllow,
				AllowedActorTypes: []ParticipantType{
					ParticipantTypeHuman,
					ParticipantTypeBot,
					ParticipantTypeAgent,
					ParticipantTypeOperator,
					ParticipantTypeService,
				},
				Rules: []CapabilityPolicyRule{},
			},
			string(CapabilityFeatureVoiceCall): {
				DefaultEffect: CapabilityPolicyEffectDeny,
				AllowedActorTypes: []ParticipantType{
					ParticipantTypeHuman,
				},
				Rules: []CapabilityPolicyRule{},
			},
		},
	}
}

// errCapabilityPolicySnapshotTooLarge identifies the canonical size guard so
// callers can distinguish it from other invalid-request failures.
var errCapabilityPolicySnapshotTooLarge = errors.New("capability policy snapshot exceeds size limit")

// ValidatePolicySnapshot checks that a capability policy snapshot is
// structurally valid: supported schema version, exactly the registered feature
// set, within the size limit, and valid per-feature settings and rules.
// Every validation failure wraps ErrInvalidRequest.
func ValidatePolicySnapshot(snapshot CapabilityPolicySnapshot) error {
	// Reject snapshots produced for a different schema version.
	if snapshot.SchemaVersion != CapabilityPolicySchemaVersion {
		return fmt.Errorf("unsupported schema version: %d: %w", snapshot.SchemaVersion, ErrInvalidRequest)
	}
	// A snapshot must carry a feature map, even if it only contains defaults.
	if snapshot.Features == nil {
		return fmt.Errorf("features must not be nil: %w", ErrInvalidRequest)
	}

	registered := []CapabilityFeature{
		CapabilityFeatureMessageSend,
		CapabilityFeatureConversationCreate,
		CapabilityFeatureVoiceCall,
	}

	// The feature map must contain exactly the registered features: a matching
	// count rules out unknown extras, and the loop below rules out missing ones.
	if len(snapshot.Features) != len(registered) {
		return fmt.Errorf("feature count = %d, want %d: %w", len(snapshot.Features), len(registered), ErrInvalidRequest)
	}
	for _, feature := range registered {
		if _, ok := snapshot.Features[string(feature)]; !ok {
			return fmt.Errorf("missing registered feature %q: %w", feature, ErrInvalidRequest)
		}
	}

	// Reject snapshots whose canonical JSON exceeds the size limit before
	// walking individual feature rules so the guard cannot be masked by an
	// earlier semantic error.
	canonical, err := encodePolicySnapshot(snapshot)
	if err != nil {
		return fmt.Errorf("canonicalize snapshot: %v: %w", err, ErrInvalidRequest)
	}
	if len(canonical) > MaxCapabilityPolicySnapshotBytes {
		return fmt.Errorf("snapshot size = %d bytes, limit = %d: %w: %w", len(canonical), MaxCapabilityPolicySnapshotBytes, ErrInvalidRequest, errCapabilityPolicySnapshotTooLarge)
	}

	// Validate the settings and rules of every registered feature.
	for _, feature := range registered {
		policy := snapshot.Features[string(feature)]
		if err := validateCapabilityPolicyFeature(policy); err != nil {
			return fmt.Errorf("feature %q: %w", feature, err)
		}
	}

	return nil
}

// maxCapabilityPolicyRulesPerFeature is the maximum number of rules per feature.
const maxCapabilityPolicyRulesPerFeature = 20

// capabilityPolicyRulePattern identifies a rule's match pattern; nil role or
// conversation type is tracked separately from its zero value because it means
// "match any".
type capabilityPolicyRulePattern struct {
	role                MemberRole
	conversationType    ConversationType
	hasRole             bool
	hasConversationType bool
}

// validateCapabilityPolicyFeature validates the default effect, allowed actor
// types and rules configured for one feature.
func validateCapabilityPolicyFeature(policy CapabilityPolicyFeature) error {
	// The default effect must be an explicit ALLOW or DENY.
	if policy.DefaultEffect != CapabilityPolicyEffectAllow && policy.DefaultEffect != CapabilityPolicyEffectDeny {
		return fmt.Errorf("invalid default effect %q: %w", policy.DefaultEffect, ErrInvalidRequest)
	}

	// At least one actor type must be allowed, and each must be unique and valid.
	if len(policy.AllowedActorTypes) == 0 {
		return fmt.Errorf("allowed actor types must not be empty: %w", ErrInvalidRequest)
	}
	seenActorTypes := make(map[ParticipantType]struct{}, len(policy.AllowedActorTypes))
	for _, actorType := range policy.AllowedActorTypes {
		if !actorType.Valid() {
			return fmt.Errorf("invalid allowed actor type %q: %w", actorType, ErrInvalidRequest)
		}
		if _, ok := seenActorTypes[actorType]; ok {
			return fmt.Errorf("duplicate allowed actor type %q: %w", actorType, ErrInvalidRequest)
		}
		seenActorTypes[actorType] = struct{}{}
	}

	// Cap the number of rules per feature.
	if len(policy.Rules) > maxCapabilityPolicyRulesPerFeature {
		return fmt.Errorf("rule count = %d, limit = %d: %w", len(policy.Rules), maxCapabilityPolicyRulesPerFeature, ErrInvalidRequest)
	}

	// Validate each rule and reject duplicate match patterns.
	seenPatterns := make(map[capabilityPolicyRulePattern]struct{}, len(policy.Rules))
	for _, rule := range policy.Rules {
		if rule.Effect != CapabilityPolicyEffectAllow && rule.Effect != CapabilityPolicyEffectDeny {
			return fmt.Errorf("invalid rule effect %q: %w", rule.Effect, ErrInvalidRequest)
		}
		pattern := capabilityPolicyRulePattern{}
		if rule.Role != nil {
			if !rule.Role.Valid() {
				return fmt.Errorf("invalid rule role %q: %w", *rule.Role, ErrInvalidRequest)
			}
			pattern.role = *rule.Role
			pattern.hasRole = true
		}
		if rule.ConversationType != nil {
			if !rule.ConversationType.Valid() {
				return fmt.Errorf("invalid rule conversation type %q: %w", *rule.ConversationType, ErrInvalidRequest)
			}
			pattern.conversationType = *rule.ConversationType
			pattern.hasConversationType = true
		}
		if _, ok := seenPatterns[pattern]; ok {
			return fmt.Errorf("duplicate rule pattern: %w", ErrInvalidRequest)
		}
		seenPatterns[pattern] = struct{}{}
	}

	return nil
}

// canonicalCapabilityPolicySnapshot is the canonical JSON shape of a policy
// snapshot: features are a map (sorted by key when marshaled), actor types and
// rules are sorted, and nil rules become an empty array.
type canonicalCapabilityPolicySnapshot struct {
	SchemaVersion int                                         `json:"schema_version"`
	Features      map[string]canonicalCapabilityPolicyFeature `json:"features"`
}

// canonicalCapabilityPolicyFeature is the canonical JSON shape of one feature policy.
type canonicalCapabilityPolicyFeature struct {
	DefaultEffect     CapabilityPolicyEffect          `json:"default_effect"`
	AllowedActorTypes []ParticipantType               `json:"allowed_actor_types"`
	Rules             []canonicalCapabilityPolicyRule `json:"rules"`
}

// canonicalCapabilityPolicyRule is the canonical JSON shape of one policy rule.
type canonicalCapabilityPolicyRule struct {
	Role             *MemberRole            `json:"role,omitempty"`
	ConversationType *ConversationType      `json:"conversation_type,omitempty"`
	Effect           CapabilityPolicyEffect `json:"effect"`
}

// encodePolicySnapshot encodes a snapshot into its canonical JSON
// representation without mutating the input snapshot. It assumes the schema
// version and exact feature set checks have already passed.
func encodePolicySnapshot(snapshot CapabilityPolicySnapshot) ([]byte, error) {
	canonical := canonicalCapabilityPolicySnapshot{
		SchemaVersion: snapshot.SchemaVersion,
		Features:      make(map[string]canonicalCapabilityPolicyFeature, len(snapshot.Features)),
	}
	for key, policy := range snapshot.Features {
		actorTypes := make([]ParticipantType, len(policy.AllowedActorTypes))
		copy(actorTypes, policy.AllowedActorTypes)
		sort.Slice(actorTypes, func(i, j int) bool { return actorTypes[i] < actorTypes[j] })

		rules := make([]canonicalCapabilityPolicyRule, 0, len(policy.Rules))
		for _, rule := range policy.Rules {
			canonicalRule := canonicalCapabilityPolicyRule{Effect: rule.Effect}
			if rule.Role != nil {
				role := *rule.Role
				canonicalRule.Role = &role
			}
			if rule.ConversationType != nil {
				conversationType := *rule.ConversationType
				canonicalRule.ConversationType = &conversationType
			}
			rules = append(rules, canonicalRule)
		}
		sort.SliceStable(rules, func(i, j int) bool {
			leftRole, rightRole := "", ""
			if rules[i].Role != nil {
				leftRole = string(*rules[i].Role)
			}
			if rules[j].Role != nil {
				rightRole = string(*rules[j].Role)
			}
			if leftRole != rightRole {
				return leftRole < rightRole
			}
			leftType, rightType := "", ""
			if rules[i].ConversationType != nil {
				leftType = string(*rules[i].ConversationType)
			}
			if rules[j].ConversationType != nil {
				rightType = string(*rules[j].ConversationType)
			}
			return leftType < rightType
		})

		canonical.Features[key] = canonicalCapabilityPolicyFeature{
			DefaultEffect:     policy.DefaultEffect,
			AllowedActorTypes: actorTypes,
			Rules:             rules,
		}
	}
	return json.Marshal(canonical)
}

// ValidateAndHashPolicySnapshot validates a policy snapshot, encodes it as
// canonical JSON, and returns the encoding together with its SHA-256 hash.
func ValidateAndHashPolicySnapshot(snapshot CapabilityPolicySnapshot) ([]byte, [32]byte, error) {
	if err := ValidatePolicySnapshot(snapshot); err != nil {
		return nil, [32]byte{}, err
	}
	canonical, err := encodePolicySnapshot(snapshot)
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("canonicalize snapshot: %v: %w", err, ErrInvalidRequest)
	}
	return canonical, sha256.Sum256(canonical), nil
}

// isRegisteredCapabilityFeature reports whether feature is in the fixed registry.
func isRegisteredCapabilityFeature(feature CapabilityFeature) bool {
	switch feature {
	case CapabilityFeatureMessageSend, CapabilityFeatureConversationCreate, CapabilityFeatureVoiceCall:
		return true
	default:
		return false
	}
}

// validateCapabilityPolicyInput checks that the evaluation context supplied by
// the caller is complete and internally consistent. Failures are technical
// errors (ErrServiceUnavailable) rather than policy denials.
func validateCapabilityPolicyInput(input CapabilityPolicyInput) error {
	if input.AppID == "" {
		return fmt.Errorf("app id is required: %w", ErrServiceUnavailable)
	}
	if input.PrincipalID == "" {
		return fmt.Errorf("principal id is required: %w", ErrServiceUnavailable)
	}
	if input.ParticipantID == "" {
		return fmt.Errorf("participant id is required: %w", ErrServiceUnavailable)
	}
	if input.Feature == "" {
		return fmt.Errorf("feature is required: %w", ErrServiceUnavailable)
	}
	if !input.PrincipalType.Valid() {
		return fmt.Errorf("invalid principal type %q: %w", input.PrincipalType, ErrServiceUnavailable)
	}
	if input.ConversationRole != "" && !input.ConversationRole.Valid() {
		return fmt.Errorf("invalid conversation role %q: %w", input.ConversationRole, ErrServiceUnavailable)
	}
	if input.ConversationType != "" && !input.ConversationType.Valid() {
		return fmt.Errorf("invalid conversation type %q: %w", input.ConversationType, ErrServiceUnavailable)
	}
	if input.MessageType != "" && !input.MessageType.Valid() {
		return fmt.Errorf("invalid message type %q: %w", input.MessageType, ErrServiceUnavailable)
	}

	switch input.Feature {
	case CapabilityFeatureMessageSend:
		// Message send always targets an existing conversation and membership.
		if input.ConversationRole == "" {
			return fmt.Errorf("conversation role is required for message send: %w", ErrServiceUnavailable)
		}
		if input.ConversationType == "" {
			return fmt.Errorf("conversation type is required for message send: %w", ErrServiceUnavailable)
		}
	case CapabilityFeatureConversationCreate:
		// Conversation creation happens before any membership exists.
		if input.ConversationRole != "" {
			return fmt.Errorf("conversation role must be empty for conversation create: %w", ErrServiceUnavailable)
		}
		if input.ConversationType == "" {
			return fmt.Errorf("conversation type is required for conversation create: %w", ErrServiceUnavailable)
		}
	}

	return nil
}

// capabilityPolicyRulePrecision returns whether rule matches input and, if so,
// how specific it is: role+conversation type (3), role only (2), conversation
// type only (1), or global (0).
func capabilityPolicyRulePrecision(rule CapabilityPolicyRule, input CapabilityPolicyInput) (int, bool) {
	precision := 0
	if rule.Role != nil {
		if input.ConversationRole == "" || *rule.Role != input.ConversationRole {
			return 0, false
		}
		precision += 2
	}
	if rule.ConversationType != nil {
		if input.ConversationType == "" || *rule.ConversationType != input.ConversationType {
			return 0, false
		}
		precision++
	}
	return precision, true
}

// AuthorizeByPolicy checks one capability request against a policy snapshot
// and returns the allow/deny decision with the evaluated policy version.
func AuthorizeByPolicy(snapshot CapabilityPolicySnapshot, policyVersion int64, input CapabilityPolicyInput) (CapabilityPolicyDecision, error) {
	if err := validateCapabilityPolicyInput(input); err != nil {
		return CapabilityPolicyDecision{}, err
	}

	deny := CapabilityPolicyDecision{Allowed: false, PolicyVersion: policyVersion}
	allow := CapabilityPolicyDecision{Allowed: true, PolicyVersion: policyVersion}

	// Unregistered features are always denied, even if a snapshot contains a
	// stray entry for them.
	if !isRegisteredCapabilityFeature(input.Feature) {
		return deny, nil
	}
	policy, ok := snapshot.Features[string(input.Feature)]
	if !ok {
		return CapabilityPolicyDecision{}, fmt.Errorf("registered feature %q missing from snapshot: %w", input.Feature, ErrServiceUnavailable)
	}

	// allowed_actor_types is a hard gate applied before rules.
	actorAllowed := false
	for _, actorType := range policy.AllowedActorTypes {
		if actorType == input.PrincipalType {
			actorAllowed = true
			break
		}
	}
	if !actorAllowed {
		return deny, nil
	}

	// Pick the most specific matching rule; ties resolve to DENY defensively.
	bestPrecision := -1
	bestEffect := CapabilityPolicyEffect("")
	matched := false
	for _, rule := range policy.Rules {
		precision, matches := capabilityPolicyRulePrecision(rule, input)
		if !matches {
			continue
		}
		switch {
		case precision > bestPrecision:
			bestPrecision = precision
			bestEffect = rule.Effect
			matched = true
		case precision == bestPrecision && rule.Effect == CapabilityPolicyEffectDeny:
			bestEffect = CapabilityPolicyEffectDeny
		}
	}

	effect := policy.DefaultEffect
	if matched {
		effect = bestEffect
	}
	if effect == CapabilityPolicyEffectAllow {
		return allow, nil
	}
	return deny, nil
}
