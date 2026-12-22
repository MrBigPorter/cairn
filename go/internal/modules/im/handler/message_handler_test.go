package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
)

func intPointer(value int) *int { return &value }

func int64Pointer(value int64) *int64 { return &value }

func float64Pointer(value float64) *float64 { return &value }

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestHandler_SendMessageMapsPayloadAndReturnsCreated(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantType    imdomain.MessageType
		wantContent string
		wantMeta    imdomain.MessageMeta
	}{
		{
			name:        "text without meta",
			body:        `{"type":"TEXT","content":"hello"}`,
			wantType:    imdomain.MessageTypeText,
			wantContent: "hello",
			wantMeta:    imdomain.MessageMeta{},
		},
		{
			name:        "image meta",
			body:        `{"type":"IMAGE","content":"https://cdn.example.test/i.png","meta":{"width":800,"height":600}}`,
			wantType:    imdomain.MessageTypeImage,
			wantContent: "https://cdn.example.test/i.png",
			wantMeta:    imdomain.MessageMeta{Width: intPointer(800), Height: intPointer(600)},
		},
		{
			name:        "audio meta",
			body:        `{"type":"AUDIO","content":"https://cdn.example.test/a.m4a","meta":{"duration_ms":1500}}`,
			wantType:    imdomain.MessageTypeAudio,
			wantContent: "https://cdn.example.test/a.m4a",
			wantMeta:    imdomain.MessageMeta{DurationMS: int64Pointer(1500)},
		},
		{
			name:        "video meta",
			body:        `{"type":"VIDEO","content":"https://cdn.example.test/v.mp4","meta":{"width":1920,"height":1080,"duration_ms":9000}}`,
			wantType:    imdomain.MessageTypeVideo,
			wantContent: "https://cdn.example.test/v.mp4",
			wantMeta:    imdomain.MessageMeta{Width: intPointer(1920), Height: intPointer(1080), DurationMS: int64Pointer(9000)},
		},
		{
			name:        "file meta",
			body:        `{"type":"FILE","content":"https://cdn.example.test/f.pdf","meta":{"file_name":"report.pdf","size_bytes":2048}}`,
			wantType:    imdomain.MessageTypeFile,
			wantContent: "https://cdn.example.test/f.pdf",
			wantMeta:    imdomain.MessageMeta{FileName: stringPointer("report.pdf"), SizeBytes: int64Pointer(2048)},
		},
		{
			name:        "location meta keeps zero coordinate",
			body:        `{"type":"LOCATION","content":"geo:0,120.5","meta":{"latitude":0,"longitude":120.5}}`,
			wantType:    imdomain.MessageTypeLocation,
			wantContent: "geo:0,120.5",
			wantMeta:    imdomain.MessageMeta{Latitude: float64Pointer(0), Longitude: float64Pointer(120.5)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metaJSON, err := json.Marshal(tt.wantMeta)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			message := sampleMessage()
			message.Type = tt.wantType
			message.Meta = metaJSON
			message.Content = "stored"
			fake := &fakeIM{sendOut: serviceim.SendMessageResult{Message: message, Replayed: false}}
			identity := testIdentity()
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			headers := map[string][]string{
				"X-Request-Id":     {"req-send-ok"},
				"Idempotency-Key":  {"send-key-1"},
				"X-App-Id":         {"99999999-9999-4999-8999-999999999999"},
				"X-Principal-Id":   {"99999999-9999-4999-8999-999999999998"},
				"X-Participant-Id": {"99999999-9999-4999-8999-999999999997"},
			}
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages", tt.body, headers)
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
			}
			if fake.sendCalls != 1 {
				t.Fatalf("send calls = %d, want 1", fake.sendCalls)
			}
			input := fake.sendInput
			if input.AppID != testAppID || input.PrincipalID != testPrincipalID ||
				input.ParticipantID != testParticipantID || input.ConversationID != testConversationID ||
				input.IdempotencyKey != "send-key-1" || input.Type != tt.wantType || input.Content != tt.wantContent {
				t.Fatalf("send input = %+v", input)
			}
			if !reflect.DeepEqual(input.Meta, tt.wantMeta) {
				t.Fatalf("send meta input = %+v, want %+v", input.Meta, tt.wantMeta)
			}

			body := decodeObject(t, rec)
			if body["id"] != testMessageID || body["conversation_id"] != testConversationID ||
				body["seq"] != float64(7) || body["sender_participant_id"] != testParticipantID ||
				body["type"] != string(tt.wantType) || body["content"] != "stored" || body["is_self"] != true {
				t.Fatalf("unexpected message response: %v", body)
			}
			if body["created_at"] != testFixedTime.Format("2006-01-02T15:04:05.999999999Z07:00") {
				t.Fatalf("created_at = %v", body["created_at"])
			}
			var wantMetaMap map[string]any
			if err := json.Unmarshal(metaJSON, &wantMetaMap); err != nil {
				t.Fatalf("unmarshal want meta: %v", err)
			}
			if gotMeta, ok := body["meta"].(map[string]any); !ok || !reflect.DeepEqual(gotMeta, wantMetaMap) {
				t.Fatalf("meta = %v, want JSON object %v", body["meta"], wantMetaMap)
			}
			for _, forbidden := range []string{"app_id", "replayed", "request_hash"} {
				if _, exists := body[forbidden]; exists {
					t.Fatalf("response contains forbidden field %q: %v", forbidden, body)
				}
			}
		})
	}
}

