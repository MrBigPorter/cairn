package contract_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

const capabilityPolicyContractPath = "/v1/im/capability-policy"

type imCapabilityPolicyContract struct {
	Version  int    `json:"version"`
	BasePath string `json:"base_path"`
	Auth     struct {
		Required               bool     `json:"required"`
		RequiredIdentityFields []string `json:"required_identity_fields"`
		MissingIdentityCode    string   `json:"missing_identity_code"`
		MissingIdentityStatus  int      `json:"missing_identity_http_status"`
		AdminScope             string   `json:"admin_scope"`
		InsufficientScopeCode  string   `json:"insufficient_scope_code"`
		InsufficientScopeStat  int      `json:"insufficient_scope_http_status"`
	} `json:"auth"`
	Routes []struct {
		Name            string   `json:"name"`
		Method          string   `json:"method"`
		Path            string   `json:"path"`
		RequiredScopes  []string `json:"required_scopes"`
		SuccessStatuses []int    `json:"success_statuses"`
		RequestFields   []string `json:"request_fields"`
		ResponseObject  string   `json:"response_object"`
	} `json:"routes"`
	PolicySchema struct {
		SchemaVersion  int      `json:"schema_version"`
		SnapshotFields []string `json:"snapshot_fields"`
		FeatureFields  []string `json:"feature_fields"`
		RuleFields     []string `json:"rule_fields"`
		RuleDefaults   struct {
			Role             string `json:"role"`
			ConversationType string `json:"conversation_type"`
		} `json:"rule_defaults"`
		Baseline struct {
			Version  int64                                       `json:"version"`
			Features map[string]imdomain.CapabilityPolicyFeature `json:"features"`
		} `json:"baseline"`
	} `json:"policy_schema"`
	Enums struct {
		Features          []string `json:"features"`
		Effects           []string `json:"effects"`
		PrincipalTypes    []string `json:"principal_types"`
		ConversationRoles []string `json:"conversation_roles"`
		ConversationTypes []string `json:"conversation_types"`
	} `json:"enums"`
	Limits struct {
		MaxRulesPerFeature  int   `json:"max_rules_per_feature"`
		MaxSnapshotBytes    int   `json:"max_snapshot_bytes"`
		MaxExpectedVersion  int64 `json:"max_expected_version"`
		MinExpectedVersion  int64 `json:"min_expected_version"`
		MaxRequestBodyBytes int64 `json:"max_request_body_bytes"`
	} `json:"limits"`
	Objects map[string][]string `json:"objects"`
	Audit   struct {
		EventType      string   `json:"event_type"`
		ResourceType   string   `json:"resource_type"`
		MetadataFields []string `json:"metadata_fields"`
	} `json:"audit"`
	ErrorCodes map[string]struct {
		HTTPStatus int  `json:"http_status"`
		Retryable  bool `json:"retryable"`
	} `json:"error_codes"`
}

func loadIMCapabilityPolicyContract(t *testing.T) imCapabilityPolicyContract {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "im-capability-policy.json"))
	if err != nil {
		t.Fatalf("read im-capability-policy.json: %v", err)
	}
	var contract imCapabilityPolicyContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("parse im-capability-policy.json: %v", err)
	}
	return contract
}

type contractCapabilityPolicyService struct {
	getCalls   int
	getAppID   string
	getOut     imdomain.CapabilityPolicyCurrent
	getErr     error
	updateCall int
	updateIn   imdomain.CapabilityPolicyUpdateInput
	updateOut  imdomain.CapabilityPolicyUpdateResult
	updateErr  error
}

func (s *contractCapabilityPolicyService) GetCurrentPolicy(_ context.Context, appID string) (imdomain.CapabilityPolicyCurrent, error) {
	s.getCalls++
	s.getAppID = appID
	if s.getErr != nil {
		return imdomain.CapabilityPolicyCurrent{}, s.getErr
	}
	if s.getOut.Version == 0 && len(s.getOut.Snapshot.Features) == 0 {
		s.getOut = imdomain.CapabilityPolicyCurrent{AppID: appID, Version: 3, Snapshot: contractCapabilityPolicySnapshot()}
	}
	return s.getOut, nil
}

