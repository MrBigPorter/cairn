package integration_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imrepo "github.com/MrBigPorter/cairn/go/internal/modules/im/repository"
)

type imConversationFixture struct {
	ID          string
	AppID       string
	Type        imdomain.ConversationType
	Status      imdomain.ConversationStatus
	CreatedBy   string
	Name        *string
	ExternalRef *imdomain.ExternalReference
	DirectA     *string
	DirectB     *string
	CreatedAt   time.Time
}

func newTestUUID(t *testing.T, pool *integrationDB) string {
	t.Helper()
	return queryID(t, pool, `SELECT gen_random_uuid()::text`)
}

func insertIMConversationFixture(t *testing.T, pool *integrationDB, fixture imConversationFixture) {
	t.Helper()
	var name, refType, refID, directA, directB any
	if fixture.Name != nil {
		name = *fixture.Name
	}
	if fixture.ExternalRef != nil {
		refType = fixture.ExternalRef.Type
		refID = fixture.ExternalRef.ID
	}
	if fixture.DirectA != nil {
		directA = *fixture.DirectA
	}
	if fixture.DirectB != nil {
		directB = *fixture.DirectB
	}
	status := fixture.Status
	if status == "" {
		status = imdomain.ConversationStatusActive
	}
	execSQL(t, pool, `INSERT INTO conversations
		(id, app_id, type, status, name, external_ref_type, external_ref_id,
		 direct_a_participant_id, direct_b_participant_id, created_by_participant_id,
		 created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8::uuid, $9::uuid, $10::uuid, $11, $11)`,
		fixture.ID, fixture.AppID, string(fixture.Type), string(status), name, refType, refID,
		directA, directB, fixture.CreatedBy, fixture.CreatedAt)
}

func insertIMConversationMemberFixture(
	t *testing.T,
	pool *integrationDB,
	appID, conversationID, participantID string,
	role imdomain.MemberRole,
	joinedAt time.Time,
	mutedUntil *time.Time,
) {
	t.Helper()
	var muted any
	if mutedUntil != nil {
		muted = *mutedUntil
	}
	execSQL(t, pool, `INSERT INTO conversation_members
		(conversation_id, participant_id, app_id, role, muted_until, joined_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6)`,
		conversationID, participantID, appID, string(role), muted, joinedAt)
}

func insertIMConversationSequenceFixture(
	t *testing.T,
	pool *integrationDB,
	appID, conversationID string,
	lastSeq int64,
	lastActivityAt time.Time,
) {
	t.Helper()
	execSQL(t, pool, `INSERT INTO conversation_sequences
		(conversation_id, app_id, last_seq, last_activity_at)
		VALUES ($1::uuid, $2::uuid, $3, $4)`,
		conversationID, appID, lastSeq, lastActivityAt)
}

func insertIMMessageFixture(
	t *testing.T,
	pool *integrationDB,
	messageID, appID, conversationID string,
	seq int64,
	senderParticipantID *string,
	messageType imdomain.MessageType,
	content string,
	createdAt time.Time,
) {
	t.Helper()
	var sender any
	if senderParticipantID != nil {
		sender = *senderParticipantID
	}
	execSQL(t, pool, `INSERT INTO messages
		(id, app_id, conversation_id, seq, sender_participant_id, type, content, meta, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::uuid, $6, $7, '{}'::jsonb, $8)`,
		messageID, appID, conversationID, seq, sender, string(messageType), content, createdAt)
}

