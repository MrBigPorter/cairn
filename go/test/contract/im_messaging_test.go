package contract_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

const (
	contractAppID          = "11111111-1111-4111-8111-111111111111"
	contractPrincipalID    = "22222222-2222-4222-8222-222222222222"
	contractParticipantID  = "33333333-3333-4333-8333-333333333333"
	contractTargetID       = "55555555-5555-4555-8555-555555555555"
	contractConversationID = "44444444-4444-4444-8444-444444444444"
	contractMessageID      = "0193f0d2-8f40-7b1e-9d3a-0123456789ab"
)

type imMessagingContract struct {
	Auth struct {
		Required               bool     `json:"required"`
		RequiredIdentityFields []string `json:"required_identity_fields"`
		MissingIdentityCode    string   `json:"missing_identity_code"`
		MissingIdentityStatus  int      `json:"missing_identity_http_status"`
	} `json:"auth"`
	Routes []struct {
		Name            string   `json:"name"`
		Method          string   `json:"method"`
		Path            string   `json:"path"`
		SuccessStatuses []int    `json:"success_statuses"`
		RequestFields   []string `json:"request_fields"`
		QueryFields     []string `json:"query_fields"`
		RequiredHeaders []string `json:"required_headers"`
		ResponseObject  string   `json:"response_object"`
	} `json:"routes"`
	Enums struct {
		ConversationTypes      []string `json:"conversation_types"`
		GeneralCreationTypes   []string `json:"general_creation_types"`
		ConversationStatuses   []string `json:"conversation_statuses"`
		MemberRoles            []string `json:"member_roles"`
		MessageTypes           []string `json:"message_types"`
		PublicSendMessageTypes []string `json:"public_send_message_types"`
	} `json:"enums"`
	Limits struct {
		MaxInitialMembers              int `json:"max_initial_members"`
		MaxConversationNameLength      int `json:"max_conversation_name_length"`
		MaxExternalReferenceTypeLength int `json:"max_external_reference_type_length"`
		MaxExternalReferenceIDLength   int `json:"max_external_reference_id_length"`
		MaxTextContentBytes            int `json:"max_text_content_bytes"`
		MaxSystemContentBytes          int `json:"max_system_content_bytes"`
		MaxMediaReferenceBytes         int `json:"max_media_reference_bytes"`
		MaxCanonicalMetaBytes          int `json:"max_canonical_meta_bytes"`
		MinIdempotencyKeyLength        int `json:"min_idempotency_key_length"`
		MaxIdempotencyKeyLength        int `json:"max_idempotency_key_length"`
		MaxRequestBodyBytes            int `json:"max_request_body_bytes"`
	} `json:"limits"`
	Pagination struct {
		Conversations struct {
			DefaultLimit int      `json:"default_limit"`
			MinLimit     int      `json:"min_limit"`
			MaxLimit     int      `json:"max_limit"`
			CursorFields []string `json:"cursor_fields"`
		} `json:"conversations"`
		History struct {
			DefaultLimit int      `json:"default_limit"`
			MinLimit     int      `json:"min_limit"`
			MaxLimit     int      `json:"max_limit"`
			CursorFields []string `json:"cursor_fields"`
		} `json:"history"`
	} `json:"pagination"`
	Objects    map[string][]string `json:"objects"`
	ErrorCodes map[string]struct {
		HTTPStatus int  `json:"http_status"`
		Retryable  bool `json:"retryable"`
	} `json:"error_codes"`
}

