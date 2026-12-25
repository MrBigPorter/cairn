package handler

import (
	"bytes"
	"encoding/json"
	"errors"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

type capabilityPolicyRuleRequest struct {
	Role             *imdomain.MemberRole
	ConversationType *imdomain.ConversationType
	Effect           imdomain.CapabilityPolicyEffect
}

func (req *capabilityPolicyRuleRequest) UnmarshalJSON(data []byte) error {
	raw, err := decodeStrictObject(data, []string{"effect"}, []string{"role", "conversation_type"})
	if err != nil {
		return err
	}
	var effect imdomain.CapabilityPolicyEffect
	if err := json.Unmarshal(raw["effect"], &effect); err != nil {
		return err
	}
	rule := capabilityPolicyRuleRequest{Effect: effect}
	if value, ok := raw["role"]; ok {
		var role imdomain.MemberRole
		if err := json.Unmarshal(value, &role); err != nil {
			return err
		}
		rule.Role = &role
	}
	if value, ok := raw["conversation_type"]; ok {
		var conversationType imdomain.ConversationType
		if err := json.Unmarshal(value, &conversationType); err != nil {
			return err
		}
		rule.ConversationType = &conversationType
	}
	*req = rule
	return nil
}

func (req capabilityPolicyRuleRequest) toDomain() imdomain.CapabilityPolicyRule {
	rule := imdomain.CapabilityPolicyRule{Effect: req.Effect}
	if req.Role != nil {
		role := *req.Role
		rule.Role = &role
	}
	if req.ConversationType != nil {
		conversationType := *req.ConversationType
		rule.ConversationType = &conversationType
	}
	return rule
}

type capabilityPolicyFeatureRequest struct {
	DefaultEffect     imdomain.CapabilityPolicyEffect
	AllowedActorTypes []imdomain.ParticipantType
	Rules             []capabilityPolicyRuleRequest
}

func (req *capabilityPolicyFeatureRequest) UnmarshalJSON(data []byte) error {
	raw, err := decodeStrictObject(
		data,
		[]string{"default_effect", "allowed_actor_types", "rules"},
		nil,
	)
	if err != nil {
		return err
	}
	var feature capabilityPolicyFeatureRequest
	if err := json.Unmarshal(raw["default_effect"], &feature.DefaultEffect); err != nil {
		return err
	}
	if err := json.Unmarshal(raw["allowed_actor_types"], &feature.AllowedActorTypes); err != nil {
		return err
	}
	rulesJSON := bytes.TrimSpace(raw["rules"])
	if len(rulesJSON) == 0 || rulesJSON[0] != '[' {
		return errors.New("rules must be a JSON array")
	}
	if err := json.Unmarshal(rulesJSON, &feature.Rules); err != nil {
		return err
	}
	*req = feature
	return nil
}

func (req capabilityPolicyFeatureRequest) toDomain() imdomain.CapabilityPolicyFeature {
	actorTypes := make([]imdomain.ParticipantType, len(req.AllowedActorTypes))
	copy(actorTypes, req.AllowedActorTypes)
	rules := make([]imdomain.CapabilityPolicyRule, 0, len(req.Rules))
	for _, rule := range req.Rules {
		rules = append(rules, rule.toDomain())
	}
	return imdomain.CapabilityPolicyFeature{
		DefaultEffect:     req.DefaultEffect,
		AllowedActorTypes: actorTypes,
		Rules:             rules,
	}
}

type updateCapabilityPolicyRequest struct {
	expectedVersion int64
	snapshot        imdomain.CapabilityPolicySnapshot
}

func (req *updateCapabilityPolicyRequest) UnmarshalJSON(data []byte) error {
	raw, err := decodeStrictObject(
		data,
		[]string{"expected_version", "schema_version", "features"},
		nil,
	)
	if err != nil {
		return err
	}
	var expectedVersion int64
	if err := json.Unmarshal(raw["expected_version"], &expectedVersion); err != nil {
		return err
	}
	var schemaVersion int
	if err := json.Unmarshal(raw["schema_version"], &schemaVersion); err != nil {
		return err
	}
	featuresJSON := bytes.TrimSpace(raw["features"])
	if len(featuresJSON) == 0 || featuresJSON[0] != '{' {
		return errors.New("features must be a JSON object")
	}
	var features map[string]capabilityPolicyFeatureRequest
	if err := json.Unmarshal(featuresJSON, &features); err != nil {
		return err
	}
	if features == nil {
		return errors.New("features must be a JSON object")
	}
	domainFeatures := make(map[string]imdomain.CapabilityPolicyFeature, len(features))
	for name, feature := range features {
		domainFeatures[name] = feature.toDomain()
	}
	*req = updateCapabilityPolicyRequest{
		expectedVersion: expectedVersion,
		snapshot: imdomain.CapabilityPolicySnapshot{
			SchemaVersion: schemaVersion,
			Features:      domainFeatures,
		},
	}
	return nil
}

func (req updateCapabilityPolicyRequest) validate() error {
	if req.expectedVersion < 0 {
		return invalidRequest()
	}
	if err := imdomain.ValidatePolicySnapshot(req.snapshot); err != nil {
		return invalidRequest()
	}
	return nil
}

func (req updateCapabilityPolicyRequest) toInput(identity requestcontext.Identity, requestID string) imdomain.CapabilityPolicyUpdateInput {
	return imdomain.CapabilityPolicyUpdateInput{
		AppID:           identity.AppID,
		PrincipalID:     identity.PrincipalID,
		PrincipalType:   imdomain.ParticipantType(identity.PrincipalType),
		Scopes:          append([]string(nil), identity.Scopes...),
		RequestID:       requestID,
		ExpectedVersion: req.expectedVersion,
		Snapshot:        req.snapshot,
	}
}

type capabilityPolicyRuleResponse struct {
	Role             *imdomain.MemberRole            `json:"role,omitempty"`
	ConversationType *imdomain.ConversationType      `json:"conversation_type,omitempty"`
	Effect           imdomain.CapabilityPolicyEffect `json:"effect"`
}

type capabilityPolicyFeatureResponse struct {
	DefaultEffect     imdomain.CapabilityPolicyEffect `json:"default_effect"`
	AllowedActorTypes []imdomain.ParticipantType      `json:"allowed_actor_types"`
	Rules             []capabilityPolicyRuleResponse  `json:"rules"`
}

type capabilityPolicyResponse struct {
	Version       int64                                      `json:"version"`
	SchemaVersion int                                        `json:"schema_version"`
	Features      map[string]capabilityPolicyFeatureResponse `json:"features"`
}

func capabilityPolicyResponseFromSnapshot(version int64, snapshot imdomain.CapabilityPolicySnapshot) capabilityPolicyResponse {
	features := make(map[string]capabilityPolicyFeatureResponse, len(snapshot.Features))
	for name, feature := range snapshot.Features {
		actorTypes := make([]imdomain.ParticipantType, len(feature.AllowedActorTypes))
		copy(actorTypes, feature.AllowedActorTypes)
		rules := make([]capabilityPolicyRuleResponse, 0, len(feature.Rules))
		for _, rule := range feature.Rules {
			responseRule := capabilityPolicyRuleResponse{Effect: rule.Effect}
			if rule.Role != nil {
				role := *rule.Role
				responseRule.Role = &role
			}
			if rule.ConversationType != nil {
				conversationType := *rule.ConversationType
				responseRule.ConversationType = &conversationType
			}
			rules = append(rules, responseRule)
		}
		features[name] = capabilityPolicyFeatureResponse{
			DefaultEffect:     feature.DefaultEffect,
			AllowedActorTypes: actorTypes,
			Rules:             rules,
		}
	}
	return capabilityPolicyResponse{
		Version:       version,
		SchemaVersion: snapshot.SchemaVersion,
		Features:      features,
	}
}

// decodeStrictObject decodes a JSON object while rejecting non-objects,
// unknown fields, missing required fields, and explicit null values.
func decodeStrictObject(data []byte, required []string, optional []string) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("value must be a JSON object")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, err
	}
	allowed := make(map[string]struct{}, len(required)+len(optional))
	for _, field := range required {
		allowed[field] = struct{}{}
		value, ok := raw[field]
		if !ok || isJSONNull(value) {
			return nil, errors.New("required field missing or null")
		}
	}
	for _, field := range optional {
		allowed[field] = struct{}{}
		if value, ok := raw[field]; ok && isJSONNull(value) {
			return nil, errors.New("field must not be null")
		}
	}
	for field := range raw {
		if _, ok := allowed[field]; !ok {
			return nil, errors.New("unknown field")
		}
	}
	return raw, nil
}

func isJSONNull(value json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(value), []byte("null"))
}