func TestConversationQueryRepository_FindConversationMemberAndMembers(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	appID, actors := createMessagingActors(t, pool, "im-query-find", 2)

	firstID, secondID := actors[0].ParticipantID, actors[1].ParticipantID
	if firstID > secondID {
		firstID, secondID = secondID, firstID
	}
	conversationID := newTestUUID(t, pool)
	createdAt := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	joinedAt := createdAt.Add(time.Minute)
	mutedUntil := createdAt.Add(2 * time.Hour)

	insertIMConversationFixture(t, pool, imConversationFixture{
		ID: conversationID, AppID: appID, Type: imdomain.ConversationTypeDirect,
		CreatedBy: actors[0].ParticipantID, DirectA: &firstID, DirectB: &secondID,
		CreatedAt: createdAt,
	})
	insertIMConversationMemberFixture(t, pool, appID, conversationID, actors[0].ParticipantID,
		imdomain.MemberRoleMember, joinedAt, &mutedUntil)
	insertIMConversationMemberFixture(t, pool, appID, conversationID, actors[1].ParticipantID,
		imdomain.MemberRoleMember, joinedAt, nil)
	insertIMConversationSequenceFixture(t, pool, appID, conversationID, 0, createdAt)

	repo := imrepo.NewConversationQueryRepository(pool.gorm)

	conversation, found, err := repo.FindConversation(ctx, appID, conversationID)
	if err != nil {
		t.Fatalf("FindConversation() error = %v", err)
	}
	if !found {
		t.Fatal("FindConversation() found = false, want true")
	}
	if conversation.ID != conversationID || conversation.AppID != appID {
		t.Fatalf("FindConversation() ids = %s/%s, want %s/%s",
			conversation.ID, conversation.AppID, conversationID, appID)
	}
	if conversation.Type != imdomain.ConversationTypeDirect || !conversation.Active() {
		t.Fatalf("FindConversation() type/status = %s/%s, want DIRECT/ACTIVE",
			conversation.Type, conversation.Status)
	}
	if conversation.Name != nil || conversation.ExternalRef != nil {
		t.Fatalf("FindConversation() name/ref = %v/%v, want nil/nil", conversation.Name, conversation.ExternalRef)
	}
	if conversation.DirectAParticipantID == nil || *conversation.DirectAParticipantID != firstID ||
		conversation.DirectBParticipantID == nil || *conversation.DirectBParticipantID != secondID {
		t.Fatalf("FindConversation() direct pair = %v/%v, want %s/%s",
			conversation.DirectAParticipantID, conversation.DirectBParticipantID, firstID, secondID)
	}
	if conversation.CreatedByParticipantID != actors[0].ParticipantID {
		t.Fatalf("created_by = %s, want %s", conversation.CreatedByParticipantID, actors[0].ParticipantID)
	}
	if !conversation.CreatedAt.Equal(createdAt) || !conversation.UpdatedAt.Equal(createdAt) {
		t.Fatalf("timestamps = %s/%s, want %s", conversation.CreatedAt, conversation.UpdatedAt, createdAt)
	}

	member, found, err := repo.FindMember(ctx, appID, conversationID, actors[0].ParticipantID)
	if err != nil {
		t.Fatalf("FindMember() error = %v", err)
	}
	if !found {
		t.Fatal("FindMember() found = false, want true")
	}
	if member.Role != imdomain.MemberRoleMember || member.MutedUntil == nil || !member.MutedUntil.Equal(mutedUntil) {
		t.Fatalf("FindMember() role/muted = %s/%v, want MEMBER/%s", member.Role, member.MutedUntil, mutedUntil)
	}
	if !member.MutedAt(mutedUntil.Add(-time.Nanosecond)) || member.MutedAt(mutedUntil) {
		t.Fatal("FindMember() mute boundary behavior is incorrect")
	}

	members, err := repo.ListConversationMembers(ctx, appID, conversationID)
	if err != nil {
		t.Fatalf("ListConversationMembers() error = %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("ListConversationMembers() len = %d, want 2", len(members))
	}
	wantOrder := []string{actors[0].ParticipantID, actors[1].ParticipantID}
	sort.Strings(wantOrder)
	if members[0].ParticipantID != wantOrder[0] || members[1].ParticipantID != wantOrder[1] {
		t.Fatalf("ListConversationMembers() order = %s,%s, want %s,%s",
			members[0].ParticipantID, members[1].ParticipantID, wantOrder[0], wantOrder[1])
	}

	_, found, err = repo.FindConversation(ctx, actors[1].ParticipantID, conversationID)
	if err != nil || found {
		t.Fatalf("FindConversation() wrong app = found:%v err:%v, want false/nil", found, err)
	}
	_, found, err = repo.FindMember(ctx, appID, conversationID, actors[1].ParticipantID)
	if err != nil || !found {
		t.Fatalf("FindMember() other member = found:%v err:%v, want true/nil", found, err)
	}
}

func TestConversationQueryRepository_ListConversationsKeysetAndLastMessages(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	appID, actors := createMessagingActors(t, pool, "im-query-list", 2)
	otherAppID, otherActors := createMessagingActors(t, pool, "im-query-list-other", 1)

	base := time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC)
	createConversation := func(label string, activity time.Time, lastSeq int64, memberID string,
		status imdomain.ConversationStatus) string {
		conversationID := newTestUUID(t, pool)
		insertIMConversationFixture(t, pool, imConversationFixture{
			ID: conversationID, AppID: appID, Type: imdomain.ConversationTypeGroup,
			Status: status, CreatedBy: actors[0].ParticipantID, CreatedAt: base,
		})
		insertIMConversationMemberFixture(t, pool, appID, conversationID, memberID,
			imdomain.MemberRoleOwner, base, nil)
		insertIMConversationSequenceFixture(t, pool, appID, conversationID, lastSeq, activity)
		_ = label
		return conversationID
	}

	conversationOld := createConversation("old", base.Add(1*time.Minute), 1, actors[0].ParticipantID,
		imdomain.ConversationStatusActive)
	conversationMid := createConversation("mid", base.Add(2*time.Minute), 2, actors[0].ParticipantID,
		imdomain.ConversationStatusActive)
	conversationTieA := createConversation("tie-a", base.Add(3*time.Minute), 0, actors[0].ParticipantID,
		imdomain.ConversationStatusActive)
	conversationTieB := createConversation("tie-b", base.Add(3*time.Minute), 0, actors[0].ParticipantID,
		imdomain.ConversationStatusActive)
	conversationOther := createConversation("other", base.Add(4*time.Minute), 0, actors[1].ParticipantID,
		imdomain.ConversationStatusActive)
	conversationArchived := createConversation("archived", base.Add(5*time.Minute), 0, actors[0].ParticipantID,
		imdomain.ConversationStatusArchived)

	oldMessageID := newTestUUID(t, pool)
	insertIMMessageFixture(t, pool, oldMessageID, appID, conversationOld, 1, &actors[0].ParticipantID,
		imdomain.MessageTypeText, "old", base.Add(1*time.Minute))
	insertIMMessageFixture(t, pool, newTestUUID(t, pool), appID, conversationMid, 1, &actors[0].ParticipantID,
		imdomain.MessageTypeText, "mid-1", base.Add(2*time.Minute))
	midMessageID := newTestUUID(t, pool)
	insertIMMessageFixture(t, pool, midMessageID, appID, conversationMid, 2, &actors[0].ParticipantID,
		imdomain.MessageTypeText, "mid-2", base.Add(2*time.Minute))
	insertIMMessageFixture(t, pool, newTestUUID(t, pool), appID, conversationOther, 1, &actors[1].ParticipantID,
		imdomain.MessageTypeText, "other", base.Add(4*time.Minute))

	repo := imrepo.NewConversationQueryRepository(pool.gorm)

	firstPage, err := repo.ListConversations(ctx, imdomain.ConversationListQuery{
		AppID: appID, ParticipantID: actors[0].ParticipantID, Limit: 2,
	})
	if err != nil {
		t.Fatalf("ListConversations() first page error = %v", err)
	}
	if !firstPage.HasMore || len(firstPage.Items) != 2 {
		t.Fatalf("ListConversations() first page len/hasMore = %d/%v, want 2/true",
			len(firstPage.Items), firstPage.HasMore)
	}
	tieOrder := []string{conversationTieA, conversationTieB}
	if tieOrder[0] < tieOrder[1] {
		tieOrder[0], tieOrder[1] = tieOrder[1], tieOrder[0]
	}
	if firstPage.Items[0].Conversation.ID != tieOrder[0] || firstPage.Items[1].Conversation.ID != tieOrder[1] {
		t.Fatalf("ListConversations() tie order = %s,%s, want %s,%s",
			firstPage.Items[0].Conversation.ID, firstPage.Items[1].Conversation.ID, tieOrder[0], tieOrder[1])
	}
	for _, item := range firstPage.Items {
		if item.LastSeq != 0 || !item.LastActivityAt.Equal(base.Add(3*time.Minute)) {
			t.Fatalf("ListConversations() tie item seq/activity = %d/%s, want 0/%s",
				item.LastSeq, item.LastActivityAt, base.Add(3*time.Minute))
		}
	}

	last := firstPage.Items[len(firstPage.Items)-1]
	cursorActivity := last.LastActivityAt
	secondPage, err := repo.ListConversations(ctx, imdomain.ConversationListQuery{
		AppID: appID, ParticipantID: actors[0].ParticipantID,
		BeforeActivityAt: &cursorActivity, BeforeConversationID: last.Conversation.ID, Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListConversations() second page error = %v", err)
	}
	if secondPage.HasMore || len(secondPage.Items) != 2 {
		t.Fatalf("ListConversations() second page len/hasMore = %d/%v, want 2/false",
			len(secondPage.Items), secondPage.HasMore)
	}
	if secondPage.Items[0].Conversation.ID != conversationMid || secondPage.Items[0].LastSeq != 2 {
		t.Fatalf("ListConversations() second page[0] = %s/%d, want %s/2",
			secondPage.Items[0].Conversation.ID, secondPage.Items[0].LastSeq, conversationMid)
	}
	if secondPage.Items[1].Conversation.ID != conversationOld || secondPage.Items[1].LastSeq != 1 {
		t.Fatalf("ListConversations() second page[1] = %s/%d, want %s/1",
			secondPage.Items[1].Conversation.ID, secondPage.Items[1].LastSeq, conversationOld)
	}
	for _, item := range append(firstPage.Items, secondPage.Items...) {
		if item.Conversation.ID == conversationOther || item.Conversation.ID == conversationArchived {
			t.Fatalf("ListConversations() leaked %s", item.Conversation.ID)
		}
	}

	lastMessages, err := repo.FindLastMessages(ctx, appID, []imdomain.LastMessageRef{
		{ConversationID: conversationOld, Seq: 1},
		{ConversationID: conversationMid, Seq: 2},
	})
	if err != nil {
		t.Fatalf("FindLastMessages() error = %v", err)
	}
	if len(lastMessages) != 2 || lastMessages[conversationOld].ID != oldMessageID ||
		lastMessages[conversationMid].ID != midMessageID {
		t.Fatalf("FindLastMessages() = %#v, want old=%s mid=%s",
			lastMessages, oldMessageID, midMessageID)
	}
	if string(lastMessages[conversationMid].Meta) != "{}" {
		t.Fatalf("FindLastMessages() meta = %q, want {}", lastMessages[conversationMid].Meta)
	}

	crossApp, err := repo.FindLastMessages(ctx, otherAppID, []imdomain.LastMessageRef{
		{ConversationID: conversationOld, Seq: 1},
	})
	if err != nil || len(crossApp) != 0 {
		t.Fatalf("FindLastMessages() cross-app = len:%d err:%v, want 0/nil", len(crossApp), err)
	}
	_ = otherActors

	_, err = repo.ListConversations(ctx, imdomain.ConversationListQuery{
		AppID: appID, ParticipantID: actors[0].ParticipantID, Limit: 0,
	})
	if !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("ListConversations() limit=0 error = %v, want ErrInvalidRequest", err)
	}
	_, err = repo.ListConversations(ctx, imdomain.ConversationListQuery{
		AppID: appID, ParticipantID: actors[0].ParticipantID,
		BeforeActivityAt: &cursorActivity, Limit: 10,
	})
	if !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("ListConversations() partial cursor error = %v, want ErrInvalidRequest", err)
	}
}