func loadIMMessagingContract(t *testing.T) imMessagingContract {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "im-messaging.json"))
	if err != nil {
		t.Fatalf("read im-messaging.json: %v", err)
	}
	var contract imMessagingContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("parse im-messaging.json: %v", err)
	}
	return contract
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: positive
func TestIMMessaging_ContractEnumsLimitsAndPaginationMatchDomain(t *testing.T) {
	contract := loadIMMessagingContract(t)

	conversationTypes := map[imdomain.ConversationType]bool{}
	for _, raw := range contract.Enums.ConversationTypes {
		conversationType := imdomain.ConversationType(raw)
		if !conversationType.Valid() {
			t.Errorf("conversation type %q is not valid in domain", raw)
		}
		conversationTypes[conversationType] = true
	}
	if len(conversationTypes) != 4 {
		t.Fatalf("contract conversation types = %d, want 4", len(conversationTypes))
	}
	if imdomain.ConversationType("UNKNOWN").Valid() {
		t.Fatal("unknown conversation type reported valid")
	}

	generalTypes := map[imdomain.ConversationType]bool{}
	for _, raw := range contract.Enums.GeneralCreationTypes {
		conversationType := imdomain.ConversationType(raw)
		if !conversationTypes[conversationType] {
			t.Errorf("general creation type %q missing from conversation types", raw)
		}
		if !conversationType.AllowsGeneralCreation() {
			t.Errorf("general creation type %q does not allow general creation", raw)
		}
		generalTypes[conversationType] = true
	}
	for conversationType := range conversationTypes {
		want := conversationType != imdomain.ConversationTypeDirect
		if got := generalTypes[conversationType]; got != want {
			t.Errorf("type %s general creation = %v, want %v", conversationType, got, want)
		}
	}

	for _, raw := range contract.Enums.ConversationStatuses {
		if !imdomain.ConversationStatus(raw).Valid() {
			t.Errorf("conversation status %q is not valid in domain", raw)
		}
	}
	if imdomain.ConversationStatus("UNKNOWN").Valid() {
		t.Fatal("unknown conversation status reported valid")
	}
	for _, raw := range contract.Enums.MemberRoles {
		if !imdomain.MemberRole(raw).Valid() {
			t.Errorf("member role %q is not valid in domain", raw)
		}
	}
	if imdomain.MemberRole("UNKNOWN").Valid() {
		t.Fatal("unknown member role reported valid")
	}

	messageTypes := map[imdomain.MessageType]bool{}
	for _, raw := range contract.Enums.MessageTypes {
		messageType := imdomain.MessageType(raw)
		if !messageType.Valid() {
			t.Errorf("message type %q is not valid in domain", raw)
		}
		messageTypes[messageType] = true
	}
	if len(messageTypes) != 7 {
		t.Fatalf("contract message types = %d, want 7", len(messageTypes))
	}
	if imdomain.MessageType("UNKNOWN").Valid() {
		t.Fatal("unknown message type reported valid")
	}
	publicTypes := map[imdomain.MessageType]bool{}
	for _, raw := range contract.Enums.PublicSendMessageTypes {
		messageType := imdomain.MessageType(raw)
		if !messageTypes[messageType] {
			t.Errorf("public send type %q missing from message types", raw)
		}
		if messageType.IsSystem() {
			t.Errorf("public send type %q must not include SYSTEM", raw)
		}
		publicTypes[messageType] = true
	}
	for messageType := range messageTypes {
		want := messageType != imdomain.MessageTypeSystem
		if got := publicTypes[messageType]; got != want {
			t.Errorf("message type %s public send = %v, want %v", messageType, got, want)
		}
	}
	if _, err := imdomain.ValidatePublicMessagePayload(imdomain.MessageTypeSystem, "synthetic", imdomain.MessageMeta{}); err == nil {
		t.Fatal("public validation accepted SYSTEM payload")
	}

	if contract.Limits.MaxInitialMembers != imdomain.MaxInitialMembers ||
		contract.Limits.MaxConversationNameLength != imdomain.MaxConversationNameLength ||
		contract.Limits.MaxExternalReferenceTypeLength != imdomain.MaxExternalReferenceTypeLength ||
		contract.Limits.MaxExternalReferenceIDLength != imdomain.MaxExternalReferenceIDLength ||
		contract.Limits.MaxTextContentBytes != imdomain.MaxTextContentBytes ||
		contract.Limits.MaxSystemContentBytes != imdomain.MaxSystemContentBytes ||
		contract.Limits.MaxMediaReferenceBytes != imdomain.MaxMediaReferenceBytes ||
		contract.Limits.MaxCanonicalMetaBytes != imdomain.MaxCanonicalMetaBytes ||
		contract.Limits.MinIdempotencyKeyLength != imdomain.MinIdempotencyKeyLength ||
		contract.Limits.MaxIdempotencyKeyLength != imdomain.MaxIdempotencyKeyLength {
		t.Fatalf("contract limits %+v diverge from IM domain constants", contract.Limits)
	}
	if contract.Limits.MaxRequestBodyBytes != 1<<20 {
		t.Fatalf("contract max_request_body_bytes = %d, want %d", contract.Limits.MaxRequestBodyBytes, 1<<20)
	}
	if !imdomain.ValidIdempotencyKey(strings.Repeat("a", contract.Limits.MinIdempotencyKeyLength)) ||
		!imdomain.ValidIdempotencyKey(strings.Repeat("a", contract.Limits.MaxIdempotencyKeyLength)) ||
		imdomain.ValidIdempotencyKey("") ||
		imdomain.ValidIdempotencyKey(strings.Repeat("a", contract.Limits.MaxIdempotencyKeyLength+1)) {
		t.Fatal("idempotency key length contract mismatches runtime validation")
	}

	conversationPaging := contract.Pagination.Conversations
	if conversationPaging.DefaultLimit != imdomain.DefaultConversationListLimit ||
		conversationPaging.MinLimit != imdomain.MinConversationListLimit ||
		conversationPaging.MaxLimit != imdomain.MaxConversationListLimit ||
		!sameStringSet(conversationPaging.CursorFields, []string{"before_activity_at", "before_conversation_id"}) {
		t.Fatalf("conversation pagination contract = %+v, diverges from domain constants", conversationPaging)
	}
	historyPaging := contract.Pagination.History
	if historyPaging.DefaultLimit != imdomain.DefaultHistoryLimit ||
		historyPaging.MinLimit != imdomain.MinHistoryLimit ||
		historyPaging.MaxLimit != imdomain.MaxHistoryLimit ||
		!sameStringSet(historyPaging.CursorFields, []string{"after_seq", "before_seq"}) {
		t.Fatalf("history pagination contract = %+v, diverges from domain constants", historyPaging)
	}
}

