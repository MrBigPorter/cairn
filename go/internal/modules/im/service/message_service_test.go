package im

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

const (
	testAppID          = "11111111-1111-4111-8111-111111111111"
	testPrincipalID    = "22222222-2222-4222-8222-222222222222"
	testParticipantID  = "33333333-3333-4333-8333-333333333333"
	testConversationID = "44444444-4444-4444-8444-444444444444"
	testMessageID      = "0193f0d2-8f40-7b1e-9d3a-0123456789ab"
	testExistingMsgID  = "0193f0d2-8f40-7b1e-9d3a-0123456789ac"
)

type serviceTxMarkerKey struct{}

type serviceCallLog struct {
	names []string
	nonTx []string
}

func (l *serviceCallLog) add(ctx context.Context, name string) {
	l.names = append(l.names, name)
	if ctx.Value(serviceTxMarkerKey{}) == nil {
		l.nonTx = append(l.nonTx, name)
	}
}

type fakeServiceTransactor struct {
	calls     int
	commits   int
	rollbacks int
	commitErr error
}

func (f *fakeServiceTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	txCtx := context.WithValue(ctx, serviceTxMarkerKey{}, true)
	if err := fn(txCtx); err != nil {
		f.rollbacks++
		return err
	}
	if f.commitErr != nil {
		f.rollbacks++
		return f.commitErr
	}
	f.commits++
	return nil
}

type fakeConversationQueries struct {
	log               *serviceCallLog
	conversation      imdomain.Conversation
	conversationFound bool
	conversationErr   error
	member            imdomain.ConversationMember
	memberFound       bool
	memberErr         error
}

var _ imdomain.ConversationQueryReader = (*fakeConversationQueries)(nil)

func (f *fakeConversationQueries) FindConversation(ctx context.Context, _, _ string) (imdomain.Conversation, bool, error) {
	f.log.add(ctx, "FindConversation")
	return f.conversation, f.conversationFound, f.conversationErr
}

func (f *fakeConversationQueries) FindMember(ctx context.Context, _, _, _ string) (imdomain.ConversationMember, bool, error) {
	f.log.add(ctx, "FindMember")
	return f.member, f.memberFound, f.memberErr
}

func (f *fakeConversationQueries) ListConversations(context.Context, imdomain.ConversationListQuery) (imdomain.ConversationListPage, error) {
	return imdomain.ConversationListPage{}, nil
}

func (f *fakeConversationQueries) ListConversationMembers(context.Context, string, string) ([]imdomain.ConversationMember, error) {
	return nil, nil
}

func (f *fakeConversationQueries) FindLastMessages(context.Context, string, []imdomain.LastMessageRef) (map[string]imdomain.Message, error) {
	return nil, nil
}

type fakeMessageCommands struct {
	log                   *serviceCallLog
	idempotencyRecord     imdomain.MessageIdempotencyRecord
	idempotencyInserted   bool
	idempotencyErr        error
	idempotencyInput      imdomain.MessageIdempotencyInsert
	findMessageResult     imdomain.Message
	findMessageFound      bool
	findMessageErr        error
	findMessageAppID      string
	findMessageID         string
	allocateSeq           int64
	allocateErr           error
	allocateAt            time.Time
	insertMessageErr      error
	insertMessageInput    imdomain.MessageInsert
	allocatedSequenceCall int
}

var _ imdomain.MessageCommandRepository = (*fakeMessageCommands)(nil)

func (f *fakeMessageCommands) InsertIdempotency(ctx context.Context, input imdomain.MessageIdempotencyInsert) (imdomain.MessageIdempotencyRecord, bool, error) {
	f.log.add(ctx, "InsertIdempotency")
	f.idempotencyInput = input
	return f.idempotencyRecord, f.idempotencyInserted, f.idempotencyErr
}

func (f *fakeMessageCommands) FindMessageByID(ctx context.Context, appID, messageID string) (imdomain.Message, bool, error) {
	f.log.add(ctx, "FindMessageByID")
	f.findMessageAppID = appID
	f.findMessageID = messageID
	return f.findMessageResult, f.findMessageFound, f.findMessageErr
}

func (f *fakeMessageCommands) AllocateSequence(ctx context.Context, _, _ string, at time.Time) (int64, error) {
	f.log.add(ctx, "AllocateSequence")
	f.allocatedSequenceCall++
	f.allocateAt = at
	return f.allocateSeq, f.allocateErr
}

