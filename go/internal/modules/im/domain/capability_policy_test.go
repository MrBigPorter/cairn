package im

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
)

func capabilityPolicyAllActorTypes() []ParticipantType {
	return []ParticipantType{
		ParticipantTypeHuman,
		ParticipantTypeBot,
		ParticipantTypeAgent,
		ParticipantTypeOperator,
		ParticipantTypeService,
	}
}

func newCapabilityPolicySnapshot(t *testing.T) CapabilityPolicySnapshot {
	t.Helper()
	return CapabilityPolicySnapshot{
		SchemaVersion: CapabilityPolicySchemaVersion,
		Features: map[string]CapabilityPolicyFeature{
			string(CapabilityFeatureMessageSend): {
				DefaultEffect:     CapabilityPolicyEffectAllow,
				AllowedActorTypes: capabilityPolicyAllActorTypes(),
				Rules:             []CapabilityPolicyRule{},
			},
			string(CapabilityFeatureConversationCreate): {
				DefaultEffect:     CapabilityPolicyEffectAllow,
				AllowedActorTypes: capabilityPolicyAllActorTypes(),
				Rules:             []CapabilityPolicyRule{},
			},
			string(CapabilityFeatureVoiceCall): {
				DefaultEffect:     CapabilityPolicyEffectDeny,
				AllowedActorTypes: []ParticipantType{ParticipantTypeHuman},
				Rules:             []CapabilityPolicyRule{},
			},
		},
	}
}

func cloneCapabilityPolicySnapshot(t *testing.T, snapshot CapabilityPolicySnapshot) CapabilityPolicySnapshot {
	t.Helper()
	out := CapabilityPolicySnapshot{SchemaVersion: snapshot.SchemaVersion}
	if snapshot.Features == nil {
		return out
	}
	out.Features = make(map[string]CapabilityPolicyFeature, len(snapshot.Features))
	for feature, policy := range snapshot.Features {
		copied := CapabilityPolicyFeature{
			DefaultEffect:     policy.DefaultEffect,
			AllowedActorTypes: append([]ParticipantType(nil), policy.AllowedActorTypes...),
		}
		if policy.Rules != nil {
			copied.Rules = make([]CapabilityPolicyRule, len(policy.Rules))
			for i, rule := range policy.Rules {
				copied.Rules[i] = CapabilityPolicyRule{Effect: rule.Effect}
				if rule.Role != nil {
					role := *rule.Role
					copied.Rules[i].Role = &role
				}
				if rule.ConversationType != nil {
					conversationType := *rule.ConversationType
					copied.Rules[i].ConversationType = &conversationType
				}
			}
		}
		out.Features[feature] = copied
	}
	return out
}

func mutateCapabilityPolicyFeature(
	snapshot *CapabilityPolicySnapshot,
	feature CapabilityFeature,
	mutate func(*CapabilityPolicyFeature),
) {
	policy := snapshot.Features[string(feature)]
	mutate(&policy)
	snapshot.Features[string(feature)] = policy
}

func capabilityPolicyMessageSendInput(feature CapabilityFeature) CapabilityPolicyInput {
	return CapabilityPolicyInput{
		AppID:            "app-test",
		PrincipalID:      "principal-test",
		ParticipantID:    "participant-test",
		PrincipalType:    ParticipantTypeHuman,
		ConversationID:   "conversation-test",
		ConversationRole: MemberRoleMember,
		ConversationType: ConversationTypeGroup,
		Feature:          feature,
		MessageType:      MessageTypeText,
	}
}

func assertCapabilityPolicyDecision(
	t *testing.T,
	decision CapabilityPolicyDecision,
	err error,
	wantAllowed bool,
	wantVersion int64,
) {
	t.Helper()
	if err != nil {
		t.Fatalf("AuthorizeByPolicy() error = %v, want nil", err)
	}
	if decision.Allowed != wantAllowed {
		t.Fatalf("decision.Allowed = %v, want %v", decision.Allowed, wantAllowed)
	}
	if decision.PolicyVersion != wantVersion {
		t.Fatalf("decision.PolicyVersion = %d, want %d", decision.PolicyVersion, wantVersion)
	}
}