func (s *contractCapabilityPolicyService) UpdatePolicy(_ context.Context, input imdomain.CapabilityPolicyUpdateInput) (imdomain.CapabilityPolicyUpdateResult, error) {
	s.updateCall++
	s.updateIn = input
	if s.updateErr != nil {
		return imdomain.CapabilityPolicyUpdateResult{}, s.updateErr
	}
	if s.updateOut.Version == 0 && len(s.updateOut.Snapshot.Features) == 0 {
		s.updateOut = imdomain.CapabilityPolicyUpdateResult{
			Version:  input.ExpectedVersion + 1,
			Snapshot: input.Snapshot,
		}
	}
	return s.updateOut, nil
}

func contractCapabilityPolicySnapshot() imdomain.CapabilityPolicySnapshot {
	snapshot := imdomain.NewDefaultPolicySnapshot()
	role := imdomain.MemberRoleOwner
	conversationType := imdomain.ConversationTypeGroup
	feature := snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	feature.Rules = []imdomain.CapabilityPolicyRule{{
		Role:             &role,
		ConversationType: &conversationType,
		Effect:           imdomain.CapabilityPolicyEffectAllow,
	}}
	snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	return snapshot
}

func contractCapabilityPolicyIdentity() requestcontext.Identity {
	return requestcontext.Identity{
		AppID:         contractAppID,
		PrincipalID:   contractPrincipalID,
		ParticipantID: contractParticipantID,
		PrincipalType: "HUMAN",
		Scopes:        []string{"im", "im_admin"},
	}
}