func (f *fakeMessageCommands) InsertMessage(ctx context.Context, input imdomain.MessageInsert) (imdomain.Message, error) {
	f.log.add(ctx, "InsertMessage")
	f.insertMessageInput = input
	if f.insertMessageErr != nil {
		return imdomain.Message{}, f.insertMessageErr
	}
	return imdomain.Message{
		ID:                  input.ID,
		AppID:               input.AppID,
		ConversationID:      input.ConversationID,
		Seq:                 input.Seq,
		SenderParticipantID: input.SenderParticipantID,
		Type:                input.Type,
		Content:             input.Content,
		Meta:                append([]byte(nil), input.Meta...),
		CreatedAt:           input.CreatedAt,
	}, nil
}

type fakeCapabilityPolicy struct {
	log      *serviceCallLog
	input    imdomain.CapabilityPolicyInput
	decision imdomain.CapabilityPolicyDecision
	calls    int
	err      error
}

func (f *fakeCapabilityPolicy) Authorize(ctx context.Context, input imdomain.CapabilityPolicyInput) (imdomain.CapabilityPolicyDecision, error) {
	if f.log != nil {
		f.log.add(ctx, "Authorize")
	}
	f.calls++
	f.input = input
	if f.err != nil {
		return imdomain.CapabilityPolicyDecision{}, f.err
	}
	return f.decision, nil
}

type fakeRecorder struct {
	log   *serviceCallLog
	event imdomain.MessageCreatedEvent
	calls int
	err   error
}

func (f *fakeRecorder) RecordMessageCreated(ctx context.Context, event imdomain.MessageCreatedEvent) error {
	f.log.add(ctx, "RecordMessageCreated")
	f.calls++
	f.event = event
	return f.err
}

type fakeServiceClock struct {
	now   time.Time
	calls int
}

func (f *fakeServiceClock) Now() time.Time {
	f.calls++
	return f.now
}

type fakeServiceIDs struct {
	id    string
	err   error
	calls int
}

func (f *fakeServiceIDs) NewUUIDv7() (string, error) {
	f.calls++
	return f.id, f.err
}

type messageServiceFixture struct {
	service       *MessageService
	log           *serviceCallLog
	conversations *fakeConversationQueries
	messages      *fakeMessageCommands
	transactor    *fakeServiceTransactor
	policy        *fakeCapabilityPolicy
	recorder      *fakeRecorder
	clock         *fakeServiceClock
	ids           *fakeServiceIDs
	now           time.Time
}

func newMessageServiceFixture(t *testing.T) *messageServiceFixture {
	t.Helper()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	log := &serviceCallLog{}
	f := &messageServiceFixture{
		log: log,
		conversations: &fakeConversationQueries{
			log: log,
			conversation: imdomain.Conversation{
				ID:     testConversationID,
				AppID:  testAppID,
				Type:   imdomain.ConversationTypeGroup,
				Status: imdomain.ConversationStatusActive,
			},
			conversationFound: true,
			member: imdomain.ConversationMember{
				ConversationID: testConversationID,
				ParticipantID:  testParticipantID,
				AppID:          testAppID,
				Role:           imdomain.MemberRoleMember,
			},
			memberFound: true,
		},
		messages: &fakeMessageCommands{
			log:                 log,
			idempotencyInserted: true,
			allocateSeq:         1,
		},
		transactor: &fakeServiceTransactor{},
		policy:     &fakeCapabilityPolicy{log: log, decision: imdomain.CapabilityPolicyDecision{Allowed: true}},
		recorder:   &fakeRecorder{log: log},
		clock:      &fakeServiceClock{now: now},
		ids:        &fakeServiceIDs{id: testMessageID},
		now:        now,
	}
	f.service = NewMessageService(
		f.messages,
		f.conversations,
		f.transactor,
		f.policy,
		f.recorder,
		f.clock,
		f.ids,
	)
	t.Cleanup(func() {
		if len(log.nonTx) != 0 {
			t.Errorf("port calls outside transaction context: %v", log.nonTx)
		}
	})
	return f
}

func defaultSendInput() SendMessageInput {
	return SendMessageInput{
		AppID:          testAppID,
		PrincipalID:    testPrincipalID,
		ParticipantID:  testParticipantID,
		ConversationID: testConversationID,
		IdempotencyKey: "send-key-1",
		Type:           imdomain.MessageTypeText,
		Content:        "hello",
		PrincipalType:  imdomain.ParticipantTypeHuman,
	}
}

