package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

const (
	testAppID             = "11111111-1111-4111-8111-111111111111"
	testPrincipalID       = "22222222-2222-4222-8222-222222222222"
	testParticipantID     = "33333333-3333-4333-8333-333333333333"
	testOtherParticipant  = "55555555-5555-4555-8555-555555555555"
	testConversationID    = "44444444-4444-4444-8444-444444444444"
	testMessageID         = "0193f0d2-8f40-7b1e-9d3a-0123456789ab"
	testFixedTimeUnixNano = int64(1766451723456000000)
)

var testFixedTime = time.Unix(0, testFixedTimeUnixNano).UTC()

// fakeIM is an in-memory implementation of the three handler use-case ports.
type fakeIM struct {
	createCalls int
	createInput serviceim.CreateConversationInput
	createOut   imdomain.Conversation
	createErr   error

	directCalls int
	directInput serviceim.GetOrCreateDirectConversationInput
	directOut   imdomain.Conversation
	directErr   error

	listCalls int
	listInput serviceim.ListConversationsInput
	listOut   serviceim.ListConversationsResult
	listErr   error

	detailCalls int
	detailInput serviceim.GetConversationInput
	detailOut   serviceim.GetConversationResult
	detailErr   error

	sendCalls int
	sendInput serviceim.SendMessageInput
	sendOut   serviceim.SendMessageResult
	sendErr   error

	historyCalls int
	historyInput serviceim.ListHistoryInput
	historyOut   serviceim.ListHistoryResult
	historyErr   error
}

func (f *fakeIM) CreateConversation(_ context.Context, input serviceim.CreateConversationInput) (imdomain.Conversation, error) {
	f.createCalls++
	f.createInput = input
	return f.createOut, f.createErr
}

func (f *fakeIM) GetOrCreateDirectConversation(_ context.Context, input serviceim.GetOrCreateDirectConversationInput) (imdomain.Conversation, error) {
	f.directCalls++
	f.directInput = input
	return f.directOut, f.directErr
}

func (f *fakeIM) ListConversations(_ context.Context, input serviceim.ListConversationsInput) (serviceim.ListConversationsResult, error) {
	f.listCalls++
	f.listInput = input
	return f.listOut, f.listErr
}

func (f *fakeIM) GetConversation(_ context.Context, input serviceim.GetConversationInput) (serviceim.GetConversationResult, error) {
	f.detailCalls++
	f.detailInput = input
	return f.detailOut, f.detailErr
}

func (f *fakeIM) SendMessage(_ context.Context, input serviceim.SendMessageInput) (serviceim.SendMessageResult, error) {
	f.sendCalls++
	f.sendInput = input
	return f.sendOut, f.sendErr
}

func (f *fakeIM) ListHistory(_ context.Context, input serviceim.ListHistoryInput) (serviceim.ListHistoryResult, error) {
	f.historyCalls++
	f.historyInput = input
	return f.historyOut, f.historyErr
}

func (f *fakeIM) totalCalls() int {
	return f.createCalls + f.directCalls + f.listCalls + f.detailCalls + f.sendCalls + f.historyCalls
}

func testIdentity() requestcontext.Identity {
	return requestcontext.Identity{
		AppID:         testAppID,
		PrincipalID:   testPrincipalID,
		PrincipalType: "HUMAN",
		Scopes:        []string{"im"},
		ParticipantID: testParticipantID,
	}
}

type testEngineOptions struct {
	identity  *requestcontext.Identity
	bodyLimit int64
}

func newTestEngine(t *testing.T, fake *fakeIM, opts testEngineOptions) (*gin.Engine, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	logger, err := logging.New(logging.Options{Level: "debug", Format: "json", Service: "gateway", Output: &buf})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := httpx.NewEngine()
	engine.Use(middleware.Recovery(logger), middleware.RequestID, middleware.AccessLog(logger))
	if opts.bodyLimit > 0 {
		engine.Use(middleware.BodyLimit(opts.bodyLimit))
	}
	if opts.identity != nil {
		identity := *opts.identity
		engine.Use(func(c *gin.Context) {
			c.Request = c.Request.WithContext(requestcontext.WithIdentity(c.Request.Context(), identity))
			c.Next()
		})
	}
	imhandler.NewHandler(fake, fake, fake).Register(engine)
	return engine, &buf
}

func doRequestWithRawQuery(engine *gin.Engine, method, path, rawQuery string, headers map[string][]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.URL.RawQuery = rawQuery
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func doRequest(engine *gin.Engine, method, target, body string, headers map[string][]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func requestIDHeader(id string) map[string][]string {
	return map[string][]string{"X-Request-Id": {id}}
}

func decodeObject(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not a JSON object: %v: %s", err, rec.Body.String())
	}
	return body
}

func assertErrorEnvelope(t *testing.T, rec *httptest.ResponseRecorder, status int, code, requestID string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
	body := decodeObject(t, rec)
	if body["code"] != code {
		t.Fatalf("code = %v, want %q; body=%v", body["code"], code, body)
	}
	if body["request_id"] != requestID {
		t.Fatalf("request_id = %v, want %q", body["request_id"], requestID)
	}
	if _, ok := body["message"].(string); !ok {
		t.Fatalf("message missing or not a string: %v", body)
	}
	if _, ok := body["retryable"].(bool); !ok {
		t.Fatalf("retryable missing or not a bool: %v", body)
	}
}

func imOperationLogs(t *testing.T, raw string) string {
	t.Helper()
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not JSON: %v: %s", err, line)
		}
		if entry["msg"] == "im_operation" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func assertNoMarkers(t *testing.T, raw string, markers ...string) {
	t.Helper()
	for _, marker := range markers {
		if marker == "" {
			continue
		}
		if strings.Contains(raw, marker) {
			t.Fatalf("output leaked marker %q: %s", marker, raw)
		}
	}
}

func stringPointer(value string) *string {
	return &value
}

func sampleConversation() imdomain.Conversation {
	name := "Team Alpha"
	createdAt := testFixedTime
	updatedAt := testFixedTime.Add(time.Minute)
	return imdomain.Conversation{
		ID:                     testConversationID,
		AppID:                  testAppID,
		Type:                   imdomain.ConversationTypeGroup,
		Status:                 imdomain.ConversationStatusActive,
		Name:                   &name,
		IsMuteAll:              false,
		CreatedByParticipantID: testParticipantID,
		CreatedAt:              createdAt,
		UpdatedAt:              updatedAt,
	}
}

func sampleMessage() imdomain.Message {
	return imdomain.Message{
		ID:                  testMessageID,
		AppID:               testAppID,
		ConversationID:      testConversationID,
		Seq:                 7,
		SenderParticipantID: stringPointer(testParticipantID),
		Type:                imdomain.MessageTypeText,
		Content:             "hello",
		Meta:                []byte(`{}`),
		CreatedAt:           testFixedTime,
	}
}
