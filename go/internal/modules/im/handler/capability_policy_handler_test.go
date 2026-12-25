package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

type fakeCapabilityPolicyService struct {
	getCalls int
	getAppID string
	getOut   imdomain.CapabilityPolicyCurrent
	getErr   error

	updateCalls int
	updateInput imdomain.CapabilityPolicyUpdateInput
	updateOut   imdomain.CapabilityPolicyUpdateResult
	updateErr   error
}

func (f *fakeCapabilityPolicyService) GetCurrentPolicy(_ context.Context, appID string) (imdomain.CapabilityPolicyCurrent, error) {
	f.getCalls++
	f.getAppID = appID
	return f.getOut, f.getErr
}

func (f *fakeCapabilityPolicyService) UpdatePolicy(_ context.Context, input imdomain.CapabilityPolicyUpdateInput) (imdomain.CapabilityPolicyUpdateResult, error) {
	f.updateCalls++
	f.updateInput = input
	return f.updateOut, f.updateErr
}

func capabilityPolicyAdminIdentity() requestcontext.Identity {
	identity := testIdentity()
	identity.Scopes = []string{"im", "im_admin"}
	return identity
}

func newCapabilityPolicyTestEngine(
	t *testing.T,
	svc imhandler.CapabilityPolicyService,
	admin imdomain.PolicyAdminAuthorizer,
	identity *requestcontext.Identity,
	bodyLimit int64,
) (*gin.Engine, *bytes.Buffer) {
	t.Helper()
	engine, logs := newTestEngine(t, &fakeIM{}, testEngineOptions{identity: identity, bodyLimit: bodyLimit})
	imhandler.NewCapabilityPolicyHandler(svc, admin).Register(engine)
	return engine, logs
}

func capabilityPolicyTestAuthorizer(t *testing.T) imdomain.PolicyAdminAuthorizer {
	t.Helper()
	authorizer, err := serviceim.NewScopePolicyAdminAuthorizer()
	if err != nil {
		t.Fatalf("NewScopePolicyAdminAuthorizer() error = %v", err)
	}
	return authorizer
}

func capabilityPolicyTestSnapshot(t *testing.T) imdomain.CapabilityPolicySnapshot {
	t.Helper()
	return imdomain.NewDefaultPolicySnapshot()
}

