package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

func assertIMTextExcludesWithoutDump(t *testing.T, label, text, marker string) {
	t.Helper()
	if marker != "" && strings.Contains(text, marker) {
		t.Fatalf("%s leaked protected marker", label)
	}
}

func findIMOperationLog(
	t *testing.T,
	raw string,
	reqID string,
) map[string]any {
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
		if entry["msg"] != "im_operation" || entry["req_id"] != reqID {
			continue
		}
		if found != nil {
			t.Fatalf("multiple im_operation log entries for req_id %q", reqID)
		}
		found = entry
	}
	if found == nil {
		t.Fatalf("missing im_operation log entry for req_id %q: %s", reqID, raw)
	}
	return found
}

func assertIMOperationLogFields(t *testing.T, event map[string]any) {
	t.Helper()
	allowed := map[string]bool{
		"ts": true, "time": true, "level": true, "msg": true, "service": true, "req_id": true,
		"app_id": true, "principal_id": true, "participant_id": true, "conversation_id": true,
		"message_id": true, "seq": true, "type": true, "result": true, "error_code": true,
		"duration_ms": true,
	}
	for key := range event {
		if !allowed[key] {
			t.Fatalf("im_operation log contains non-allowlisted field %q", key)
		}
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestMembershipAndIdempotencyNoLeak(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-security-membership",
		actorCount: 3,
	})
	owner, member, outsider := env.actor[0], env.actor[1], env.actor[2]
	conversation := env.createDirectConversation(t, env.stack, owner, member)
	const (
		knownKey      = "known-idempotency-key"
		ownerContent  = "OWNER_SECRET_CONTENT_MARKER"
		outsiderOther = "OUTSIDER_SECRET_CONTENT_MARKER"
	)
	seeded, err := env.sendText(t.Context(), env.stack, owner, conversation.ID, knownKey, ownerContent)
	if err != nil {
		t.Fatalf("owner seed SendMessage() error = %v", err)
	}
	if seeded.Replayed || seeded.Message.Seq != 1 {
		t.Fatalf("owner seed result = (replayed=%t, seq=%d), want (false, 1)", seeded.Replayed, seeded.Message.Seq)
	}
	seedCounts := imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1}
	assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, seedCounts)

	t.Run("non-member with known key is folded to not found without residue", func(t *testing.T) {
		if _, err := env.sendText(t.Context(), env.stack, outsider, conversation.ID, knownKey, ownerContent); !errors.Is(err, imdomain.ErrNotFound) {
			t.Fatalf("non-member same-payload SendMessage() error = %v, want ErrNotFound", err)
		}
		if _, err := env.sendText(t.Context(), env.stack, outsider, conversation.ID, knownKey, outsiderOther); !errors.Is(err, imdomain.ErrNotFound) {
			t.Fatalf("non-member other-payload SendMessage() error = %v, want ErrNotFound", err)
		}
		if _, err := env.stack.conversationService.GetConversation(t.Context(), serviceim.GetConversationInput{
			AppID: env.appID, ParticipantID: outsider.ParticipantID, ConversationID: conversation.ID,
		}); !errors.Is(err, imdomain.ErrNotFound) {
			t.Fatalf("non-member GetConversation() error = %v, want ErrNotFound", err)
		}
		if _, err := env.stack.historyService.ListHistory(t.Context(), serviceim.ListHistoryInput{
			AppID: env.appID, ParticipantID: outsider.ParticipantID, ConversationID: conversation.ID,
		}); !errors.Is(err, imdomain.ErrNotFound) {
			t.Fatalf("non-member ListHistory() error = %v, want ErrNotFound", err)
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, seedCounts)
		if got := imCountRows(t, env.pool, `SELECT count(*) FROM message_idempotency
			WHERE app_id = $1::uuid AND principal_id = $2::uuid`, env.appID, outsider.PrincipalID); got != 0 {
			t.Fatalf("non-member idempotency rows = %d, want 0", got)
		}
		if got := env.recorder.Len(); got != 1 {
			t.Fatalf("recorder events = %d, want 1", got)
		}

		identity := env.identity(outsider)
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		headers := map[string][]string{"Idempotency-Key": {knownKey}, "X-Request-Id": {"req-outsider-idor"}}
		rec := doIMHTTP(t, engine, http.MethodPost,
			"/v1/im/conversations/"+conversation.ID+"/messages",
			`{"type":"TEXT","content":"`+ownerContent+`"}`, headers)
		assertIMErrorResponse(t, rec, http.StatusNotFound, "NOT_FOUND")
		for _, target := range []string{
			"/v1/im/conversations/" + conversation.ID,
			"/v1/im/conversations/" + conversation.ID + "/messages",
		} {
			rec = doIMHTTP(t, engine, http.MethodGet, target, "", nil)
			assertIMErrorResponse(t, rec, http.StatusNotFound, "NOT_FOUND")
			assertIMTextExcludes(t, "outsider HTTP body", rec.Body.String(),
				[]string{ownerContent, seeded.Message.ID, env.dbURL})
		}
		assertIMTextExcludes(t, "outsider HTTP body", rec.Body.String(), []string{ownerContent, knownKey, seeded.Message.ID})
		assertIMTextExcludes(t, "outsider HTTP logs", logs.String(), []string{ownerContent, knownKey, seeded.Message.ID})
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, seedCounts)
	})

	t.Run("cross-app identity and participant cannot read or send", func(t *testing.T) {
		otherAppID, otherActors := createMessagingActors(t, env.pool, env.appCode(t)+"-other", 1)
		other := otherActors[0]
		if _, err := env.stack.messageService.SendMessage(t.Context(), serviceim.SendMessageInput{
			AppID: env.appID, PrincipalID: other.PrincipalID, ParticipantID: other.ParticipantID,
			PrincipalType:  imdomain.ParticipantTypeHuman,
			ConversationID: conversation.ID, IdempotencyKey: knownKey, Type: imdomain.MessageTypeText, Content: ownerContent,
		}); !errors.Is(err, imdomain.ErrNotFound) {
			t.Fatalf("cross-app participant with local app SendMessage() error = %v, want ErrNotFound", err)
		}
		if _, err := env.stack.messageService.SendMessage(t.Context(), serviceim.SendMessageInput{
			AppID: otherAppID, PrincipalID: other.PrincipalID, ParticipantID: other.ParticipantID,
			PrincipalType:  imdomain.ParticipantTypeHuman,
			ConversationID: conversation.ID, IdempotencyKey: knownKey, Type: imdomain.MessageTypeText, Content: ownerContent,
		}); !errors.Is(err, imdomain.ErrNotFound) {
			t.Fatalf("cross-app SendMessage() error = %v, want ErrNotFound", err)
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, seedCounts)

		otherIdentity := requestcontext.Identity{
			AppID: otherAppID, PrincipalID: other.PrincipalID, PrincipalType: "HUMAN",
			Scopes: []string{"im"}, ParticipantID: other.ParticipantID,
		}
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &otherIdentity})
		rec := doIMHTTP(t, engine, http.MethodPost,
			"/v1/im/conversations/"+conversation.ID+"/messages",
			`{"type":"TEXT","content":"`+ownerContent+`"}`,
			map[string][]string{"Idempotency-Key": {knownKey}})
		assertIMErrorResponse(t, rec, http.StatusNotFound, "NOT_FOUND")
		assertIMTextExcludes(t, "cross-app HTTP body", rec.Body.String(),
			[]string{ownerContent, knownKey, seeded.Message.ID, env.dbURL})
		for _, method := range []string{http.MethodGet} {
			rec = doIMHTTP(t, engine, method, "/v1/im/conversations/"+conversation.ID, "", nil)
			assertIMErrorResponse(t, rec, http.StatusNotFound, "NOT_FOUND")
		}
		assertIMTextExcludes(t, "cross-app HTTP logs", logs.String(),
			[]string{ownerContent, knownKey, seeded.Message.ID})
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, seedCounts)
	})

	t.Run("disabled participant is rejected on direct and group creation", func(t *testing.T) {
		disabled := env.insertInactiveParticipant(t, "DISABLED")
		before := env.snapshotResidue(t, conversation.ID)
		if _, err := env.stack.conversationService.GetOrCreateDirectConversation(t.Context(), serviceim.GetOrCreateDirectConversationInput{
			AppID: env.appID, PrincipalID: owner.PrincipalID, ParticipantID: owner.ParticipantID,
			PrincipalType: imdomain.ParticipantTypeHuman, TargetParticipantID: disabled.ParticipantID,
		}); !errors.Is(err, imdomain.ErrInvalidRequest) {
			t.Fatalf("direct conversation with disabled target error = %v, want ErrInvalidRequest", err)
		}
		if _, err := env.stack.conversationService.CreateConversation(t.Context(), serviceim.CreateConversationInput{
			AppID: env.appID, PrincipalID: owner.PrincipalID, ParticipantID: owner.ParticipantID,
			PrincipalType: imdomain.ParticipantTypeHuman,
			Type:          imdomain.ConversationTypeGroup, Name: stringPointer("Disabled Member Group"),
			MemberParticipantIDs: []string{member.ParticipantID, disabled.ParticipantID},
		}); !errors.Is(err, imdomain.ErrInvalidRequest) {
			t.Fatalf("group conversation with disabled member error = %v, want ErrInvalidRequest", err)
		}
		assertResidueUnchanged(t, before, env.snapshotResidue(t, conversation.ID))
	})

	t.Run("idempotency scope isolates principals and owner replay stays stable", func(t *testing.T) {
		memberResult, err := env.sendText(t.Context(), env.stack, member, conversation.ID, knownKey, ownerContent)
		if err != nil {
			t.Fatalf("member same-key SendMessage() error = %v", err)
		}
		if memberResult.Replayed {
			t.Fatal("member same-key SendMessage() unexpectedly replayed another principal's message")
		}
		if memberResult.Message.ID == seeded.Message.ID || memberResult.Message.Seq != 2 {
			t.Fatalf("member message = (id=%s, seq=%d), want distinct id and seq 2",
				memberResult.Message.ID, memberResult.Message.Seq)
		}
		if got := imCountRows(t, env.pool, `SELECT count(*) FROM message_idempotency
			WHERE app_id = $1::uuid AND principal_id = $2::uuid AND operation = 'SEND_MESSAGE'`,
			env.appID, owner.PrincipalID); got != 1 {
			t.Fatalf("owner idempotency rows = %d, want 1", got)
		}
		var keyHash []byte
		if err := env.pool.QueryRow(t.Context(), `SELECT idempotency_key_hash FROM message_idempotency
			WHERE app_id = $1::uuid AND principal_id = $2::uuid AND operation = 'SEND_MESSAGE'`,
			env.appID, owner.PrincipalID).Scan(&keyHash); err != nil {
			t.Fatalf("query owner idempotency hash: %v", err)
		}
		wantHash := sha256.Sum256([]byte(knownKey))
		if !bytes.Equal(keyHash, wantHash[:]) {
			t.Fatalf("stored idempotency hash length=%d, want SHA-256 of the raw key", len(keyHash))
		}

		replayed, err := env.sendText(t.Context(), env.stack, owner, conversation.ID, knownKey, ownerContent)
		if err != nil {
			t.Fatalf("owner replay SendMessage() error = %v", err)
		}
		if !replayed.Replayed || replayed.Message.ID != seeded.Message.ID || replayed.Message.Seq != 1 {
			t.Fatalf("owner replay = (replayed=%t, id=%s, seq=%d), want original message",
				replayed.Replayed, replayed.Message.ID, replayed.Message.Seq)
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 2, idempotency: 2, lastSeq: 2})
		if got := env.recorder.Len(); got != 2 {
			t.Fatalf("recorder events = %d, want 2", got)
		}
	})
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestMutedAndPolicyDenied(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-security-mute",
		actorCount: 3,
	})
	owner, admin, member := env.actor[0], env.actor[1], env.actor[2]
	group := env.createGroupConversation(t, env.stack, owner, admin, member)
	execSQL(t, env.pool, `UPDATE conversation_members SET role = 'ADMIN'
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid AND participant_id = $3::uuid`,
		env.appID, group.ID, admin.ParticipantID)
	base := env.clock.Now()

	t.Run("personal mute blocks until exact muted_until boundary without residue", func(t *testing.T) {
		mutedUntil := base.Add(time.Hour)
		execSQL(t, env.pool, `UPDATE conversation_members SET muted_until = $4
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid AND participant_id = $3::uuid`,
			env.appID, group.ID, member.ParticipantID, mutedUntil)
		before := env.snapshotResidue(t, group.ID)
		const (
			key     = "muted-key-1"
			content = "MUTED_BODY_MARKER_1"
		)
		policyCallsBefore := len(env.policy.Calls())
		identity := env.identity(member)
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		rec := doIMHTTP(t, engine, http.MethodPost,
			"/v1/im/conversations/"+group.ID+"/messages",
			`{"type":"TEXT","content":"`+content+`"}`,
			map[string][]string{"Idempotency-Key": {key}, "X-Request-Id": {"req-muted-denied"}})
		assertIMErrorResponse(t, rec, http.StatusForbidden, "FORBIDDEN")
		assertIMTextExcludes(t, "muted HTTP body", rec.Body.String(), []string{content, key, env.dbURL})
		assertIMTextExcludes(t, "muted HTTP logs", logs.String(), []string{content, key})
		assertResidueUnchanged(t, before, env.snapshotResidue(t, group.ID))
		if got := len(env.policy.Calls()); got != policyCallsBefore {
			t.Fatalf("policy calls after mute denial = %d, want %d", got, policyCallsBefore)
		}

		env.clock.Set(mutedUntil)
		result, err := env.sendText(t.Context(), env.stack, member, group.ID, key, content)
		if err != nil {
			t.Fatalf("send at exact muted_until boundary error = %v", err)
		}
		if result.Replayed || result.Message.Seq != 1 {
			t.Fatalf("boundary result = (replayed=%t, seq=%d), want (false, 1)", result.Replayed, result.Message.Seq)
		}
		assertIMStoredCounts(t, env.pool, env.appID, group.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
		if got := env.recorder.Len(); got != 1 {
			t.Fatalf("recorder events = %d, want 1", got)
		}
	})

	t.Run("mute all blocks member but exempts owner and admin while personal mute still applies", func(t *testing.T) {
		execSQL(t, env.pool, `UPDATE conversation_members SET muted_until = NULL
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, env.appID, group.ID)
		execSQL(t, env.pool, `UPDATE conversations SET is_mute_all = true
			WHERE app_id = $1::uuid AND id = $2::uuid`, env.appID, group.ID)
		before := env.snapshotResidue(t, group.ID)

		if _, err := env.sendText(t.Context(), env.stack, member, group.ID, "mute-all-member-key", "member blocked"); !errors.Is(err, imdomain.ErrForbidden) {
			t.Fatalf("member under mute all error = %v, want ErrForbidden", err)
		}
		assertResidueUnchanged(t, before, env.snapshotResidue(t, group.ID))

		ownerResult, err := env.sendText(t.Context(), env.stack, owner, group.ID, "mute-all-owner-key", "owner allowed")
		if err != nil {
			t.Fatalf("owner under mute all error = %v", err)
		}
		if ownerResult.Message.Seq != 2 {
			t.Fatalf("owner under mute all seq = %d, want 2", ownerResult.Message.Seq)
		}
		adminResult, err := env.sendText(t.Context(), env.stack, admin, group.ID, "mute-all-admin-key", "admin allowed")
		if err != nil {
			t.Fatalf("admin under mute all error = %v", err)
		}
		if adminResult.Message.Seq != 3 {
			t.Fatalf("admin under mute all seq = %d, want 3", adminResult.Message.Seq)
		}

		personalMute := base.Add(2 * time.Hour)
		execSQL(t, env.pool, `UPDATE conversation_members SET muted_until = $4
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid AND participant_id = $3::uuid`,
			env.appID, group.ID, owner.ParticipantID, personalMute)
		mutedBefore := env.snapshotResidue(t, group.ID)
		if _, err := env.sendText(t.Context(), env.stack, owner, group.ID, "mute-all-owner-new-key", "owner muted"); !errors.Is(err, imdomain.ErrForbidden) {
			t.Fatalf("personally muted owner error = %v, want ErrForbidden", err)
		}
		assertResidueUnchanged(t, mutedBefore, env.snapshotResidue(t, group.ID))
		replayed, err := env.sendText(t.Context(), env.stack, owner, group.ID, "mute-all-owner-key", "owner allowed")
		if err != nil {
			t.Fatalf("owner replay while muted error = %v", err)
		}
		if !replayed.Replayed || replayed.Message.ID != ownerResult.Message.ID || replayed.Message.Seq != 2 {
			t.Fatalf("owner replay while muted = (replayed=%t, seq=%d), want original seq 2",
				replayed.Replayed, replayed.Message.Seq)
		}
		assertResidueUnchanged(t, mutedBefore, env.snapshotResidue(t, group.ID))
	})

	t.Run("policy denial rolls back key placeholder and retry succeeds", func(t *testing.T) {
		execSQL(t, env.pool, `UPDATE conversation_members SET muted_until = NULL
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, env.appID, group.ID)
		policyCallsBefore := len(env.policy.Calls())
		env.policy.SetDecision(func(_ context.Context, input imdomain.CapabilityPolicyInput) error {
			if input.ParticipantID == admin.ParticipantID {
				return imdomain.ErrForbidden
			}
			return nil
		})
		before := env.snapshotResidue(t, group.ID)
		const (
			key     = "policy-denied-key"
			content = "POLICY_DENIED_BODY_MARKER"
		)
		if _, err := env.sendText(t.Context(), env.stack, admin, group.ID, key, content); !errors.Is(err, imdomain.ErrForbidden) {
			t.Fatalf("policy denied SendMessage() error = %v, want ErrForbidden", err)
		}
		assertResidueUnchanged(t, before, env.snapshotResidue(t, group.ID))
		if got := len(env.policy.Calls()); got != policyCallsBefore+1 {
			t.Fatalf("policy calls = %d, want %d", got, policyCallsBefore+1)
		}
		env.policy.SetDecision(nil)

		identity := env.identity(admin)
		engine, _ := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		rec := doIMHTTP(t, engine, http.MethodPost,
			"/v1/im/conversations/"+group.ID+"/messages",
			`{"type":"TEXT","content":"`+content+`"}`,
			map[string][]string{"Idempotency-Key": {key}})
		if rec.Code != http.StatusCreated {
			t.Fatalf("policy-cleared retry status = %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
		body := decodeIMMessageBody(t, rec.Body.Bytes())
		if seq, _ := body["seq"].(float64); int64(seq) != 4 {
			t.Fatalf("policy-cleared retry seq = %v, want 4", body["seq"])
		}
		assertIMStoredCounts(t, env.pool, env.appID, group.ID, imStoredCounts{messages: 4, idempotency: 4, lastSeq: 4})
		if got := env.recorder.Len(); got != 4 {
			t.Fatalf("recorder events = %d, want 4", got)
		}
		events := env.recorder.Events()
		for i, event := range events {
			if event.Seq != int64(i+1) {
				t.Fatalf("recorder event %d seq = %d, want %d", i, event.Seq, i+1)
			}
		}
	})
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestSQLInjectionParameters(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-security-injection",
		actorCount: 2,
	})
	actor := env.actor[0]
	direct := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
	identity := env.identity(actor)
	engine, _ := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})

	const (
		namePayload = "grp'); DROP TABLE conversations; --"
		refType     = "ticket' OR '1'='1"
		refID       = "T-1'); DELETE FROM messages; --"
		content     = "' OR 1=1; DROP TABLE messages; --"
		keyPayload  = "key');DROP_TABLE_messages;--"
	)

	rec := doIMHTTP(t, engine, http.MethodPost, "/v1/im/conversations",
		fmt.Sprintf(`{"type":"GROUP","name":%q,"member_participant_ids":[%q]}`, namePayload, env.actor[1].ParticipantID), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("CREATE group with injection name status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var groupBody struct {
		ID   string  `json:"id"`
		Name *string `json:"name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &groupBody); err != nil {
		t.Fatalf("decode group body: %v", err)
	}
	if groupBody.Name == nil || *groupBody.Name != namePayload {
		t.Fatalf("group name = %v, want literal payload", groupBody.Name)
	}
	var storedName string
	if err := env.pool.QueryRow(t.Context(), `SELECT name FROM conversations
		WHERE app_id = $1::uuid AND id = $2::uuid`, env.appID, groupBody.ID).Scan(&storedName); err != nil {
		t.Fatalf("query stored group name: %v", err)
	}
	if storedName != namePayload {
		t.Fatalf("stored group name = %q, want literal payload", storedName)
	}

	rec = doIMHTTP(t, engine, http.MethodPost, "/v1/im/conversations",
		fmt.Sprintf(`{"type":"BUSINESS","external_ref":{"type":%q,"id":%q}}`, refType, refID), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("CREATE business with injection ref status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var businessBody struct {
		ID          string `json:"id"`
		ExternalRef *struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"external_ref"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &businessBody); err != nil {
		t.Fatalf("decode business body: %v", err)
	}
	if businessBody.ExternalRef == nil || businessBody.ExternalRef.Type != refType || businessBody.ExternalRef.ID != refID {
		t.Fatalf("business external_ref = %+v, want literal payloads", businessBody.ExternalRef)
	}
	var storedRefType, storedRefID string
	if err := env.pool.QueryRow(t.Context(), `SELECT external_ref_type, external_ref_id FROM conversations
		WHERE app_id = $1::uuid AND id = $2::uuid`, env.appID, businessBody.ID).Scan(&storedRefType, &storedRefID); err != nil {
		t.Fatalf("query stored external reference: %v", err)
	}
	if storedRefType != refType || storedRefID != refID {
		t.Fatalf("stored external_ref = (%q, %q), want literal payloads", storedRefType, storedRefID)
	}

	rec = doIMHTTP(t, engine, http.MethodPost,
		"/v1/im/conversations/"+direct.ID+"/messages",
		fmt.Sprintf(`{"type":"TEXT","content":%q}`, content),
		map[string][]string{"Idempotency-Key": {keyPayload}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("send with injection payload status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	body := decodeIMMessageBody(t, rec.Body.Bytes())
	if got, _ := body["content"].(string); got != content {
		t.Fatalf("response content = %q, want literal payload", got)
	}
	messageID, _ := body["id"].(string)
	var storedContent string
	if err := env.pool.QueryRow(t.Context(), `SELECT content FROM messages
		WHERE app_id = $1::uuid AND id = $2::uuid`, env.appID, messageID).Scan(&storedContent); err != nil {
		t.Fatalf("query stored message content: %v", err)
	}
	if storedContent != content {
		t.Fatalf("stored content = %q, want literal payload", storedContent)
	}
	var keyHash []byte
	if err := env.pool.QueryRow(t.Context(), `SELECT idempotency_key_hash FROM message_idempotency
		WHERE app_id = $1::uuid AND principal_id = $2::uuid AND operation = 'SEND_MESSAGE'`,
		env.appID, actor.PrincipalID).Scan(&keyHash); err != nil {
		t.Fatalf("query injection key hash: %v", err)
	}
	wantHash := sha256.Sum256([]byte(keyPayload))
	if !bytes.Equal(keyHash, wantHash[:]) {
		t.Fatalf("stored idempotency hash = %x, want SHA-256 of injection key", keyHash)
	}

	queryCases := []struct {
		name   string
		target string
	}{
		{
			name:   "history after_seq injection",
			target: "/v1/im/conversations/" + direct.ID + "/messages?after_seq=" + url.QueryEscape("1' OR '1'='1"),
		},
		{
			name:   "history limit injection",
			target: "/v1/im/conversations/" + direct.ID + "/messages?limit=" + url.QueryEscape("1;DROP TABLE messages"),
		},
		{
			name: "list cursor injection",
			target: "/v1/im/conversations?before_activity_at=" +
				url.QueryEscape("2030-01-01T00:00:00Z") + "&before_conversation_id=" +
				url.QueryEscape("' OR '1'='1"),
		},
		{
			name:   "list limit injection",
			target: "/v1/im/conversations?limit=" + url.QueryEscape("1;DROP TABLE conversations"),
		},
	}
	for _, tc := range queryCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doIMHTTP(t, engine, http.MethodGet, tc.target, "", nil)
			assertIMErrorResponse(t, rec, http.StatusBadRequest, "INVALID_REQUEST")
			assertIMTextExcludes(t, tc.name, rec.Body.String(), []string{"sql:", "postgres://", env.dbURL})
		})
	}
	if _, err := env.stack.conversationService.GetConversation(t.Context(), serviceim.GetConversationInput{
		AppID: env.appID, ParticipantID: actor.ParticipantID, ConversationID: "' OR '1'='1",
	}); !errors.Is(err, imdomain.ErrNotFound) {
		t.Fatalf("GetConversation() with injection ID error = %v, want ErrNotFound", err)
	}

	for _, table := range []string{"conversations", "conversation_members", "conversation_sequences", "messages", "message_idempotency"} {
		var resolved *string
		if err := env.pool.QueryRow(t.Context(), `SELECT to_regclass($1)::text`, table).Scan(&resolved); err != nil {
			t.Fatalf("check table %s exists: %v", table, err)
		}
		if resolved == nil || *resolved != table {
			t.Fatalf("table %s resolved to %v, want intact table", table, resolved)
		}
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM conversations WHERE app_id = $1::uuid`, env.appID); got != 3 {
		t.Fatalf("conversations rows = %d, want 3", got)
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM messages WHERE app_id = $1::uuid`, env.appID); got != 1 {
		t.Fatalf("messages rows = %d, want 1", got)
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM message_idempotency WHERE app_id = $1::uuid`, env.appID); got != 1 {
		t.Fatalf("idempotency rows = %d, want 1", got)
	}

	rec = doIMHTTP(t, engine, http.MethodGet, "/v1/im/conversations/"+direct.ID+"/messages", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("history after injection attempts status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var historyBody struct {
		Items []struct {
			Content string `json:"content"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &historyBody); err != nil {
		t.Fatalf("decode history body: %v", err)
	}
	if len(historyBody.Items) != 1 || historyBody.Items[0].Content != content {
		t.Fatalf("history items = %+v, want literal injection content", historyBody.Items)
	}
}

// Req: 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestLogsRedactMessageAndKey(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-security-logs",
		actorCount: 2,
	})
	conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
	const (
		bodyMarker  = "SECRET_BODY_MARKER_7a1"
		metaMarker  = "SECRET_META_MARKER_7b2"
		keyMarker   = "SECRET_KEY_MARKER_7c3"
		tokenMarker = "SECRET_TOKEN_MARKER_7d4"
		hookMarker  = "EVENT_FAILURE_MARKER_7e5"
		dsnMarker   = "postgres://secret-user:secret-pass@security.test/cairn"
	)
	identity := env.identity(env.actor[0])
	engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
	requestBody := fmt.Sprintf(
		`{"type":"FILE","content":%q,"meta":{"file_name":%q,"size_bytes":12}}`,
		bodyMarker, metaMarker)
	env.recorder.AddHook(func(context.Context, imdomain.MessageCreatedEvent) error {
		return fmt.Errorf("%w: %s body=%s meta=%s key=%s token=%s dsn=%s",
			imdomain.ErrServiceUnavailable, hookMarker, bodyMarker, metaMarker, keyMarker, tokenMarker, dsnMarker)
	})
	failureHeaders := map[string][]string{
		"Idempotency-Key": {keyMarker},
		"Authorization":   {"Bearer " + tokenMarker},
		"X-API-Key":       {tokenMarker},
		"X-Request-Id":    {"req-redact-failure"},
	}
	rec := doIMHTTP(t, engine, http.MethodPost,
		"/v1/im/conversations/"+conversation.ID+"/messages", requestBody, failureHeaders)
	assertIMErrorResponse(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
	secrets := []string{
		bodyMarker, metaMarker, keyMarker, tokenMarker, hookMarker, dsnMarker,
		"postgres://", "sql:", "stack", "goroutine",
	}
	assertIMTextExcludes(t, "failure response body", rec.Body.String(), secrets)
	assertIMTextExcludes(t, "failure logs", logs.String(), secrets)
	assertIMTextExcludesWithoutDump(t, "failure logs", logs.String(), env.dbURL)
	env.recorder.ClearHooks()

	successHeaders := map[string][]string{
		"Idempotency-Key": {keyMarker},
		"Authorization":   {"Bearer " + tokenMarker},
		"X-API-Key":       {tokenMarker},
		"X-Request-Id":    {"req-redact-success"},
	}
	rec = doIMHTTP(t, engine, http.MethodPost,
		"/v1/im/conversations/"+conversation.ID+"/messages", requestBody, successHeaders)
	if rec.Code != http.StatusCreated {
		t.Fatalf("success send status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	assertIMTextExcludes(t, "success response body", rec.Body.String(),
		[]string{keyMarker, tokenMarker, dsnMarker, env.dbURL})
	var messageBody struct {
		ID      string `json:"id"`
		Seq     int64  `json:"seq"`
		Content string `json:"content"`
		Meta    struct {
			FileName string `json:"file_name"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &messageBody); err != nil {
		t.Fatalf("decode success response: %v", err)
	}
	if messageBody.Content != bodyMarker || messageBody.Meta.FileName != metaMarker || messageBody.Seq != 1 {
		t.Fatalf("success response payload was not preserved for the caller")
	}

	rawLogs := logs.String()
	assertIMTextExcludes(t, "combined logs", rawLogs, []string{
		bodyMarker, metaMarker, keyMarker, tokenMarker, hookMarker, dsnMarker,
		"Authorization", "Idempotency-Key", "Bearer", "postgres://", "sql:", "stack", "goroutine",
	})
	assertIMTextExcludesWithoutDump(t, "combined logs", rawLogs, env.dbURL)
	if !strings.Contains(rawLogs, `"msg":"request_failed"`) {
		t.Fatalf("logs missing request_failed entry for 5xx response: %s", rawLogs)
	}

	failureEvent := findIMOperationLog(t, rawLogs, "req-redact-failure")
	assertIMOperationLogFields(t, failureEvent)
	if failureEvent["result"] != "error" || failureEvent["error_code"] != "SERVICE_UNAVAILABLE" ||
		failureEvent["conversation_id"] != conversation.ID || failureEvent["type"] != "FILE" {
		t.Fatalf("unexpected failure operation log metadata: %v", failureEvent)
	}
	if _, exists := failureEvent["message_id"]; exists {
		t.Fatalf("failure operation log unexpectedly contains message_id: %v", failureEvent)
	}

	successEvent := findIMOperationLog(t, rawLogs, "req-redact-success")
	assertIMOperationLogFields(t, successEvent)
	if successEvent["app_id"] != env.appID ||
		successEvent["principal_id"] != env.actor[0].PrincipalID ||
		successEvent["participant_id"] != env.actor[0].ParticipantID ||
		successEvent["conversation_id"] != conversation.ID ||
		successEvent["message_id"] != messageBody.ID ||
		successEvent["seq"] != float64(1) || successEvent["type"] != "FILE" ||
		successEvent["result"] != "success" {
		t.Fatalf("unexpected success operation log metadata: %v", successEvent)
	}
	if _, ok := successEvent["duration_ms"].(float64); !ok {
		t.Fatalf("duration_ms missing or not numeric: %v", successEvent)
	}
	if code, exists := successEvent["error_code"]; exists && code != "" {
		t.Fatalf("success operation log error_code = %v, want omitted", code)
	}
}