func expectedRequestHash(t *testing.T, input SendMessageInput) []byte {
	t.Helper()
	canonicalMeta, err := imdomain.ValidatePublicMessagePayload(input.Type, input.Content, input.Meta)
	if err != nil {
		t.Fatalf("ValidatePublicMessagePayload() error = %v", err)
	}
	return hashSendRequest(input.ConversationID, input.Type, input.Content, canonicalMeta)
}

func assertCalls(t *testing.T, log *serviceCallLog, want []string) {
	t.Helper()
	if !slices.Equal(log.names, want) {
		t.Fatalf("port calls = %v, want %v", log.names, want)
	}
}

func assertZeroResult(t *testing.T, result SendMessageResult) {
	t.Helper()
	if result.Replayed || result.Message.ID != "" || result.Message.Seq != 0 {
		t.Fatalf("result = %+v, want zero result", result)
	}
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestSendMessage_CreatesMessageInTransactionOrder(t *testing.T) {
	f := newMessageServiceFixture(t)
	input := defaultSendInput()

	got, err := f.service.SendMessage(context.Background(), input)
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if got.Replayed {
		t.Fatal("Replayed = true, want false for first send")
	}
	msg := got.Message
	if msg.ID != testMessageID || msg.AppID != testAppID || msg.ConversationID != testConversationID {
		t.Fatalf("message identity = (%q,%q,%q)", msg.ID, msg.AppID, msg.ConversationID)
	}
	if msg.Seq != 1 || msg.Type != imdomain.MessageTypeText || msg.Content != "hello" {
		t.Fatalf("message payload = seq %d type %q content %q", msg.Seq, msg.Type, msg.Content)
	}
	if msg.SenderParticipantID == nil || *msg.SenderParticipantID != testParticipantID {
		t.Fatalf("SenderParticipantID = %v, want %q", msg.SenderParticipantID, testParticipantID)
	}
	if string(msg.Meta) != "{}" || !msg.CreatedAt.Equal(f.now) {
		t.Fatalf("Meta/CreatedAt = %q/%v, want {}/%v", msg.Meta, msg.CreatedAt, f.now)
	}

	assertCalls(t, f.log, []string{
		"FindConversation",
		"FindMember",
		"InsertIdempotency",
		"Authorize",
		"AllocateSequence",
		"InsertMessage",
		"RecordMessageCreated",
	})

	idem := f.messages.idempotencyInput
	if idem.AppID != testAppID || idem.PrincipalID != testPrincipalID || idem.Operation != sendMessageOperation {
		t.Fatalf("idempotency scope = (%q,%q,%q)", idem.AppID, idem.PrincipalID, idem.Operation)
	}
	if idem.MessageID != testMessageID || !idem.CreatedAt.Equal(f.now) {
		t.Fatalf("idempotency message/time = (%q,%v)", idem.MessageID, idem.CreatedAt)
	}
	if len(idem.IdempotencyKeyHash) != 32 || len(idem.RequestHash) != 32 {
		t.Fatalf("hash lengths = (%d,%d), want 32 each", len(idem.IdempotencyKeyHash), len(idem.RequestHash))
	}
	if !slices.Equal(idem.RequestHash, expectedRequestHash(t, input)) {
		t.Fatal("RequestHash does not match normalized request")
	}
	if f.clock.calls != 1 {
		t.Fatalf("clock calls = %d, want 1", f.clock.calls)
	}
	if f.policy.calls != 1 {
		t.Fatalf("policy calls = %d, want 1", f.policy.calls)
	}
	wantPolicy := imdomain.CapabilityPolicyInput{
		AppID:            testAppID,
		PrincipalID:      testPrincipalID,
		ParticipantID:    testParticipantID,
		PrincipalType:    imdomain.ParticipantTypeHuman,
		ConversationID:   testConversationID,
		ConversationRole: imdomain.MemberRoleMember,
		ConversationType: imdomain.ConversationTypeGroup,
		Feature:          imdomain.CapabilityFeatureMessageSend,
		MessageType:      imdomain.MessageTypeText,
	}
	if f.policy.input != wantPolicy {
		t.Fatalf("policy input = %+v, want %+v", f.policy.input, wantPolicy)
	}
	if !f.messages.allocateAt.Equal(f.now) || f.messages.allocatedSequenceCall != 1 {
		t.Fatalf("AllocateSequence at/calls = %v/%d", f.messages.allocateAt, f.messages.allocatedSequenceCall)
	}
	if f.recorder.calls != 1 {
		t.Fatalf("recorder calls = %d, want 1", f.recorder.calls)
	}
	event := f.recorder.event
	if event.MessageID != msg.ID || event.AppID != testAppID || event.ConversationID != testConversationID ||
		event.Seq != msg.Seq || event.Type != msg.Type || event.Content != msg.Content ||
		string(event.Meta) != string(msg.Meta) || !event.CreatedAt.Equal(msg.CreatedAt) {
		t.Fatalf("recorded event = %+v, want matching message %+v", event, msg)
	}
	if event.SenderParticipantID == nil || *event.SenderParticipantID != testParticipantID {
		t.Fatalf("event sender = %v, want %q", event.SenderParticipantID, testParticipantID)
	}
	if f.transactor.commits != 1 || f.transactor.rollbacks != 0 {
		t.Fatalf("transaction commits/rollbacks = %d/%d", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 消息请求幂等
// Type: positive
func TestSendMessage_ReplaysExistingMessage(t *testing.T) {
	f := newMessageServiceFixture(t)
	input := defaultSendInput()
	existing := imdomain.Message{
		ID:                  testExistingMsgID,
		AppID:               testAppID,
		ConversationID:      testConversationID,
		Seq:                 7,
		SenderParticipantID: serviceTestStringPtr(testParticipantID),
		Type:                imdomain.MessageTypeText,
		Content:             "hello",
		Meta:                []byte(`{}`),
		CreatedAt:           f.now.Add(-time.Minute),
	}
	f.messages.idempotencyInserted = false
	f.messages.idempotencyRecord = imdomain.MessageIdempotencyRecord{
		AppID:       testAppID,
		PrincipalID: testPrincipalID,
		Operation:   sendMessageOperation,
		RequestHash: expectedRequestHash(t, input),
		MessageID:   existing.ID,
	}
	f.messages.findMessageResult = existing
	f.messages.findMessageFound = true

	got, err := f.service.SendMessage(context.Background(), input)
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if !got.Replayed {
		t.Fatal("Replayed = false, want true")
	}
	if got.Message.ID != existing.ID || got.Message.Seq != existing.Seq || got.Message.Content != existing.Content {
		t.Fatalf("replayed message = %+v, want original %+v", got.Message, existing)
	}
	assertCalls(t, f.log, []string{
		"FindConversation",
		"FindMember",
		"InsertIdempotency",
		"FindMessageByID",
	})
	if f.messages.findMessageAppID != testAppID || f.messages.findMessageID != existing.ID {
		t.Fatalf("FindMessageByID args = (%q,%q), want (%q,%q)", f.messages.findMessageAppID, f.messages.findMessageID, testAppID, existing.ID)
	}
	if f.policy.calls != 0 || f.messages.allocatedSequenceCall != 0 || f.messages.insertMessageInput.ID != "" || f.recorder.calls != 0 {
		t.Fatal("replay performed forbidden policy/sequence/insert/event side effects")
	}
	if f.transactor.commits != 1 || f.transactor.rollbacks != 0 {
		t.Fatalf("transaction commits/rollbacks = %d/%d", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 消息请求幂等
// Type: negative
func TestSendMessage_RejectsDifferentRequestHash(t *testing.T) {
	f := newMessageServiceFixture(t)
	input := defaultSendInput()
	f.messages.idempotencyInserted = false
	f.messages.idempotencyRecord = imdomain.MessageIdempotencyRecord{
		AppID:       testAppID,
		PrincipalID: testPrincipalID,
		Operation:   sendMessageOperation,
		RequestHash: []byte("different-request-hash"),
		MessageID:   testExistingMsgID,
	}

	got, err := f.service.SendMessage(context.Background(), input)
	if !errors.Is(err, imdomain.ErrConflict) {
		t.Fatalf("SendMessage() error = %v, want ErrConflict", err)
	}
	assertZeroResult(t, got)
	assertCalls(t, f.log, []string{
		"FindConversation",
		"FindMember",
		"InsertIdempotency",
	})
	if f.messages.findMessageID != "" || f.policy.calls != 0 || f.messages.allocatedSequenceCall != 0 ||
		f.messages.insertMessageInput.ID != "" || f.recorder.calls != 0 {
		t.Fatal("conflict performed forbidden lookup/policy/sequence/insert/event side effects")
	}
	if f.transactor.commits != 0 || f.transactor.rollbacks != 1 {
		t.Fatalf("transaction commits/rollbacks = %d/%d", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 消息请求幂等
// Type: negative
func TestSendMessage_ReplayMissingMessageIsUnavailable(t *testing.T) {
	f := newMessageServiceFixture(t)
	input := defaultSendInput()
	f.messages.idempotencyInserted = false
	f.messages.idempotencyRecord = imdomain.MessageIdempotencyRecord{
		AppID:       testAppID,
		PrincipalID: testPrincipalID,
		Operation:   sendMessageOperation,
		RequestHash: expectedRequestHash(t, input),
		MessageID:   testExistingMsgID,
	}
	f.messages.findMessageFound = false

	got, err := f.service.SendMessage(context.Background(), input)
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("SendMessage() error = %v, want ErrServiceUnavailable", err)
	}
	assertZeroResult(t, got)
	if f.policy.calls != 0 || f.messages.allocatedSequenceCall != 0 || f.recorder.calls != 0 {
		t.Fatal("missing replay message performed forbidden side effects")
	}
	if f.transactor.rollbacks != 1 {
		t.Fatalf("transaction rollbacks = %d, want 1", f.transactor.rollbacks)
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestSendMessage_NotFoundFoldsConversationAndMemberFailures(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*messageServiceFixture)
		wantCalls []string
	}{
		{
			name: "unknown conversation",
			configure: func(f *messageServiceFixture) {
				f.conversations.conversationFound = false
			},
			wantCalls: []string{"FindConversation"},
		},
		{
			name: "archived conversation",
			configure: func(f *messageServiceFixture) {
				f.conversations.conversation.Status = imdomain.ConversationStatusArchived
			},
			wantCalls: []string{"FindConversation"},
		},
		{
			name: "non-member",
			configure: func(f *messageServiceFixture) {
				f.conversations.memberFound = false
			},
			wantCalls: []string{"FindConversation", "FindMember"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newMessageServiceFixture(t)
			tc.configure(f)
			got, err := f.service.SendMessage(context.Background(), defaultSendInput())
			if !errors.Is(err, imdomain.ErrNotFound) {
				t.Fatalf("SendMessage() error = %v, want ErrNotFound", err)
			}
			assertZeroResult(t, got)
			assertCalls(t, f.log, tc.wantCalls)
			if f.messages.idempotencyInput.MessageID != "" || f.messages.allocatedSequenceCall != 0 || f.recorder.calls != 0 {
				t.Fatal("not-found path performed forbidden write side effects")
			}
			if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
				t.Fatalf("transaction commits/rollbacks = %d/%d", f.transactor.commits, f.transactor.rollbacks)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestSendMessage_ForbiddenPathsRollbackPlaceholder(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*messageServiceFixture)
		wantCalls []string
	}{
		{
			name: "personal mute",
			configure: func(f *messageServiceFixture) {
				mutedUntil := f.now.Add(time.Second)
				f.conversations.member.MutedUntil = &mutedUntil
			},
			wantCalls: []string{"FindConversation", "FindMember", "InsertIdempotency"},
		},
		{
			name: "mute all member",
			configure: func(f *messageServiceFixture) {
				f.conversations.conversation.IsMuteAll = true
			},
			wantCalls: []string{"FindConversation", "FindMember", "InsertIdempotency"},
		},
		{
			name: "policy denied",
			configure: func(f *messageServiceFixture) {
				f.policy.decision = imdomain.CapabilityPolicyDecision{Allowed: false, PolicyVersion: 1}
			},
			wantCalls: []string{"FindConversation", "FindMember", "InsertIdempotency", "Authorize"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newMessageServiceFixture(t)
			tc.configure(f)
			got, err := f.service.SendMessage(context.Background(), defaultSendInput())
			if !errors.Is(err, imdomain.ErrForbidden) {
				t.Fatalf("SendMessage() error = %v, want ErrForbidden", err)
			}
			assertZeroResult(t, got)
			assertCalls(t, f.log, tc.wantCalls)
			if f.messages.allocatedSequenceCall != 0 || f.messages.insertMessageInput.ID != "" || f.recorder.calls != 0 {
				t.Fatal("forbidden path allocated sequence, inserted message, or recorded event")
			}
			if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
				t.Fatalf("transaction commits/rollbacks = %d/%d", f.transactor.commits, f.transactor.rollbacks)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestSendMessage_MuteBoundariesAllowSend(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*messageServiceFixture)
	}{
		{
			name: "personal mute ends exactly at now",
			configure: func(f *messageServiceFixture) {
				mutedUntil := f.now
				f.conversations.member.MutedUntil = &mutedUntil
			},
		},
		{
			name: "mute all allows owner",
			configure: func(f *messageServiceFixture) {
				f.conversations.conversation.IsMuteAll = true
				f.conversations.member.Role = imdomain.MemberRoleOwner
			},
		},
		{
			name: "mute all allows admin",
			configure: func(f *messageServiceFixture) {
				f.conversations.conversation.IsMuteAll = true
				f.conversations.member.Role = imdomain.MemberRoleAdmin
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newMessageServiceFixture(t)
			tc.configure(f)
			got, err := f.service.SendMessage(context.Background(), defaultSendInput())
			if err != nil {
				t.Fatalf("SendMessage() error = %v", err)
			}
			if got.Replayed || got.Message.Seq != 1 || f.policy.calls != 1 || f.recorder.calls != 1 {
				t.Fatalf("allowed boundary did not complete send: result=%+v policy=%d recorder=%d", got, f.policy.calls, f.recorder.calls)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestSendMessage_EventFailureReturnsErrorWithoutResult(t *testing.T) {
	f := newMessageServiceFixture(t)
	f.recorder.err = imdomain.ErrServiceUnavailable

	got, err := f.service.SendMessage(context.Background(), defaultSendInput())
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("SendMessage() error = %v, want ErrServiceUnavailable", err)
	}
	assertZeroResult(t, got)
	assertCalls(t, f.log, []string{
		"FindConversation",
		"FindMember",
		"InsertIdempotency",
		"Authorize",
		"AllocateSequence",
		"InsertMessage",
		"RecordMessageCreated",
	})
	if f.transactor.commits != 0 || f.transactor.rollbacks != 1 {
		t.Fatalf("transaction commits/rollbacks = %d/%d", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestSendMessage_RejectsInvalidInputBeforeTransaction(t *testing.T) {
	invalidMetaImage := imdomain.MessageMeta{}
	tests := []struct {
		name   string
		mutate func(*SendMessageInput)
	}{
		{
			name: "empty idempotency key",
			mutate: func(input *SendMessageInput) {
				input.IdempotencyKey = ""
			},
		},
		{
			name: "idempotency key with space",
			mutate: func(input *SendMessageInput) {
				input.IdempotencyKey = "bad key"
			},
		},
		{
			name: "public system message",
			mutate: func(input *SendMessageInput) {
				input.Type = imdomain.MessageTypeSystem
			},
		},
		{
			name: "empty content",
			mutate: func(input *SendMessageInput) {
				input.Content = ""
			},
		},
		{
			name: "image missing required meta",
			mutate: func(input *SendMessageInput) {
				input.Type = imdomain.MessageTypeImage
				input.Content = "media://image/1"
				input.Meta = invalidMetaImage
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newMessageServiceFixture(t)
			input := defaultSendInput()
			tc.mutate(&input)
			got, err := f.service.SendMessage(context.Background(), input)
			if !errors.Is(err, imdomain.ErrInvalidRequest) {
				t.Fatalf("SendMessage() error = %v, want ErrInvalidRequest", err)
			}
			assertZeroResult(t, got)
			assertCalls(t, f.log, nil)
			if f.transactor.calls != 0 || f.ids.calls != 0 || f.clock.calls != 0 {
				t.Fatalf("invalid input touched transactor/ids/clock: %d/%d/%d", f.transactor.calls, f.ids.calls, f.clock.calls)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestSendMessage_IDGenerationFailureSkipsTransaction(t *testing.T) {
	f := newMessageServiceFixture(t)
	f.ids.err = imdomain.ErrInternal

	got, err := f.service.SendMessage(context.Background(), defaultSendInput())
	if !errors.Is(err, imdomain.ErrInternal) {
		t.Fatalf("SendMessage() error = %v, want ErrInternal", err)
	}
	assertZeroResult(t, got)
	assertCalls(t, f.log, nil)
	if f.transactor.calls != 0 {
		t.Fatalf("transactor calls = %d, want 0", f.transactor.calls)
	}
}

func serviceTestStringPtr(value string) *string {
	return &value
}