type contractIMService struct {
	replayed bool
}

func (s contractIMService) CreateConversation(context.Context, serviceim.CreateConversationInput) (imdomain.Conversation, error) {
	return contractConversation(), nil
}

func (s contractIMService) GetOrCreateDirectConversation(context.Context, serviceim.GetOrCreateDirectConversationInput) (imdomain.Conversation, error) {
	return contractConversation(), nil
}

func (s contractIMService) ListConversations(context.Context, serviceim.ListConversationsInput) (serviceim.ListConversationsResult, error) {
	message := contractMessage()
	return serviceim.ListConversationsResult{
		Items: []serviceim.ConversationSummary{{
			Conversation:   contractConversation(),
			LastSeq:        message.Seq,
			LastActivityAt: contractTime(),
			LastMessage:    &message,
		}},
		HasMore: true,
	}, nil
}

func (s contractIMService) GetConversation(context.Context, serviceim.GetConversationInput) (serviceim.GetConversationResult, error) {
	member := contractMember()
	return serviceim.GetConversationResult{
		Conversation: contractConversation(),
		Member:       member,
		Members:      []imdomain.ConversationMember{member},
	}, nil
}

func (s contractIMService) SendMessage(context.Context, serviceim.SendMessageInput) (serviceim.SendMessageResult, error) {
	return serviceim.SendMessageResult{Message: contractMessage(), Replayed: s.replayed}, nil
}

func (s contractIMService) ListHistory(context.Context, serviceim.ListHistoryInput) (serviceim.ListHistoryResult, error) {
	message := contractMessage()
	return serviceim.ListHistoryResult{
		Items:   []serviceim.MessageHistoryItem{{Message: message, IsSelf: true}},
		HasMore: false,
	}, nil
}

func contractTime() time.Time {
	return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
}

func contractConversation() imdomain.Conversation {
	peer := contractTargetID
	return imdomain.Conversation{
		ID:                     contractConversationID,
		AppID:                  contractAppID,
		Type:                   imdomain.ConversationTypeDirect,
		Status:                 imdomain.ConversationStatusActive,
		DirectAParticipantID:   &peer,
		DirectBParticipantID:   &peer,
		CreatedByParticipantID: contractParticipantID,
		CreatedAt:              contractTime(),
		UpdatedAt:              contractTime(),
	}
}

func contractMember() imdomain.ConversationMember {
	return imdomain.ConversationMember{
		ConversationID: contractConversationID,
		ParticipantID:  contractParticipantID,
		AppID:          contractAppID,
		Role:           imdomain.MemberRoleMember,
		JoinedAt:       contractTime(),
	}
}

func contractMessage() imdomain.Message {
	sender := contractParticipantID
	return imdomain.Message{
		ID:                  contractMessageID,
		AppID:               contractAppID,
		ConversationID:      contractConversationID,
		Seq:                 1,
		SenderParticipantID: &sender,
		Type:                imdomain.MessageTypeText,
		Content:             "synthetic message",
		Meta:                []byte(`{}`),
		CreatedAt:           contractTime(),
	}
}