// Req: 能力策略判定模型
// Type: positive
func TestCapabilityPolicyEvaluator_MatchesMostSpecificRule(t *testing.T) {
	specificAllow := CapabilityPolicyRule{
		Role:             testPtr(MemberRoleMember),
		ConversationType: testPtr(ConversationTypeGroup),
		Effect:           CapabilityPolicyEffectAllow,
	}
	broadDeny := CapabilityPolicyRule{
		Role:   testPtr(MemberRoleMember),
		Effect: CapabilityPolicyEffectDeny,
	}
	cases := []struct {
		name  string
		rules []CapabilityPolicyRule
	}{
		{name: "specific rule first", rules: []CapabilityPolicyRule{specificAllow, broadDeny}},
		{name: "broad rule first", rules: []CapabilityPolicyRule{broadDeny, specificAllow}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := newCapabilityPolicySnapshot(t)
			mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
				policy.DefaultEffect = CapabilityPolicyEffectDeny
				policy.Rules = tc.rules
			})
			decision, err := AuthorizeByPolicy(
				snapshot,
				7,
				capabilityPolicyMessageSendInput(CapabilityFeatureMessageSend),
			)
			assertCapabilityPolicyDecision(t, decision, err, true, 7)
		})
	}
}

// Req: 能力策略判定模型
// Type: positive
func TestCapabilityPolicyEvaluator_RoleOnlyBeatsConversationTypeOnly(t *testing.T) {
	cases := []struct {
		name       string
		roleEffect CapabilityPolicyEffect
		typeEffect CapabilityPolicyEffect
		want       bool
	}{
		{name: "role deny beats conversation type allow", roleEffect: CapabilityPolicyEffectDeny, typeEffect: CapabilityPolicyEffectAllow, want: false},
		{name: "role allow beats conversation type deny", roleEffect: CapabilityPolicyEffectAllow, typeEffect: CapabilityPolicyEffectDeny, want: true},
	}
	orders := []struct {
		name  string
		first int
	}{
		{name: "role rule first", first: 0},
		{name: "conversation type rule first", first: 1},
	}
	for _, tc := range cases {
		for _, order := range orders {
			t.Run(tc.name+"/"+order.name, func(t *testing.T) {
				roleRule := CapabilityPolicyRule{
					Role:   testPtr(MemberRoleMember),
					Effect: tc.roleEffect,
				}
				typeRule := CapabilityPolicyRule{
					ConversationType: testPtr(ConversationTypeGroup),
					Effect:           tc.typeEffect,
				}
				rules := []CapabilityPolicyRule{roleRule, typeRule}
				if order.first == 1 {
					rules = []CapabilityPolicyRule{typeRule, roleRule}
				}
				snapshot := newCapabilityPolicySnapshot(t)
				mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.DefaultEffect = CapabilityPolicyEffectDeny
					policy.Rules = rules
				})
				decision, err := AuthorizeByPolicy(
					snapshot,
					3,
					capabilityPolicyMessageSendInput(CapabilityFeatureMessageSend),
				)
				assertCapabilityPolicyDecision(t, decision, err, tc.want, 3)
			})
		}
	}
}

// Req: 能力策略判定模型
// Type: positive
func TestCapabilityPolicyEvaluator_ActorConstraintNarrowsAllow(t *testing.T) {
	snapshot := newCapabilityPolicySnapshot(t)
	mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
		policy.DefaultEffect = CapabilityPolicyEffectAllow
		policy.AllowedActorTypes = []ParticipantType{ParticipantTypeHuman}
		policy.Rules = []CapabilityPolicyRule{
			{Effect: CapabilityPolicyEffectAllow},
		}
	})
	cases := []struct {
		name        string
		actorType   ParticipantType
		wantAllowed bool
	}{
		{name: "human allowed", actorType: ParticipantTypeHuman, wantAllowed: true},
		{name: "bot rejected", actorType: ParticipantTypeBot, wantAllowed: false},
		{name: "agent rejected", actorType: ParticipantTypeAgent, wantAllowed: false},
		{name: "operator rejected", actorType: ParticipantTypeOperator, wantAllowed: false},
		{name: "service rejected", actorType: ParticipantTypeService, wantAllowed: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := capabilityPolicyMessageSendInput(CapabilityFeatureMessageSend)
			input.PrincipalType = tc.actorType
			decision, err := AuthorizeByPolicy(snapshot, 2, input)
			assertCapabilityPolicyDecision(t, decision, err, tc.wantAllowed, 2)
		})
	}
}

