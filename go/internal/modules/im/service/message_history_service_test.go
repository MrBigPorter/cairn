package im

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

type fakeMessageHistoryReader struct {
	page  imdomain.MessageHistoryPage
	err   error
	calls int
	query imdomain.MessageHistoryQuery
}

var _ imdomain.MessageHistoryReader = (*fakeMessageHistoryReader)(nil)

func (f *fakeMessageHistoryReader) ListHistory(_ context.Context, query imdomain.MessageHistoryQuery) (imdomain.MessageHistoryPage, error) {
	f.calls++
	f.query = query
	if f.err != nil {
		return imdomain.MessageHistoryPage{}, f.err
	}
	return f.page, nil
}

type messageHistoryServiceFixture struct {
	service       *MessageHistoryService
	histories     *fakeMessageHistoryReader
	conversations *fakeConversationQueryReader
}

func newMessageHistoryServiceFixture(t *testing.T) *messageHistoryServiceFixture {
	t.Helper()
	f := &messageHistoryServiceFixture{
		histories: &fakeMessageHistoryReader{},
		conversations: &fakeConversationQueryReader{
			findConversationResult: imdomain.Conversation{
				ID:     testConversationID,
				AppID:  testAppID,
				Type:   imdomain.ConversationTypeGroup,
				Status: imdomain.ConversationStatusActive,
			},
			findConversationFound: true,
			findMemberResult: imdomain.ConversationMember{
				ConversationID: testConversationID,
				ParticipantID:  testParticipantID,
				AppID:          testAppID,
				Role:           imdomain.MemberRoleMember,
			},
			findMemberFound: true,
		},
	}
	f.service = NewMessageHistoryService(f.histories, f.conversations)
	return f
}

func defaultListHistoryInput() ListHistoryInput {
	return ListHistoryInput{
		AppID:          testAppID,
		ParticipantID:  testParticipantID,
		ConversationID: testConversationID,
	}
}

func serviceTestInt64Ptr(value int64) *int64 {
	return &value
}

// Type: positive
func TestListHistory_DefaultsLimitAndMarksSelf(t *testing.T) {
	f := newMessageHistoryServiceFixture(t)
	messages := []imdomain.Message{
		{
			ID:                  testMessageID,
			AppID:               testAppID,
			ConversationID:      testConversationID,
			Seq:                 2,
			SenderParticipantID: serviceTestStringPtr(strings.ToUpper(testParticipantID)),
			Type:                imdomain.MessageTypeText,
			Content:             "self",
		},
		{
			ID:                  testExistingMsgID,
			AppID:               testAppID,
			ConversationID:      testConversationID,
			Seq:                 3,
			SenderParticipantID: serviceTestStringPtr(testPeerParticipantID),
			Type:                imdomain.MessageTypeText,
			Content:             "other",
		},
		{
			ID:                  "0193f0d2-8f40-7b1e-9d3a-0123456789ad",
			AppID:               testAppID,
			ConversationID:      testConversationID,
			Seq:                 5,
			SenderParticipantID: nil,
			Type:                imdomain.MessageTypeSystem,
			Content:             "system",
		},
	}
	f.histories.page = imdomain.MessageHistoryPage{
		Messages: messages,
		HasMore:  true,
	}

	result, err := f.service.ListHistory(context.Background(), defaultListHistoryInput())
	if err != nil {
		t.Fatalf("ListHistory() error = %v, want nil", err)
	}
	if !result.HasMore {
		t.Fatal("HasMore = false, want true")
	}
	if len(result.Items) != len(messages) {
		t.Fatalf("len(Items) = %d, want %d", len(result.Items), len(messages))
	}
	wantSelf := []bool{true, false, false}
	for i, message := range messages {
		if !reflect.DeepEqual(result.Items[i].Message, message) {
			t.Fatalf("Items[%d].Message = %+v, want %+v", i, result.Items[i].Message, message)
		}
		if result.Items[i].IsSelf != wantSelf[i] {
			t.Fatalf("Items[%d].IsSelf = %v, want %v", i, result.Items[i].IsSelf, wantSelf[i])
		}
	}
	if f.histories.calls != 1 {
		t.Fatalf("ListHistory calls = %d, want 1", f.histories.calls)
	}
	wantQuery := imdomain.MessageHistoryQuery{
		AppID:          testAppID,
		ConversationID: testConversationID,
		Limit:          imdomain.DefaultHistoryLimit,
	}
	if !reflect.DeepEqual(f.histories.query, wantQuery) {
		t.Fatalf("ListHistory query = %+v, want %+v", f.histories.query, wantQuery)
	}
	if f.conversations.findConversationCalls != 1 ||
		f.conversations.findConversationAppID != testAppID ||
		f.conversations.findConversationID != testConversationID {
		t.Fatalf("FindConversation calls=%d app=%q conversation=%q",
			f.conversations.findConversationCalls, f.conversations.findConversationAppID, f.conversations.findConversationID)
	}
	if f.conversations.findMemberCalls != 1 ||
		f.conversations.findMemberAppID != testAppID ||
		f.conversations.findMemberConversationID != testConversationID ||
		f.conversations.findMemberParticipantID != testParticipantID {
		t.Fatalf("FindMember calls=%d app=%q conversation=%q participant=%q",
			f.conversations.findMemberCalls, f.conversations.findMemberAppID,
			f.conversations.findMemberConversationID, f.conversations.findMemberParticipantID)
	}
}