func newContractCapabilityPolicyEngine(
	t *testing.T,
	identity *requestcontext.Identity,
	svc imhandler.CapabilityPolicyService,
	bodyLimit int64,
) *gin.Engine {
	t.Helper()
	var logs bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &logs})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	authorizer, err := serviceim.NewScopePolicyAdminAuthorizer()
	if err != nil {
		t.Fatalf("NewScopePolicyAdminAuthorizer() error = %v", err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(middleware.Recovery(logger), middleware.RequestID, middleware.AccessLog(logger))
	if bodyLimit > 0 {
		engine.Use(middleware.BodyLimit(bodyLimit))
	}
	if identity != nil {
		id := *identity
		engine.Use(func(c *gin.Context) {
			ctx := logging.WithLogger(c.Request.Context(), slog.New(slog.NewTextHandler(io.Discard, nil)))
			ctx = requestcontext.WithIdentity(ctx, id)
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
	}
	imhandler.NewCapabilityPolicyHandler(svc, authorizer).Register(engine)
	return engine
}

func contractCapabilityPolicyPutBody(t *testing.T, expectedVersion int64, snapshot imdomain.CapabilityPolicySnapshot) string {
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

func contractCapabilityPolicyRequest(engine *gin.Engine, method, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, capabilityPolicyContractPath, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("X-Request-Id", "req-contract-policy")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func contractCapabilityPolicyRules(count int) []imdomain.CapabilityPolicyRule {
	roles := []*imdomain.MemberRole{
		nil,
		contractPolicyMemberRole(imdomain.MemberRoleOwner),
		contractPolicyMemberRole(imdomain.MemberRoleAdmin),
		contractPolicyMemberRole(imdomain.MemberRoleMember),
	}
	types := []*imdomain.ConversationType{
		nil,
		contractPolicyConversationType(imdomain.ConversationTypeDirect),
		contractPolicyConversationType(imdomain.ConversationTypeGroup),
		contractPolicyConversationType(imdomain.ConversationTypeSupport),
		contractPolicyConversationType(imdomain.ConversationTypeBusiness),
	}
	rules := make([]imdomain.CapabilityPolicyRule, 0, len(roles)*len(types))
	for _, role := range roles {
		for _, conversationType := range types {
			rules = append(rules, imdomain.CapabilityPolicyRule{
				Role:             role,
				ConversationType: conversationType,
				Effect:           imdomain.CapabilityPolicyEffectAllow,
			})
		}
	}
	if count <= len(rules) {
		return rules[:count]
	}
	for len(rules) < count {
		rules = append(rules, imdomain.CapabilityPolicyRule{Effect: imdomain.CapabilityPolicyEffectDeny})
	}
	return rules
}

func contractPolicyMemberRole(role imdomain.MemberRole) *imdomain.MemberRole {
	return &role
}

func contractPolicyConversationType(conversationType imdomain.ConversationType) *imdomain.ConversationType {
	return &conversationType
}

// Req: 能力策略判定模型; 基线版本与判定结果; 策略管理授权与租户隔离; 策略输入校验
// Type: positive
func TestIMCapabilityPolicy_ContractEnumsLimitsAndRoutesMatchDomain(t *testing.T) {
	contract := loadIMCapabilityPolicyContract(t)

	if contract.Version != 1 || contract.BasePath != "/v1/im" {
		t.Fatalf("contract version/base_path = %d/%q, want 1//v1/im", contract.Version, contract.BasePath)
	}
	if !contract.Auth.Required || !sameStringSet(contract.Auth.RequiredIdentityFields, []string{"app_id", "principal_id", "participant_id"}) {
		t.Fatalf("contract auth = %+v", contract.Auth)
	}
	if contract.Auth.AdminScope != "im_admin" || contract.Auth.InsufficientScopeCode != "FORBIDDEN" ||
		contract.Auth.InsufficientScopeStat != http.StatusForbidden ||
		contract.Auth.MissingIdentityCode != "UNAUTHORIZED" || contract.Auth.MissingIdentityStatus != http.StatusUnauthorized {
		t.Fatalf("contract auth statuses/scopes = %+v", contract.Auth)
	}

	cases := []struct {
		name           string
		effects        []string
		principalTypes []string
		roles          []string
		types          []string
	}{
		{
			name:           "enums",
			effects:        contract.Enums.Effects,
			principalTypes: contract.Enums.PrincipalTypes,
			roles:          contract.Enums.ConversationRoles,
			types:          contract.Enums.ConversationTypes,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defaults := imdomain.NewDefaultPolicySnapshot()
			features := make([]string, 0, len(defaults.Features))
			for name := range defaults.Features {
				features = append(features, name)
			}
			if !sameStringSet(features, contract.Enums.Features) {
				t.Errorf("contract features = %v, default snapshot features = %v", contract.Enums.Features, features)
			}
			if !sameStringSet(tc.effects, []string{string(imdomain.CapabilityPolicyEffectAllow), string(imdomain.CapabilityPolicyEffectDeny)}) {
				t.Errorf("contract effects = %v", tc.effects)
			}
			wantPrincipalTypes := []string{
				string(imdomain.ParticipantTypeHuman),
				string(imdomain.ParticipantTypeBot),
				string(imdomain.ParticipantTypeAgent),
				string(imdomain.ParticipantTypeOperator),
				string(imdomain.ParticipantTypeService),
			}
			if !sameStringSet(tc.principalTypes, wantPrincipalTypes) {
				t.Errorf("contract principal types = %v, want %v", tc.principalTypes, wantPrincipalTypes)
			}
			for _, raw := range tc.principalTypes {
				if !imdomain.ParticipantType(raw).Valid() {
					t.Errorf("contract principal type %q invalid in domain", raw)
				}
			}
			wantRoles := []string{
				string(imdomain.MemberRoleOwner),
				string(imdomain.MemberRoleAdmin),
				string(imdomain.MemberRoleMember),
			}
			if !sameStringSet(tc.roles, wantRoles) {
				t.Errorf("contract roles = %v, want %v", tc.roles, wantRoles)
			}
			for _, raw := range tc.roles {
				if !imdomain.MemberRole(raw).Valid() {
					t.Errorf("contract role %q invalid in domain", raw)
				}
			}
			wantTypes := []string{
				string(imdomain.ConversationTypeDirect),
				string(imdomain.ConversationTypeGroup),
				string(imdomain.ConversationTypeSupport),
				string(imdomain.ConversationTypeBusiness),
			}
			if !sameStringSet(tc.types, wantTypes) {
				t.Errorf("contract conversation types = %v, want %v", tc.types, wantTypes)
			}
			for _, raw := range tc.types {
				if !imdomain.ConversationType(raw).Valid() {
					t.Errorf("contract conversation type %q invalid in domain", raw)
				}
			}
		})
	}

	// Baseline snapshot matches the domain default policy.
	defaultSnapshot := imdomain.NewDefaultPolicySnapshot()
	if contract.PolicySchema.SchemaVersion != imdomain.CapabilityPolicySchemaVersion ||
		contract.PolicySchema.Baseline.Version != imdomain.CapabilityPolicyBaselineVersion {
		t.Fatalf("contract schema/baseline version = %d/%d, domain = %d/%d",
			contract.PolicySchema.SchemaVersion, contract.PolicySchema.Baseline.Version,
			imdomain.CapabilityPolicySchemaVersion, imdomain.CapabilityPolicyBaselineVersion)
	}
	if !reflect.DeepEqual(contract.PolicySchema.Baseline.Features, defaultSnapshot.Features) {
		rawContract, _ := json.Marshal(contract.PolicySchema.Baseline.Features)
		rawDomain, _ := json.Marshal(defaultSnapshot.Features)
		t.Fatalf("contract baseline features diverge from domain default:\ncontract=%s\ndomain=%s", rawContract, rawDomain)
	}
	if !sameStringSet(contract.PolicySchema.SnapshotFields, []string{"schema_version", "features"}) {
		t.Fatalf("contract snapshot fields = %v", contract.PolicySchema.SnapshotFields)
	}
	if !sameStringSet(contract.PolicySchema.FeatureFields, []string{"default_effect", "allowed_actor_types", "rules"}) {
		t.Fatalf("contract feature fields = %v", contract.PolicySchema.FeatureFields)
	}
	if !sameStringSet(contract.PolicySchema.RuleFields, []string{"role", "conversation_type", "effect"}) {
		t.Fatalf("contract rule fields = %v", contract.PolicySchema.RuleFields)
	}

	// Limits match compiled-in domain and platform constants.
	if contract.Limits.MaxRulesPerFeature != 20 ||
		contract.Limits.MinExpectedVersion != 0 ||
		contract.Limits.MaxExpectedVersion != math.MaxInt64 ||
		contract.Limits.MaxRequestBodyBytes != 1<<20 {
		t.Fatalf("contract limits = %+v", contract.Limits)
	}
	if contract.Limits.MaxSnapshotBytes != imdomain.MaxCapabilityPolicySnapshotBytes {
		t.Fatalf("contract max snapshot bytes = %d, domain = %d", contract.Limits.MaxSnapshotBytes, imdomain.MaxCapabilityPolicySnapshotBytes)
	}
	maxRuleSnapshot := imdomain.NewDefaultPolicySnapshot()
	feature := maxRuleSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	feature.Rules = contractCapabilityPolicyRules(contract.Limits.MaxRulesPerFeature)
	maxRuleSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	if err := imdomain.ValidatePolicySnapshot(maxRuleSnapshot); err != nil {
		t.Errorf("snapshot with %d rules rejected: %v", contract.Limits.MaxRulesPerFeature, err)
	}
	overRuleSnapshot := imdomain.NewDefaultPolicySnapshot()
	overFeature := overRuleSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	overFeature.Rules = append(contractCapabilityPolicyRules(contract.Limits.MaxRulesPerFeature), imdomain.CapabilityPolicyRule{Effect: imdomain.CapabilityPolicyEffectDeny})
	overRuleSnapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = overFeature
	if err := imdomain.ValidatePolicySnapshot(overRuleSnapshot); err == nil {
		t.Errorf("snapshot with %d rules accepted, want rejection", contract.Limits.MaxRulesPerFeature+1)
	}

	// Routes registered by the handler match the contract methods and paths.
	identity := contractCapabilityPolicyIdentity()
	engine := newContractCapabilityPolicyEngine(t, &identity, &contractCapabilityPolicyService{}, contract.Limits.MaxRequestBodyBytes)
	registered := map[string]string{}
	for _, route := range engine.Routes() {
		if route.Path == capabilityPolicyContractPath {
			registered[route.Method] = route.Path
		}
	}
	if len(contract.Routes) != 2 {
		t.Fatalf("contract routes = %d, want 2", len(contract.Routes))
	}
	for _, route := range contract.Routes {
		if route.Path != capabilityPolicyContractPath {
			t.Errorf("contract route %s path = %q, want %q", route.Name, route.Path, capabilityPolicyContractPath)
		}
		if len(route.SuccessStatuses) != 1 || route.SuccessStatuses[0] != http.StatusOK {
			t.Errorf("contract route %s success statuses = %v, want [200]", route.Name, route.SuccessStatuses)
		}
		if !sameStringSet(route.RequiredScopes, []string{"im", "im_admin"}) {
			t.Errorf("contract route %s required scopes = %v, want [im im_admin]", route.Name, route.RequiredScopes)
		}
		if registered[route.Method] != route.Path {
			t.Errorf("contract route %s %s %s not registered by handler (registered=%v)", route.Name, route.Method, route.Path, registered)
		}
	}
	if len(registered) != 2 {
		t.Fatalf("handler registered %d capability policy routes, want 2: %v", len(registered), registered)
	}

	// GET returns the contract object shape.
	svc := &contractCapabilityPolicyService{}
	readEngine := newContractCapabilityPolicyEngine(t, &identity, svc, contract.Limits.MaxRequestBodyBytes)
	rec := contractCapabilityPolicyRequest(readEngine, http.MethodGet, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if svc.getCalls != 1 || svc.getAppID != contractAppID {
		t.Fatalf("GetCurrentPolicy calls/app = %d/%q, want 1/%q", svc.getCalls, svc.getAppID, contractAppID)
	}
	assertCapabilityPolicyResponse(t, "get", decodeObject(t, rec), contract.Objects)

	// PUT accepts the contract request fields and returns the contract object shape.
	putSvc := &contractCapabilityPolicyService{}
	writeEngine := newContractCapabilityPolicyEngine(t, &identity, putSvc, contract.Limits.MaxRequestBodyBytes)
	snapshot := contractCapabilityPolicySnapshot()
	putBody := contractCapabilityPolicyPutBody(t, contract.Limits.MaxExpectedVersion, snapshot)
	rec = contractCapabilityPolicyRequest(writeEngine, http.MethodPut, putBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if putSvc.updateCall != 1 {
		t.Fatalf("UpdatePolicy calls = %d, want 1", putSvc.updateCall)
	}
	if putSvc.updateIn.ExpectedVersion != contract.Limits.MaxExpectedVersion ||
		putSvc.updateIn.AppID != contractAppID ||
		putSvc.updateIn.PrincipalID != contractPrincipalID ||
		putSvc.updateIn.RequestID != "req-contract-policy" {
		t.Fatalf("UpdatePolicy input = %+v", putSvc.updateIn)
	}
	assertCapabilityPolicyResponse(t, "put", decodeObject(t, rec), contract.Objects)

	updateRoute := contractPolicyRoute(t, contract, "update_capability_policy")
	requestFields := []string{}
	var rawPayload map[string]any
	if err := json.Unmarshal([]byte(putBody), &rawPayload); err != nil {
		t.Fatalf("decode PUT body: %v", err)
	}
	for key := range rawPayload {
		requestFields = append(requestFields, key)
	}
	if !sameStringSet(requestFields, updateRoute.RequestFields) {
		t.Fatalf("PUT request fields = %v, contract = %v", requestFields, updateRoute.RequestFields)
	}

	getRoute := contractPolicyRoute(t, contract, "get_capability_policy")
	if getRoute.ResponseObject != "capability_policy" || updateRoute.ResponseObject != "capability_policy" {
		t.Fatalf("contract response objects = %q/%q", getRoute.ResponseObject, updateRoute.ResponseObject)
	}
}

func assertCapabilityPolicyResponse(t *testing.T, label string, body map[string]any, objects map[string][]string) {
	t.Helper()
	assertObjectFields(t, label, body, objects["capability_policy"])
	features, ok := body["features"].(map[string]any)
	if !ok || len(features) == 0 {
		t.Fatalf("%s features = %v, want non-empty object", label, body["features"])
	}
	for name, rawFeature := range features {
		feature, ok := rawFeature.(map[string]any)
		if !ok {
			t.Fatalf("%s feature %s = %T, want object", label, name, rawFeature)
		}
		assertObjectFields(t, label+".feature", feature, objects["feature_policy"])
		rules, ok := feature["rules"].([]any)
		if !ok {
			t.Fatalf("%s feature %s rules = %T, want array", label, name, feature["rules"])
		}
		for _, rawRule := range rules {
			rule, ok := rawRule.(map[string]any)
			if !ok {
				t.Fatalf("%s rule = %T, want object", label, rawRule)
			}
			assertObjectFields(t, label+".rule", rule, objects["rule"])
		}
	}
}

func contractPolicyRoute(t *testing.T, contract imCapabilityPolicyContract, name string) struct {
	Name            string   `json:"name"`
	Method          string   `json:"method"`
	Path            string   `json:"path"`
	RequiredScopes  []string `json:"required_scopes"`
	SuccessStatuses []int    `json:"success_statuses"`
	RequestFields   []string `json:"request_fields"`
	ResponseObject  string   `json:"response_object"`
} {
	t.Helper()
	for _, route := range contract.Routes {
		if route.Name == name {
			return route
		}
	}
	t.Fatalf("contract route %s missing", name)
	return contract.Routes[0]
}

// Req: 策略管理授权与租户隔离; 策略输入校验; 能力策略判定模型
// Type: negative
func TestIMCapabilityPolicy_ContractErrorCodesMatchHandler(t *testing.T) {
	contract := loadIMCapabilityPolicyContract(t)

	domainErrorMap := map[string]error{
		"INVALID_REQUEST":     imdomain.ErrInvalidRequest,
		"FORBIDDEN":           imdomain.ErrForbidden,
		"CONFLICT":            imdomain.ErrConflict,
		"SERVICE_UNAVAILABLE": imdomain.ErrServiceUnavailable,
		"CANCELLED":           imdomain.ErrCancelled,
		"UPSTREAM_TIMEOUT":    imdomain.ErrUpstreamTimeout,
		"INTERNAL_ERROR":      imdomain.ErrInternal,
	}
	for code, err := range domainErrorMap {
		want, ok := contract.ErrorCodes[code]
		if !ok {
			t.Errorf("contract missing error code %s", code)
			continue
		}
		appErr := imhandler.ErrorFor(err)
		if string(appErr.Code) != code {
			t.Errorf("ErrorFor(%s) code = %s", code, appErr.Code)
			continue
		}
		spec, ok := apperror.Spec(appErr.Code)
		if !ok {
			t.Errorf("apperror spec missing for %s", code)
			continue
		}
		if spec.HTTPStatus != want.HTTPStatus || spec.Retryable != want.Retryable {
			t.Errorf("error %s runtime = %d/%v, contract = %d/%v", code, spec.HTTPStatus, spec.Retryable, want.HTTPStatus, want.Retryable)
		}
	}
	for code, want := range contract.ErrorCodes {
		spec, ok := apperror.Spec(apperror.Code(code))
		if !ok {
			t.Errorf("contract error code %s missing from apperror specs", code)
			continue
		}
		if spec.HTTPStatus != want.HTTPStatus || spec.Retryable != want.Retryable {
			t.Errorf("contract error %s = %d/%v, runtime = %d/%v", code, want.HTTPStatus, want.Retryable, spec.HTTPStatus, spec.Retryable)
		}
	}

	adminIdentity := contractCapabilityPolicyIdentity()
	normalIdentity := adminIdentity
	normalIdentity.Scopes = []string{"im"}
	operatorIdentity := normalIdentity
	operatorIdentity.PrincipalType = "OPERATOR"
	missingParticipantIdentity := adminIdentity
	missingParticipantIdentity.ParticipantID = ""
	validBody := contractCapabilityPolicyPutBody(t, 0, contractCapabilityPolicySnapshot())

	cases := []struct {
		name       string
		identity   *requestcontext.Identity
		method     string
		body       string
		updateErr  error
		wantStatus int
		wantCode   string
	}{
		{name: "invalid request", identity: &adminIdentity, method: http.MethodPut, body: "{", wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST"},
		{name: "missing identity", identity: nil, method: http.MethodGet, wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED"},
		{name: "missing participant identity", identity: &missingParticipantIdentity, method: http.MethodGet, wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED"},
		{name: "normal scope", identity: &normalIdentity, method: http.MethodGet, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "operator without admin scope", identity: &operatorIdentity, method: http.MethodPut, body: validBody, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "stale version conflict", identity: &adminIdentity, method: http.MethodPut, body: validBody, updateErr: imdomain.ErrConflict, wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "body too large", identity: &adminIdentity, method: http.MethodPut, body: `{"pad":"` + strings.Repeat("a", int(contract.Limits.MaxRequestBodyBytes)) + `"}`, wantStatus: http.StatusRequestEntityTooLarge, wantCode: "PAYLOAD_TOO_LARGE"},
		{name: "cancelled", identity: &adminIdentity, method: http.MethodPut, body: validBody, updateErr: imdomain.ErrCancelled, wantStatus: 499, wantCode: "CANCELLED"},
		{name: "internal error", identity: &adminIdentity, method: http.MethodPut, body: validBody, updateErr: imdomain.ErrInternal, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_ERROR"},
		{name: "service unavailable", identity: &adminIdentity, method: http.MethodPut, body: validBody, updateErr: imdomain.ErrServiceUnavailable, wantStatus: http.StatusServiceUnavailable, wantCode: "SERVICE_UNAVAILABLE"},
		{name: "upstream timeout", identity: &adminIdentity, method: http.MethodPut, body: validBody, updateErr: imdomain.ErrUpstreamTimeout, wantStatus: http.StatusGatewayTimeout, wantCode: "UPSTREAM_TIMEOUT"},
	}

	seenStatuses := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &contractCapabilityPolicyService{updateErr: tc.updateErr, getErr: tc.updateErr}
			engine := newContractCapabilityPolicyEngine(t, tc.identity, svc, contract.Limits.MaxRequestBodyBytes)
			rec := contractCapabilityPolicyRequest(engine, tc.method, tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			wantSpec, ok := contract.ErrorCodes[tc.wantCode]
			if !ok {
				t.Fatalf("case wants code %s missing from contract", tc.wantCode)
			}
			if wantSpec.HTTPStatus != tc.wantStatus {
				t.Fatalf("contract %s status = %d, case expects %d", tc.wantCode, wantSpec.HTTPStatus, tc.wantStatus)
			}
			seenStatuses[tc.wantCode] = true
			body := decodeObject(t, rec)
			if body["code"] != tc.wantCode {
				t.Fatalf("error code = %v, want %s (body=%s)", body["code"], tc.wantCode, rec.Body.String())
			}
			for _, field := range []string{"code", "message", "request_id"} {
				if _, ok := body[field]; !ok {
					t.Fatalf("error envelope missing %q: %s", field, rec.Body.String())
				}
			}
			for _, forbidden := range []string{"stack", "snapshot", "features", "rules", "allowed_actor_types", "expected_version"} {
				if _, ok := body[forbidden]; ok {
					t.Fatalf("error envelope leaked %q: %s", forbidden, rec.Body.String())
				}
			}
		})
	}
	for code := range contract.ErrorCodes {
		if !seenStatuses[code] {
			t.Errorf("contract error code %s not exercised by handler cases", code)
		}
	}
}