// Req: 能力策略判定模型
// Type: positive
func TestCapabilityPolicyEvaluator_FallsBackToExplicitDefault(t *testing.T) {
	cases := []struct {
		name          string
		defaultEffect CapabilityPolicyEffect
		rules         []CapabilityPolicyRule
		want          bool
	}{
		{
			name:          "explicit deny default",
			defaultEffect: CapabilityPolicyEffectDeny,
			rules:         []CapabilityPolicyRule{{Role: testPtr(MemberRoleOwner), Effect: CapabilityPolicyEffectAllow}},
			want:          false,
		},
		{
			name:          "explicit allow default",
			defaultEffect: CapabilityPolicyEffectAllow,
			rules:         []CapabilityPolicyRule{{Role: testPtr(MemberRoleOwner), Effect: CapabilityPolicyEffectDeny}},
			want:          true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := newCapabilityPolicySnapshot(t)
			mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
				policy.DefaultEffect = tc.defaultEffect
				policy.Rules = tc.rules
			})
			decision, err := AuthorizeByPolicy(
				snapshot,
				4,
				capabilityPolicyMessageSendInput(CapabilityFeatureMessageSend),
			)
			assertCapabilityPolicyDecision(t, decision, err, tc.want, 4)
		})
	}
}

// Req: 能力策略判定模型
// Type: negative
func TestCapabilityPolicyEvaluator_DeniesUnknownFeature(t *testing.T) {
	const unknownFeature CapabilityFeature = "im.unregistered"
	snapshot := newCapabilityPolicySnapshot(t)
	input := capabilityPolicyMessageSendInput(unknownFeature)

	decision, err := AuthorizeByPolicy(snapshot, 5, input)
	assertCapabilityPolicyDecision(t, decision, err, false, 5)

	t.Run("snapshot entry for unregistered feature is ignored", func(t *testing.T) {
		contaminated := cloneCapabilityPolicySnapshot(t, snapshot)
		contaminated.Features[string(unknownFeature)] = CapabilityPolicyFeature{
			DefaultEffect:     CapabilityPolicyEffectAllow,
			AllowedActorTypes: capabilityPolicyAllActorTypes(),
			Rules:             []CapabilityPolicyRule{{Effect: CapabilityPolicyEffectAllow}},
		}
		decision, err := AuthorizeByPolicy(contaminated, 6, input)
		assertCapabilityPolicyDecision(t, decision, err, false, 6)
	})
}

// Req: 能力策略判定模型; 会话创建与后续能力接入
// Type: positive
func TestCapabilityPolicyEvaluator_ConversationCreateUsesEmptyRole(t *testing.T) {
	cases := []struct {
		name  string
		rules []CapabilityPolicyRule
		want  bool
	}{
		{
			name:  "role-only rule does not match empty role",
			rules: []CapabilityPolicyRule{{Role: testPtr(MemberRoleMember), Effect: CapabilityPolicyEffectAllow}},
			want:  false,
		},
		{
			name: "role and conversation type rule does not match empty role",
			rules: []CapabilityPolicyRule{{
				Role:             testPtr(MemberRoleMember),
				ConversationType: testPtr(ConversationTypeGroup),
				Effect:           CapabilityPolicyEffectAllow,
			}},
			want: false,
		},
		{
			name:  "conversation type-only rule matches empty role",
			rules: []CapabilityPolicyRule{{ConversationType: testPtr(ConversationTypeGroup), Effect: CapabilityPolicyEffectAllow}},
			want:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := newCapabilityPolicySnapshot(t)
			mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureConversationCreate, func(policy *CapabilityPolicyFeature) {
				policy.DefaultEffect = CapabilityPolicyEffectDeny
				policy.Rules = tc.rules
			})
			input := CapabilityPolicyInput{
				AppID:            "app-test",
				PrincipalID:      "principal-test",
				ParticipantID:    "participant-test",
				PrincipalType:    ParticipantTypeHuman,
				ConversationRole: "",
				ConversationType: ConversationTypeGroup,
				Feature:          CapabilityFeatureConversationCreate,
			}
			decision, err := AuthorizeByPolicy(snapshot, 8, input)
			assertCapabilityPolicyDecision(t, decision, err, tc.want, 8)
		})
	}
}