// Type: positive
func TestListHistory_PassesCursorsAndLimit(t *testing.T) {
	tests := []struct {
		name      string
		input     ListHistoryInput
		wantQuery imdomain.MessageHistoryQuery
	}{
		{
			name: "after seq with limit",
			input: func() ListHistoryInput {
				input := defaultListHistoryInput()
				input.AfterSeq = serviceTestInt64Ptr(7)
				input.Limit = 10
				return input
			}(),
			wantQuery: imdomain.MessageHistoryQuery{
				AppID:          testAppID,
				ConversationID: testConversationID,
				AfterSeq:       serviceTestInt64Ptr(7),
				Limit:          10,
			},
		},
		{
			name: "before seq with maximum limit",
			input: func() ListHistoryInput {
				input := defaultListHistoryInput()
				input.BeforeSeq = serviceTestInt64Ptr(20)
				input.Limit = imdomain.MaxHistoryLimit
				return input
			}(),
			wantQuery: imdomain.MessageHistoryQuery{
				AppID:          testAppID,
				ConversationID: testConversationID,
				BeforeSeq:      serviceTestInt64Ptr(20),
				Limit:          imdomain.MaxHistoryLimit,
			},
		},
		{
			name: "minimum limit without cursor",
			input: func() ListHistoryInput {
				input := defaultListHistoryInput()
				input.Limit = imdomain.MinHistoryLimit
				return input
			}(),
			wantQuery: imdomain.MessageHistoryQuery{
				AppID:          testAppID,
				ConversationID: testConversationID,
				Limit:          imdomain.MinHistoryLimit,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMessageHistoryServiceFixture(t)

			result, err := f.service.ListHistory(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("ListHistory() error = %v, want nil", err)
			}
			if result.Items == nil || len(result.Items) != 0 {
				t.Fatalf("Items = %#v, want non-nil empty slice", result.Items)
			}
			if result.HasMore {
				t.Fatal("HasMore = true, want false")
			}
			if f.histories.calls != 1 || !reflect.DeepEqual(f.histories.query, tt.wantQuery) {
				t.Fatalf("ListHistory calls=%d query=%+v, want 1/%+v", f.histories.calls, f.histories.query, tt.wantQuery)
			}
			if f.conversations.findConversationCalls != 1 || f.conversations.findMemberCalls != 1 {
				t.Fatalf("visibility calls find=%d member=%d, want 1/1",
					f.conversations.findConversationCalls, f.conversations.findMemberCalls)
			}
		})
	}
}

