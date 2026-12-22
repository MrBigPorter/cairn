package im

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

const (
	testPeerParticipantID         = "12121212-1212-4121-8121-121212121212"
	testOtherAppID                = "55555555-5555-4555-8555-555555555555"
	testLetterAppID               = "c1c1c1c1-c1c1-41c1-81c1-c1c1c1c1c1c1"
	testLetterCallerID            = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	testLetterTargetParticipantID = "1a1a1a1a-1a1a-41a1-81a1-1a1a1a1a1a1a"
)

type fakeParticipantProjectionReader struct {
	projection    imdomain.ParticipantProjection
	found         bool
	err           error
	calls         int
	appID         string
	participantID string
}

var _ imdomain.ParticipantReader = (*fakeParticipantProjectionReader)(nil)

func (f *fakeParticipantProjectionReader) FindParticipantByID(_ context.Context, appID, participantID string) (imdomain.ParticipantProjection, bool, error) {
	f.calls++
	f.appID = appID
	f.participantID = participantID
	return f.projection, f.found, f.err
}

type fakeDirectConversationEnsurer struct {
	conversation imdomain.Conversation
	err          error
	calls        int
	input        imdomain.DirectConversationCreate
	inTx         bool
}

var _ imdomain.DirectConversationEnsurer = (*fakeDirectConversationEnsurer)(nil)

func (f *fakeDirectConversationEnsurer) EnsureDirectConversation(ctx context.Context, input imdomain.DirectConversationCreate) (imdomain.Conversation, error) {
	f.calls++
	f.input = input
	f.inTx = ctx.Value(serviceTxMarkerKey{}) != nil
	if f.err != nil {
		return imdomain.Conversation{}, f.err
	}
	return f.conversation, nil
}

type conversationServiceFixture struct {
	service       *ConversationService
	participants  *fakeParticipantProjectionReader
	conversations *fakeDirectConversationEnsurer
	transactor    *fakeServiceTransactor
	clock         *fakeServiceClock
	ids           *fakeServiceIDs
	now           time.Time
}

func newConversationServiceFixture(t *testing.T) *conversationServiceFixture {
	t.Helper()
	now := time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)
	f := &conversationServiceFixture{
		participants: &fakeParticipantProjectionReader{
			projection: imdomain.ParticipantProjection{
				ID:          testPeerParticipantID,
				AppID:       testAppID,
				PrincipalID: "66666666-6666-4666-8666-666666666666",
				Status:      imdomain.ParticipantStatusActive,
			},
			found: true,
		},
		conversations: &fakeDirectConversationEnsurer{
			conversation: imdomain.Conversation{
				ID:     testConversationID,
				AppID:  testAppID,
				Type:   imdomain.ConversationTypeDirect,
				Status: imdomain.ConversationStatusActive,
			},
		},
		transactor: &fakeServiceTransactor{},
		clock:      &fakeServiceClock{now: now},
		ids:        &fakeServiceIDs{id: testConversationID},
		now:        now,
	}
	f.service = NewConversationService(
		f.participants,
		f.conversations,
		f.transactor,
		f.clock,
		f.ids,
	)
	return f
}

