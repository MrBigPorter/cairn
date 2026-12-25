package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

func doIMHTTP(
	t *testing.T,
	engine *gin.Engine,
	method, target, body string,
	headers map[string][]string,
) *httptest.ResponseRecorder {
	t.Helper()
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

func assertIMErrorResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) map[string]any {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, wantStatus, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not a JSON object: %v; body=%s", err, rec.Body.String())
	}
	if got, _ := body["code"].(string); got != wantCode {
		t.Fatalf("code = %v, want %q; body=%s", body["code"], wantCode, rec.Body.String())
	}
	if requestID, _ := body["request_id"].(string); requestID == "" {
		t.Fatalf("request_id missing in error envelope: %s", rec.Body.String())
	}
	if _, ok := body["message"].(string); !ok {
		t.Fatalf("message missing or not a string: %s", rec.Body.String())
	}
	return body
}

type imResidueSnapshot struct {
	tableCounts map[string]int
	lastSeq     map[string]int64
	events      int
}

func (e *imMessagingEnv) snapshotResidue(t *testing.T, conversationIDs ...string) imResidueSnapshot {
	t.Helper()
	snapshot := imResidueSnapshot{
		tableCounts: e.tableCounts(t),
		lastSeq:     make(map[string]int64, len(conversationIDs)),
		events:      e.recorder.Len(),
	}
	for _, conversationID := range conversationIDs {
		snapshot.lastSeq[conversationID] = e.sequenceLast(t, conversationID)
	}
	return snapshot
}