// Req: 消息请求幂等
// Type: positive
func TestHandler_SendMessageReplayReturnsOK(t *testing.T) {
	message := sampleMessage()
	fake := &fakeIM{sendOut: serviceim.SendMessageResult{Message: message, Replayed: true}}
	identity := testIdentity()
	engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
	rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages",
		`{"type":"TEXT","content":"hello"}`,
		map[string][]string{"X-Request-Id": {"req-send-replay"}, "Idempotency-Key": {"send-key-replay"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.sendCalls != 1 {
		t.Fatalf("send calls = %d, want 1", fake.sendCalls)
	}
	body := decodeObject(t, rec)
	if body["id"] != testMessageID || body["is_self"] != true {
		t.Fatalf("unexpected replay response: %v", body)
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestHandler_SendMessageRejectsInvalidJSONAndSystemBeforeService(t *testing.T) {
	const marker = "SECRET_SEND_VALIDATION_MARKER_21"
	cases := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{"type":"TEXT"`},
		{name: "empty body", body: ``},
		{name: "null body", body: `null`},
		{name: "missing type", body: `{"content":"hi"}`},
		{name: "missing content", body: `{"type":"TEXT"}`},
		{name: "public system", body: `{"type":"SYSTEM","content":"` + marker + `"}`},
		{name: "unknown type", body: `{"type":"` + marker + `","content":"hi"}`},
		{name: "unknown top-level field", body: `{"type":"TEXT","content":"hi","extra":"` + marker + `"}`},
		{name: "unknown meta field", body: `{"type":"IMAGE","content":"u","meta":{"width":1,"height":1,"extra":"` + marker + `"}}`},
		{name: "wrong content type", body: `{"type":"TEXT","content":7}`},
		{name: "wrong meta type", body: `{"type":"TEXT","content":"hi","meta":"` + marker + `"}`},
		{name: "null meta", body: `{"type":"TEXT","content":"hi","meta":null}`},
		{name: "null meta field for text", body: `{"type":"TEXT","content":"hi","meta":{"width":null}}`},
		{name: "null extra meta field for image", body: `{"type":"IMAGE","content":"u","meta":{"width":1,"height":1,"duration_ms":null}}`},
		{name: "wrong meta field type", body: `{"type":"IMAGE","content":"u","meta":{"width":"wide","height":1}}`},
		{name: "fractional integer meta", body: `{"type":"IMAGE","content":"u","meta":{"width":1.5,"height":1}}`},
		{name: "trailing json", body: `{"type":"TEXT","content":"hi"} {}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages", tc.body,
				map[string][]string{"X-Request-Id": {"req-send-bad"}, "Idempotency-Key": {"key-valid"}})
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-send-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, logs.String(), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 消息请求幂等
// Type: negative
func TestHandler_SendMessageValidatesIdempotencyKey(t *testing.T) {
	const marker = "SECRET_IDEMPOTENCY_KEY_MARKER_22"
	longKey := strings.Repeat("a", imdomain.MaxIdempotencyKeyLength+1)
	cases := []struct {
		name   string
		values []string
	}{
		{name: "missing", values: nil},
		{name: "empty", values: []string{""}},
		{name: "space", values: []string{"has space " + marker}},
		{name: "too long", values: []string{longKey}},
		{name: "unicode", values: []string{"键" + marker}},
		{name: "duplicate headers", values: []string{"dup-key", "dup-key-2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			headers := requestIDHeader("req-idem-bad")
			if tc.values != nil {
				headers["Idempotency-Key"] = tc.values
			}
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages",
				`{"type":"TEXT","content":"hi"}`, headers)
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-idem-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, logs.String(), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 消息请求幂等
// Type: positive
func TestHandler_SendMessageAcceptsIdempotencyKeyBoundaries(t *testing.T) {
	for _, key := range []string{"k", strings.Repeat("a", imdomain.MaxIdempotencyKeyLength)} {
		t.Run(fmt.Sprintf("len_%d", len(key)), func(t *testing.T) {
			fake := &fakeIM{sendOut: serviceim.SendMessageResult{Message: sampleMessage()}}
			identity := testIdentity()
			engine, _ := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages",
				`{"type":"TEXT","content":"hi"}`,
				map[string][]string{"Idempotency-Key": {key}})
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
			}
			if fake.sendCalls != 1 || fake.sendInput.IdempotencyKey != key {
				t.Fatalf("send input key = %q calls=%d, want %q", fake.sendInput.IdempotencyKey, fake.sendCalls, key)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestHandler_SendMessageRejectsInvalidConversationIDBeforeService(t *testing.T) {
	const marker = "SECRET_SEND_PATH_MARKER_23"
	for _, id := range []string{marker, "44444444444444448444444444444444", "not-a-uuid"} {
		t.Run(id, func(t *testing.T) {
			fake := &fakeIM{}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+id+"/messages",
				`{"type":"TEXT","content":"hi"}`,
				map[string][]string{"X-Request-Id": {"req-send-path-bad"}, "Idempotency-Key": {"key-valid"}})
			assertErrorEnvelope(t, rec, http.StatusBadRequest, "INVALID_REQUEST", "req-send-path-bad")
			assertNoMarkers(t, rec.Body.String(), marker)
			assertNoMarkers(t, imOperationLogs(t, logs.String()), marker)
			if fake.totalCalls() != 0 {
				t.Fatalf("service calls = %d, want 0", fake.totalCalls())
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestHandler_SendMessageMapsErrorsToUnifiedEnvelope(t *testing.T) {
	const marker = "SECRET_SEND_ERROR_CAUSE_24"
	tests := []struct {
		name          string
		err           error
		wantStatus    int
		wantCode      string
		wantRetryable bool
	}{
		{name: "invalid request", err: imdomain.NewDomainError(imdomain.ErrorCodeInvalidRequest, errors.New(marker)), wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST"},
		{name: "forbidden", err: imdomain.NewDomainError(imdomain.ErrorCodeForbidden, errors.New(marker)), wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "not found", err: imdomain.NewDomainError(imdomain.ErrorCodeNotFound, errors.New(marker)), wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "conflict", err: imdomain.NewDomainError(imdomain.ErrorCodeConflict, errors.New(marker)), wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "service unavailable", err: imdomain.NewDomainError(imdomain.ErrorCodeServiceUnavailable, errors.New(marker)), wantStatus: http.StatusServiceUnavailable, wantCode: "SERVICE_UNAVAILABLE", wantRetryable: true},
		{name: "domain cancelled", err: imdomain.NewDomainError(imdomain.ErrorCodeCancelled, errors.New(marker)), wantStatus: 499, wantCode: "CANCELLED"},
		{name: "domain timeout", err: imdomain.NewDomainError(imdomain.ErrorCodeUpstreamTimeout, errors.New(marker)), wantStatus: http.StatusGatewayTimeout, wantCode: "UPSTREAM_TIMEOUT", wantRetryable: true},
		{name: "domain internal", err: imdomain.NewDomainError(imdomain.ErrorCodeInternal, errors.New(marker)), wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_ERROR"},
		{name: "context cancelled", err: fmt.Errorf("wrapped: %w", context.Canceled), wantStatus: 499, wantCode: "CANCELLED"},
		{name: "context deadline", err: fmt.Errorf("wrapped: %w", context.DeadlineExceeded), wantStatus: http.StatusGatewayTimeout, wantCode: "UPSTREAM_TIMEOUT", wantRetryable: true},
		{name: "unknown error", err: errors.New("postgres://user:pass@db/cairn " + marker), wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_ERROR"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeIM{sendErr: tc.err}
			identity := testIdentity()
			engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity})
			rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages",
				`{"type":"TEXT","content":"hi"}`,
				map[string][]string{"X-Request-Id": {"req-send-error"}, "Idempotency-Key": {"key-valid"}})
			assertErrorEnvelope(t, rec, tc.wantStatus, tc.wantCode, "req-send-error")
			body := decodeObject(t, rec)
			if body["retryable"] != tc.wantRetryable {
				t.Fatalf("retryable = %v, want %v", body["retryable"], tc.wantRetryable)
			}
			for _, output := range []string{rec.Body.String(), logs.String()} {
				assertNoMarkers(t, output, marker, "postgres://", "stack", "goroutine")
			}
			if fake.sendCalls != 1 {
				t.Fatalf("send calls = %d, want 1", fake.sendCalls)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestHandler_SendMessageBodyLimitReturnsPayloadTooLarge(t *testing.T) {
	fake := &fakeIM{}
	identity := testIdentity()
	engine, logs := newTestEngine(t, fake, testEngineOptions{identity: &identity, bodyLimit: 16})
	const marker = "SECRET_SEND_OVERSIZED_MARKER_25"
	rec := doRequest(engine, http.MethodPost, "/v1/im/conversations/"+testConversationID+"/messages",
		`{"type":"TEXT","content":"`+marker+`-012345678901234567890123456789"}`,
		map[string][]string{"X-Request-Id": {"req-send-large"}, "Idempotency-Key": {"key-valid"}})
	assertErrorEnvelope(t, rec, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "req-send-large")
	assertNoMarkers(t, rec.Body.String(), marker)
	assertNoMarkers(t, logs.String(), marker)
	if fake.totalCalls() != 0 {
		t.Fatalf("service calls = %d, want 0", fake.totalCalls())
	}
}
