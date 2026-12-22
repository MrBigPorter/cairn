package handler_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

// Req: 会话基础与单聊唯一性
// Type: positive
func TestHandler_CreateGeneralConversation(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		wantType      imdomain.ConversationType
		wantName      string
		wantExternal  *imdomain.ExternalReference
		wantMemberIDs []string
	}{
		{
			name:          "group minimal",
			body:          `{"type":"GROUP"}`,
			wantType:      imdomain.ConversationTypeGroup,
			wantMemberIDs: nil,
		},
		{
			name:          "support with name and members",
			body:          `{"type":"SUPPORT","name":"Desk","member_participant_ids":["` + testOtherParticipant + `"]}`,
			wantType:      imdomain.ConversationTypeSupport,
			wantName:      "Desk",
			wantMemberIDs: []string{testOtherParticipant},
		},
		{
			name:         "business with external reference",
			body:         `{"type":"BUSINESS","external_ref":{"type":"order","id":"order-42"}}`,
			wantType:     imdomain.ConversationTypeBusiness,
			wantExternal: &imdomain.ExternalReference{Type: "order", ID: "order-42"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeIM{createOut: sampleConversation()}
			identity := testIdentity()
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations", tt.body, map[string][]string{
				"X-Request-Id":     {"req-create-ok"},
				"X-App-Id":         {"99999999-9999-4999-8999-999999999999"},
				"X-Principal-Id":   {"99999999-9999-4999-8999-999999999998"},
				"X-Participant-Id": {"99999999-9999-4999-8999-999999999997"},
			})
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
			}
			if fake.createCalls != 1 {
				t.Fatalf("create calls = %d, want 1", fake.createCalls)
			}
			if fake.createInput.AppID != testAppID || fake.createInput.ParticipantID != testParticipantID {
				t.Fatalf("identity input = %+v, want server identity", fake.createInput)
			}
			if fake.createInput.Type != tt.wantType {
				t.Fatalf("type input = %q, want %q", fake.createInput.Type, tt.wantType)
			}
			if tt.wantName == "" {
				if fake.createInput.Name != nil {
					t.Fatalf("name input = %v, want nil", *fake.createInput.Name)
				}
			} else if fake.createInput.Name == nil || *fake.createInput.Name != tt.wantName {
				t.Fatalf("name input = %v, want %q", fake.createInput.Name, tt.wantName)
			}
			if tt.wantExternal == nil {
				if fake.createInput.ExternalRef != nil {
					t.Fatalf("external ref input = %+v, want nil", fake.createInput.ExternalRef)
				}
			} else if fake.createInput.ExternalRef == nil || *fake.createInput.ExternalRef != *tt.wantExternal {
				t.Fatalf("external ref input = %+v, want %+v", fake.createInput.ExternalRef, tt.wantExternal)
			}
			if len(fake.createInput.MemberParticipantIDs) != len(tt.wantMemberIDs) {
				t.Fatalf("member IDs = %v, want %v", fake.createInput.MemberParticipantIDs, tt.wantMemberIDs)
			}
			for i := range tt.wantMemberIDs {
				if fake.createInput.MemberParticipantIDs[i] != tt.wantMemberIDs[i] {
					t.Fatalf("member IDs = %v, want %v", fake.createInput.MemberParticipantIDs, tt.wantMemberIDs)
				}
			}

			body := decodeObject(t, rec)
			if body["id"] != testConversationID || body["type"] != "GROUP" || body["status"] != "ACTIVE" {
				t.Fatalf("unexpected conversation response: %v", body)
			}
			if body["name"] != "Team Alpha" || body["is_mute_all"] != false {
				t.Fatalf("unexpected conversation fields: %v", body)
			}
			if body["external_ref"] != nil || body["direct_a_participant_id"] != nil || body["direct_b_participant_id"] != nil {
				t.Fatalf("nullable conversation fields = %v", body)
			}
			if body["created_by_participant_id"] != testParticipantID {
				t.Fatalf("created_by_participant_id = %v", body["created_by_participant_id"])
			}
			if body["created_at"] != testFixedTime.Format(time.RFC3339Nano) {
				t.Fatalf("created_at = %v, want %v", body["created_at"], testFixedTime.Format(time.RFC3339Nano))
			}
			for _, forbidden := range []string{"app_id", "unread", "total", "snapshot"} {
				if _, exists := body[forbidden]; exists {
					t.Fatalf("response contains forbidden field %q: %v", forbidden, body)
				}
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_CreateConversationRejectsInvalidRequestsBeforeService(t *testing.T) {
	const marker = "SECRET_CREATE_VALIDATION_MARKER_11"
	cases := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{"type":`},
		{name: "empty body", body: ``},
		{name: "null body", body: `null`},
		{name: "missing type", body: `{}`},
		{name: "direct type", body: `{"type":"DIRECT"}`},
		{name: "unknown type", body: `{"type":"` + marker + `"}`},
		{name: "unknown top-level field", body: `{"type":"GROUP","extra":"` + marker + `"}`},
		{name: "wrong type field type", body: `{"type":7}`},
		{name: "wrong name type", body: `{"type":"GROUP","name":7}`},
		{name: "wrong members type", body: `{"type":"GROUP","member_participant_ids":"` + marker + `"}`},
		{name: "unknown external ref field", body: `{"type":"BUSINESS","external_ref":{"type":"order","id":"1","extra":"` + marker + `"}}`},
		{name: "invalid member uuid", body: `{"type":"GROUP","member_participant_ids":["` + marker + `"]}`},
		{name: "empty member uuid", body: `{"type":"GROUP","member_participant_ids":[""]}`},
		{name: "trailing json", body: `{"type":"GROUP"} {"type":"GROUP"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations", tc.body, requestIDHeader("req-create-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-create-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, logs.String(), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestHandler_GetOrCreateDirectConversation(t *testing.T) {
	conversation := sampleConversation()
	conversation.Type = imdomain.ConversationTypeDirect
	conversation.Name = nil
	conversation.DirectAParticipantID = stringPointer(testParticipantID)
	conversation.DirectBParticipantID = stringPointer(testOtherParticipant)
	fake := &fakeIM{directOut: conversation}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})

	rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/direct",
		`{"target_participant_id":"`+testOtherParticipant+`"}`, requestIDHeader("req-direct-ok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.directCalls != 1 || fake.directInput.AppID != testAppID ||
		fake.directInput.ParticipantID != testParticipantID || fake.directInput.TargetParticipantID != testOtherParticipant {
		t.Fatalf("direct input = %+v calls=%d", fake.directInput, fake.directCalls)
	}
	body := decodeObject(t, rec)
	if body["type"] != "DIRECT" || body["direct_a_participant_id"] != testParticipantID ||
		body["direct_b_participant_id"] != testOtherParticipant || body["name"] != nil {
		t.Fatalf("unexpected direct response: %v", body)
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_DirectConversationRejectsInvalidRequestsBeforeService(t *testing.T) {
	const marker = "SECRET_DIRECT_MARKER_12"
	cases := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{"target_participant_id":`},
		{name: "null body", body: `null`},
		{name: "missing target", body: `{}`},
		{name: "invalid target uuid", body: `{"target_participant_id":"` + marker + `"}`},
		{name: "unknown field", body: `{"target_participant_id":"` + testOtherParticipant + `","extra":"` + marker + `"}`},
		{name: "wrong target type", body: `{"target_participant_id":123}`},
		{name: "trailing json", body: `{"target_participant_id":"` + testOtherParticipant + `"} {}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/direct", tc.body, requestIDHeader("req-direct-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-direct-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, logs.String(), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestHandler_ListConversationsReturnsKeysetPage(t *testing.T) {
	first := sampleConversation()
	second := sampleConversation()
	second.ID = "66666666-6666-4666-8666-666666666666"
	second.Name = nil
	lastMessage := sampleMessage()
	lastMessage.Content = "last"
	lastMessage.Meta = []byte(`{"file_name":"a.txt","size_bytes":12}`)
	lastMessage.Type = imdomain.MessageTypeFile
	lastMessage.SenderParticipantID = stringPointer(testOtherParticipant)

	fake := &fakeIM{listOut: serviceim.ListConversationsResult{
		Items: []serviceim.ConversationSummary{
			{Conversation: first, LastSeq: 7, LastActivityAt: testFixedTime, LastMessage: &lastMessage},
			{Conversation: second, LastSeq: 0, LastActivityAt: testFixedTime.Add(-time.Hour), LastMessage: nil},
		},
		HasMore: true,
	}}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodGet, "/v1/im/conversations", "", requestIDHeader("req-list-ok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.listCalls != 1 || fake.listInput.AppID != testAppID || fake.listInput.ParticipantID != testParticipantID ||
		fake.listInput.Limit != 0 || fake.listInput.BeforeActivityAt != nil || fake.listInput.BeforeConversationID != "" {
		t.Fatalf("list input = %+v calls=%d", fake.listInput, fake.listCalls)
	}
	body := decodeObject(t, rec)
	if body["has_more"] != true {
		t.Fatalf("has_more = %v, want true", body["has_more"])
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("items = %v, want 2 items", body["items"])
	}
	firstItem := items[0].(map[string]any)
	if firstItem["last_seq"] != float64(7) || firstItem["last_activity_at"] != testFixedTime.Format(time.RFC3339Nano) {
		t.Fatalf("first summary = %v", firstItem)
	}
	last, ok := firstItem["last_message"].(map[string]any)
	if !ok {
		t.Fatalf("last_message = %v, want object", firstItem["last_message"])
	}
	if last["content"] != "last" || last["is_self"] != false || last["seq"] != float64(7) {
		t.Fatalf("last message = %v", last)
	}
	meta, ok := last["meta"].(map[string]any)
	if !ok || meta["file_name"] != "a.txt" || meta["size_bytes"] != float64(12) {
		t.Fatalf("last message meta = %v, want JSON object", last["meta"])
	}
	secondItem := items[1].(map[string]any)
	if secondItem["last_message"] != nil || secondItem["last_seq"] != float64(0) {
		t.Fatalf("second summary = %v", secondItem)
	}
	for _, forbidden := range []string{"total", "unread_count", "snapshot"} {
		if _, exists := body[forbidden]; exists {
			t.Fatalf("response contains forbidden field %q: %v", forbidden, body)
		}
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestHandler_ListConversationsReturnsEmptyArrayNotNull(t *testing.T) {
	fake := &fakeIM{listOut: serviceim.ListConversationsResult{Items: nil, HasMore: false}}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodGet, "/v1/im/conversations", "", requestIDHeader("req-list-empty"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("response items must be an empty array: %s", rec.Body.String())
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestHandler_ListConversationsParsesCursorAndLimit(t *testing.T) {
	fake := &fakeIM{}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	activity := time.Date(2026, 12, 23, 9, 2, 3, 456000000, time.FixedZone("UTC+8", 8*60*60))
	target := "/v1/im/conversations?before_activity_at=" + url.QueryEscape(activity.Format(time.RFC3339Nano)) +
		"&before_conversation_id=" + testConversationID + "&limit=100"
	rec := doRequest(engine, http.MethodGet, target, "", requestIDHeader("req-list-query"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.listCalls != 1 || fake.listInput.Limit != 100 ||
		fake.listInput.BeforeConversationID != testConversationID ||
		fake.listInput.BeforeActivityAt == nil || !fake.listInput.BeforeActivityAt.Equal(activity) ||
		fake.listInput.BeforeActivityAt.Location() != time.UTC {
		t.Fatalf("list input = %+v", fake.listInput)
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_ListConversationsRejectsInvalidQueryBeforeService(t *testing.T) {
	const marker = "SECRET_LIST_QUERY_MARKER_13"
	cases := []struct {
		name  string
		query string
	}{
		{name: "zero limit", query: "limit=0"},
		{name: "negative limit", query: "limit=-1"},
		{name: "limit over max", query: "limit=101"},
		{name: "non numeric limit", query: "limit=" + marker},
		{name: "empty limit", query: "limit="},
		{name: "duplicate limit", query: "limit=10&limit=20"},
		{name: "cursor activity only", query: "before_activity_at=" + url.QueryEscape(testFixedTime.Format(time.RFC3339Nano))},
		{name: "cursor id only", query: "before_conversation_id=" + testConversationID},
		{name: "invalid activity time", query: "before_activity_at=" + marker + "&before_conversation_id=" + testConversationID},
		{name: "invalid cursor id", query: "before_activity_at=" + url.QueryEscape(testFixedTime.Format(time.RFC3339Nano)) + "&before_conversation_id=" + marker},
		{name: "empty activity", query: "before_activity_at=&before_conversation_id=" + testConversationID},
		{name: "duplicate cursor id", query: "before_activity_at=" + url.QueryEscape(testFixedTime.Format(time.RFC3339Nano)) +
			"&before_conversation_id=" + testConversationID + "&before_conversation_id=" + testConversationID},
		{name: "duplicate unknown parameter", query: "foo=1&foo=2"},
		{name: "empty unknown parameter", query: "foo="},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodGet, "/v1/im/conversations?"+tc.query, "", requestIDHeader("req-list-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-list-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, logs.String(), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_ListConversationsRejectsMalformedRawQuery(t *testing.T) {
	cases := []struct {
		name     string
		rawQuery string
	}{
		{name: "invalid percent escape", rawQuery: "limit=%zz"},
		{name: "invalid semicolon separator", rawQuery: "limit=10;ignored=1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequestWithRawQuery(engine, http.MethodGet, "/v1/im/conversations", tc.rawQuery,
				requestIDHeader("req-list-raw-query-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-list-raw-query-bad")
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestHandler_GetConversationReturnsDetail(t *testing.T) {
	conversation := sampleConversation()
	mutedUntil := testFixedTime.Add(2 * time.Hour)
	member := imdomain.ConversationMember{
		ConversationID: testConversationID,
		ParticipantID:  testParticipantID,
		AppID:          testAppID,
		Role:           imdomain.MemberRoleOwner,
		MutedUntil:     &mutedUntil,
		JoinedAt:       testFixedTime,
	}
	other := imdomain.ConversationMember{
		ConversationID: testConversationID,
		ParticipantID:  testOtherParticipant,
		AppID:          testAppID,
		Role:           imdomain.MemberRoleMember,
		JoinedAt:       testFixedTime.Add(time.Minute),
	}
	fake := &fakeIM{detailOut: serviceim.GetConversationResult{
		Conversation: conversation,
		Member:       member,
		Members:      []imdomain.ConversationMember{member, other},
	}}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+testConversationID, "", requestIDHeader("req-detail-ok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.detailCalls != 1 || fake.detailInput.AppID != testAppID ||
		fake.detailInput.ParticipantID != testParticipantID || fake.detailInput.ConversationID != testConversationID {
		t.Fatalf("detail input = %+v calls=%d", fake.detailInput, fake.detailCalls)
	}
	body := decodeObject(t, rec)
	if body["conversation"] == nil || body["member"] == nil {
		t.Fatalf("detail response missing conversation or member: %v", body)
	}
	memberBody := body["member"].(map[string]any)
	if memberBody["participant_id"] != testParticipantID || memberBody["role"] != "OWNER" ||
		memberBody["muted_until"] != mutedUntil.Format(time.RFC3339Nano) ||
		memberBody["joined_at"] != testFixedTime.Format(time.RFC3339Nano) {
		t.Fatalf("member response = %v", memberBody)
	}
	members, ok := body["members"].([]any)
	if !ok || len(members) != 2 {
		t.Fatalf("members = %v, want 2", body["members"])
	}
	otherBody := members[1].(map[string]any)
	if otherBody["muted_until"] != nil || otherBody["role"] != "MEMBER" {
		t.Fatalf("other member response = %v", otherBody)
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestHandler_GetConversationReturnsEmptyMembersArrayNotNull(t *testing.T) {
	member := imdomain.ConversationMember{
		ConversationID: testConversationID,
		ParticipantID:  testParticipantID,
		AppID:          testAppID,
		Role:           imdomain.MemberRoleOwner,
		JoinedAt:       testFixedTime,
	}
	fake := &fakeIM{detailOut: serviceim.GetConversationResult{
		Conversation: sampleConversation(),
		Member:       member,
		Members:      nil,
	}}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+testConversationID, "", requestIDHeader("req-detail-empty"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"members":[]`) {
		t.Fatalf("response members must be an empty array: %s", rec.Body.String())
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_ConversationDetailRejectsInvalidIDBeforeService(t *testing.T) {
	const marker = "SECRET_DETAIL_MARKER_14"
	for _, id := range []string{marker, "44444444444444448444444444444444", "%7B" + marker + "%7D"} {
		t.Run(id, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+id, "", requestIDHeader("req-detail-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-detail-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, imOperationLogs(t, logs.String()), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_AllRoutesFailClosedWithoutIdentity(t *testing.T) {
	cases := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{name: "create", method: http.MethodPost, target: "/v1/im/conversations", body: `{"type":"GROUP"}`},
		{name: "direct", method: http.MethodPost, target: "/v1/im/conversations/direct", body: `{"target_participant_id":"` + testOtherParticipant + `"}`},
		{name: "list", method: http.MethodGet, target: "/v1/im/conversations"},
		{name: "detail", method: http.MethodGet, target: "/v1/im/conversations/" + testConversationID},
		{name: "send", method: http.MethodPost, target: "/v1/im/conversations/" + testConversationID + "/messages", body: `{"type":"TEXT","content":"hi"}`},
		{name: "history", method: http.MethodGet, target: "/v1/im/conversations/" + testConversationID + "/messages"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			engine, _ := newTestEngine(t, fake, testEngineOptions{})
			headers := requestIDHeader("req-no-identity")
			if tc.name == "send" {
				headers["Idempotency-Key"] = []string{"key-1"}
			}
			rec := doRequest(engine, tc.method, tc.target, tc.body, headers)
			assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", "req-no-identity")
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_RequireIdentityRejectsIncompleteIdentity(t *testing.T) {
	cases := []struct {
		name     string
		identity requestcontext.Identity
	}{
		{name: "missing app", identity: requestcontext.Identity{PrincipalID: testPrincipalID, ParticipantID: testParticipantID}},
		{name: "missing principal", identity: requestcontext.Identity{AppID: testAppID, ParticipantID: testParticipantID}},
		{name: "missing participant", identity: requestcontext.Identity{AppID: testAppID, PrincipalID: testPrincipalID}},
		{name: "blank participant", identity: requestcontext.Identity{AppID: testAppID, PrincipalID: testPrincipalID, ParticipantID: "  "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := tc.identity
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations", `{"type":"GROUP"}`,
				requestIDHeader("req-incomplete-identity"))
			assertErrorEnvelope(t, rec, http.StatusUnauthorized, "UNAUTHORIZED", "req-incomplete-identity")
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_BodyLimitReturnsPayloadTooLarge(t *testing.T) {
	fake := &fakeIM{}
	identity := testIdentity()
	engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity, bodyLimit: 16})
	const marker = "SECRET_OVERSIZED_BODY_MARKER_15"
	rec := doRequest(engine, http.MethodPost, "/v1/im/conversations",
		`{"type":"GROUP","name":"`+marker+`-012345678901234567890123456789"}`,
		requestIDHeader("req-too-large"))
	assertErrorEnvelope(t, rec, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "req-too-large")
	assertNoMarkers(t, rec.Body.String(), marker)
	assertNoMarkers(t, logs.String(), marker)
	if fake.totalCalls() != 0 {
		t.Fatalf("service calls = %d, want 0", fake.totalCalls())
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestHandler_ConversationErrorsUseUnifiedEnvelope(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "not found", err: imdomain.ErrNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "forbidden", err: imdomain.ErrForbidden, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "invalid request", err: imdomain.ErrInvalidRequest, wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{detailErr: tc.err}
			identity := testIdentity()
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+testConversationID, "", requestIDHeader("req-error"))
			assertErrorEnvelope(t, rec, tc.wantStatus, tc.wantCode, "req-error")
			if strings.Contains(rec.Body.String(), tc.err.Error()) {
				t.Fatalf("response leaked raw error: %s", rec.Body.String())
			}
		})
	}
}
