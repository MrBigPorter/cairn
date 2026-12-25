package im

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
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

type fakeConversationCreator struct {
	conversation imdomain.Conversation
	err          error
	calls        int
	input        imdomain.ConversationCreate
	inTx         bool
}

var _ imdomain.ConversationCreator = (*fakeConversationCreator)(nil)

func (f *fakeConversationCreator) CreateConversation(ctx context.Context, input imdomain.ConversationCreate) (imdomain.Conversation, error) {
	f.calls++
	f.input = input
	f.inTx = ctx.Value(serviceTxMarkerKey{}) != nil
	if f.err != nil {
		return imdomain.Conversation{}, f.err
	}
	return f.conversation, nil
}

type fakeConversationQueryReader struct {
	findConversationResult    imdomain.Conversation
	findConversationFound     bool
	findConversationErr       error
	findConversationCalls     int
	findConversationAppID     string
	findConversationID        string
	findMemberResult          imdomain.ConversationMember
	findMemberFound           bool
	findMemberErr             error
	findMemberCalls           int
	findMemberAppID           string
	findMemberConversationID  string
	findMemberParticipantID   string
	listConversationsPage     imdomain.ConversationListPage
	listConversationsErr      error
	listConversationsCalls    int
	listConversationsQuery    imdomain.ConversationListQuery
	listMembersResult         []imdomain.ConversationMember
	listMembersErr            error
	listMembersCalls          int
	listMembersAppID          string
	listMembersConversationID string
	lastMessagesResult        map[string]imdomain.Message
	lastMessagesErr           error
	lastMessagesCalls         int
	lastMessagesAppID         string
	lastMessagesRefs          []imdomain.LastMessageRef
}

var _ imdomain.ConversationQueryReader = (*fakeConversationQueryReader)(nil)

func (f *fakeConversationQueryReader) FindConversation(_ context.Context, appID, conversationID string) (imdomain.Conversation, bool, error) {
	f.findConversationCalls++
	f.findConversationAppID = appID
	f.findConversationID = conversationID
	return f.findConversationResult, f.findConversationFound, f.findConversationErr
}

func (f *fakeConversationQueryReader) FindMember(_ context.Context, appID, conversationID, participantID string) (imdomain.ConversationMember, bool, error) {
	f.findMemberCalls++
	f.findMemberAppID = appID
	f.findMemberConversationID = conversationID
	f.findMemberParticipantID = participantID
	return f.findMemberResult, f.findMemberFound, f.findMemberErr
}

func (f *fakeConversationQueryReader) ListConversations(_ context.Context, query imdomain.ConversationListQuery) (imdomain.ConversationListPage, error) {
	f.listConversationsCalls++
	f.listConversationsQuery = query
	return f.listConversationsPage, f.listConversationsErr
}

func (f *fakeConversationQueryReader) ListConversationMembers(_ context.Context, appID, conversationID string) ([]imdomain.ConversationMember, error) {
	f.listMembersCalls++
	f.listMembersAppID = appID
	f.listMembersConversationID = conversationID
	return f.listMembersResult, f.listMembersErr
}

func (f *fakeConversationQueryReader) FindLastMessages(_ context.Context, appID string, refs []imdomain.LastMessageRef) (map[string]imdomain.Message, error) {
	f.lastMessagesCalls++
	f.lastMessagesAppID = appID
	f.lastMessagesRefs = append([]imdomain.LastMessageRef(nil), refs...)
	return f.lastMessagesResult, f.lastMessagesErr
}

type conversationServiceFixture struct {
	service       *ConversationService
	participants  *fakeParticipantProjectionReader
	conversations *fakeDirectConversationEnsurer
	creator       *fakeConversationCreator
	queries       *fakeConversationQueryReader
	transactor    *fakeServiceTransactor
	policy        *fakeCapabilityPolicy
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
		creator:    &fakeConversationCreator{},
		queries:    &fakeConversationQueryReader{},
		transactor: &fakeServiceTransactor{},
		policy:     &fakeCapabilityPolicy{decision: imdomain.CapabilityPolicyDecision{Allowed: true}},
		clock:      &fakeServiceClock{now: now},
		ids:        &fakeServiceIDs{id: testConversationID},
		now:        now,
	}
	f.service = NewConversationService(
		f.participants,
		f.conversations,
		f.creator,
		f.queries,
		f.transactor,
		f.policy,
		f.clock,
		f.ids,
	)
	return f
}