// Type: negative
func TestListHistory_RejectsInvalidCursorsAndLimit(t *testing.T) {
	base := defaultListHistoryInput()
	tests := []struct {
		name  string
		input ListHistoryInput
	}{
		{
			name: "both cursors set",
			input: func() ListHistoryInput {
				input := base
				input.AfterSeq = serviceTestInt64Ptr(1)
				input.BeforeSeq = serviceTestInt64Ptr(2)
				return input
			}(),
		},
		{
			name: "zero after seq",
			input: func() ListHistoryInput {
				input := base
				input.AfterSeq = serviceTestInt64Ptr(0)
				return input
			}(),
		},
		{
			name: "negative after seq",
			input: func() ListHistoryInput {
				input := base
				input.AfterSeq = serviceTestInt64Ptr(-1)
				return input
			}(),
		},
		{
			name: "zero before seq",
			input: func() ListHistoryInput {
				input := base
				input.BeforeSeq = serviceTestInt64Ptr(0)
				return input
			}(),
		},
		{
			name: "negative before seq",
			input: func() ListHistoryInput {
				input := base
				input.BeforeSeq = serviceTestInt64Ptr(-1)
				return input
			}(),
		},
		{
			name: "negative limit",
			input: func() ListHistoryInput {
				input := base
				input.Limit = -1
				return input
			}(),
		},
		{
			name: "limit above maximum",
			input: func() ListHistoryInput {
				input := base
				input.Limit = imdomain.MaxHistoryLimit + 1
				return input
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMessageHistoryServiceFixture(t)

			result, err := f.service.ListHistory(context.Background(), tt.input)
			if !errors.Is(err, imdomain.ErrInvalidRequest) {
				t.Fatalf("error = %v, want ErrInvalidRequest", err)
			}
			if !reflect.DeepEqual(result, ListHistoryResult{}) {
				t.Fatalf("result = %+v, want zero result", result)
			}
			if f.conversations.findConversationCalls != 0 ||
				f.conversations.findMemberCalls != 0 ||
				f.histories.calls != 0 {
				t.Fatalf("unexpected calls find=%d member=%d history=%d, want 0/0/0",
					f.conversations.findConversationCalls, f.conversations.findMemberCalls, f.histories.calls)
			}
		})
	}
}

// Type: negative
func TestListHistory_FoldsHiddenConversationsToNotFound(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(*fakeConversationQueryReader)
		wantMemberCalls  int
		wantHistoryCalls int
	}{
		{
			name: "missing conversation",
			setup: func(q *fakeConversationQueryReader) {
				q.findConversationFound = false
			},
			wantMemberCalls:  0,
			wantHistoryCalls: 0,
		},
		{
			name: "archived conversation",
			setup: func(q *fakeConversationQueryReader) {
				q.findConversationResult.Status = imdomain.ConversationStatusArchived
			},
			wantMemberCalls:  0,
			wantHistoryCalls: 0,
		},
		{
			name: "non member",
			setup: func(q *fakeConversationQueryReader) {
				q.findMemberFound = false
			},
			wantMemberCalls:  1,
			wantHistoryCalls: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMessageHistoryServiceFixture(t)
			tt.setup(f.conversations)

			result, err := f.service.ListHistory(context.Background(), defaultListHistoryInput())
			if !errors.Is(err, imdomain.ErrNotFound) {
				t.Fatalf("error = %v, want ErrNotFound", err)
			}
			if !reflect.DeepEqual(result, ListHistoryResult{}) {
				t.Fatalf("result = %+v, want zero result", result)
			}
			if f.conversations.findConversationCalls != 1 ||
				f.conversations.findMemberCalls != tt.wantMemberCalls ||
				f.histories.calls != tt.wantHistoryCalls {
				t.Fatalf("calls find=%d member=%d history=%d, want 1/%d/%d",
					f.conversations.findConversationCalls, f.conversations.findMemberCalls, f.histories.calls,
					tt.wantMemberCalls, tt.wantHistoryCalls)
			}
		})
	}
}

// Type: exception
func TestListHistory_PropagatesPortErrors(t *testing.T) {
	sentinel := errors.New("port failed")
	tests := []struct {
		name             string
		setup            func(*messageHistoryServiceFixture)
		wantMemberCalls  int
		wantHistoryCalls int
	}{
		{
			name: "find conversation error",
			setup: func(f *messageHistoryServiceFixture) {
				f.conversations.findConversationErr = sentinel
			},
			wantMemberCalls:  0,
			wantHistoryCalls: 0,
		},
		{
			name: "find member error",
			setup: func(f *messageHistoryServiceFixture) {
				f.conversations.findMemberErr = sentinel
			},
			wantMemberCalls:  1,
			wantHistoryCalls: 0,
		},
		{
			name: "list history error",
			setup: func(f *messageHistoryServiceFixture) {
				f.histories.err = sentinel
			},
			wantMemberCalls:  1,
			wantHistoryCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMessageHistoryServiceFixture(t)
			tt.setup(f)

			result, err := f.service.ListHistory(context.Background(), defaultListHistoryInput())
			if !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want %v", err, sentinel)
			}
			if !reflect.DeepEqual(result, ListHistoryResult{}) {
				t.Fatalf("result = %+v, want zero result", result)
			}
			if f.conversations.findMemberCalls != tt.wantMemberCalls ||
				f.histories.calls != tt.wantHistoryCalls {
				t.Fatalf("calls member=%d history=%d, want %d/%d",
					f.conversations.findMemberCalls, f.histories.calls,
					tt.wantMemberCalls, tt.wantHistoryCalls)
			}
		})
	}
}