func newContractIMEngine(service contractIMService, withIdentity bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		ctx := c.Request.Context()
		ctx = logging.WithLogger(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if withIdentity {
			ctx = requestcontext.WithIdentity(ctx, requestcontext.Identity{
				AppID:         contractAppID,
				PrincipalID:   contractPrincipalID,
				ParticipantID: contractParticipantID,
				PrincipalType: "HUMAN",
				Scopes:        []string{"im"},
			})
		}
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	imhandler.NewHandler(service, service, service).Register(engine)
	return engine
}

func assertObjectFields(t *testing.T, label string, object map[string]any, want []string) {
	t.Helper()
	got := make([]string, 0, len(object))
	for key := range object {
		got = append(got, key)
	}
	sort.Strings(got)
	wantSorted := append([]string(nil), want...)
	sort.Strings(wantSorted)
	if strings.Join(got, ",") != strings.Join(wantSorted, ",") {
		t.Fatalf("%s fields = %v, want %v", label, got, wantSorted)
	}
}

func decodeObject(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &object); err != nil {
		t.Fatalf("decode response JSON: %v (body=%s)", err, recorder.Body.String())
	}
	return object
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: positive
func TestIMMessaging_ContractRoutesAndResponseShapesMatchHandler(t *testing.T) {
	contract := loadIMMessagingContract(t)
	cases := []struct {
		routeName string
		method    string
		path      string
		body      string
		headers   map[string]string
		replayed  bool
	}{
		{routeName: "create_conversation", method: http.MethodPost, path: "/v1/im/conversations", body: `{"type":"GROUP"}`},
		{routeName: "get_or_create_direct", method: http.MethodPost, path: "/v1/im/conversations/direct", body: `{"target_participant_id":"` + contractTargetID + `"}`},
		{routeName: "list_conversations", method: http.MethodGet, path: "/v1/im/conversations"},
		{routeName: "get_conversation", method: http.MethodGet, path: "/v1/im/conversations/" + contractConversationID},
		{routeName: "send_message", method: http.MethodPost, path: "/v1/im/conversations/" + contractConversationID + "/messages", body: `{"type":"TEXT","content":"synthetic message"}`, headers: map[string]string{"Idempotency-Key": "contract-send-1"}},
		{routeName: "send_message_replay", method: http.MethodPost, path: "/v1/im/conversations/" + contractConversationID + "/messages", body: `{"type":"TEXT","content":"synthetic message"}`, headers: map[string]string{"Idempotency-Key": "contract-send-1"}, replayed: true},
		{routeName: "list_history", method: http.MethodGet, path: "/v1/im/conversations/" + contractConversationID + "/messages"},
	}

	routeByName := make(map[string]int, len(contract.Routes))
	for index, route := range contract.Routes {
		routeByName[route.Name] = index
	}

	for _, tc := range cases {
		lookupName := strings.TrimSuffix(tc.routeName, "_replay")
		routeIndex, ok := routeByName[lookupName]
		if !ok {
			t.Fatalf("route %s missing from contract", lookupName)
		}
		route := contract.Routes[routeIndex]
		requestPathPattern := strings.ReplaceAll(tc.path, contractConversationID, ":conversation_id")
		if route.Method != tc.method || route.Path != requestPathPattern {
			t.Fatalf("route %s contract = %s %s, want %s %s", lookupName, route.Method, route.Path, tc.method, requestPathPattern)
		}
		service := contractIMService{replayed: tc.replayed}
		caseEngine := newContractIMEngine(service, true)

		name := tc.routeName
		if tc.replayed {
			name += "_replay"
		}
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			for key, value := range tc.headers {
				request.Header.Set(key, value)
			}
			recorder := httptest.NewRecorder()
			caseEngine.ServeHTTP(recorder, request)

			wantStatus := route.SuccessStatuses[0]
			if tc.replayed {
				wantStatus = route.SuccessStatuses[1]
			}
			if recorder.Code != wantStatus {
				t.Fatalf("%s status = %d, want %d (body=%s)", tc.routeName, recorder.Code, wantStatus, recorder.Body.String())
			}
			body := decodeObject(t, recorder)
			assertObjectFields(t, tc.routeName, body, contract.Objects[route.ResponseObject])

			switch route.ResponseObject {
			case "conversation":
				assertObjectFields(t, "conversation", body, contract.Objects["conversation"])
			case "message":
				assertObjectFields(t, "message", body, contract.Objects["message"])
			case "conversation_detail":
				assertObjectFields(t, "detail.conversation", body["conversation"].(map[string]any), contract.Objects["conversation"])
				assertObjectFields(t, "detail.member", body["member"].(map[string]any), contract.Objects["member"])
				members := body["members"].([]any)
				if len(members) != 1 {
					t.Fatalf("detail.members len = %d, want 1", len(members))
				}
				assertObjectFields(t, "detail.members[0]", members[0].(map[string]any), contract.Objects["member"])
			case "conversation_list":
				items := body["items"].([]any)
				if len(items) != 1 {
					t.Fatalf("list.items len = %d, want 1", len(items))
				}
				summary := items[0].(map[string]any)
				assertObjectFields(t, "list.items[0]", summary, contract.Objects["conversation_summary"])
				assertObjectFields(t, "list.items[0].conversation", summary["conversation"].(map[string]any), contract.Objects["conversation"])
				assertObjectFields(t, "list.items[0].last_message", summary["last_message"].(map[string]any), contract.Objects["message"])
			case "history_list":
				items := body["items"].([]any)
				if len(items) != 1 {
					t.Fatalf("history.items len = %d, want 1", len(items))
				}
				assertObjectFields(t, "history.items[0]", items[0].(map[string]any), contract.Objects["message"])
			}
		})
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: negative
func TestIMMessaging_ContractMissingIdentityAndErrorCodesMatchHandler(t *testing.T) {
	contract := loadIMMessagingContract(t)
	if !contract.Auth.Required {
		t.Fatal("contract auth.required = false, want true")
	}
	if !sameStringSet(contract.Auth.RequiredIdentityFields, []string{"app_id", "principal_id", "participant_id"}) {
		t.Fatalf("auth required identity fields = %v", contract.Auth.RequiredIdentityFields)
	}

	unauthenticatedEngine := newContractIMEngine(contractIMService{}, false)
	for _, route := range contract.Routes {
		path := strings.ReplaceAll(route.Path, ":conversation_id", contractConversationID)
		request := httptest.NewRequest(route.Method, path, strings.NewReader(`{}`))
		if route.Name == "send_message" {
			request.Header.Set("Idempotency-Key", "contract-missing-identity")
		}
		recorder := httptest.NewRecorder()
		unauthenticatedEngine.ServeHTTP(recorder, request)
		if recorder.Code != contract.Auth.MissingIdentityStatus {
			t.Errorf("%s unauthenticated status = %d, want %d", route.Name, recorder.Code, contract.Auth.MissingIdentityStatus)
		}
		body := decodeObject(t, recorder)
		if body["code"] != contract.Auth.MissingIdentityCode {
			t.Errorf("%s unauthenticated code = %v, want %s", route.Name, body["code"], contract.Auth.MissingIdentityCode)
		}
	}

	domainErrorMap := map[string]error{
		"INVALID_REQUEST":     imdomain.ErrInvalidRequest,
		"FORBIDDEN":           imdomain.ErrForbidden,
		"NOT_FOUND":           imdomain.ErrNotFound,
		"CONFLICT":            imdomain.ErrConflict,
		"SERVICE_UNAVAILABLE": imdomain.ErrServiceUnavailable,
		"CANCELLED":           imdomain.ErrCancelled,
		"UPSTREAM_TIMEOUT":    imdomain.ErrUpstreamTimeout,
		"INTERNAL_ERROR":      imdomain.ErrInternal,
	}
	for code, err := range domainErrorMap {
		want, ok := contract.ErrorCodes[code]
		if !ok {
			t.Errorf("contract missing IM error code %s", code)
			continue
		}
		appErr := imhandler.ErrorFor(err)
		if string(appErr.Code) != code {
			t.Errorf("ErrorFor(%s) code = %s, want %s", code, appErr.Code, code)
			continue
		}
		spec, ok := apperror.Spec(appErr.Code)
		if !ok {
			t.Errorf("apperror spec missing for %s", code)
			continue
		}
		if spec.HTTPStatus != want.HTTPStatus || spec.Retryable != want.Retryable {
			t.Errorf("error %s runtime status/retryable = %d/%v, contract = %d/%v",
				code, spec.HTTPStatus, spec.Retryable, want.HTTPStatus, want.Retryable)
		}
	}
	for code, want := range contract.ErrorCodes {
		spec, ok := apperror.Spec(apperror.Code(code))
		if !ok {
			t.Errorf("contract error code %s missing from apperror specs", code)
			continue
		}
		if spec.HTTPStatus != want.HTTPStatus || spec.Retryable != want.Retryable {
			t.Errorf("contract error %s status/retryable = %d/%v, runtime = %d/%v",
				code, want.HTTPStatus, want.Retryable, spec.HTTPStatus, spec.Retryable)
		}
	}
	if _, ok := domainErrorMap[contract.Auth.MissingIdentityCode]; ok {
		t.Fatal("UNAUTHORIZED must come from the platform handler, not an IM domain error")
	}
}

func sameStringSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	leftCopy := append([]string(nil), left...)
	rightCopy := append([]string(nil), right...)
	sort.Strings(leftCopy)
	sort.Strings(rightCopy)
	for i := range leftCopy {
		if leftCopy[i] != rightCopy[i] {
			return false
		}
	}
	return true
}