func capabilityPolicyPutBody(t *testing.T, expectedVersion int64, snapshot imdomain.CapabilityPolicySnapshot) string {
	t.Helper()
	payload := struct {
		ExpectedVersion int64                                       `json:"expected_version"`
		SchemaVersion   int                                         `json:"schema_version"`
		Features        map[string]imdomain.CapabilityPolicyFeature `json:"features"`
	}{
		ExpectedVersion: expectedVersion,
		SchemaVersion:   snapshot.SchemaVersion,
		Features:        snapshot.Features,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return string(raw)
}

// Req: 策略管理授权与租户隔离
// Type: positive
func TestHandler_GetCapabilityPolicyReturnsCurrentPolicy(t *testing.T) {
	snapshot := capabilityPolicyTestSnapshot(t)
	owner := imdomain.MemberRoleOwner
	group := imdomain.ConversationTypeGroup
	feature := snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	feature.Rules = []imdomain.CapabilityPolicyRule{{
		Role:             &owner,
		ConversationType: &group,
		Effect:           imdomain.CapabilityPolicyEffectAllow,
	}}
	snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	svc := &fakeCapabilityPolicyService{
		getOut: imdomain.CapabilityPolicyCurrent{
			AppID:    testAppID,
			Version:  4,
			Snapshot: snapshot,
		},
	}
	identity := capabilityPolicyAdminIdentity()
	engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)

	rec := doRequest(engine, http.MethodGet, "/v1/im/capability-policy", "",
		map[string][]string{"X-Request-Id": {"req-policy-get-1"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if svc.getCalls != 1 || svc.getAppID != testAppID {
		t.Fatalf("GetCurrentPolicy calls=%d app=%q, want 1/%q", svc.getCalls, svc.getAppID, testAppID)
	}
	body := decodeObject(t, rec)
	if body["version"] != float64(4) || body["schema_version"] != float64(imdomain.CapabilityPolicySchemaVersion) {
		t.Fatalf("response version/schema = %v/%v", body["version"], body["schema_version"])
	}
	if _, exists := body["app_id"]; exists {
		t.Fatalf("response must not expose app_id: %v", body)
	}
	features, ok := body["features"].(map[string]any)
	if !ok {
		t.Fatalf("features is not an object: %v", body["features"])
	}
	for _, name := range []string{
		string(imdomain.CapabilityFeatureMessageSend),
		string(imdomain.CapabilityFeatureConversationCreate),
		string(imdomain.CapabilityFeatureVoiceCall),
	} {
		if _, exists := features[name]; !exists {
			t.Fatalf("features missing %q: %v", name, features)
		}
	}
	sendFeature := features[string(imdomain.CapabilityFeatureMessageSend)].(map[string]any)
	rules, ok := sendFeature["rules"].([]any)
	if !ok || len(rules) != 1 {
		t.Fatalf("message send rules = %v, want one rule array", sendFeature["rules"])
	}
	rule := rules[0].(map[string]any)
	if rule["role"] != "OWNER" || rule["conversation_type"] != "GROUP" || rule["effect"] != "ALLOW" {
		t.Fatalf("rule = %v", rule)
	}
}

// Req: 策略管理授权与租户隔离; 策略版本化与并发更新
// Type: positive
func TestHandler_PutCapabilityPolicyUpdatesAndReturnsVersion(t *testing.T) {
	snapshot := capabilityPolicyTestSnapshot(t)
	feature := snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	feature.DefaultEffect = imdomain.CapabilityPolicyEffectDeny
	snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	svc := &fakeCapabilityPolicyService{
		updateOut: imdomain.CapabilityPolicyUpdateResult{
			Version:  3,
			Snapshot: snapshot,
		},
	}
	identity := capabilityPolicyAdminIdentity()
	engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)

	body := capabilityPolicyPutBody(t, 2, snapshot)
	headers := map[string][]string{"X-Request-Id": {"req-policy-put-1"}, "Content-Type": {"application/json"}}
	rec := doRequest(engine, http.MethodPut, "/v1/im/capability-policy", body, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if svc.updateCalls != 1 {
		t.Fatalf("UpdatePolicy calls = %d, want 1", svc.updateCalls)
	}
	input := svc.updateInput
	if input.AppID != testAppID || input.PrincipalID != testPrincipalID ||
		input.PrincipalType != imdomain.ParticipantTypeHuman ||
		input.RequestID != "req-policy-put-1" || input.ExpectedVersion != 2 {
		t.Fatalf("UpdatePolicy input = %+v", input)
	}
	if len(input.Scopes) != 2 || input.Scopes[0] != "im" || input.Scopes[1] != "im_admin" {
		t.Fatalf("UpdatePolicy scopes = %v, want [im im_admin]", input.Scopes)
	}
	if err := imdomain.ValidatePolicySnapshot(input.Snapshot); err != nil {
		t.Fatalf("UpdatePolicy snapshot invalid: %v", err)
	}
	responseBody := decodeObject(t, rec)
	if responseBody["version"] != float64(3) {
		t.Fatalf("response version = %v, want 3", responseBody["version"])
	}
	features := responseBody["features"].(map[string]any)
	sendFeature := features[string(imdomain.CapabilityFeatureMessageSend)].(map[string]any)
	if sendFeature["default_effect"] != "DENY" {
		t.Fatalf("response default_effect = %v, want DENY", sendFeature["default_effect"])
	}
}

// Req: 策略输入校验
// Type: negative
func TestHandler_CapabilityPolicyRejectsUnknownFieldsAndNulls(t *testing.T) {
	valid := capabilityPolicyPutBody(t, 0, capabilityPolicyTestSnapshot(t))
	ruleSnapshot := capabilityPolicyTestSnapshot(t)
	owner := imdomain.MemberRoleOwner
	feature := ruleSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	feature.Rules = []imdomain.CapabilityPolicyRule{{Role: &owner, Effect: imdomain.CapabilityPolicyEffectAllow}}
	ruleSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	withRule := capabilityPolicyPutBody(t, 0, ruleSnapshot)
	withUnknownTopLevel := strings.Replace(valid, `"expected_version":0`, `"expected_version":0,"unknown":true`, 1)
	withNullRules := strings.Replace(valid, `"rules":[]`, `"rules":null`, 1)
	withNullDefaultEffect := strings.Replace(valid, `"default_effect":"ALLOW"`, `"default_effect":null`, 1)
	withNullActorTypes := strings.Replace(valid, `"allowed_actor_types":["HUMAN","BOT","AGENT","OPERATOR","SERVICE"]`, `"allowed_actor_types":null`, 1)
	withNullRole := strings.Replace(withRule, `"role":"OWNER"`, `"role":null`, 1)
	tests := []struct {
		name string
		body string
	}{
		{name: "unknown top-level field", body: withUnknownTopLevel},
		{name: "missing expected_version", body: strings.Replace(valid, `"expected_version":0,`, "", 1)},
		{name: "explicit null features", body: `{"expected_version":0,"schema_version":1,"features":null}`},
		{name: "explicit null rules", body: withNullRules},
		{name: "explicit null default_effect", body: withNullDefaultEffect},
		{name: "explicit null allowed_actor_types", body: withNullActorTypes},
		{
			name: "unknown feature",
			body: `{"expected_version":0,"schema_version":1,"features":{"im.message.send":{"default_effect":"ALLOW","allowed_actor_types":["HUMAN"],"rules":[],"extra":true}}}`,
		},
		{
			name: "unknown rule field",
			body: `{"expected_version":0,"schema_version":1,"features":{"im.message.send":{"default_effect":"ALLOW","allowed_actor_types":["HUMAN"],"rules":[{"effect":"ALLOW","extra":true}]}}}`,
		},
		{name: "explicit null rule role", body: withNullRole},
		{
			name: "wrong expected_version type",
			body: `{"expected_version":"0","schema_version":1,"features":{}}`,
		},
		{
			name: "wrong rules type",
			body: `{"expected_version":0,"schema_version":1,"features":{"im.message.send":{"default_effect":"ALLOW","allowed_actor_types":["HUMAN"],"rules":{}}}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeCapabilityPolicyService{}
			identity := capabilityPolicyAdminIdentity()
			engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
			rec := doRequest(engine, http.MethodPut, "/v1/im/capability-policy", tt.body,
				map[string][]string{"X-Request-Id": {"req-policy-invalid"}})
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-policy-invalid")
			if svc.updateCalls != 0 {
				t.Fatalf("UpdatePolicy calls = %d, want 0", svc.updateCalls)
			}
		})
	}
}

// Req: 策略输入校验
// Type: negative
func TestHandler_CapabilityPolicyRejectsMalformedRequestBeforeService(t *testing.T) {
	validSnapshot := capabilityPolicyTestSnapshot(t)
	oversizedRules := make([]imdomain.CapabilityPolicyRule, 21)
	for i := range oversizedRules {
		oversizedRules[i] = imdomain.CapabilityPolicyRule{Effect: imdomain.CapabilityPolicyEffectAllow}
	}
	tooManyRules := capabilityPolicyTestSnapshot(t)
	feature := tooManyRules.Features[string(imdomain.CapabilityFeatureMessageSend)]
	feature.Rules = oversizedRules
	tooManyRules.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	tests := []struct {
		name string
		body string
	}{
		{name: "invalid json", body: `{"expected_version":0`},
		{name: "trailing data", body: capabilityPolicyPutBody(t, 0, validSnapshot) + `{}`},
		{name: "negative expected version", body: capabilityPolicyPutBody(t, -1, validSnapshot)},
		{name: "unsupported schema version", body: strings.Replace(capabilityPolicyPutBody(t, 0, validSnapshot), `"schema_version":1`, `"schema_version":2`, 1)},
		{name: "missing registered feature", body: `{"expected_version":0,"schema_version":1,"features":{"im.message.send":{"default_effect":"ALLOW","allowed_actor_types":["HUMAN"],"rules":[]}}}`},
		{name: "invalid effect", body: `{"expected_version":0,"schema_version":1,"features":{"im.message.send":{"default_effect":"MAYBE","allowed_actor_types":["HUMAN"],"rules":[]}}}`},
		{name: "too many rules", body: capabilityPolicyPutBody(t, 0, tooManyRules)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeCapabilityPolicyService{}
			identity := capabilityPolicyAdminIdentity()
			engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
			rec := doRequest(engine, http.MethodPut, "/v1/im/capability-policy", tt.body,
				map[string][]string{"X-Request-Id": {"req-policy-malformed"}})
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-policy-malformed")
			if svc.updateCalls != 0 {
				t.Fatalf("UpdatePolicy calls = %d, want 0", svc.updateCalls)
			}
		})
	}
}

// Req: 策略输入校验
// Type: exception
func TestHandler_CapabilityPolicyMapsErrorsToUnifiedEnvelope(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "invalid request", err: imdomain.ErrInvalidRequest, wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST"},
		{name: "forbidden", err: imdomain.ErrForbidden, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "conflict", err: imdomain.ErrConflict, wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "service unavailable", err: imdomain.ErrServiceUnavailable, wantStatus: http.StatusServiceUnavailable, wantCode: "SERVICE_UNAVAILABLE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			identity := capabilityPolicyAdminIdentity()
			getSvc := &fakeCapabilityPolicyService{getErr: tt.err}
			getEngine, _ := newCapabilityPolicyTestEngine(t, getSvc, capabilityPolicyTestAuthorizer(t), &identity, 0)
			getRec := doRequest(getEngine, http.MethodGet, "/v1/im/capability-policy", "",
				map[string][]string{"X-Request-Id": {"req-policy-get-error"}})
			assertErrorEnvelope(t, getRec, tt.wantStatus, tt.wantCode, "req-policy-get-error")
			assertNoMarkers(t, getRec.Body.String(), "postgres://", "goroutine", "features")

			putSvc := &fakeCapabilityPolicyService{updateErr: tt.err}
			putEngine, _ := newCapabilityPolicyTestEngine(t, putSvc, capabilityPolicyTestAuthorizer(t), &identity, 0)
			body := capabilityPolicyPutBody(t, 0, capabilityPolicyTestSnapshot(t))
			putRec := doRequest(putEngine, http.MethodPut, "/v1/im/capability-policy", body,
				map[string][]string{"X-Request-Id": {"req-policy-put-error"}})
			assertErrorEnvelope(t, putRec, tt.wantStatus, tt.wantCode, "req-policy-put-error")
			assertNoMarkers(t, putRec.Body.String(), "postgres://", "goroutine", "features")
		})
	}
}

// Req: 策略管理授权与租户隔离
// Type: negative
func TestHandler_CapabilityPolicyRejectsOperatorWithoutAdminGrant(t *testing.T) {
	identity := testIdentity()
	identity.PrincipalType = "OPERATOR"
	identity.Scopes = []string{"im"}
	tests := []struct {
		name   string
		method string
		body   string
	}{
		{name: "get", method: http.MethodGet},
		{name: "put", method: http.MethodPut, body: capabilityPolicyPutBody(t, 0, capabilityPolicyTestSnapshot(t))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeCapabilityPolicyService{}
			engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
			rec := doRequest(engine, tt.method, "/v1/im/capability-policy", tt.body,
				map[string][]string{"X-Request-Id": {"req-policy-operator"}})
			assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", "req-policy-operator")
			if svc.getCalls != 0 || svc.updateCalls != 0 {
				t.Fatalf("service calls = get %d update %d, want 0/0", svc.getCalls, svc.updateCalls)
			}
			assertNoMarkers(t, logs.String(), "features", "default_effect", "allowed_actor_types")
		})
	}
}

// Req: 策略管理授权与租户隔离
// Type: negative
func TestHandler_CapabilityPolicyRejectsNormalScope(t *testing.T) {
	identity := testIdentity()
	identity.Scopes = []string{"im"}
	svc := &fakeCapabilityPolicyService{}
	engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
	rec := doRequest(engine, http.MethodGet, "/v1/im/capability-policy", "",
		map[string][]string{"X-Request-Id": {"req-policy-normal-scope"}})
	assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", "req-policy-normal-scope")
	if svc.getCalls != 0 {
		t.Fatalf("GetCurrentPolicy calls = %d, want 0", svc.getCalls)
	}
}

// Req: 策略管理授权与租户隔离; 策略输入校验
// Type: negative
func TestHandler_CapabilityPolicyRequiresIdentityAndBodyLimit(t *testing.T) {
	identity := capabilityPolicyAdminIdentity()
	t.Run("missing identity returns unauthorized", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{}
		engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), nil, 0)
		rec := doRequest(engine, http.MethodGet, "/v1/im/capability-policy", "",
			map[string][]string{"X-Request-Id": {"req-policy-no-identity"}})
		assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", "req-policy-no-identity")
		if svc.getCalls != 0 {
			t.Fatalf("GetCurrentPolicy calls = %d, want 0", svc.getCalls)
		}
	})
	t.Run("body over limit returns payload too large", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{}
		engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 32)
		body := capabilityPolicyPutBody(t, 0, capabilityPolicyTestSnapshot(t))
		rec := doRequest(engine, http.MethodPut, "/v1/im/capability-policy", body,
			map[string][]string{"X-Request-Id": {"req-policy-too-large"}})
		assertErrorEnvelope(t, rec, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "req-policy-too-large")
		if svc.updateCalls != 0 {
			t.Fatalf("UpdatePolicy calls = %d, want 0", svc.updateCalls)
		}
	})
}

// Req: 策略变更审计; 策略输入校验
// Type: security
func TestHandler_CapabilityPolicyLogsMetadataOnlyWithoutSnapshot(t *testing.T) {
	const internalMarker = "INTERNAL_POLICY_FAILURE_MARKER"
	snapshot := capabilityPolicyTestSnapshot(t)
	svc := &fakeCapabilityPolicyService{
		updateErr: imdomain.NewDomainError(imdomain.ErrorCodeServiceUnavailable, errors.New(internalMarker)),
	}
	identity := capabilityPolicyAdminIdentity()
	engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
	body := capabilityPolicyPutBody(t, 0, snapshot)
	rec := doRequest(engine, http.MethodPut, "/v1/im/capability-policy", body,
		map[string][]string{"X-Request-Id": {"req-policy-logs"}})
	assertErrorEnvelope(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "req-policy-logs")
	assertNoMarkers(t, rec.Body.String(), internalMarker, "default_effect", "allowed_actor_types", "im.message.send")
	assertNoMarkers(t, logs.String(), internalMarker, "default_effect", "allowed_actor_types", "im.message.send", "schema_version")

	event := findIMLogEvent(t, logs.String())
	if event["req_id"] != "req-policy-logs" || event["app_id"] != testAppID ||
		event["principal_id"] != testPrincipalID || event["participant_id"] != testParticipantID ||
		event["result"] != "error" || event["error_code"] != "SERVICE_UNAVAILABLE" {
		t.Fatalf("operation log metadata = %v", event)
	}
	assertAllowedLogFields(t, event)
}

// Req: 策略管理授权与租户隔离; 策略输入校验
// Type: security
func TestCapabilityPolicy_IgnoresClientAppAndIdentityFields(t *testing.T) {
	snapshot := capabilityPolicyTestSnapshot(t)
	const (
		spoofAppID       = "00000000-0000-7000-8000-000000000999"
		spoofPrincipalID = "spoof-principal-id"
		spoofBodyMarker  = `"app_id":"00000000-0000-7000-8000-000000000999","principal_id":"spoof-principal-id","principal_type":"OPERATOR","scopes":["im_admin"]`
	)
	spoofHeaders := func(requestID string) map[string][]string {
		return map[string][]string{
			"X-Request-Id":     {requestID},
			"X-App-Id":         {spoofAppID},
			"X-Principal-Id":   {spoofPrincipalID},
			"X-Principal-Type": {"OPERATOR"},
			"X-Scopes":         {"im_admin"},
			"X-Participant-Id": {"spoof-participant-id"},
		}
	}

	t.Run("get ignores query parameters and client identity headers", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{
			getOut: imdomain.CapabilityPolicyCurrent{
				AppID:    testAppID,
				Version:  2,
				Snapshot: snapshot,
			},
		}
		identity := capabilityPolicyAdminIdentity()
		engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		rec := doRequestWithRawQuery(
			engine,
			http.MethodGet,
			"/v1/im/capability-policy",
			"app_id="+spoofAppID+"&principal_id="+spoofPrincipalID+"&principal_type=OPERATOR&scopes=im_admin",
			spoofHeaders("req-policy-spoof-get"),
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if svc.getCalls != 1 || svc.getAppID != testAppID {
			t.Fatalf("GetCurrentPolicy calls=%d app=%q, want 1/%q", svc.getCalls, svc.getAppID, testAppID)
		}
		assertNoMarkers(t, rec.Body.String(), spoofAppID, spoofPrincipalID, "spoof-participant-id")
		assertNoMarkers(t, logs.String(), spoofAppID, spoofPrincipalID, "spoof-participant-id")
		event := findIMLogEvent(t, logs.String())
		if event["app_id"] != testAppID || event["principal_id"] != testPrincipalID ||
			event["participant_id"] != testParticipantID {
			t.Fatalf("operation log identity = %v, want server identity", event)
		}
	})

	t.Run("put ignores client identity headers and uses server identity", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{
			updateOut: imdomain.CapabilityPolicyUpdateResult{Version: 1, Snapshot: capabilityPolicyTestSnapshot(t)},
		}
		identity := capabilityPolicyAdminIdentity()
		engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		rec := doRequest(
			engine,
			http.MethodPut,
			"/v1/im/capability-policy",
			capabilityPolicyPutBody(t, 0, snapshot),
			spoofHeaders("req-policy-spoof-put"),
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if svc.updateCalls != 1 {
			t.Fatalf("UpdatePolicy calls = %d, want 1", svc.updateCalls)
		}
		input := svc.updateInput
		if input.AppID != testAppID || input.PrincipalID != testPrincipalID ||
			input.PrincipalType != imdomain.ParticipantTypeHuman {
			t.Fatalf("UpdatePolicy identity = %+v, want server identity", input)
		}
		if len(input.Scopes) != 2 || input.Scopes[0] != "im" || input.Scopes[1] != "im_admin" {
			t.Fatalf("UpdatePolicy scopes = %v, want server scopes", input.Scopes)
		}
		assertNoMarkers(t, logs.String(), spoofAppID, spoofPrincipalID, "spoof-participant-id")
	})

	t.Run("put rejects client supplied identity fields in body", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{}
		identity := capabilityPolicyAdminIdentity()
		engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		body := strings.Replace(
			capabilityPolicyPutBody(t, 0, snapshot),
			`"expected_version":0`,
			`"expected_version":0,`+spoofBodyMarker,
			1,
		)
		rec := doRequest(
			engine,
			http.MethodPut,
			"/v1/im/capability-policy",
			body,
			map[string][]string{"X-Request-Id": {"req-policy-spoof-body"}},
		)
		assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-policy-spoof-body")
		if svc.updateCalls != 0 {
			t.Fatalf("UpdatePolicy calls = %d, want 0", svc.updateCalls)
		}
		assertNoMarkers(t, rec.Body.String(), spoofAppID, spoofPrincipalID, "OPERATOR")
		assertNoMarkers(t, logs.String(), spoofAppID, spoofPrincipalID, "OPERATOR")
	})

	t.Run("missing server identity is rejected despite spoofed headers", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{}
		identity := capabilityPolicyAdminIdentity()
		identity.AppID = ""
		engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		rec := doRequest(
			engine,
			http.MethodGet,
			"/v1/im/capability-policy",
			"",
			spoofHeaders("req-policy-spoof-no-server-identity"),
		)
		assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", "req-policy-spoof-no-server-identity")
		if svc.getCalls != 0 {
			t.Fatalf("GetCurrentPolicy calls = %d, want 0", svc.getCalls)
		}
		assertNoMarkers(t, rec.Body.String(), spoofAppID, spoofPrincipalID)
	})
}

// Req: 策略变更审计; 策略输入校验
// Type: security
func TestCapabilityPolicy_LogsAndErrorsRedactPolicyDetails(t *testing.T) {
	const marker = "SECRET_RULE_CONTENT_MARKER_88c1"
	snapshot := capabilityPolicyTestSnapshot(t)
	policyMarkers := []string{
		marker,
		"default_effect",
		"allowed_actor_types",
		"im.message.send",
		"schema_version",
		"rules",
	}

	t.Run("403 forbidden does not leak policy details", func(t *testing.T) {
		identity := testIdentity()
		identity.Scopes = []string{"im"}
		svc := &fakeCapabilityPolicyService{}
		engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		rec := doRequest(
			engine,
			http.MethodGet,
			"/v1/im/capability-policy",
			"",
			map[string][]string{"X-Request-Id": {"req-policy-redact-403"}},
		)
		assertErrorEnvelope(t, rec, http.StatusForbidden, "FORBIDDEN", "req-policy-redact-403")
		assertNoMarkers(t, rec.Body.String(), policyMarkers...)
		assertNoMarkers(t, logs.String(), policyMarkers...)
		if svc.getCalls != 0 {
			t.Fatalf("GetCurrentPolicy calls = %d, want 0", svc.getCalls)
		}
	})

	t.Run("400 invalid payload does not echo body or policy details", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{}
		identity := capabilityPolicyAdminIdentity()
		engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		body := strings.Replace(
			capabilityPolicyPutBody(t, 0, snapshot),
			`"expected_version":0`,
			fmt.Sprintf(`"expected_version":0,"secret_rule":"%s"`, marker),
			1,
		)
		rec := doRequest(
			engine,
			http.MethodPut,
			"/v1/im/capability-policy",
			body,
			map[string][]string{"X-Request-Id": {"req-policy-redact-400"}},
		)
		assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-policy-redact-400")
		assertNoMarkers(t, rec.Body.String(), policyMarkers...)
		assertNoMarkers(t, logs.String(), policyMarkers...)
		if svc.updateCalls != 0 {
			t.Fatalf("UpdatePolicy calls = %d, want 0", svc.updateCalls)
		}
		event := findIMLogEvent(t, logs.String())
		if event["error_code"] != "INVALID_REQUEST" {
			t.Fatalf("operation log error_code = %v, want INVALID_REQUEST", event["error_code"])
		}
		assertAllowedLogFields(t, event)
	})

	t.Run("503 technical failure hides internal cause and snapshot", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{
			getErr: imdomain.NewDomainError(
				imdomain.ErrorCodeServiceUnavailable,
				errors.New(marker+" snapshot rules default_effect allowed_actor_types im.message.send"),
			),
		}
		identity := capabilityPolicyAdminIdentity()
		engine, logs := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		rec := doRequest(
			engine,
			http.MethodGet,
			"/v1/im/capability-policy",
			"",
			map[string][]string{"X-Request-Id": {"req-policy-redact-503"}},
		)
		assertErrorEnvelope(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "req-policy-redact-503")
		assertNoMarkers(t, rec.Body.String(), policyMarkers...)
		assertNoMarkers(t, logs.String(), policyMarkers...)
		event := findIMLogEvent(t, logs.String())
		if event["error_code"] != "SERVICE_UNAVAILABLE" || event["result"] != "error" {
			t.Fatalf("operation log event = %v", event)
		}
		assertAllowedLogFields(t, event)
	})
}

func capabilityPolicyBoundaryRules() []imdomain.CapabilityPolicyRule {
	roles := []*imdomain.MemberRole{
		nil,
		stringPointerRole(imdomain.MemberRoleOwner),
		stringPointerRole(imdomain.MemberRoleAdmin),
		stringPointerRole(imdomain.MemberRoleMember),
	}
	conversationTypes := []*imdomain.ConversationType{
		nil,
		stringPointerConversationType(imdomain.ConversationTypeDirect),
		stringPointerConversationType(imdomain.ConversationTypeGroup),
		stringPointerConversationType(imdomain.ConversationTypeSupport),
		stringPointerConversationType(imdomain.ConversationTypeBusiness),
	}
	rules := make([]imdomain.CapabilityPolicyRule, 0, len(roles)*len(conversationTypes))
	for _, role := range roles {
		for _, conversationType := range conversationTypes {
			rules = append(rules, imdomain.CapabilityPolicyRule{
				Role:             role,
				ConversationType: conversationType,
				Effect:           imdomain.CapabilityPolicyEffectAllow,
			})
		}
	}
	return rules
}

func stringPointerRole(role imdomain.MemberRole) *imdomain.MemberRole { return &role }

func stringPointerConversationType(conversationType imdomain.ConversationType) *imdomain.ConversationType {
	return &conversationType
}

func capabilityPolicyBoundarySnapshot(t *testing.T, ruleCount int) imdomain.CapabilityPolicySnapshot {
	t.Helper()
	rules := capabilityPolicyBoundaryRules()
	snapshot := capabilityPolicyTestSnapshot(t)
	for _, featureName := range []imdomain.CapabilityFeature{
		imdomain.CapabilityFeatureMessageSend,
		imdomain.CapabilityFeatureConversationCreate,
		imdomain.CapabilityFeatureVoiceCall,
	} {
		feature := snapshot.Features[string(featureName)]
		feature.Rules = append([]imdomain.CapabilityPolicyRule(nil), rules[:ruleCount]...)
		snapshot.Features[string(featureName)] = feature
	}
	return snapshot
}

// Req: 策略输入校验; 能力策略判定模型; 策略版本化与并发更新
// Type: exception
func TestCapabilityPolicySnapshotLimitBoundary(t *testing.T) {
	if imdomain.MaxCapabilityPolicySnapshotBytes != 64*1024 {
		t.Fatalf("MaxCapabilityPolicySnapshotBytes = %d, want 65536", imdomain.MaxCapabilityPolicySnapshotBytes)
	}
	if imdomain.CapabilityPolicyBaselineVersion != 0 {
		t.Fatalf("CapabilityPolicyBaselineVersion = %d, want 0", imdomain.CapabilityPolicyBaselineVersion)
	}

	maxSnapshot := capabilityPolicyBoundarySnapshot(t, 20)
	canonical, _, err := imdomain.ValidateAndHashPolicySnapshot(maxSnapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot(20 rules) error = %v", err)
	}
	if len(canonical) > imdomain.MaxCapabilityPolicySnapshotBytes {
		t.Fatalf("maximal valid snapshot size = %d, exceeds limit %d", len(canonical), imdomain.MaxCapabilityPolicySnapshotBytes)
	}

	overLimitSnapshot := capabilityPolicyTestSnapshot(t)
	overLimitFeature := overLimitSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	overLimitFeature.Rules = append(capabilityPolicyBoundaryRules(), imdomain.CapabilityPolicyRule{Effect: imdomain.CapabilityPolicyEffectDeny})
	overLimitSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = overLimitFeature
	if err := imdomain.ValidatePolicySnapshot(overLimitSnapshot); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("ValidatePolicySnapshot(21 rules) error = %v, want ErrInvalidRequest", err)
	}

	t.Run("20 rules accepted over HTTP", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{
			updateOut: imdomain.CapabilityPolicyUpdateResult{Version: 1, Snapshot: maxSnapshot},
		}
		identity := capabilityPolicyAdminIdentity()
		engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		rec := doRequest(
			engine,
			http.MethodPut,
			"/v1/im/capability-policy",
			capabilityPolicyPutBody(t, 0, maxSnapshot),
			map[string][]string{"X-Request-Id": {"req-policy-limit-20"}},
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if svc.updateCalls != 1 {
			t.Fatalf("UpdatePolicy calls = %d, want 1", svc.updateCalls)
		}
		gotRules := svc.updateInput.Snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)].Rules
		if len(gotRules) != 20 {
			t.Fatalf("UpdatePolicy rules = %d, want 20", len(gotRules))
		}
	})

	t.Run("21 rules rejected before service", func(t *testing.T) {
		svc := &fakeCapabilityPolicyService{}
		identity := capabilityPolicyAdminIdentity()
		engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, 0)
		rec := doRequest(
			engine,
			http.MethodPut,
			"/v1/im/capability-policy",
			capabilityPolicyPutBody(t, 0, overLimitSnapshot),
			map[string][]string{"X-Request-Id": {"req-policy-limit-21"}},
		)
		assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-policy-limit-21")
		if svc.updateCalls != 0 {
			t.Fatalf("UpdatePolicy calls = %d, want 0", svc.updateCalls)
		}
	})

	t.Run("1 MiB body limit accepts exact limit and rejects one byte over", func(t *testing.T) {
		const limit = 1 << 20
		body := capabilityPolicyPutBody(t, 0, capabilityPolicyTestSnapshot(t))
		if len(body) >= limit {
			t.Fatalf("valid PUT body length = %d, must be smaller than limit", len(body))
		}
		exact := strings.Repeat(" ", limit-len(body)) + body
		if len(exact) != limit {
			t.Fatalf("exact body length = %d, want %d", len(exact), limit)
		}
		over := " " + exact

		svc := &fakeCapabilityPolicyService{
			updateOut: imdomain.CapabilityPolicyUpdateResult{Version: 1, Snapshot: capabilityPolicyTestSnapshot(t)},
		}
		identity := capabilityPolicyAdminIdentity()
		engine, _ := newCapabilityPolicyTestEngine(t, svc, capabilityPolicyTestAuthorizer(t), &identity, limit)
		exactRec := doRequest(
			engine,
			http.MethodPut,
			"/v1/im/capability-policy",
			exact,
			map[string][]string{"X-Request-Id": {"req-policy-body-exact"}},
		)
		if exactRec.Code != http.StatusOK {
			t.Fatalf("exact limit status = %d, want 200: %s", exactRec.Code, exactRec.Body.String())
		}
		if svc.updateCalls != 1 {
			t.Fatalf("UpdatePolicy calls after exact body = %d, want 1", svc.updateCalls)
		}

		overSvc := &fakeCapabilityPolicyService{}
		overEngine, _ := newCapabilityPolicyTestEngine(t, overSvc, capabilityPolicyTestAuthorizer(t), &identity, limit)
		overRec := doRequest(
			overEngine,
			http.MethodPut,
			"/v1/im/capability-policy",
			over,
			map[string][]string{"X-Request-Id": {"req-policy-body-over"}},
		)
		assertErrorEnvelope(t, overRec, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "req-policy-body-over")
		if overSvc.updateCalls != 0 {
			t.Fatalf("UpdatePolicy calls over limit = %d, want 0", overSvc.updateCalls)
		}
	})
}
