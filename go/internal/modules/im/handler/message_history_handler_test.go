package handler_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
)

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestHandler_ListHistoryReturnsMessagesAndIsSelf(t *testing.T) {
	own := sampleMessage()
	other := sampleMessage()
	other.ID = "0193f0d2-8f40-7b1e-9d3a-0123456789ac"
	other.Seq = 8
	other.SenderParticipantID = stringPointer(testOtherParticipant)
	other.Content = "theirs"
	other.Type = imdomain.MessageTypeImage
	other.Meta = []byte(`{"width":10,"height":20}`)
	system := sampleMessage()
	system.ID = "0193f0d2-8f40-7b1e-9d3a-0123456789ad"
	system.Seq = 9
	system.SenderParticipantID = nil
	system.Content = "system notice"
	system.Type = imdomain.MessageTypeSystem
	system.Meta = []byte(`{}`)
	fake := &fakeIM{historyOut: serviceim.ListHistoryResult{
		Items: []serviceim.MessageHistoryItem{
			{Message: own, IsSelf: true},
			{Message: other, IsSelf: false},
			{Message: system, IsSelf: false},
		},
		HasMore: true,
	}}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+testConversationID+"/messages", "", requestIDHeader("req-history-ok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.historyCalls != 1 || fake.historyInput.AppID != testAppID ||
		fake.historyInput.ParticipantID != testParticipantID || fake.historyInput.ConversationID != testConversationID ||
		fake.historyInput.AfterSeq != nil || fake.historyInput.BeforeSeq != nil || fake.historyInput.Limit != 0 {
		t.Fatalf("history input = %+v calls=%d", fake.historyInput, fake.historyCalls)
	}
	body := decodeObject(t, rec)
	if body["has_more"] != true {
		t.Fatalf("has_more = %v, want true", body["has_more"])
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 3 {
		t.Fatalf("items = %v, want 3", body["items"])
	}
	first := items[0].(map[string]any)
	second := items[1].(map[string]any)
	third := items[2].(map[string]any)
	if first["is_self"] != true || first["seq"] != float64(7) || first["content"] != "hello" {
		t.Fatalf("first history item = %v", first)
	}
	if second["is_self"] != false || second["seq"] != float64(8) || second["content"] != "theirs" ||
		second["sender_participant_id"] != testOtherParticipant || second["type"] != "IMAGE" {
		t.Fatalf("second history item = %v", second)
	}
	meta, ok := second["meta"].(map[string]any)
	if !ok || meta["width"] != float64(10) || meta["height"] != float64(20) {
		t.Fatalf("second meta = %v, want JSON object", second["meta"])
	}
	sender, senderExists := third["sender_participant_id"]
	if !senderExists || sender != nil || third["type"] != "SYSTEM" || third["is_self"] != false {
		t.Fatalf("system history item = %v, want explicit null sender and is_self false", third)
	}
	if systemMeta, ok := third["meta"].(map[string]any); !ok || len(systemMeta) != 0 {
		t.Fatalf("system meta = %v, want empty JSON object", third["meta"])
	}
	for _, forbidden := range []string{"total", "unread_count", "snapshot"} {
		if _, exists := body[forbidden]; exists {
			t.Fatalf("response contains forbidden field %q: %v", forbidden, body)
		}
	}
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestHandler_ListHistoryReturnsEmptyArrayNotNull(t *testing.T) {
	fake := &fakeIM{historyOut: serviceim.ListHistoryResult{Items: nil, HasMore: false}}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+testConversationID+"/messages", "", requestIDHeader("req-history-empty"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("response items must be an empty array: %s", rec.Body.String())
	}
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestHandler_ListHistoryPassesCursorsAndLimit(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		wantAfter  *int64
		wantBefore *int64
		wantLimit  int
	}{
		{name: "after seq", query: "after_seq=5&limit=100", wantAfter: int64Pointer(5), wantLimit: 100},
		{name: "before seq", query: "before_seq=10", wantBefore: int64Pointer(10), wantLimit: 0},
		{name: "limit min", query: "limit=1", wantLimit: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+testConversationID+"/messages?"+tc.query, "", requestIDHeader("req-history-query"))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			input := fake.historyInput
			if input.Limit != tc.wantLimit {
				t.Fatalf("limit = %d, want %d", input.Limit, tc.wantLimit)
			}
			if (input.AfterSeq == nil) != (tc.wantAfter == nil) || (input.AfterSeq != nil && *input.AfterSeq != *tc.wantAfter) {
				t.Fatalf("after_seq = %v, want %v", input.AfterSeq, tc.wantAfter)
			}
			if (input.BeforeSeq == nil) != (tc.wantBefore == nil) || (input.BeforeSeq != nil && *input.BeforeSeq != *tc.wantBefore) {
				t.Fatalf("before_seq = %v, want %v", input.BeforeSeq, tc.wantBefore)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestHandler_ListHistoryRejectsInvalidQueryBeforeService(t *testing.T) {
	const marker = "SECRET_HISTORY_QUERY_MARKER_31"
	cases := []struct {
		name  string
		query string
	}{
		{name: "after zero", query: "after_seq=0"},
		{name: "after negative", query: "after_seq=-2"},
		{name: "after non numeric", query: "after_seq=" + marker},
		{name: "after empty", query: "after_seq="},
		{name: "before zero", query: "before_seq=0"},
		{name: "before non numeric", query: "before_seq=" + marker},
		{name: "both cursors", query: "after_seq=1&before_seq=2"},
		{name: "duplicate after", query: "after_seq=1&after_seq=2"},
		{name: "duplicate before", query: "before_seq=1&before_seq=2"},
		{name: "limit zero", query: "limit=0"},
		{name: "limit negative", query: "limit=-1"},
		{name: "limit over max", query: "limit=101"},
		{name: "limit non numeric", query: "limit=" + marker},
		{name: "limit empty", query: "limit="},
		{name: "duplicate limit", query: "limit=10&limit=20"},
		{name: "duplicate unknown parameter", query: "foo=1&foo=2"},
		{name: "empty unknown parameter", query: "foo="},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+testConversationID+"/messages?"+tc.query,
				"", requestIDHeader("req-history-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-history-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, logs.String(), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestHandler_ListHistoryRejectsMalformedRawQuery(t *testing.T) {
	cases := []struct {
		name     string
		rawQuery string
	}{
		{name: "invalid percent escape", rawQuery: "after_seq=%zz"},
		{name: "invalid semicolon separator", rawQuery: "limit=10;ignored=1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequestWithRawQuery(engine, http.MethodGet,
				"/v1/im/conversations/"+testConversationID+"/messages", tc.rawQuery,
				requestIDHeader("req-history-raw-query-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-history-raw-query-bad")
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestHandler_ListHistoryRejectsInvalidConversationIDBeforeService(t *testing.T) {
	const marker = "SECRET_HISTORY_PATH_MARKER_32"
	for _, id := range []string{marker, "44444444444444448444444444444444", "not-a-uuid"} {
		t.Run(id, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodGet, "/v1/im/conversations/"+id+"/messages",
				"", requestIDHeader("req-history-path-bad"))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-history-path-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, imOperationLogs(t, logs.String()), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: security
func TestHandler_LogsMetadataOnlyWithoutPayloadOrIdempotencyKey(t *testing.T) {
	const (
		bodyMarker  = "SECRET_BODY_MARKER_41"
		metaMarker  = "SECRET_META_MARKER_42"
		keyMarker   = "SECRET_IDEM_KEY_MARKER_43"
		tokenMarker = "SECRET_TOKEN_MARKER_44"
		dsnMarker   = "postgres://secret-user:secret-pass@db/cairn"
	)
	message := sampleMessage()
	message.Type = imdomain.MessageTypeFile
	message.Content = bodyMarker
	message.Meta = []byte(`{"file_name":"` + metaMarker + `","size_bytes":12}`)
	fake := &fakeIM{sendOut: serviceim.SendMessageResult{Message: message}}
	identity := testIdentity()
	engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages",
		`{"type":"FILE","content":"`+bodyMarker+`","meta":{"file_name":"`+metaMarker+`","size_bytes":12}}`,
		map[string][]string{
			"X-Request-Id":    {"req-log-safe"},
			"Idempotency-Key": {keyMarker},
			"Authorization":   {"Bearer " + tokenMarker},
			"X-API-Key":       {tokenMarker},
		})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	assertNoMarkers(t, rec.Body.String(), keyMarker, tokenMarker)
	assertNoMarkers(t, logs.String(), bodyMarker, metaMarker, keyMarker, tokenMarker)

	event := findIMLogEvent(t, logs.String())
	if event["req_id"] != "req-log-safe" || event["app_id"] != testAppID ||
		event["principal_id"] != testPrincipalID || event["participant_id"] != testParticipantID ||
		event["conversation_id"] != testConversationID || event["message_id"] != testMessageID ||
		event["seq"] != float64(7) || event["type"] != "FILE" || event["result"] != "success" {
		t.Fatalf("unexpected success log metadata: %v", event)
	}
	if _, ok := event["duration_ms"].(float64); !ok {
		t.Fatalf("duration_ms missing or not numeric: %v", event)
	}
	assertAllowedLogFields(t, event)
	if code, exists := event["error_code"]; exists && code != "" {
		t.Fatalf("success log error_code = %v, want omitted", code)
	}

	fakeError := &fakeIM{sendErr: imdomain.NewDomainError(imdomain.ErrorCodeServiceUnavailable, errors.New(dsnMarker))}
	errorEngine, errorLogs := newTestEngine(t, fakeError, testEngineOptions{identity: &identity})
	errorRec := doRequest(errorEngine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages",
		`{"type":"TEXT","content":"plain"}`,
		map[string][]string{"X-Request-Id": {"req-log-error"}, "Idempotency-Key": {"key-error"}})
	assertErrorEnvelope(t, errorRec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "req-log-error")
	assertNoMarkers(t, errorRec.Body.String(), dsnMarker, "secret-user", "secret-pass")
	assertNoMarkers(t, errorLogs.String(), dsnMarker, "secret-user", "secret-pass")
	errorEvent := findIMLogEvent(t, errorLogs.String())
	if errorEvent["result"] != "error" || errorEvent["error_code"] != "SERVICE_UNAVAILABLE" {
		t.Fatalf("unexpected error log metadata: %v", errorEvent)
	}
	assertAllowedLogFields(t, errorEvent)
}

func findIMLogEvent(t *testing.T, raw string) map[string]any {
	t.Helper()
	var found map[string]any
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not JSON: %v: %s", err, line)
		}
		if entry["msg"] == "im_operation" {
			if found != nil {
				t.Fatalf("multiple im_operation log entries: %s", raw)
			}
			found = entry
		}
	}
	if found == nil {
		t.Fatalf("missing im_operation log entry: %s", raw)
	}
	return found
}

func assertAllowedLogFields(t *testing.T, event map[string]any) {
	t.Helper()
	allowed := map[string]bool{
		"ts": true, "time": true, "level": true, "msg": true, "service": true, "req_id": true,
		"app_id": true, "principal_id": true, "participant_id": true, "conversation_id": true,
		"message_id": true, "seq": true, "type": true, "result": true, "error_code": true,
		"duration_ms": true,
	}
	for key := range event {
		if !allowed[key] {
			t.Fatalf("log event contains non-allowlisted field %q: %v", key, event)
		}
	}
}