func TestMessageHistoryRepository_ListHistoryPagination(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	appID, actors := createMessagingActors(t, pool, "im-history-list", 1)
	conversationID := newTestUUID(t, pool)
	base := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)

	insertIMConversationFixture(t, pool, imConversationFixture{
		ID: conversationID, AppID: appID, Type: imdomain.ConversationTypeGroup,
		CreatedBy: actors[0].ParticipantID, CreatedAt: base,
	})
	insertIMConversationMemberFixture(t, pool, appID, conversationID, actors[0].ParticipantID,
		imdomain.MemberRoleOwner, base, nil)
	insertIMConversationSequenceFixture(t, pool, appID, conversationID, 5, base)

	messageIDs := make(map[int64]string, 5)
	for seq := int64(1); seq <= 5; seq++ {
		messageID := newTestUUID(t, pool)
		messageIDs[seq] = messageID
		insertIMMessageFixture(t, pool, messageID, appID, conversationID, seq, &actors[0].ParticipantID,
			imdomain.MessageTypeText, fmt.Sprintf("m%d", seq), base.Add(time.Duration(seq)*time.Minute))
	}

	otherConversationID := newTestUUID(t, pool)
	insertIMConversationFixture(t, pool, imConversationFixture{
		ID: otherConversationID, AppID: appID, Type: imdomain.ConversationTypeGroup,
		CreatedBy: actors[0].ParticipantID, CreatedAt: base,
	})
	insertIMConversationMemberFixture(t, pool, appID, otherConversationID, actors[0].ParticipantID,
		imdomain.MemberRoleOwner, base, nil)
	insertIMConversationSequenceFixture(t, pool, appID, otherConversationID, 1, base)
	insertIMMessageFixture(t, pool, newTestUUID(t, pool), appID, otherConversationID, 1, &actors[0].ParticipantID,
		imdomain.MessageTypeText, "other", base)

	repo := imrepo.NewMessageHistoryRepository(pool.gorm)

	seqAfter := func(seq int64) *int64 { return &seq }
	cases := []struct {
		name     string
		query    imdomain.MessageHistoryQuery
		wantSeqs []int64
		wantMore bool
	}{
		{
			name: "no cursor returns latest ascending",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, Limit: 2,
			},
			wantSeqs: []int64{4, 5}, wantMore: true,
		},
		{
			name: "no cursor exact limit has no more",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, Limit: 5,
			},
			wantSeqs: []int64{1, 2, 3, 4, 5}, wantMore: false,
		},
		{
			name: "after_seq returns following ascending",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, AfterSeq: seqAfter(2), Limit: 2,
			},
			wantSeqs: []int64{3, 4}, wantMore: true,
		},
		{
			name: "after_seq reaches end",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, AfterSeq: seqAfter(2), Limit: 3,
			},
			wantSeqs: []int64{3, 4, 5}, wantMore: false,
		},
		{
			name: "before_seq returns nearest older ascending",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, BeforeSeq: seqAfter(5), Limit: 2,
			},
			wantSeqs: []int64{3, 4}, wantMore: true,
		},
		{
			name: "before_seq exact boundary",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, BeforeSeq: seqAfter(3), Limit: 2,
			},
			wantSeqs: []int64{1, 2}, wantMore: false,
		},
		{
			name: "before_seq 1 is empty",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, BeforeSeq: seqAfter(1), Limit: 2,
			},
			wantSeqs: nil, wantMore: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := repo.ListHistory(ctx, tc.query)
			if err != nil {
				t.Fatalf("ListHistory() error = %v", err)
			}
			if page.HasMore != tc.wantMore {
				t.Fatalf("ListHistory() hasMore = %v, want %v", page.HasMore, tc.wantMore)
			}
			if len(page.Messages) != len(tc.wantSeqs) {
				t.Fatalf("ListHistory() len = %d, want %d", len(page.Messages), len(tc.wantSeqs))
			}
			for i, wantSeq := range tc.wantSeqs {
				got := page.Messages[i]
				if got.Seq != wantSeq {
					t.Fatalf("ListHistory() seq[%d] = %d, want %d", i, got.Seq, wantSeq)
				}
				if got.ID != messageIDs[wantSeq] || got.Content != fmt.Sprintf("m%d", wantSeq) {
					t.Fatalf("ListHistory() item[%d] = %s/%q, want %s/m%d",
						i, got.ID, got.Content, messageIDs[wantSeq], wantSeq)
				}
				if got.SenderParticipantID == nil || *got.SenderParticipantID != actors[0].ParticipantID {
					t.Fatalf("ListHistory() item[%d] sender = %v", i, got.SenderParticipantID)
				}
				if wantCreatedAt := base.Add(time.Duration(wantSeq) * time.Minute); !got.CreatedAt.Equal(wantCreatedAt) {
					t.Fatalf("ListHistory() item[%d] createdAt = %s, want %s", i, got.CreatedAt, wantCreatedAt)
				}
			}
		})
	}

	invalidCases := []struct {
		name  string
		query imdomain.MessageHistoryQuery
	}{
		{
			name: "both cursors",
			query: imdomain.MessageHistoryQuery{
				AppID: appID, ConversationID: conversationID, AfterSeq: seqAfter(1), BeforeSeq: seqAfter(5), Limit: 2,
			},
		},
		{
			name:  "zero limit",
			query: imdomain.MessageHistoryQuery{AppID: appID, ConversationID: conversationID, Limit: 0},
		},
		{
			name:  "limit above max",
			query: imdomain.MessageHistoryQuery{AppID: appID, ConversationID: conversationID, Limit: imdomain.MaxHistoryLimit + 1},
		},
		{
			name:  "zero after_seq",
			query: imdomain.MessageHistoryQuery{AppID: appID, ConversationID: conversationID, AfterSeq: seqAfter(0), Limit: 2},
		},
		{
			name:  "negative before_seq",
			query: imdomain.MessageHistoryQuery{AppID: appID, ConversationID: conversationID, BeforeSeq: seqAfter(-1), Limit: 2},
		},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := repo.ListHistory(ctx, tc.query)
			if !errors.Is(err, imdomain.ErrInvalidRequest) {
				t.Fatalf("ListHistory() error = %v, want ErrInvalidRequest", err)
			}
		})
	}
}