// Req: 能力策略判定模型
// Type: negative
func TestCapabilityPolicyEvaluator_DefensiveDenyOnTie(t *testing.T) {
	tieAllow := CapabilityPolicyRule{
		Role:             testPtr(MemberRoleMember),
		ConversationType: testPtr(ConversationTypeGroup),
		Effect:           CapabilityPolicyEffectAllow,
	}
	tieDeny := CapabilityPolicyRule{
		Role:             testPtr(MemberRoleMember),
		ConversationType: testPtr(ConversationTypeGroup),
		Effect:           CapabilityPolicyEffectDeny,
	}
	cases := []struct {
		name  string
		rules []CapabilityPolicyRule
	}{
		{name: "allow first", rules: []CapabilityPolicyRule{tieAllow, tieDeny}},
		{name: "deny first", rules: []CapabilityPolicyRule{tieDeny, tieAllow}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := newCapabilityPolicySnapshot(t)
			mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
				policy.DefaultEffect = CapabilityPolicyEffectAllow
				policy.Rules = tc.rules
			})
			decision, err := AuthorizeByPolicy(
				snapshot,
				9,
				capabilityPolicyMessageSendInput(CapabilityFeatureMessageSend),
			)
			assertCapabilityPolicyDecision(t, decision, err, false, 9)
		})
	}
}

// Req: 能力策略判定模型; 策略输入校验
// Type: negative
func TestCapabilityPolicyEvaluator_RejectsInvalidInputContext(t *testing.T) {
	base := capabilityPolicyMessageSendInput(CapabilityFeatureMessageSend)
	cases := []struct {
		name   string
		mutate func(*CapabilityPolicyInput)
	}{
		{
			name: "missing app id",
			mutate: func(input *CapabilityPolicyInput) {
				input.AppID = ""
			},
		},
		{
			name: "missing principal id",
			mutate: func(input *CapabilityPolicyInput) {
				input.PrincipalID = ""
			},
		},
		{
			name: "missing participant id",
			mutate: func(input *CapabilityPolicyInput) {
				input.ParticipantID = ""
			},
		},
		{
			name: "missing feature",
			mutate: func(input *CapabilityPolicyInput) {
				input.Feature = ""
			},
		},
		{
			name: "missing principal type",
			mutate: func(input *CapabilityPolicyInput) {
				input.PrincipalType = ""
			},
		},
		{
			name: "invalid principal type",
			mutate: func(input *CapabilityPolicyInput) {
				input.PrincipalType = ParticipantType("ROBOT")
			},
		},
		{
			name: "invalid conversation role",
			mutate: func(input *CapabilityPolicyInput) {
				input.ConversationRole = MemberRole("GUEST")
			},
		},
		{
			name: "missing conversation role for message send",
			mutate: func(input *CapabilityPolicyInput) {
				input.ConversationRole = ""
			},
		},
		{
			name: "missing conversation type for message send",
			mutate: func(input *CapabilityPolicyInput) {
				input.ConversationType = ""
			},
		},
		{
			name: "invalid conversation type",
			mutate: func(input *CapabilityPolicyInput) {
				input.ConversationType = ConversationType("CHANNEL")
			},
		},
		{
			name: "conversation create missing conversation type",
			mutate: func(input *CapabilityPolicyInput) {
				input.Feature = CapabilityFeatureConversationCreate
				input.ConversationID = ""
				input.ConversationRole = ""
				input.ConversationType = ""
			},
		},
		{
			name: "conversation create invalid conversation type",
			mutate: func(input *CapabilityPolicyInput) {
				input.Feature = CapabilityFeatureConversationCreate
				input.ConversationID = ""
				input.ConversationRole = ""
				input.ConversationType = ConversationType("CHANNEL")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := base
			tc.mutate(&input)
			decision, err := AuthorizeByPolicy(newCapabilityPolicySnapshot(t), 1, input)
			if err == nil || !errors.Is(err, ErrServiceUnavailable) {
				t.Fatalf("AuthorizeByPolicy() error = %v, decision = %+v, want ErrServiceUnavailable", err, decision)
			}
		})
	}
}

const canonicalCapabilityPolicyJSON = `{"schema_version":1,"features":{"im.conversation.create":{"default_effect":"ALLOW","allowed_actor_types":["AGENT","BOT","HUMAN","OPERATOR","SERVICE"],"rules":[]},"im.message.send":{"default_effect":"ALLOW","allowed_actor_types":["AGENT","BOT","HUMAN","OPERATOR","SERVICE"],"rules":[{"effect":"DENY"},{"conversation_type":"GROUP","effect":"DENY"},{"role":"MEMBER","effect":"ALLOW"},{"role":"MEMBER","conversation_type":"GROUP","effect":"ALLOW"}]},"im.voice.call":{"default_effect":"DENY","allowed_actor_types":["HUMAN"],"rules":[]}}}`