func assertResidueUnchanged(t *testing.T, want, got imResidueSnapshot) {
	t.Helper()
	for table, wantCount := range want.tableCounts {
		if gotCount := got.tableCounts[table]; gotCount != wantCount {
			t.Errorf("table %s count = %d, want unchanged %d", table, gotCount, wantCount)
		}
	}
	for conversationID, wantSeq := range want.lastSeq {
		if gotSeq := got.lastSeq[conversationID]; gotSeq != wantSeq {
			t.Errorf("conversation %s last_seq = %d, want unchanged %d", conversationID, gotSeq, wantSeq)
		}
	}
	if got.events != want.events {
		t.Errorf("recorder events = %d, want unchanged %d", got.events, want.events)
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: negative
func TestIMMessaging_HTTPRejectsInvalidRequestsWithoutResidue(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-http-negative",
		actorCount: 4,
	})
	actor := env.actor
	direct := env.createDirectConversation(t, env.stack, actor[0], actor[1])
	group := env.createGroupConversation(t, env.stack, actor[0], actor[1])
	archived := env.createDirectConversation(t, env.stack, actor[0], actor[3])
	execSQL(t, env.pool, `UPDATE conversations SET status = 'ARCHIVED', updated_at = updated_at
		WHERE app_id = $1::uuid AND id = $2::uuid`, env.appID, archived.ID)

	mutedUntil := env.clock.Now().Add(time.Hour)
	execSQL(t, env.pool, `UPDATE conversation_members SET muted_until = $3
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid AND participant_id = $4::uuid`,
		env.appID, direct.ID, mutedUntil, actor[1].ParticipantID)

	disabledActor := env.insertInactiveParticipant(t, "DISABLED")
	otherAppActor := env.otherAppActor(t)
	unknownParticipantID := newTestUUID(t, env.pool)
	unknownConversationID := newTestUUID(t, env.pool)

	env.policy.SetDecision(func(_ context.Context, input imdomain.CapabilityPolicyInput) error {
		if input.ConversationID == group.ID {
			return imdomain.ErrForbidden
		}
		return nil
	})

	original, err := env.sendText(t.Context(), env.stack, actor[0], direct.ID, "conflict-key", "original")
	if err != nil {
		t.Fatalf("setup SendMessage() error = %v", err)
	}

	engines := make(map[string]*gin.Engine, len(actor))
	for _, messagingActor := range actor {
		identity := env.identity(messagingActor)
		engine, _ := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		engines[messagingActor.ParticipantID] = engine
	}

	conversationIDs := []string{direct.ID, group.ID, archived.ID}
	tooManyMembers := make([]string, 0, imdomain.MaxInitialMembers+1)
	for i := 0; i < imdomain.MaxInitialMembers+1; i++ {
		tooManyMembers = append(tooManyMembers, fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1))
	}
	tooManyMembersJSON, err := json.Marshal(map[string]any{
		"type":                   "GROUP",
		"member_participant_ids": tooManyMembers,
	})
	if err != nil {
		t.Fatalf("marshal too many members: %v", err)
	}
	oversizedText := strings.Repeat("a", imdomain.MaxTextContentBytes+1)
	oversizedBody := `{"type":"GROUP","name":"` + strings.Repeat("a", (1<<20)+64) + `"}`
	oversizedSendBody := `{"type":"TEXT","content":"` + strings.Repeat("a", (1<<20)+64) + `"}`

	type negativeCase struct {
		name       string
		actor      messagingActor
		method     string
		target     string
		body       string
		headers    map[string][]string
		wantStatus int
		wantCode   string
		verify     func(t *testing.T)
	}
	sendPath := func(conversationID string) string {
		return "/v1/im/conversations/" + conversationID + "/messages"
	}
	detailPath := func(conversationID string) string {
		return "/v1/im/conversations/" + conversationID
	}
	idempotencyKey := func(value string) map[string][]string {
		return map[string][]string{"Idempotency-Key": {value}}
	}
	validSendHeaders := idempotencyKey("negative-key")

	cases := []negativeCase{
		// Malformed JSON and unknown fields.
		{
			name: "create conversation malformed json", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations", body: `{`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation unknown field", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"GROUP","bogus":true}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation trailing data", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"GROUP"}{"type":"GROUP"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		// Enum and pairing validation.
		{
			name: "create conversation direct via general endpoint", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"DIRECT"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation unknown type", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"CHANNEL"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create group with external reference", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"GROUP","external_ref":{"type":"ticket","id":"T-1"}}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create business without external reference", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"BUSINESS"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create business with incomplete external reference", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"BUSINESS","external_ref":{"type":"ticket"}}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create business with empty external reference id", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"BUSINESS","external_ref":{"type":"ticket","id":""}}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		// Length and participant validation.
		{
			name: "create conversation with control character name", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"GROUP","name":"bad\u0007name"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation with oversized name", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"GROUP","name":"` + strings.Repeat("n", imdomain.MaxConversationNameLength+1) + `"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation over initial member limit", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       string(tooManyMembersJSON),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation with unknown participant", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       fmt.Sprintf(`{"type":"GROUP","member_participant_ids":[%q]}`, unknownParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation with cross app participant", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       fmt.Sprintf(`{"type":"GROUP","member_participant_ids":[%q]}`, otherAppActor.ParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation with disabled participant", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       fmt.Sprintf(`{"type":"GROUP","member_participant_ids":[%q]}`, disabledActor.ParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation invalid participant uuid", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       `{"type":"GROUP","member_participant_ids":["not-a-uuid"]}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "create conversation body over one mebibyte", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations",
			body:       oversizedBody,
			wantStatus: http.StatusRequestEntityTooLarge, wantCode: "PAYLOAD_TOO_LARGE",
		},
		// Direct conversation validation.
		{
			name: "direct conversation self chat", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations/direct",
			body:       fmt.Sprintf(`{"target_participant_id":%q}`, actor[0].ParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "direct conversation unknown target", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations/direct",
			body:       fmt.Sprintf(`{"target_participant_id":%q}`, unknownParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "direct conversation cross app target", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations/direct",
			body:       fmt.Sprintf(`{"target_participant_id":%q}`, otherAppActor.ParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "direct conversation disabled target", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations/direct",
			body:       fmt.Sprintf(`{"target_participant_id":%q}`, disabledActor.ParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "direct conversation malformed target uuid", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations/direct",
			body:       `{"target_participant_id":"not-a-uuid"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "direct conversation unknown field", actor: actor[0],
			method: http.MethodPost, target: "/v1/im/conversations/direct",
			body:       fmt.Sprintf(`{"target_participant_id":%q,"bogus":1}`, actor[1].ParticipantID),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		// Send payload validation.
		{
			name: "send malformed json", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID), body: `{`,
			headers: validSendHeaders, wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send unknown field", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello","bogus":1}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send unknown type", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"STICKER","content":"hello"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send public system message", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"SYSTEM","content":"system"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send empty content", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":""}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send oversized text content", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"` + oversizedText + `"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send image wrong meta type", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"IMAGE","content":"https://cdn.example.test/i.png","meta":{"width":"800","height":600}}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send image missing meta field", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"IMAGE","content":"https://cdn.example.test/i.png","meta":{"width":800}}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send with unknown meta field", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello","meta":{"bogus":1}}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send with null meta", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello","meta":null}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send body over one mebibyte", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       oversizedSendBody,
			headers:    validSendHeaders,
			wantStatus: http.StatusRequestEntityTooLarge, wantCode: "PAYLOAD_TOO_LARGE",
		},
		// Idempotency-Key validation.
		{
			name: "send missing idempotency key", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send empty idempotency key", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    idempotencyKey(""),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send duplicate idempotency key headers", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    map[string][]string{"Idempotency-Key": {"first", "second"}},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send idempotency key with space", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    idempotencyKey("invalid key"),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send idempotency key too long", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    idempotencyKey(strings.Repeat("k", imdomain.MaxIdempotencyKeyLength+1)),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		// Path and resource visibility errors.
		{
			name: "send invalid conversation id", actor: actor[0],
			method: http.MethodPost, target: sendPath("not-a-uuid"),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "send unknown conversation", actor: actor[0],
			method: http.MethodPost, target: sendPath(unknownConversationID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{
			name: "send non member", actor: actor[2],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{
			name: "send archived conversation", actor: actor[3],
			method: http.MethodPost, target: sendPath(archived.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{
			name: "send muted member", actor: actor[1],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN",
		},
		{
			name: "send policy denied", actor: actor[0],
			method: http.MethodPost, target: sendPath(group.ID),
			body:       `{"type":"TEXT","content":"hello"}`,
			headers:    validSendHeaders,
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN",
		},
		{
			name: "send idempotency conflict", actor: actor[0],
			method: http.MethodPost, target: sendPath(direct.ID),
			body:       `{"type":"TEXT","content":"changed"}`,
			headers:    idempotencyKey("conflict-key"),
			wantStatus: http.StatusConflict, wantCode: "CONFLICT",
			verify: func(t *testing.T) {
				t.Helper()
				var content string
				if err := env.pool.QueryRow(t.Context(), `SELECT content FROM messages
					WHERE app_id = $1::uuid AND id = $2::uuid`, env.appID, original.Message.ID).Scan(&content); err != nil {
					t.Fatalf("query original message: %v", err)
				}
				if content != "original" {
					t.Fatalf("original message content = %q, want unchanged %q", content, "original")
				}
			},
		},
		// Conversation detail errors.
		{
			name: "get detail invalid conversation id", actor: actor[0],
			method: http.MethodGet, target: detailPath("not-a-uuid"),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "get detail unknown conversation", actor: actor[0],
			method: http.MethodGet, target: detailPath(unknownConversationID),
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{
			name: "get detail non member", actor: actor[2],
			method: http.MethodGet, target: detailPath(direct.ID),
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{
			name: "get detail archived conversation", actor: actor[3],
			method: http.MethodGet, target: detailPath(archived.ID),
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		// Conversation list query validation.
		{
			name: "list only before activity cursor", actor: actor[0],
			method: http.MethodGet, target: "/v1/im/conversations?before_activity_at=2030-01-02T03:04:05Z",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "list only before conversation cursor", actor: actor[0],
			method: http.MethodGet, target: "/v1/im/conversations?before_conversation_id=" + direct.ID,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "list invalid cursor timestamp", actor: actor[0],
			method: http.MethodGet, target: "/v1/im/conversations?before_activity_at=not-a-time&before_conversation_id=" + direct.ID,
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "list invalid cursor conversation id", actor: actor[0],
			method: http.MethodGet, target: "/v1/im/conversations?before_activity_at=2030-01-02T03:04:05Z&before_conversation_id=not-a-uuid",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "list zero limit", actor: actor[0],
			method: http.MethodGet, target: "/v1/im/conversations?limit=0",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "list limit above maximum", actor: actor[0],
			method: http.MethodGet, target: fmt.Sprintf("/v1/im/conversations?limit=%d", imdomain.MaxConversationListLimit+1),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "list duplicate limit", actor: actor[0],
			method: http.MethodGet, target: "/v1/im/conversations?limit=1&limit=2",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		// History query validation.
		{
			name: "history both cursors", actor: actor[0],
			method: http.MethodGet, target: sendPath(direct.ID) + "?after_seq=1&before_seq=2",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "history zero after_seq", actor: actor[0],
			method: http.MethodGet, target: sendPath(direct.ID) + "?after_seq=0",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "history negative before_seq", actor: actor[0],
			method: http.MethodGet, target: sendPath(direct.ID) + "?before_seq=-1",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "history limit above maximum", actor: actor[0],
			method: http.MethodGet, target: fmt.Sprintf("%s?limit=%d", sendPath(direct.ID), imdomain.MaxHistoryLimit+1),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "history non numeric limit", actor: actor[0],
			method: http.MethodGet, target: sendPath(direct.ID) + "?limit=abc",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "history duplicate cursor", actor: actor[0],
			method: http.MethodGet, target: sendPath(direct.ID) + "?after_seq=1&after_seq=2",
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "history invalid conversation id", actor: actor[0],
			method: http.MethodGet, target: sendPath("not-a-uuid"),
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_REQUEST",
		},
		{
			name: "history unknown conversation", actor: actor[0],
			method: http.MethodGet, target: sendPath(unknownConversationID),
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{
			name: "history non member", actor: actor[2],
			method: http.MethodGet, target: sendPath(direct.ID),
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{
			name: "history archived conversation", actor: actor[3],
			method: http.MethodGet, target: sendPath(archived.ID),
			wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := env.snapshotResidue(t, conversationIDs...)
			engine := engines[tc.actor.ParticipantID]
			rec := doIMHTTP(t, engine, tc.method, tc.target, tc.body, tc.headers)
			assertIMErrorResponse(t, rec, tc.wantStatus, tc.wantCode)
			after := env.snapshotResidue(t, conversationIDs...)
			assertResidueUnchanged(t, before, after)
			if tc.verify != nil {
				tc.verify(t)
			}
		})
	}
}
