package im

import (
	"context"
	"errors"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// Req: 能力策略判定模型; 能力判定端口与消息发送接入
// Type: positive
func TestSendMessage_PolicyReceivesRoleAndPrincipalType(t *testing.T) {
	f := newMessageServiceFixture(t)
	f.conversations.member.Role = imdomain.MemberRoleAdmin
	f.conversations.conversation.Type = imdomain.ConversationTypeSupport
	input := defaultSendInput()
	input.PrincipalType = imdomain.ParticipantTypeOperator

	if _, err := f.service.SendMessage(context.Background(), input); err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	want := imdomain.CapabilityPolicyInput{
		AppID:            testAppID,
		PrincipalID:      testPrincipalID,
		ParticipantID:    testParticipantID,
		PrincipalType:    imdomain.ParticipantTypeOperator,
		ConversationID:   testConversationID,
		ConversationRole: imdomain.MemberRoleAdmin,
		ConversationType: imdomain.ConversationTypeSupport,
		Feature:          imdomain.CapabilityFeatureMessageSend,
		MessageType:      imdomain.MessageTypeText,
	}
	if f.policy.calls != 1 || f.policy.input != want {
		t.Fatalf("policy input = %+v (calls=%d), want %+v", f.policy.input, f.policy.calls, want)
	}
}

// Req: 能力策略判定模型; 消息请求幂等
// Type: negative
func TestSendMessage_PolicyDeniedRollsBackPlaceholder(t *testing.T) {
	f := newMessageServiceFixture(t)
	f.policy.decision = imdomain.CapabilityPolicyDecision{Allowed: false, PolicyVersion: 3}
	got, err := f.service.SendMessage(context.Background(), defaultSendInput())
	if !errors.Is(err, imdomain.ErrForbidden) {
		t.Fatalf("SendMessage() error = %v, want ErrForbidden", err)
	}
	assertZeroResult(t, got)
	assertCalls(t, f.log, []string{"FindConversation", "FindMember", "InsertIdempotency", "Authorize"})
	if f.messages.allocatedSequenceCall != 0 || f.messages.insertMessageInput.ID != "" || f.recorder.calls != 0 {
		t.Fatal("policy denial allocated sequence, inserted message, or recorded event")
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transaction commits/rollbacks = %d/%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 消息请求幂等
// Type: positive
func TestSendMessage_ReplaySkipsPolicyEvaluation(t *testing.T) {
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
	f.messages.findMessageFound = true
	f.messages.findMessageResult = imdomain.Message{
		ID:                  testExistingMsgID,
		AppID:               testAppID,
		ConversationID:      testConversationID,
		Seq:                 7,
		SenderParticipantID: serviceTestStringPtr(testParticipantID),
		Type:                imdomain.MessageTypeText,
		Content:             input.Content,
		Meta:                []byte(`{}`),
		CreatedAt:           f.now,
	}

	got, err := f.service.SendMessage(context.Background(), input)
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if !got.Replayed || got.Message.ID != testExistingMsgID {
		t.Fatalf("SendMessage() = %+v, want replay of %s", got, testExistingMsgID)
	}
	if f.policy.calls != 0 {
		t.Fatalf("policy calls on replay = %d, want 0", f.policy.calls)
	}
	if f.messages.allocatedSequenceCall != 0 || f.recorder.calls != 0 {
		t.Fatal("replay allocated sequence or recorded event")
	}
}

// Req: 能力判定端口与消息发送接入
// Type: exception
func TestSendMessage_PolicyFailureReturnsServiceUnavailable(t *testing.T) {
	f := newMessageServiceFixture(t)
	f.policy.err = imdomain.ErrServiceUnavailable
	got, err := f.service.SendMessage(context.Background(), defaultSendInput())
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("SendMessage() error = %v, want ErrServiceUnavailable", err)
	}
	assertZeroResult(t, got)
	if f.messages.allocatedSequenceCall != 0 || f.messages.insertMessageInput.ID != "" || f.recorder.calls != 0 {
		t.Fatal("policy failure allocated sequence, inserted message, or recorded event")
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transaction commits/rollbacks = %d/%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

func conversationCreatePolicyInput(conversationType imdomain.ConversationType) CreateConversationInput {
	return CreateConversationInput{
		AppID:                testAppID,
		PrincipalID:          testPrincipalID,
		ParticipantID:        testParticipantID,
		PrincipalType:        imdomain.ParticipantTypeAgent,
		Type:                 conversationType,
		Name:                 serviceTestStringPtr("Policy Test Group"),
		MemberParticipantIDs: []string{testPeerParticipantID},
	}
}

// Req: 会话创建与后续能力接入
// Type: positive
func TestCreateConversation_PolicyReceivesTypeAndEmptyRole(t *testing.T) {
	f := newConversationServiceFixture(t)
	input := conversationCreatePolicyInput(imdomain.ConversationTypeGroup)
	f.creator.conversation = imdomain.Conversation{
		ID:     testConversationID,
		AppID:  testAppID,
		Type:   imdomain.ConversationTypeGroup,
		Status: imdomain.ConversationStatusActive,
	}
	if _, err := f.service.CreateConversation(context.Background(), input); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	want := imdomain.CapabilityPolicyInput{
		AppID:            testAppID,
		PrincipalID:      testPrincipalID,
		ParticipantID:    testParticipantID,
		PrincipalType:    imdomain.ParticipantTypeAgent,
		ConversationID:   "",
		ConversationRole: "",
		ConversationType: imdomain.ConversationTypeGroup,
		Feature:          imdomain.CapabilityFeatureConversationCreate,
		MessageType:      "",
	}
	if f.policy.calls != 1 || f.policy.input != want {
		t.Fatalf("policy input = %+v (calls=%d), want %+v", f.policy.input, f.policy.calls, want)
	}
	if f.creator.calls != 1 || f.transactor.commits != 1 {
		t.Fatalf("creator calls=%d commits=%d, want 1/1", f.creator.calls, f.transactor.commits)
	}
}

// Req: 会话创建与后续能力接入
// Type: negative
func TestCreateConversation_PolicyDeniedLeavesNoSideEffects(t *testing.T) {
	f := newConversationServiceFixture(t)
	f.policy.decision = imdomain.CapabilityPolicyDecision{Allowed: false, PolicyVersion: 2}
	result, err := f.service.CreateConversation(context.Background(), conversationCreatePolicyInput(imdomain.ConversationTypeGroup))
	if !errors.Is(err, imdomain.ErrForbidden) {
		t.Fatalf("CreateConversation() error = %v, want ErrForbidden", err)
	}
	if result != (imdomain.Conversation{}) {
		t.Fatalf("result = %+v, want zero conversation", result)
	}
	if f.creator.calls != 0 || f.conversations.calls != 0 {
		t.Fatalf("creator calls=%d ensurer calls=%d, want 0/0", f.creator.calls, f.conversations.calls)
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transaction commits/rollbacks = %d/%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 会话创建与后续能力接入
// Type: exception
func TestCreateConversation_PolicyFailureReturnsServiceUnavailable(t *testing.T) {
	f := newConversationServiceFixture(t)
	f.policy.err = imdomain.ErrServiceUnavailable
	result, err := f.service.CreateConversation(context.Background(), conversationCreatePolicyInput(imdomain.ConversationTypeGroup))
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("CreateConversation() error = %v, want ErrServiceUnavailable", err)
	}
	if result != (imdomain.Conversation{}) {
		t.Fatalf("result = %+v, want zero conversation", result)
	}
	if f.creator.calls != 0 {
		t.Fatalf("creator calls = %d, want 0", f.creator.calls)
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transaction commits/rollbacks = %d/%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 会话创建与后续能力接入
// Type: negative
func TestGetOrCreateDirectConversation_PolicyDeniedLeavesNoSideEffects(t *testing.T) {
	f := newConversationServiceFixture(t)
	f.policy.decision = imdomain.CapabilityPolicyDecision{Allowed: false, PolicyVersion: 2}
	result, err := f.service.GetOrCreateDirectConversation(context.Background(), defaultGetOrCreateDirectInput())
	if !errors.Is(err, imdomain.ErrForbidden) {
		t.Fatalf("GetOrCreateDirectConversation() error = %v, want ErrForbidden", err)
	}
	if result != (imdomain.Conversation{}) {
		t.Fatalf("result = %+v, want zero conversation", result)
	}
	want := imdomain.CapabilityPolicyInput{
		AppID:            testAppID,
		PrincipalID:      testPrincipalID,
		ParticipantID:    testParticipantID,
		PrincipalType:    imdomain.ParticipantTypeHuman,
		ConversationID:   "",
		ConversationRole: "",
		ConversationType: imdomain.ConversationTypeDirect,
		Feature:          imdomain.CapabilityFeatureConversationCreate,
		MessageType:      "",
	}
	if f.policy.calls != 1 || f.policy.input != want {
		t.Fatalf("policy input = %+v (calls=%d), want %+v", f.policy.input, f.policy.calls, want)
	}
	if f.conversations.calls != 0 {
		t.Fatalf("EnsureDirectConversation calls = %d, want 0", f.conversations.calls)
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transaction commits/rollbacks = %d/%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}