func defaultGetOrCreateDirectInput() GetOrCreateDirectConversationInput {
	return GetOrCreateDirectConversationInput{
		AppID:               testAppID,
		ParticipantID:       testParticipantID,
		TargetParticipantID: testPeerParticipantID,
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestGetOrCreateDirectConversation_NormalizesPairInTransaction(t *testing.T) {
	f := newConversationServiceFixture(t)

	result, err := f.service.GetOrCreateDirectConversation(context.Background(), defaultGetOrCreateDirectInput())
	if err != nil {
		t.Fatalf("GetOrCreateDirectConversation() error = %v, want nil", err)
	}
	if result != f.conversations.conversation {
		t.Fatalf("result = %+v, want ensured conversation %+v", result, f.conversations.conversation)
	}
	if f.participants.calls != 1 || f.participants.appID != testAppID || f.participants.participantID != testPeerParticipantID {
		t.Fatalf("FindParticipantByID calls=%d app=%q participant=%q", f.participants.calls, f.participants.appID, f.participants.participantID)
	}
	if f.ids.calls != 1 || f.clock.calls != 1 {
		t.Fatalf("pre-transaction generation ids=%d clock=%d, want 1/1", f.ids.calls, f.clock.calls)
	}
	if f.transactor.calls != 1 || f.transactor.commits != 1 || f.transactor.rollbacks != 0 {
		t.Fatalf("transaction calls=%d commits=%d rollbacks=%d, want 1/1/0", f.transactor.calls, f.transactor.commits, f.transactor.rollbacks)
	}
	if f.conversations.calls != 1 || !f.conversations.inTx {
		t.Fatalf("EnsureDirectConversation calls=%d inTx=%v, want 1/true", f.conversations.calls, f.conversations.inTx)
	}
	wantCreate := imdomain.DirectConversationCreate{
		ID:                     testConversationID,
		AppID:                  testAppID,
		DirectAParticipantID:   testPeerParticipantID,
		DirectBParticipantID:   testParticipantID,
		CreatedByParticipantID: testParticipantID,
		CreatedAt:              f.now,
	}
	if f.conversations.input != wantCreate {
		t.Fatalf("DirectConversationCreate = %+v, want %+v", f.conversations.input, wantCreate)
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestGetOrCreateDirectConversation_CanonicalizesUUIDInputs(t *testing.T) {
	f := newConversationServiceFixture(t)
	f.participants.projection = imdomain.ParticipantProjection{
		ID:     testLetterTargetParticipantID,
		AppID:  testLetterAppID,
		Status: imdomain.ParticipantStatusActive,
	}
	input := GetOrCreateDirectConversationInput{
		AppID:               strings.ToUpper(testLetterAppID),
		ParticipantID:       strings.ToUpper(testLetterCallerID),
		TargetParticipantID: strings.ToUpper(testLetterTargetParticipantID),
	}

	_, err := f.service.GetOrCreateDirectConversation(context.Background(), input)
	if err != nil {
		t.Fatalf("GetOrCreateDirectConversation(upper IDs) error = %v, want nil", err)
	}
	if f.conversations.calls != 1 {
		t.Fatalf("EnsureDirectConversation calls = %d, want 1", f.conversations.calls)
	}
	if got := f.conversations.input.DirectAParticipantID; got != testLetterTargetParticipantID {
		t.Fatalf("DirectAParticipantID = %q, want canonical lowercase %q", got, testLetterTargetParticipantID)
	}
	if got := f.conversations.input.DirectBParticipantID; got != testLetterCallerID {
		t.Fatalf("DirectBParticipantID = %q, want canonical lowercase %q", got, testLetterCallerID)
	}
	if got := f.conversations.input.CreatedByParticipantID; got != testLetterCallerID {
		t.Fatalf("CreatedByParticipantID = %q, want canonical lowercase %q", got, testLetterCallerID)
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestGetOrCreateDirectConversation_RejectsInvalidTarget(t *testing.T) {
	tests := []struct {
		name       string
		found      bool
		projection imdomain.ParticipantProjection
	}{
		{
			name:  "not found",
			found: false,
		},
		{
			name:  "disabled target",
			found: true,
			projection: imdomain.ParticipantProjection{
				ID:     testPeerParticipantID,
				AppID:  testAppID,
				Status: imdomain.ParticipantStatusDisabled,
			},
		},
		{
			name:  "cross app target",
			found: true,
			projection: imdomain.ParticipantProjection{
				ID:     testPeerParticipantID,
				AppID:  testOtherAppID,
				Status: imdomain.ParticipantStatusActive,
			},
		},
		{
			name:  "self target",
			found: true,
			projection: imdomain.ParticipantProjection{
				ID:     testParticipantID,
				AppID:  testAppID,
				Status: imdomain.ParticipantStatusActive,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			f.participants.found = tt.found
			f.participants.projection = tt.projection
			input := defaultGetOrCreateDirectInput()
			if tt.name == "self target" {
				input.TargetParticipantID = testParticipantID
			}

			_, err := f.service.GetOrCreateDirectConversation(context.Background(), input)
			if !errors.Is(err, imdomain.ErrInvalidRequest) {
				t.Fatalf("error = %v, want ErrInvalidRequest", err)
			}
			if f.ids.calls != 0 || f.clock.calls != 0 || f.transactor.calls != 0 || f.conversations.calls != 0 {
				t.Fatalf("unexpected side effects: ids=%d clock=%d tx=%d ensure=%d", f.ids.calls, f.clock.calls, f.transactor.calls, f.conversations.calls)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: exception
func TestGetOrCreateDirectConversation_PropagatesPortErrors(t *testing.T) {
	sentinel := errors.New("port failed")
	tests := []struct {
		name  string
		setup func(f *conversationServiceFixture)
	}{
		{
			name: "participant reader error",
			setup: func(f *conversationServiceFixture) {
				f.participants.err = sentinel
			},
		},
		{
			name: "id generator error",
			setup: func(f *conversationServiceFixture) {
				f.ids.err = sentinel
			},
		},
		{
			name: "ensure direct conversation error",
			setup: func(f *conversationServiceFixture) {
				f.conversations.err = sentinel
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			tt.setup(f)

			result, err := f.service.GetOrCreateDirectConversation(context.Background(), defaultGetOrCreateDirectInput())
			if !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want %v", err, sentinel)
			}
			if result != (imdomain.Conversation{}) {
				t.Fatalf("result = %+v, want zero conversation", result)
			}
		})
	}
}