func assertCapabilityPolicyActorSet(t *testing.T, got []ParticipantType, want []ParticipantType) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("allowed_actor_types length = %d, want %d (%v)", len(got), len(want), want)
	}
	seen := make(map[ParticipantType]bool, len(got))
	for _, actorType := range got {
		if seen[actorType] {
			t.Fatalf("allowed_actor_types has duplicate %q: %v", actorType, got)
		}
		seen[actorType] = true
	}
	for _, actorType := range want {
		if !seen[actorType] {
			t.Fatalf("allowed_actor_types = %v, missing %q", got, actorType)
		}
	}
}

// Req: 能力策略判定模型; 基线版本与判定结果
// Type: positive
func TestCapabilityPolicySnapshot_ValidateAndHash(t *testing.T) {
	snapshot := CapabilityPolicySnapshot{
		SchemaVersion: CapabilityPolicySchemaVersion,
		Features: map[string]CapabilityPolicyFeature{
			string(CapabilityFeatureVoiceCall): {
				DefaultEffect:     CapabilityPolicyEffectDeny,
				AllowedActorTypes: []ParticipantType{ParticipantTypeHuman},
				Rules:             nil,
			},
			string(CapabilityFeatureMessageSend): {
				DefaultEffect: CapabilityPolicyEffectAllow,
				AllowedActorTypes: []ParticipantType{
					ParticipantTypeHuman,
					ParticipantTypeBot,
					ParticipantTypeAgent,
					ParticipantTypeOperator,
					ParticipantTypeService,
				},
				Rules: []CapabilityPolicyRule{
					{
						Role:             testPtr(MemberRoleMember),
						ConversationType: testPtr(ConversationTypeGroup),
						Effect:           CapabilityPolicyEffectAllow,
					},
					{Effect: CapabilityPolicyEffectDeny},
					{
						ConversationType: testPtr(ConversationTypeGroup),
						Effect:           CapabilityPolicyEffectDeny,
					},
					{
						Role:   testPtr(MemberRoleMember),
						Effect: CapabilityPolicyEffectAllow,
					},
				},
			},
			string(CapabilityFeatureConversationCreate): {
				DefaultEffect: CapabilityPolicyEffectAllow,
				AllowedActorTypes: []ParticipantType{
					ParticipantTypeService,
					ParticipantTypeOperator,
					ParticipantTypeAgent,
					ParticipantTypeBot,
					ParticipantTypeHuman,
				},
				Rules: []CapabilityPolicyRule{},
			},
		},
	}
	if err := ValidatePolicySnapshot(snapshot); err != nil {
		t.Fatalf("ValidatePolicySnapshot() error = %v, want nil", err)
	}
	canonical, hash, err := ValidateAndHashPolicySnapshot(snapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v, want nil", err)
	}
	if string(canonical) != canonicalCapabilityPolicyJSON {
		t.Fatalf("canonical JSON = %s, want %s", canonical, canonicalCapabilityPolicyJSON)
	}
	wantHash := sha256.Sum256([]byte(canonicalCapabilityPolicyJSON))
	if hash != wantHash {
		t.Fatalf("snapshot hash = %x, want %x", hash, wantHash)
	}
	if len(hash) != sha256.Size {
		t.Fatalf("snapshot hash length = %d, want %d", len(hash), sha256.Size)
	}
}