func TestConversationCreationRepository_CreateConversation(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	appID, actors := createMessagingActors(t, pool, "im-create-general", 3)
	otherAppID, otherActors := createMessagingActors(t, pool, "im-create-general-other", 1)
	disabledActor := actors[2]
	execSQL(t, pool, `UPDATE participants SET status = 'DISABLED' WHERE id = $1::uuid`, disabledActor.ParticipantID)

	transactor := imrepo.NewTransactor(pool.gorm)
	repo := imrepo.NewConversationCreationRepository(pool.gorm)
	createdAt := time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC)

	runCreate := func(input imdomain.ConversationCreate) (imdomain.Conversation, error) {
		var result imdomain.Conversation
		err := transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
			var createErr error
			result, createErr = repo.CreateConversation(txCtx, input)
			return createErr
		})
		return result, err
	}

	t.Run("group creation deduplicates members and assigns owner", func(t *testing.T) {
		name := "Team Chat"
		input := imdomain.ConversationCreate{
			ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
			Name: &name, CreatedByParticipantID: actors[0].ParticipantID,
			MemberParticipantIDs: []string{actors[1].ParticipantID, actors[0].ParticipantID, actors[1].ParticipantID},
			CreatedAt:            createdAt,
		}
		conversation, err := runCreate(input)
		if err != nil {
			t.Fatalf("CreateConversation() error = %v", err)
		}
		if conversation.ID != input.ID || conversation.AppID != appID ||
			conversation.Type != imdomain.ConversationTypeGroup || !conversation.Active() ||
			conversation.Name == nil || *conversation.Name != name ||
			conversation.CreatedByParticipantID != actors[0].ParticipantID {
			t.Fatalf("CreateConversation() = %#v", conversation)
		}
		if !conversation.CreatedAt.Equal(createdAt) || !conversation.UpdatedAt.Equal(createdAt) {
			t.Fatalf("CreateConversation() timestamps = %s/%s, want %s",
				conversation.CreatedAt, conversation.UpdatedAt, createdAt)
		}

		var memberCount int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM conversation_members
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, appID, input.ID).Scan(&memberCount); err != nil {
			t.Fatalf("count members: %v", err)
		}
		if memberCount != 2 {
			t.Fatalf("member count = %d, want 2", memberCount)
		}
		roleByParticipant := map[string]string{}
		rows, err := pool.gorm.WithContext(ctx).Raw(`SELECT participant_id::text, role FROM conversation_members
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, appID, input.ID).Rows()
		if err != nil {
			t.Fatalf("query members: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var participantID, role string
			if err := rows.Scan(&participantID, &role); err != nil {
				t.Fatalf("scan member: %v", err)
			}
			roleByParticipant[participantID] = role
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rows error: %v", err)
		}
		if roleByParticipant[actors[0].ParticipantID] != string(imdomain.MemberRoleOwner) ||
			roleByParticipant[actors[1].ParticipantID] != string(imdomain.MemberRoleMember) {
			t.Fatalf("roles = %#v, want owner=%s member=%s",
				roleByParticipant, actors[0].ParticipantID, actors[1].ParticipantID)
		}

		var lastSeq int64
		var lastActivity time.Time
		if err := pool.QueryRow(ctx, `SELECT last_seq, last_activity_at FROM conversation_sequences
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, appID, input.ID).
			Scan(&lastSeq, &lastActivity); err != nil {
			t.Fatalf("query sequence: %v", err)
		}
		if lastSeq != 0 || !lastActivity.Equal(createdAt) {
			t.Fatalf("sequence = %d/%s, want 0/%s", lastSeq, lastActivity, createdAt)
		}
	})

	t.Run("support creation gives all members MEMBER role", func(t *testing.T) {
		input := imdomain.ConversationCreate{
			ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeSupport,
			CreatedByParticipantID: actors[0].ParticipantID,
			MemberParticipantIDs:   []string{actors[1].ParticipantID},
			CreatedAt:              createdAt,
		}
		conversation, err := runCreate(input)
		if err != nil {
			t.Fatalf("CreateConversation() error = %v", err)
		}
		if conversation.Type != imdomain.ConversationTypeSupport {
			t.Fatalf("type = %s, want SUPPORT", conversation.Type)
		}
		var nonMember int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM conversation_members
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid AND role <> 'MEMBER'`,
			appID, input.ID).Scan(&nonMember); err != nil {
			t.Fatalf("count non-members: %v", err)
		}
		if nonMember != 0 {
			t.Fatalf("non-MEMBER count = %d, want 0", nonMember)
		}
	})

	t.Run("business creation stores external reference", func(t *testing.T) {
		ref := &imdomain.ExternalReference{Type: "ticket", ID: "T-100"}
		input := imdomain.ConversationCreate{
			ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeBusiness,
			ExternalRef: ref, CreatedByParticipantID: actors[0].ParticipantID,
			MemberParticipantIDs: []string{actors[1].ParticipantID},
			CreatedAt:            createdAt,
		}
		conversation, err := runCreate(input)
		if err != nil {
			t.Fatalf("CreateConversation() error = %v", err)
		}
		if conversation.ExternalRef == nil || conversation.ExternalRef.Type != ref.Type ||
			conversation.ExternalRef.ID != ref.ID {
			t.Fatalf("ExternalRef = %#v, want %#v", conversation.ExternalRef, ref)
		}
	})

	validUUID := func(n int) string {
		return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
	}
	longMembers := make([]string, 0, imdomain.MaxInitialMembers+1)
	for i := 0; i < imdomain.MaxInitialMembers+1; i++ {
		longMembers = append(longMembers, validUUID(i+1))
	}
	ownerOverflowMembers := make([]string, 0, imdomain.MaxInitialMembers)
	for i := 0; i < imdomain.MaxInitialMembers; i++ {
		ownerOverflowMembers = append(ownerOverflowMembers, validUUID(i+1))
	}
	invalidCases := []struct {
		name  string
		input imdomain.ConversationCreate
	}{
		{
			name: "direct is not general creation",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeDirect,
				CreatedByParticipantID: actors[0].ParticipantID, CreatedAt: createdAt,
			},
		},
		{
			name: "non business with external reference",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
				ExternalRef:            &imdomain.ExternalReference{Type: "ticket", ID: "T-1"},
				CreatedByParticipantID: actors[0].ParticipantID, CreatedAt: createdAt,
			},
		},
		{
			name: "business without external reference",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeBusiness,
				CreatedByParticipantID: actors[0].ParticipantID, CreatedAt: createdAt,
			},
		},
		{
			name: "invalid name",
			input: func() imdomain.ConversationCreate {
				invalid := " bad"
				return imdomain.ConversationCreate{
					ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
					Name: &invalid, CreatedByParticipantID: actors[0].ParticipantID, CreatedAt: createdAt,
				}
			}(),
		},
		{
			name: "too many initial members",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
				CreatedByParticipantID: actors[0].ParticipantID, MemberParticipantIDs: longMembers,
				CreatedAt: createdAt,
			},
		},
		{
			name: "owner pushes members over limit",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
				CreatedByParticipantID: actors[0].ParticipantID, MemberParticipantIDs: ownerOverflowMembers,
				CreatedAt: createdAt,
			},
		},
		{
			name: "disabled participant",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
				CreatedByParticipantID: actors[0].ParticipantID,
				MemberParticipantIDs:   []string{disabledActor.ParticipantID},
				CreatedAt:              createdAt,
			},
		},
		{
			name: "cross app participant",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
				CreatedByParticipantID: actors[0].ParticipantID,
				MemberParticipantIDs:   []string{otherActors[0].ParticipantID},
				CreatedAt:              createdAt,
			},
		},
		{
			name: "unknown participant",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
				CreatedByParticipantID: actors[0].ParticipantID,
				MemberParticipantIDs:   []string{validUUID(999999999)},
				CreatedAt:              createdAt,
			},
		},
		{
			name: "invalid participant uuid",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
				CreatedByParticipantID: actors[0].ParticipantID,
				MemberParticipantIDs:   []string{"not-a-uuid"},
				CreatedAt:              createdAt,
			},
		},
		{
			name: "invalid app uuid",
			input: imdomain.ConversationCreate{
				ID: newTestUUID(t, pool), AppID: "not-a-uuid", Type: imdomain.ConversationTypeGroup,
				CreatedByParticipantID: actors[0].ParticipantID, CreatedAt: createdAt,
			},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			beforeConversations := imCountRows(t, pool, `SELECT count(*) FROM conversations WHERE app_id = $1::uuid`, appID)
			beforeMembers := imCountRows(t, pool, `SELECT count(*) FROM conversation_members WHERE app_id = $1::uuid`, appID)
			beforeSequences := imCountRows(t, pool, `SELECT count(*) FROM conversation_sequences WHERE app_id = $1::uuid`, appID)

			_, err := runCreate(tc.input)
			if !errors.Is(err, imdomain.ErrInvalidRequest) {
				t.Fatalf("CreateConversation() error = %v, want ErrInvalidRequest", err)
			}

			if got := imCountRows(t, pool, `SELECT count(*) FROM conversations WHERE app_id = $1::uuid`, appID); got != beforeConversations {
				t.Fatalf("conversation count = %d, want %d", got, beforeConversations)
			}
			if got := imCountRows(t, pool, `SELECT count(*) FROM conversation_members WHERE app_id = $1::uuid`, appID); got != beforeMembers {
				t.Fatalf("member count = %d, want %d", got, beforeMembers)
			}
			if got := imCountRows(t, pool, `SELECT count(*) FROM conversation_sequences WHERE app_id = $1::uuid`, appID); got != beforeSequences {
				t.Fatalf("sequence count = %d, want %d", got, beforeSequences)
			}
		})
	}
	t.Run("member insert failure rolls back conversation and owner", func(t *testing.T) {
		execSQL(t, pool, `CREATE FUNCTION reject_test_member_insert() RETURNS trigger
			LANGUAGE plpgsql AS $$
			BEGIN
				IF NEW.participant_id = '`+actors[1].ParticipantID+`'::uuid THEN
					RAISE EXCEPTION 'forced member insert failure';
				END IF;
				RETURN NEW;
			END
			$$`)
		execSQL(t, pool, `CREATE TRIGGER reject_test_member_insert_trigger
			BEFORE INSERT ON conversation_members
			FOR EACH ROW EXECUTE FUNCTION reject_test_member_insert()`)
		t.Cleanup(func() {
			_ = pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS reject_test_member_insert_trigger ON conversation_members`)
			_ = pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS reject_test_member_insert()`)
		})

		beforeConversations := imCountRows(t, pool, `SELECT count(*) FROM conversations WHERE app_id = $1::uuid`, appID)
		beforeMembers := imCountRows(t, pool, `SELECT count(*) FROM conversation_members WHERE app_id = $1::uuid`, appID)
		beforeSequences := imCountRows(t, pool, `SELECT count(*) FROM conversation_sequences WHERE app_id = $1::uuid`, appID)
		input := imdomain.ConversationCreate{
			ID: newTestUUID(t, pool), AppID: appID, Type: imdomain.ConversationTypeGroup,
			CreatedByParticipantID: actors[0].ParticipantID,
			MemberParticipantIDs:   []string{actors[1].ParticipantID},
			CreatedAt:              createdAt,
		}

		_, err := runCreate(input)
		if !errors.Is(err, imdomain.ErrServiceUnavailable) {
			t.Fatalf("CreateConversation() error = %v, want ErrServiceUnavailable", err)
		}
		if got := imCountRows(t, pool, `SELECT count(*) FROM conversations WHERE app_id = $1::uuid`, appID); got != beforeConversations {
			t.Fatalf("conversation count = %d, want %d", got, beforeConversations)
		}
		if got := imCountRows(t, pool, `SELECT count(*) FROM conversation_members WHERE app_id = $1::uuid`, appID); got != beforeMembers {
			t.Fatalf("member count = %d, want %d", got, beforeMembers)
		}
		if got := imCountRows(t, pool, `SELECT count(*) FROM conversation_sequences WHERE app_id = $1::uuid`, appID); got != beforeSequences {
			t.Fatalf("sequence count = %d, want %d", got, beforeSequences)
		}
	})
	_ = otherAppID
}

func imCountRows(t *testing.T, pool *integrationDB, query string, args ...any) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(t.Context(), query, args...).Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	return count
}
