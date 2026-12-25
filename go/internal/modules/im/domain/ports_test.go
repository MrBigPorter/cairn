package im

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type portsTestContextKey string

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}

type fakeUUIDv7Generator struct {
	id  string
	err error
}

func (f fakeUUIDv7Generator) NewUUIDv7() (string, error) {
	return f.id, f.err
}

type fakeParticipantReader struct {
	projection    ParticipantProjection
	found         bool
	err           error
	appID         string
	participantID string
}

func (f *fakeParticipantReader) FindParticipantByID(_ context.Context, appID, participantID string) (ParticipantProjection, bool, error) {
	f.appID = appID
	f.participantID = participantID
	return f.projection, f.found, f.err
}

type fakeCapabilityPolicy struct {
	called   bool
	input    CapabilityPolicyInput
	ctxVal   any
	decision CapabilityPolicyDecision
	err      error
}

func (f *fakeCapabilityPolicy) Authorize(ctx context.Context, input CapabilityPolicyInput) (CapabilityPolicyDecision, error) {
	f.called = true
	f.input = input
	f.ctxVal = ctx.Value(portsTestContextKey("marker"))
	return f.decision, f.err
}

type fakeMessageEventRecorder struct {
	called bool
	event  MessageCreatedEvent
	ctxVal any
	err    error
}

func (f *fakeMessageEventRecorder) RecordMessageCreated(ctx context.Context, event MessageCreatedEvent) error {
	f.called = true
	f.event = event
	f.ctxVal = ctx.Value(portsTestContextKey("marker"))
	return f.err
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestDomainPorts_NeutralContractsAndFakes(t *testing.T) {
	var (
		_ Clock                = fakeClock{}
		_ Clock                = SystemClock{}
		_ UUIDv7Generator      = fakeUUIDv7Generator{}
		_ CapabilityPolicy     = (*fakeCapabilityPolicy)(nil)
		_ MessageEventRecorder = (*fakeMessageEventRecorder)(nil)
		_ ParticipantReader    = (*fakeParticipantReader)(nil)
	)

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	if got := (fakeClock{now: now}).Now(); !got.Equal(now) {
		t.Fatalf("fake clock Now() = %v, want %v", got, now)
	}

	before := time.Now().UTC().Add(-time.Second)
	systemNow := (SystemClock{}).Now()
	after := time.Now().UTC().Add(time.Second)
	if systemNow.Before(before) || systemNow.After(after) {
		t.Fatalf("SystemClock.Now() = %v, want between %v and %v", systemNow, before, after)
	}
	if systemNow.Location() != time.UTC {
		t.Fatalf("SystemClock.Now() location = %v, want UTC", systemNow.Location())
	}

	gen := fakeUUIDv7Generator{id: "0193f0d2-8f40-7b1e-9d3a-0123456789ab"}
	if got, err := gen.NewUUIDv7(); err != nil || got != gen.id {
		t.Fatalf("fake UUIDv7 generator = %q, %v; want %q, nil", got, err, gen.id)
	}
	genErr := errors.New("id source failed")
	if _, err := (fakeUUIDv7Generator{err: genErr}).NewUUIDv7(); !errors.Is(err, genErr) {
		t.Fatalf("fake UUIDv7 generator error = %v, want %v", err, genErr)
	}

	ctx := context.WithValue(context.Background(), portsTestContextKey("marker"), "trace-1")
	policyInput := CapabilityPolicyInput{
		AppID:            "app-1",
		PrincipalID:      "principal-1",
		ParticipantID:    "participant-1",
		PrincipalType:    ParticipantTypeHuman,
		ConversationID:   "conversation-1",
		ConversationRole: "member",
		ConversationType: ConversationTypeGroup,
		Feature:          CapabilityFeatureMessageSend,
		MessageType:      MessageTypeText,
	}
	policyErr := ErrServiceUnavailable
	policyDecision := CapabilityPolicyDecision{Allowed: false, PolicyVersion: 1}
	policy := &fakeCapabilityPolicy{decision: policyDecision, err: policyErr}
	decision, err := policy.Authorize(ctx, policyInput)
	if !errors.Is(err, policyErr) || decision != policyDecision {
		t.Fatalf("fake CapabilityPolicy = (%+v, %v), want (%+v, %v)", decision, err, policyDecision, policyErr)
	}
	if !policy.called || policy.ctxVal != "trace-1" || !reflect.DeepEqual(policy.input, policyInput) {
		t.Fatalf("fake CapabilityPolicy captured called=%v ctxVal=%v input=%+v", policy.called, policy.ctxVal, policy.input)
	}

	event := MessageCreatedEvent{
		MessageID:           "message-1",
		AppID:               "app-1",
		ConversationID:      "conversation-1",
		Seq:                 42,
		SenderParticipantID: testPtr("participant-1"),
		Type:                MessageTypeText,
		Content:             "hello",
		Meta:                []byte(`{}`),
		CreatedAt:           now,
	}
	recorderErr := errors.New("recorder unavailable")
	recorder := &fakeMessageEventRecorder{err: recorderErr}
	if err := recorder.RecordMessageCreated(ctx, event); !errors.Is(err, recorderErr) {
		t.Fatalf("fake MessageEventRecorder error = %v, want %v", err, recorderErr)
	}
	if !recorder.called || recorder.ctxVal != "trace-1" || !reflect.DeepEqual(recorder.event, event) {
		t.Fatalf("fake MessageEventRecorder captured called=%v ctxVal=%v event=%+v", recorder.called, recorder.ctxVal, recorder.event)
	}
}