// Req: 基线版本与判定结果
// Type: positive
func TestBaselinePolicy_DefaultsForRegisteredFeatures(t *testing.T) {
	if CapabilityPolicyBaselineVersion != 0 {
		t.Fatalf("CapabilityPolicyBaselineVersion = %d, want 0", CapabilityPolicyBaselineVersion)
	}
	if CapabilityPolicySchemaVersion != 1 {
		t.Fatalf("CapabilityPolicySchemaVersion = %d, want 1", CapabilityPolicySchemaVersion)
	}
	baseline := NewDefaultPolicySnapshot()
	if baseline.SchemaVersion != CapabilityPolicySchemaVersion {
		t.Fatalf("baseline.SchemaVersion = %d, want %d", baseline.SchemaVersion, CapabilityPolicySchemaVersion)
	}
	if len(baseline.Features) != 3 {
		t.Fatalf("baseline feature count = %d, want 3", len(baseline.Features))
	}

	messageSend, ok := baseline.Features[string(CapabilityFeatureMessageSend)]
	if !ok {
		t.Fatalf("baseline missing %q", CapabilityFeatureMessageSend)
	}
	if messageSend.DefaultEffect != CapabilityPolicyEffectAllow {
		t.Fatalf("%s default effect = %q, want ALLOW", CapabilityFeatureMessageSend, messageSend.DefaultEffect)
	}
	assertCapabilityPolicyActorSet(t, messageSend.AllowedActorTypes, []ParticipantType{
		ParticipantTypeHuman,
		ParticipantTypeBot,
		ParticipantTypeAgent,
		ParticipantTypeOperator,
		ParticipantTypeService,
	})
	if len(messageSend.Rules) != 0 {
		t.Fatalf("%s baseline rules = %v, want empty", CapabilityFeatureMessageSend, messageSend.Rules)
	}

	conversationCreate, ok := baseline.Features[string(CapabilityFeatureConversationCreate)]
	if !ok {
		t.Fatalf("baseline missing %q", CapabilityFeatureConversationCreate)
	}
	if conversationCreate.DefaultEffect != CapabilityPolicyEffectAllow {
		t.Fatalf("%s default effect = %q, want ALLOW", CapabilityFeatureConversationCreate, conversationCreate.DefaultEffect)
	}
	assertCapabilityPolicyActorSet(t, conversationCreate.AllowedActorTypes, []ParticipantType{
		ParticipantTypeHuman,
		ParticipantTypeBot,
		ParticipantTypeAgent,
		ParticipantTypeOperator,
		ParticipantTypeService,
	})
	if len(conversationCreate.Rules) != 0 {
		t.Fatalf("%s baseline rules = %v, want empty", CapabilityFeatureConversationCreate, conversationCreate.Rules)
	}

	voiceCall, ok := baseline.Features[string(CapabilityFeatureVoiceCall)]
	if !ok {
		t.Fatalf("baseline missing %q", CapabilityFeatureVoiceCall)
	}
	if voiceCall.DefaultEffect != CapabilityPolicyEffectDeny {
		t.Fatalf("%s default effect = %q, want DENY", CapabilityFeatureVoiceCall, voiceCall.DefaultEffect)
	}
	assertCapabilityPolicyActorSet(t, voiceCall.AllowedActorTypes, []ParticipantType{ParticipantTypeHuman})
	if len(voiceCall.Rules) != 0 {
		t.Fatalf("%s baseline rules = %v, want empty", CapabilityFeatureVoiceCall, voiceCall.Rules)
	}

	if err := ValidatePolicySnapshot(baseline); err != nil {
		t.Fatalf("baseline ValidatePolicySnapshot() error = %v, want nil", err)
	}
	canonical, hash, err := ValidateAndHashPolicySnapshot(baseline)
	if err != nil {
		t.Fatalf("baseline ValidateAndHashPolicySnapshot() error = %v, want nil", err)
	}
	if len(canonical) == 0 || len(canonical) > MaxCapabilityPolicySnapshotBytes {
		t.Fatalf("baseline canonical length = %d, want (0, %d]", len(canonical), MaxCapabilityPolicySnapshotBytes)
	}
	if hash != sha256.Sum256(canonical) {
		t.Fatalf("baseline hash does not match canonical JSON")
	}

	t.Run("voice call baseline denies human caller", func(t *testing.T) {
		input := CapabilityPolicyInput{
			AppID:         "app-test",
			PrincipalID:   "principal-test",
			ParticipantID: "participant-test",
			PrincipalType: ParticipantTypeHuman,
			Feature:       CapabilityFeatureVoiceCall,
		}
		decision, err := AuthorizeByPolicy(baseline, CapabilityPolicyBaselineVersion, input)
		assertCapabilityPolicyDecision(t, decision, err, false, CapabilityPolicyBaselineVersion)
	})

	t.Run("returns independent snapshot", func(t *testing.T) {
		mutable := NewDefaultPolicySnapshot()
		policy := mutable.Features[string(CapabilityFeatureMessageSend)]
		policy.AllowedActorTypes[0] = ParticipantTypeService
		mutable.Features[string(CapabilityFeatureMessageSend)] = policy
		delete(mutable.Features, string(CapabilityFeatureVoiceCall))

		fresh := NewDefaultPolicySnapshot()
		freshCanonical, _, err := ValidateAndHashPolicySnapshot(fresh)
		if err != nil {
			t.Fatalf("fresh baseline ValidateAndHashPolicySnapshot() error = %v, want nil", err)
		}
		if string(freshCanonical) != string(canonical) {
			t.Fatalf("baseline changed after mutating a previous return value: %s", freshCanonical)
		}
	})
}