func defaultGetOrCreateDirectInput() GetOrCreateDirectConversationInput {
	return GetOrCreateDirectConversationInput{
		AppID:               testAppID,
		PrincipalID:         testPrincipalID,
		ParticipantID:       testParticipantID,
		PrincipalType:       imdomain.ParticipantTypeHuman,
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
		PrincipalID:         testPrincipalID,
		ParticipantID:       strings.ToUpper(testLetterCallerID),
		PrincipalType:       imdomain.ParticipantTypeHuman,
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

// Req: 会话基础与单聊唯一性
// Type: positive
func TestCreateConversation_CreateAllTypes(t *testing.T) {
	businessRef := &imdomain.ExternalReference{Type: "order", ID: "order-123"}
	tests := []struct {
		name        string
		input       CreateConversationInput
		wantMembers []string
	}{
		{
			name: "group conversation with name and member",
			input: CreateConversationInput{
				AppID:                testAppID,
				PrincipalID:          testPrincipalID,
				ParticipantID:        testParticipantID,
				PrincipalType:        imdomain.ParticipantTypeHuman,
				Type:                 imdomain.ConversationTypeGroup,
				Name:                 serviceTestStringPtr("Project Group"),
				MemberParticipantIDs: []string{testPeerParticipantID},
			},
			wantMembers: []string{testParticipantID, testPeerParticipantID},
		},
		{
			name: "support conversation with only creator",
			input: CreateConversationInput{
				AppID:         testAppID,
				PrincipalID:   testPrincipalID,
				ParticipantID: testParticipantID,
				PrincipalType: imdomain.ParticipantTypeHuman,
				Type:          imdomain.ConversationTypeSupport,
			},
			wantMembers: []string{testParticipantID},
		},
		{
			name: "business conversation with external reference",
			input: CreateConversationInput{
				AppID:                testAppID,
				PrincipalID:          testPrincipalID,
				ParticipantID:        testParticipantID,
				PrincipalType:        imdomain.ParticipantTypeHuman,
				Type:                 imdomain.ConversationTypeBusiness,
				ExternalRef:          businessRef,
				MemberParticipantIDs: []string{testPeerParticipantID},
			},
			wantMembers: []string{testParticipantID, testPeerParticipantID},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			wantConversation := imdomain.Conversation{
				ID:     testConversationID,
				AppID:  testAppID,
				Type:   tt.input.Type,
				Status: imdomain.ConversationStatusActive,
			}
			f.creator.conversation = wantConversation

			result, err := f.service.CreateConversation(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("CreateConversation() error = %v, want nil", err)
			}
			if result != wantConversation {
				t.Fatalf("result = %+v, want %+v", result, wantConversation)
			}
			if f.participants.calls != 0 {
				t.Fatalf("FindParticipantByID calls = %d, want 0", f.participants.calls)
			}
			if f.ids.calls != 1 || f.clock.calls != 1 {
				t.Fatalf("pre-transaction generation ids=%d clock=%d, want 1/1", f.ids.calls, f.clock.calls)
			}
			if f.transactor.calls != 1 || f.transactor.commits != 1 || f.transactor.rollbacks != 0 {
				t.Fatalf("transaction calls=%d commits=%d rollbacks=%d, want 1/1/0", f.transactor.calls, f.transactor.commits, f.transactor.rollbacks)
			}
			if f.creator.calls != 1 || !f.creator.inTx {
				t.Fatalf("CreateConversation calls=%d inTx=%v, want 1/true", f.creator.calls, f.creator.inTx)
			}
			want := imdomain.ConversationCreate{
				ID:                     testConversationID,
				AppID:                  testAppID,
				Type:                   tt.input.Type,
				Name:                   tt.input.Name,
				ExternalRef:            tt.input.ExternalRef,
				CreatedByParticipantID: testParticipantID,
				MemberParticipantIDs:   tt.wantMembers,
				CreatedAt:              f.now,
			}
			if !reflect.DeepEqual(f.creator.input, want) {
				t.Fatalf("ConversationCreate = %+v, want %+v", f.creator.input, want)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestCreateConversation_NormalizesAndDedupesMembers(t *testing.T) {
	f := newConversationServiceFixture(t)
	input := CreateConversationInput{
		AppID:         testAppID,
		PrincipalID:   testPrincipalID,
		ParticipantID: strings.ToUpper(testLetterCallerID),
		PrincipalType: imdomain.ParticipantTypeHuman,
		Type:          imdomain.ConversationTypeGroup,
		MemberParticipantIDs: []string{
			strings.ToUpper(testLetterTargetParticipantID),
			testLetterTargetParticipantID,
			strings.ToUpper(testLetterCallerID),
		},
	}

	if _, err := f.service.CreateConversation(context.Background(), input); err != nil {
		t.Fatalf("CreateConversation() error = %v, want nil", err)
	}
	if got := f.creator.input.CreatedByParticipantID; got != testLetterCallerID {
		t.Fatalf("CreatedByParticipantID = %q, want %q", got, testLetterCallerID)
	}
	wantMembers := []string{testLetterCallerID, testLetterTargetParticipantID}
	if !slices.Equal(f.creator.input.MemberParticipantIDs, wantMembers) {
		t.Fatalf("MemberParticipantIDs = %v, want %v", f.creator.input.MemberParticipantIDs, wantMembers)
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestCreateConversation_RejectsInvalidInput(t *testing.T) {
	tooLongName := strings.Repeat("a", imdomain.MaxConversationNameLength+1)
	tests := []struct {
		name   string
		mutate func(*CreateConversationInput)
	}{
		{
			name: "direct type",
			mutate: func(input *CreateConversationInput) {
				input.Type = imdomain.ConversationTypeDirect
			},
		},
		{
			name: "unknown type",
			mutate: func(input *CreateConversationInput) {
				input.Type = imdomain.ConversationType("UNKNOWN")
			},
		},
		{
			name: "empty name",
			mutate: func(input *CreateConversationInput) {
				input.Name = serviceTestStringPtr("")
			},
		},
		{
			name: "untrimmed name",
			mutate: func(input *CreateConversationInput) {
				input.Name = serviceTestStringPtr(" Project Group ")
			},
		},
		{
			name: "too long name",
			mutate: func(input *CreateConversationInput) {
				input.Name = serviceTestStringPtr(tooLongName)
			},
		},
		{
			name: "business missing external reference",
			mutate: func(input *CreateConversationInput) {
				input.Type = imdomain.ConversationTypeBusiness
			},
		},
		{
			name: "business incomplete external reference",
			mutate: func(input *CreateConversationInput) {
				input.Type = imdomain.ConversationTypeBusiness
				input.ExternalRef = &imdomain.ExternalReference{Type: "order"}
			},
		},
		{
			name: "group with external reference",
			mutate: func(input *CreateConversationInput) {
				input.ExternalRef = &imdomain.ExternalReference{Type: "order", ID: "order-123"}
			},
		},
		{
			name: "empty creator",
			mutate: func(input *CreateConversationInput) {
				input.ParticipantID = ""
			},
		},
		{
			name: "empty requested member",
			mutate: func(input *CreateConversationInput) {
				input.MemberParticipantIDs = []string{""}
			},
		},
		{
			name: "too many unique members including creator",
			mutate: func(input *CreateConversationInput) {
				input.MemberParticipantIDs = makeTestMemberIDs(imdomain.MaxInitialMembers)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			input := CreateConversationInput{
				AppID:                testAppID,
				PrincipalID:          testPrincipalID,
				ParticipantID:        testParticipantID,
				PrincipalType:        imdomain.ParticipantTypeHuman,
				Type:                 imdomain.ConversationTypeGroup,
				MemberParticipantIDs: []string{testPeerParticipantID},
			}
			tt.mutate(&input)

			result, err := f.service.CreateConversation(context.Background(), input)
			if !errors.Is(err, imdomain.ErrInvalidRequest) {
				t.Fatalf("error = %v, want ErrInvalidRequest", err)
			}
			if result != (imdomain.Conversation{}) {
				t.Fatalf("result = %+v, want zero conversation", result)
			}
			if f.ids.calls != 0 || f.clock.calls != 0 || f.transactor.calls != 0 || f.creator.calls != 0 {
				t.Fatalf("unexpected side effects: ids=%d clock=%d tx=%d create=%d", f.ids.calls, f.clock.calls, f.transactor.calls, f.creator.calls)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: exception
func TestCreateConversation_PropagatesPortErrors(t *testing.T) {
	sentinel := errors.New("port failed")
	tests := []struct {
		name             string
		setup            func(f *conversationServiceFixture)
		wantClockCalls   int
		wantTxCalls      int
		wantCommits      int
		wantRollbacks    int
		wantCreatorCalls int
	}{
		{
			name: "id generator error",
			setup: func(f *conversationServiceFixture) {
				f.ids.err = sentinel
			},
			wantClockCalls: 0,
		},
		{
			name: "create conversation error",
			setup: func(f *conversationServiceFixture) {
				f.creator.err = sentinel
			},
			wantClockCalls:   1,
			wantTxCalls:      1,
			wantCommits:      0,
			wantRollbacks:    1,
			wantCreatorCalls: 1,
		},
		{
			name: "transaction commit error",
			setup: func(f *conversationServiceFixture) {
				f.transactor.commitErr = sentinel
			},
			wantClockCalls:   1,
			wantTxCalls:      1,
			wantCommits:      0,
			wantRollbacks:    1,
			wantCreatorCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			tt.setup(f)
			input := CreateConversationInput{
				AppID:                testAppID,
				PrincipalID:          testPrincipalID,
				ParticipantID:        testParticipantID,
				PrincipalType:        imdomain.ParticipantTypeHuman,
				Type:                 imdomain.ConversationTypeGroup,
				MemberParticipantIDs: []string{testPeerParticipantID},
			}

			result, err := f.service.CreateConversation(context.Background(), input)
			if !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want %v", err, sentinel)
			}
			if result != (imdomain.Conversation{}) {
				t.Fatalf("result = %+v, want zero conversation", result)
			}
			if f.ids.calls != 1 || f.clock.calls != tt.wantClockCalls {
				t.Fatalf("ids=%d clock=%d, want 1/%d", f.ids.calls, f.clock.calls, tt.wantClockCalls)
			}
			if f.transactor.calls != tt.wantTxCalls || f.transactor.commits != tt.wantCommits || f.transactor.rollbacks != tt.wantRollbacks {
				t.Fatalf("transaction calls=%d commits=%d rollbacks=%d, want %d/%d/%d",
					f.transactor.calls, f.transactor.commits, f.transactor.rollbacks,
					tt.wantTxCalls, tt.wantCommits, tt.wantRollbacks)
			}
			if f.creator.calls != tt.wantCreatorCalls {
				t.Fatalf("CreateConversation calls = %d, want %d", f.creator.calls, tt.wantCreatorCalls)
			}
			if tt.wantCreatorCalls > 0 && !f.creator.inTx {
				t.Fatal("CreateConversation was called outside the transaction")
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestNormalizeInitialMembers_FiltersDuplicatesAndEnforcesLimit(t *testing.T) {
	repeated := repeatTestMemberID(testPeerParticipantID, imdomain.MaxInitialMembers+10)
	exactLimit := append([]string{testParticipantID}, makeTestMemberIDs(imdomain.MaxInitialMembers-1)...)
	tests := []struct {
		name      string
		creatorID string
		requested []string
		want      []string
		wantOK    bool
	}{
		{
			name:      "includes creator and dedupes case-insensitively",
			creatorID: testLetterCallerID,
			requested: []string{
				strings.ToUpper(testLetterTargetParticipantID),
				testLetterTargetParticipantID,
				strings.ToUpper(testLetterCallerID),
			},
			want:   []string{testLetterCallerID, testLetterTargetParticipantID},
			wantOK: true,
		},
		{
			name:      "accepts exactly max members",
			creatorID: testParticipantID,
			requested: makeTestMemberIDs(imdomain.MaxInitialMembers - 1),
			want:      exactLimit,
			wantOK:    true,
		},
		{
			name:      "rejects over max members",
			creatorID: testParticipantID,
			requested: makeTestMemberIDs(imdomain.MaxInitialMembers),
			wantOK:    false,
		},
		{
			name:      "duplicates do not consume member slots",
			creatorID: testParticipantID,
			requested: repeated,
			want:      []string{testParticipantID, testPeerParticipantID},
			wantOK:    true,
		},
		{
			name:      "rejects empty creator",
			creatorID: "",
			requested: []string{testPeerParticipantID},
			wantOK:    false,
		},
		{
			name:      "rejects empty member",
			creatorID: testParticipantID,
			requested: []string{""},
			wantOK:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := normalizeInitialMembers(tt.creatorID, tt.requested)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (members=%v)", ok, tt.wantOK, got)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("members = %v, want %v", got, tt.want)
			}
		})
	}
}

func makeTestMemberIDs(count int) []string {
	ids := make([]string, count)
	for i := range ids {
		ids[i] = fmt.Sprintf("22222222-2222-4222-8222-%012d", i+1)
	}
	return ids
}

func repeatTestMemberID(id string, count int) []string {
	ids := make([]string, count)
	for i := range ids {
		ids[i] = id
	}
	return ids
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestGetConversation_ReturnsVisibleDetail(t *testing.T) {
	f := newConversationServiceFixture(t)
	conversation := imdomain.Conversation{
		ID:     testConversationID,
		AppID:  testAppID,
		Type:   imdomain.ConversationTypeGroup,
		Status: imdomain.ConversationStatusActive,
	}
	member := imdomain.ConversationMember{
		ConversationID: testConversationID,
		ParticipantID:  testParticipantID,
		AppID:          testAppID,
		Role:           imdomain.MemberRoleOwner,
	}
	members := []imdomain.ConversationMember{
		member,
		{
			ConversationID: testConversationID,
			ParticipantID:  testPeerParticipantID,
			AppID:          testAppID,
			Role:           imdomain.MemberRoleMember,
		},
	}
	f.queries.findConversationResult = conversation
	f.queries.findConversationFound = true
	f.queries.findMemberResult = member
	f.queries.findMemberFound = true
	f.queries.listMembersResult = members

	result, err := f.service.GetConversation(context.Background(), GetConversationInput{
		AppID:          testAppID,
		ConversationID: testConversationID,
		ParticipantID:  testParticipantID,
	})
	if err != nil {
		t.Fatalf("GetConversation() error = %v, want nil", err)
	}
	if result.Conversation != conversation {
		t.Fatalf("Conversation = %+v, want %+v", result.Conversation, conversation)
	}
	if result.Member != member {
		t.Fatalf("Member = %+v, want %+v", result.Member, member)
	}
	if !slices.Equal(result.Members, members) {
		t.Fatalf("Members = %+v, want %+v", result.Members, members)
	}
	if f.queries.findConversationCalls != 1 || f.queries.findConversationAppID != testAppID || f.queries.findConversationID != testConversationID {
		t.Fatalf("FindConversation calls=%d app=%q conversation=%q",
			f.queries.findConversationCalls, f.queries.findConversationAppID, f.queries.findConversationID)
	}
	if f.queries.findMemberCalls != 1 || f.queries.findMemberAppID != testAppID ||
		f.queries.findMemberConversationID != testConversationID || f.queries.findMemberParticipantID != testParticipantID {
		t.Fatalf("FindMember calls=%d app=%q conversation=%q participant=%q",
			f.queries.findMemberCalls, f.queries.findMemberAppID, f.queries.findMemberConversationID, f.queries.findMemberParticipantID)
	}
	if f.queries.listMembersCalls != 1 || f.queries.listMembersAppID != testAppID || f.queries.listMembersConversationID != testConversationID {
		t.Fatalf("ListConversationMembers calls=%d app=%q conversation=%q",
			f.queries.listMembersCalls, f.queries.listMembersAppID, f.queries.listMembersConversationID)
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestGetConversation_FoldsHiddenConversationsToNotFound(t *testing.T) {
	tests := []struct {
		name                string
		setup               func(*fakeConversationQueryReader)
		wantFindCalls       int
		wantMemberCalls     int
		wantListMembersCall int
	}{
		{
			name: "missing conversation",
			setup: func(q *fakeConversationQueryReader) {
				q.findConversationFound = false
			},
			wantFindCalls:       1,
			wantMemberCalls:     0,
			wantListMembersCall: 0,
		},
		{
			name: "archived conversation",
			setup: func(q *fakeConversationQueryReader) {
				q.findConversationResult.Status = imdomain.ConversationStatusArchived
			},
			wantFindCalls:       1,
			wantMemberCalls:     0,
			wantListMembersCall: 0,
		},
		{
			name: "non member",
			setup: func(q *fakeConversationQueryReader) {
				q.findMemberFound = false
			},
			wantFindCalls:       1,
			wantMemberCalls:     1,
			wantListMembersCall: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			f.queries.findConversationResult = imdomain.Conversation{
				ID:     testConversationID,
				AppID:  testAppID,
				Type:   imdomain.ConversationTypeGroup,
				Status: imdomain.ConversationStatusActive,
			}
			f.queries.findConversationFound = true
			f.queries.findMemberResult = imdomain.ConversationMember{
				ConversationID: testConversationID,
				ParticipantID:  testParticipantID,
				AppID:          testAppID,
				Role:           imdomain.MemberRoleMember,
			}
			f.queries.findMemberFound = true
			f.queries.listMembersResult = []imdomain.ConversationMember{f.queries.findMemberResult}
			tt.setup(f.queries)

			result, err := f.service.GetConversation(context.Background(), GetConversationInput{
				AppID:          testAppID,
				ConversationID: testConversationID,
				ParticipantID:  testParticipantID,
			})
			if !errors.Is(err, imdomain.ErrNotFound) {
				t.Fatalf("error = %v, want ErrNotFound", err)
			}
			if !reflect.DeepEqual(result, GetConversationResult{}) {
				t.Fatalf("result = %+v, want zero result", result)
			}
			if f.queries.findConversationCalls != tt.wantFindCalls ||
				f.queries.findMemberCalls != tt.wantMemberCalls ||
				f.queries.listMembersCalls != tt.wantListMembersCall {
				t.Fatalf("query calls find=%d member=%d listMembers=%d, want %d/%d/%d",
					f.queries.findConversationCalls, f.queries.findMemberCalls, f.queries.listMembersCalls,
					tt.wantFindCalls, tt.wantMemberCalls, tt.wantListMembersCall)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: exception
func TestGetConversation_PropagatesQueryErrors(t *testing.T) {
	sentinel := errors.New("query failed")
	tests := []struct {
		name  string
		setup func(*fakeConversationQueryReader)
	}{
		{
			name: "find conversation error",
			setup: func(q *fakeConversationQueryReader) {
				q.findConversationErr = sentinel
			},
		},
		{
			name: "find member error",
			setup: func(q *fakeConversationQueryReader) {
				q.findMemberErr = sentinel
			},
		},
		{
			name: "list members error",
			setup: func(q *fakeConversationQueryReader) {
				q.listMembersErr = sentinel
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			f.queries.findConversationResult = imdomain.Conversation{
				ID:     testConversationID,
				AppID:  testAppID,
				Type:   imdomain.ConversationTypeGroup,
				Status: imdomain.ConversationStatusActive,
			}
			f.queries.findConversationFound = true
			f.queries.findMemberResult = imdomain.ConversationMember{
				ConversationID: testConversationID,
				ParticipantID:  testParticipantID,
				AppID:          testAppID,
				Role:           imdomain.MemberRoleMember,
			}
			f.queries.findMemberFound = true
			f.queries.listMembersResult = []imdomain.ConversationMember{f.queries.findMemberResult}
			tt.setup(f.queries)

			result, err := f.service.GetConversation(context.Background(), GetConversationInput{
				AppID:          testAppID,
				ConversationID: testConversationID,
				ParticipantID:  testParticipantID,
			})
			if !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want %v", err, sentinel)
			}
			if !reflect.DeepEqual(result, GetConversationResult{}) {
				t.Fatalf("result = %+v, want zero result", result)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestListConversations_DefaultsLimitAndBatchesLastMessages(t *testing.T) {
	f := newConversationServiceFixture(t)
	const (
		firstConversationID  = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		secondConversationID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		thirdConversationID  = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)
	firstActivity := f.now.Add(-time.Hour)
	secondActivity := f.now.Add(-2 * time.Hour)
	thirdActivity := f.now.Add(-3 * time.Hour)

	f.queries.listConversationsPage = imdomain.ConversationListPage{
		Items: []imdomain.ConversationListItem{
			{
				Conversation: imdomain.Conversation{
					ID:     firstConversationID,
					AppID:  testAppID,
					Type:   imdomain.ConversationTypeGroup,
					Status: imdomain.ConversationStatusActive,
				},
				LastSeq:        2,
				LastActivityAt: firstActivity,
			},
			{
				Conversation: imdomain.Conversation{
					ID:     secondConversationID,
					AppID:  testAppID,
					Type:   imdomain.ConversationTypeDirect,
					Status: imdomain.ConversationStatusActive,
				},
				LastSeq:        0,
				LastActivityAt: secondActivity,
			},
			{
				Conversation: imdomain.Conversation{
					ID:     thirdConversationID,
					AppID:  testAppID,
					Type:   imdomain.ConversationTypeSupport,
					Status: imdomain.ConversationStatusActive,
				},
				LastSeq:        5,
				LastActivityAt: thirdActivity,
			},
		},
		HasMore: true,
	}
	firstMessage := imdomain.Message{
		ID:             "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
		AppID:          testAppID,
		ConversationID: firstConversationID,
		Seq:            2,
		Type:           imdomain.MessageTypeText,
		Content:        "first",
	}
	thirdMessage := imdomain.Message{
		ID:             "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee",
		AppID:          testAppID,
		ConversationID: thirdConversationID,
		Seq:            5,
		Type:           imdomain.MessageTypeText,
		Content:        "third",
	}
	f.queries.lastMessagesResult = map[string]imdomain.Message{
		firstConversationID: firstMessage,
		thirdConversationID: thirdMessage,
	}

	result, err := f.service.ListConversations(context.Background(), ListConversationsInput{
		AppID:         testAppID,
		ParticipantID: testParticipantID,
	})
	if err != nil {
		t.Fatalf("ListConversations() error = %v, want nil", err)
	}
	if !result.HasMore {
		t.Fatal("HasMore = false, want true")
	}
	if len(result.Items) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(result.Items))
	}
	if result.Items[0].Conversation.ID != firstConversationID ||
		result.Items[1].Conversation.ID != secondConversationID ||
		result.Items[2].Conversation.ID != thirdConversationID {
		t.Fatalf("item order = [%q %q %q], want repository order",
			result.Items[0].Conversation.ID, result.Items[1].Conversation.ID, result.Items[2].Conversation.ID)
	}
	if result.Items[0].LastSeq != 2 || result.Items[0].LastActivityAt != firstActivity ||
		result.Items[0].LastMessage == nil || !reflect.DeepEqual(*result.Items[0].LastMessage, firstMessage) {
		t.Fatalf("first summary = %+v, want last message %+v", result.Items[0], firstMessage)
	}
	if result.Items[1].LastSeq != 0 || result.Items[1].LastMessage != nil {
		t.Fatalf("second summary = %+v, want nil last message", result.Items[1])
	}
	if result.Items[2].LastSeq != 5 || result.Items[2].LastActivityAt != thirdActivity ||
		result.Items[2].LastMessage == nil || !reflect.DeepEqual(*result.Items[2].LastMessage, thirdMessage) {
		t.Fatalf("third summary = %+v, want last message %+v", result.Items[2], thirdMessage)
	}
	if f.queries.listConversationsCalls != 1 {
		t.Fatalf("ListConversations calls = %d, want 1", f.queries.listConversationsCalls)
	}
	wantQuery := imdomain.ConversationListQuery{
		AppID:         testAppID,
		ParticipantID: testParticipantID,
		Limit:         imdomain.DefaultConversationListLimit,
	}
	if !reflect.DeepEqual(f.queries.listConversationsQuery, wantQuery) {
		t.Fatalf("ListConversations query = %+v, want %+v", f.queries.listConversationsQuery, wantQuery)
	}
	wantRefs := []imdomain.LastMessageRef{
		{ConversationID: firstConversationID, Seq: 2},
		{ConversationID: thirdConversationID, Seq: 5},
	}
	if f.queries.lastMessagesCalls != 1 || f.queries.lastMessagesAppID != testAppID ||
		!slices.Equal(f.queries.lastMessagesRefs, wantRefs) {
		t.Fatalf("FindLastMessages calls=%d app=%q refs=%+v, want 1 app=%q refs=%+v",
			f.queries.lastMessagesCalls, f.queries.lastMessagesAppID, f.queries.lastMessagesRefs, testAppID, wantRefs)
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestListConversations_LeavesLastMessageNilWhenBatchOmitsEntry(t *testing.T) {
	const (
		conversationID      = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		otherConversationID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	)
	otherMessage := imdomain.Message{
		ID:             "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
		AppID:          testAppID,
		ConversationID: otherConversationID,
		Seq:            3,
		Type:           imdomain.MessageTypeText,
		Content:        "other",
	}
	tests := []struct {
		name            string
		lastMessagesMap map[string]imdomain.Message
	}{
		{
			name:            "nil batch result",
			lastMessagesMap: nil,
		},
		{
			name: "unrelated batch entry",
			lastMessagesMap: map[string]imdomain.Message{
				otherConversationID: otherMessage,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			f.queries.listConversationsPage = imdomain.ConversationListPage{
				Items: []imdomain.ConversationListItem{
					{
						Conversation: imdomain.Conversation{
							ID:     conversationID,
							AppID:  testAppID,
							Type:   imdomain.ConversationTypeGroup,
							Status: imdomain.ConversationStatusActive,
						},
						LastSeq:        3,
						LastActivityAt: f.now,
					},
				},
			}
			f.queries.lastMessagesResult = tt.lastMessagesMap

			result, err := f.service.ListConversations(context.Background(), ListConversationsInput{
				AppID:         testAppID,
				ParticipantID: testParticipantID,
			})
			if err != nil {
				t.Fatalf("ListConversations() error = %v, want nil", err)
			}
			if len(result.Items) != 1 || result.Items[0].LastSeq != 3 || result.Items[0].LastMessage != nil {
				t.Fatalf("result = %+v, want one item with LastSeq 3 and nil last message", result)
			}
			wantRefs := []imdomain.LastMessageRef{{ConversationID: conversationID, Seq: 3}}
			if f.queries.lastMessagesCalls != 1 || f.queries.lastMessagesAppID != testAppID ||
				!slices.Equal(f.queries.lastMessagesRefs, wantRefs) {
				t.Fatalf("FindLastMessages calls=%d app=%q refs=%+v, want 1 app=%q refs=%+v",
					f.queries.lastMessagesCalls, f.queries.lastMessagesAppID, f.queries.lastMessagesRefs, testAppID, wantRefs)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestListConversations_RejectsInvalidCursorAndLimit(t *testing.T) {
	cursor := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		input ListConversationsInput
	}{
		{
			name: "only before activity",
			input: ListConversationsInput{
				AppID:            testAppID,
				ParticipantID:    testParticipantID,
				BeforeActivityAt: &cursor,
				Limit:            20,
			},
		},
		{
			name: "only before conversation ID",
			input: ListConversationsInput{
				AppID:                testAppID,
				ParticipantID:        testParticipantID,
				BeforeConversationID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
				Limit:                20,
			},
		},
		{
			name: "limit below minimum",
			input: ListConversationsInput{
				AppID:         testAppID,
				ParticipantID: testParticipantID,
				Limit:         -1,
			},
		},
		{
			name: "limit above maximum",
			input: ListConversationsInput{
				AppID:         testAppID,
				ParticipantID: testParticipantID,
				Limit:         imdomain.MaxConversationListLimit + 1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			result, err := f.service.ListConversations(context.Background(), tt.input)
			if !errors.Is(err, imdomain.ErrInvalidRequest) {
				t.Fatalf("error = %v, want ErrInvalidRequest", err)
			}
			if !reflect.DeepEqual(result, ListConversationsResult{}) {
				t.Fatalf("result = %+v, want zero result", result)
			}
			if f.queries.listConversationsCalls != 0 || f.queries.lastMessagesCalls != 0 {
				t.Fatalf("query calls list=%d lastMessages=%d, want 0/0",
					f.queries.listConversationsCalls, f.queries.lastMessagesCalls)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestListConversations_PassesCursorAndLimit(t *testing.T) {
	cursor := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	const cursorConversationID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	tests := []struct {
		name      string
		input     ListConversationsInput
		wantLimit int
	}{
		{
			name: "minimum limit",
			input: ListConversationsInput{
				AppID:         testAppID,
				ParticipantID: testParticipantID,
				Limit:         imdomain.MinConversationListLimit,
			},
			wantLimit: imdomain.MinConversationListLimit,
		},
		{
			name: "maximum limit",
			input: ListConversationsInput{
				AppID:         testAppID,
				ParticipantID: testParticipantID,
				Limit:         imdomain.MaxConversationListLimit,
			},
			wantLimit: imdomain.MaxConversationListLimit,
		},
		{
			name: "cursor with explicit limit",
			input: ListConversationsInput{
				AppID:                testAppID,
				ParticipantID:        testParticipantID,
				BeforeActivityAt:     &cursor,
				BeforeConversationID: cursorConversationID,
				Limit:                35,
			},
			wantLimit: 35,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			result, err := f.service.ListConversations(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("ListConversations() error = %v, want nil", err)
			}
			if len(result.Items) != 0 || result.HasMore {
				t.Fatalf("result = %+v, want empty page", result)
			}
			wantQuery := imdomain.ConversationListQuery{
				AppID:                tt.input.AppID,
				ParticipantID:        tt.input.ParticipantID,
				BeforeActivityAt:     tt.input.BeforeActivityAt,
				BeforeConversationID: tt.input.BeforeConversationID,
				Limit:                tt.wantLimit,
			}
			if f.queries.listConversationsCalls != 1 ||
				!reflect.DeepEqual(f.queries.listConversationsQuery, wantQuery) {
				t.Fatalf("ListConversations calls=%d query=%+v, want 1 %+v",
					f.queries.listConversationsCalls, f.queries.listConversationsQuery, wantQuery)
			}
			if f.queries.lastMessagesCalls != 0 {
				t.Fatalf("FindLastMessages calls = %d, want 0", f.queries.lastMessagesCalls)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestListConversations_SkipsLastMessagesWhenNoPositiveSeq(t *testing.T) {
	f := newConversationServiceFixture(t)
	f.queries.listConversationsPage = imdomain.ConversationListPage{
		Items: []imdomain.ConversationListItem{
			{
				Conversation: imdomain.Conversation{
					ID:     testConversationID,
					AppID:  testAppID,
					Type:   imdomain.ConversationTypeGroup,
					Status: imdomain.ConversationStatusActive,
				},
				LastSeq:        0,
				LastActivityAt: f.now,
			},
		},
	}

	result, err := f.service.ListConversations(context.Background(), ListConversationsInput{
		AppID:         testAppID,
		ParticipantID: testParticipantID,
	})
	if err != nil {
		t.Fatalf("ListConversations() error = %v, want nil", err)
	}
	if len(result.Items) != 1 || result.Items[0].LastMessage != nil {
		t.Fatalf("result = %+v, want one item with nil last message", result)
	}
	if f.queries.lastMessagesCalls != 0 {
		t.Fatalf("FindLastMessages calls = %d, want 0", f.queries.lastMessagesCalls)
	}
}

// Req: 会话基础与单聊唯一性
// Type: exception
func TestListConversations_PropagatesQueryErrors(t *testing.T) {
	sentinel := errors.New("query failed")
	tests := []struct {
		name          string
		setup         func(*fakeConversationQueryReader)
		wantLastCalls int
		wantListCalls int
	}{
		{
			name: "list conversations error",
			setup: func(q *fakeConversationQueryReader) {
				q.listConversationsErr = sentinel
			},
			wantListCalls: 1,
			wantLastCalls: 0,
		},
		{
			name: "find last messages error",
			setup: func(q *fakeConversationQueryReader) {
				q.listConversationsPage = imdomain.ConversationListPage{
					Items: []imdomain.ConversationListItem{
						{
							Conversation: imdomain.Conversation{
								ID:     testConversationID,
								AppID:  testAppID,
								Type:   imdomain.ConversationTypeGroup,
								Status: imdomain.ConversationStatusActive,
							},
							LastSeq:        1,
							LastActivityAt: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
						},
					},
				}
				q.lastMessagesErr = sentinel
			},
			wantListCalls: 1,
			wantLastCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConversationServiceFixture(t)
			tt.setup(f.queries)

			result, err := f.service.ListConversations(context.Background(), ListConversationsInput{
				AppID:         testAppID,
				ParticipantID: testParticipantID,
			})
			if !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want %v", err, sentinel)
			}
			if !reflect.DeepEqual(result, ListConversationsResult{}) {
				t.Fatalf("result = %+v, want zero result", result)
			}
			if f.queries.listConversationsCalls != tt.wantListCalls ||
				f.queries.lastMessagesCalls != tt.wantLastCalls {
				t.Fatalf("query calls list=%d lastMessages=%d, want %d/%d",
					f.queries.listConversationsCalls, f.queries.lastMessagesCalls,
					tt.wantListCalls, tt.wantLastCalls)
			}
		})
	}
}