// Req: 策略输入校验
// Type: negative
func TestCapabilityPolicySnapshot_Validation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*CapabilityPolicySnapshot)
	}{
		{
			name: "wrong schema version",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				snapshot.SchemaVersion = CapabilityPolicySchemaVersion + 1
			},
		},
		{
			name: "missing registered feature",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				delete(snapshot.Features, string(CapabilityFeatureVoiceCall))
			},
		},
		{
			name: "unknown feature",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				snapshot.Features["im.unknown"] = CapabilityPolicyFeature{
					DefaultEffect:     CapabilityPolicyEffectAllow,
					AllowedActorTypes: []ParticipantType{ParticipantTypeHuman},
					Rules:             []CapabilityPolicyRule{},
				}
			},
		},
		{
			name: "invalid default effect",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.DefaultEffect = CapabilityPolicyEffect("MAYBE")
				})
			},
		},
		{
			name: "invalid rule effect",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.Rules = []CapabilityPolicyRule{{
						Role:   testPtr(MemberRoleMember),
						Effect: CapabilityPolicyEffect("MAYBE"),
					}}
				})
			},
		},
		{
			name: "empty allowed actor types",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.AllowedActorTypes = []ParticipantType{}
				})
			},
		},
		{
			name: "duplicate allowed actor types",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.AllowedActorTypes = []ParticipantType{ParticipantTypeHuman, ParticipantTypeHuman}
				})
			},
		},
		{
			name: "invalid allowed actor type",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.AllowedActorTypes = []ParticipantType{ParticipantType("ROBOT")}
				})
			},
		},
		{
			name: "invalid rule role",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.Rules = []CapabilityPolicyRule{{
						Role:   testPtr(MemberRole("GUEST")),
						Effect: CapabilityPolicyEffectAllow,
					}}
				})
			},
		},
		{
			name: "invalid rule conversation type",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.Rules = []CapabilityPolicyRule{{
						ConversationType: testPtr(ConversationType("CHANNEL")),
						Effect:           CapabilityPolicyEffectAllow,
					}}
				})
			},
		},
		{
			name: "duplicate rule pattern",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.Rules = []CapabilityPolicyRule{
						{
							Role:             testPtr(MemberRoleMember),
							ConversationType: testPtr(ConversationTypeGroup),
							Effect:           CapabilityPolicyEffectAllow,
						},
						{
							Role:             testPtr(MemberRoleMember),
							ConversationType: testPtr(ConversationTypeGroup),
							Effect:           CapabilityPolicyEffectDeny,
						},
					}
				})
			},
		},
		{
			name: "duplicate wildcard rule pattern",
			mutate: func(snapshot *CapabilityPolicySnapshot) {
				mutateCapabilityPolicyFeature(snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.Rules = []CapabilityPolicyRule{
						{Effect: CapabilityPolicyEffectAllow},
						{Effect: CapabilityPolicyEffectDeny},
					}
				})
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := newCapabilityPolicySnapshot(t)
			tc.mutate(&snapshot)
			err := ValidatePolicySnapshot(snapshot)
			if err == nil || !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("ValidatePolicySnapshot() error = %v, want ErrInvalidRequest", err)
			}
		})
	}

	t.Run("valid snapshot passes", func(t *testing.T) {
		snapshot := newCapabilityPolicySnapshot(t)
		if err := ValidatePolicySnapshot(snapshot); err != nil {
			t.Fatalf("ValidatePolicySnapshot() error = %v, want nil", err)
		}
	})
}

// Req: 策略输入校验
// Type: negative
func TestCapabilityPolicySnapshot_RejectsInvalidShapes(t *testing.T) {
	cases := []struct {
		name     string
		valid    bool
		snapshot func(t *testing.T) CapabilityPolicySnapshot
	}{
		{
			name: "zero snapshot",
			snapshot: func(t *testing.T) CapabilityPolicySnapshot {
				t.Helper()
				return CapabilityPolicySnapshot{}
			},
		},
		{
			name: "nil features map",
			snapshot: func(t *testing.T) CapabilityPolicySnapshot {
				t.Helper()
				return CapabilityPolicySnapshot{SchemaVersion: CapabilityPolicySchemaVersion}
			},
		},
		{
			name: "nil allowed actor types",
			snapshot: func(t *testing.T) CapabilityPolicySnapshot {
				t.Helper()
				snapshot := newCapabilityPolicySnapshot(t)
				mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.AllowedActorTypes = nil
				})
				return snapshot
			},
		},
		{
			name:  "nil rules are normalized to empty array",
			valid: true,
			snapshot: func(t *testing.T) CapabilityPolicySnapshot {
				t.Helper()
				snapshot := newCapabilityPolicySnapshot(t)
				mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
					policy.Rules = nil
				})
				return snapshot
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := tc.snapshot(t)
			if tc.valid {
				if err := ValidatePolicySnapshot(snapshot); err != nil {
					t.Fatalf("ValidatePolicySnapshot() error = %v, want nil", err)
				}
				canonical, _, err := ValidateAndHashPolicySnapshot(snapshot)
				if err != nil {
					t.Fatalf("ValidateAndHashPolicySnapshot() error = %v, want nil", err)
				}
				if !strings.Contains(string(canonical), `"rules":[]`) {
					t.Fatalf("canonical JSON = %s, want empty rules arrays", canonical)
				}
				return
			}
			err := ValidatePolicySnapshot(snapshot)
			if err == nil || !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("ValidatePolicySnapshot() error = %v, want ErrInvalidRequest", err)
			}
			_, _, canonicalErr := ValidateAndHashPolicySnapshot(snapshot)
			if canonicalErr == nil || !errors.Is(canonicalErr, ErrInvalidRequest) {
				t.Fatalf("ValidateAndHashPolicySnapshot() error = %v, want ErrInvalidRequest", canonicalErr)
			}
		})
	}
}

// Req: 策略输入校验
// Type: negative
func TestCapabilityPolicySnapshot_RejectsOversizeAndRuleLimit(t *testing.T) {
	allPatterns := func() []CapabilityPolicyRule {
		roles := []*MemberRole{
			nil,
			testPtr(MemberRoleOwner),
			testPtr(MemberRoleAdmin),
			testPtr(MemberRoleMember),
		}
		conversationTypes := []*ConversationType{
			nil,
			testPtr(ConversationTypeDirect),
			testPtr(ConversationTypeGroup),
			testPtr(ConversationTypeSupport),
			testPtr(ConversationTypeBusiness),
		}
		rules := make([]CapabilityPolicyRule, 0, len(roles)*len(conversationTypes))
		for _, role := range roles {
			for _, conversationType := range conversationTypes {
				rule := CapabilityPolicyRule{Effect: CapabilityPolicyEffectAllow}
				if role != nil {
					value := *role
					rule.Role = &value
				}
				if conversationType != nil {
					value := *conversationType
					rule.ConversationType = &value
				}
				rules = append(rules, rule)
			}
		}
		return rules
	}

	t.Run("twenty unique rules are accepted", func(t *testing.T) {
		snapshot := newCapabilityPolicySnapshot(t)
		mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
			policy.Rules = allPatterns()
		})
		if len(snapshot.Features[string(CapabilityFeatureMessageSend)].Rules) != 20 {
			t.Fatalf("test setup produced %d rules, want 20", len(snapshot.Features[string(CapabilityFeatureMessageSend)].Rules))
		}
		if err := ValidatePolicySnapshot(snapshot); err != nil {
			t.Fatalf("ValidatePolicySnapshot() error = %v, want nil", err)
		}
	})

	t.Run("twenty-first rule is rejected", func(t *testing.T) {
		snapshot := newCapabilityPolicySnapshot(t)
		mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
			policy.Rules = append(allPatterns(), CapabilityPolicyRule{Effect: CapabilityPolicyEffectDeny})
		})
		err := ValidatePolicySnapshot(snapshot)
		if err == nil || !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("ValidatePolicySnapshot() error = %v, want ErrInvalidRequest", err)
		}
	})

	t.Run("snapshot larger than 64 KiB is rejected by size guard", func(t *testing.T) {
		snapshot := newCapabilityPolicySnapshot(t)
		oversized := make([]ParticipantType, 0, 9000)
		for i := 0; i < 9000; i++ {
			oversized = append(oversized, ParticipantTypeHuman)
		}
		mutateCapabilityPolicyFeature(&snapshot, CapabilityFeatureMessageSend, func(policy *CapabilityPolicyFeature) {
			policy.AllowedActorTypes = oversized
		})
		canonical, err := encodePolicySnapshot(snapshot)
		if err != nil {
			t.Fatalf("encodePolicySnapshot() error = %v", err)
		}
		if len(canonical) <= MaxCapabilityPolicySnapshotBytes {
			t.Fatalf("test setup canonical size = %d, want > %d", len(canonical), MaxCapabilityPolicySnapshotBytes)
		}
		err = ValidatePolicySnapshot(snapshot)
		if err == nil || !errors.Is(err, ErrInvalidRequest) || !errors.Is(err, errCapabilityPolicySnapshotTooLarge) {
			t.Fatalf("ValidatePolicySnapshot() error = %v, want ErrInvalidRequest and errCapabilityPolicySnapshotTooLarge", err)
		}
	})
}
