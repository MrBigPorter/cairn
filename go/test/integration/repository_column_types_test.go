package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/modules/identity/repository"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imrepo "github.com/MrBigPorter/cairn/go/internal/modules/im/repository"
)

// Req: 接入平台、身份来源与主体模型; 平台访问令牌换发
// Type: positive
func TestRepositoryColumnTypes_IdentityRoundTripAndInvalidUUID(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	appID := insertTestApp(t, pool, "column-types")
	insertTestSource(t, pool, appID, "joymini", "user")
	upperAppID := strings.ToUpper(appID)

	identityRepo := identityrepo.NewIdentityRepository(pool.gorm)
	sourceRepo := identityrepo.NewAppIdentitySourceRepository(pool.gorm)
	apiKeyRepo := identityrepo.NewAPIKeyRepository(pool.gorm)
	provisioningRepo := identityrepo.NewProvisioningRepository(pool.gorm)

	app, found, err := identityRepo.FindAppByID(ctx, upperAppID)
	if err != nil || !found {
		t.Fatalf("FindAppByID(upper) = found:%v err:%v, want true/nil", found, err)
	}
	if app.ID != appID || app.Code != "column-types" {
		t.Fatalf("FindAppByID(upper) = %+v, want id=%s code=column-types", app, appID)
	}

	allowed, err := sourceRepo.Exists(ctx, upperAppID, "joymini", "user")
	if err != nil || !allowed {
		t.Fatalf("Exists(upper) = (%v, %v), want true/nil", allowed, err)
	}

	key, err := provisioningRepo.CreateAPIKey(ctx, identitydomain.APIKeyCreateInput{
		AppCode:   "column-types",
		Name:      "column-types-client",
		KeyPrefix: "coltype1",
		KeyHash:   bytes.Repeat([]byte{0x5a}, 32),
		Scopes:    []string{identitydomain.ScopeIM},
	})
	if err != nil {
		t.Fatalf("CreateAPIKey() error = %v", err)
	}
	if key.ID != strings.ToLower(key.ID) || key.AppID != appID {
		t.Fatalf("CreateAPIKey() ids = %s/%s, want lowercase id and app %s", key.ID, key.AppID, appID)
	}
	if len(key.Scopes) != 1 || key.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("CreateAPIKey() scopes = %v, want [%s]", key.Scopes, identitydomain.ScopeIM)
	}

	loadedKey, found, err := apiKeyRepo.FindByPrefix(ctx, key.KeyPrefix)
	if err != nil || !found {
		t.Fatalf("FindByPrefix() = found:%v err:%v, want true/nil", found, err)
	}
	if loadedKey.ID != key.ID || len(loadedKey.Scopes) != 1 ||
		loadedKey.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("FindByPrefix() = %+v, want id=%s scopes=[%s]",
			loadedKey, key.ID, identitydomain.ScopeIM)
	}
	usedAt := time.Date(2030, 5, 6, 7, 8, 9, 123456000, time.UTC)
	if err := apiKeyRepo.TouchLastUsedAt(ctx, strings.ToUpper(key.ID), usedAt); err != nil {
		t.Fatalf("TouchLastUsedAt(upper ID) error = %v", err)
	}
	refreshedKey, found, err := apiKeyRepo.FindByPrefix(ctx, key.KeyPrefix)
	if err != nil || !found {
		t.Fatalf("FindByPrefix() after touch = found:%v err:%v, want true/nil", found, err)
	}
	if refreshedKey.LastUsedAt == nil || !refreshedKey.LastUsedAt.Equal(usedAt) {
		t.Fatalf("last_used_at = %v, want %v", refreshedKey.LastUsedAt, usedAt)
	}

	account, _, err := identityRepo.EnsureAccountForExternalIdentity(ctx,
		identitydomain.ExternalIdentityInput{Provider: "joymini", Issuer: "user", Subject: "column-types-user"})
	if err != nil {
		t.Fatalf("EnsureAccountForExternalIdentity() error = %v", err)
	}
	accountReloaded, found, err := identityRepo.FindAccountByID(ctx, strings.ToUpper(account.ID))
	if err != nil || !found || accountReloaded.ID != account.ID {
		t.Fatalf("FindAccountByID(upper) = (%+v, %v, %v), want id=%s", accountReloaded, found, err, account.ID)
	}

	displayName := "Column Types User"
	avatarURL := "https://example.invalid/column-types.png"
	principal, err := identityRepo.EnsurePrincipal(ctx, identitydomain.PrincipalUpsert{
		AppID:         upperAppID,
		AccountID:     strings.ToUpper(account.ID),
		PrincipalType: identitydomain.PrincipalTypeHuman,
		Profile:       identitydomain.Profile{DisplayName: &displayName, AvatarURL: &avatarURL},
	})
	if err != nil {
		t.Fatalf("EnsurePrincipal() error = %v", err)
	}
	if principal.ID != strings.ToLower(principal.ID) || principal.AccountID == nil ||
		*principal.AccountID != account.ID || principal.DisplayName == nil ||
		*principal.DisplayName != displayName || principal.AvatarURL == nil ||
		*principal.AvatarURL != avatarURL {
		t.Fatalf("EnsurePrincipal() = %+v, want account/display/avatar mapped", principal)
	}
	reloadedPrincipal, found, err := identityRepo.FindPrincipalByID(ctx, upperAppID, strings.ToUpper(principal.ID))
	if err != nil || !found {
		t.Fatalf("FindPrincipalByID(upper) = found:%v err:%v, want true/nil", found, err)
	}
	if reloadedPrincipal.ID != principal.ID || reloadedPrincipal.AppID != appID ||
		reloadedPrincipal.AccountID == nil || *reloadedPrincipal.AccountID != account.ID ||
		reloadedPrincipal.DisplayName == nil || *reloadedPrincipal.DisplayName != displayName ||
		reloadedPrincipal.AvatarURL == nil || *reloadedPrincipal.AvatarURL != avatarURL {
		t.Fatalf("FindPrincipalByID(upper) = %+v, want matching nullable profile fields", reloadedPrincipal)
	}

	emptyAccount, _, err := identityRepo.EnsureAccountForExternalIdentity(ctx,
		identitydomain.ExternalIdentityInput{Provider: "joymini", Issuer: "user", Subject: "column-types-empty"})
	if err != nil {
		t.Fatalf("EnsureAccountForExternalIdentity(empty) error = %v", err)
	}
	empty := ""
	emptyPrincipal, err := identityRepo.EnsurePrincipal(ctx, identitydomain.PrincipalUpsert{
		AppID:         appID,
		AccountID:     emptyAccount.ID,
		PrincipalType: identitydomain.PrincipalTypeHuman,
		Profile:       identitydomain.Profile{DisplayName: &empty, AvatarURL: &empty},
	})
	if err != nil {
		t.Fatalf("EnsurePrincipal(empty profile) error = %v", err)
	}
	if emptyPrincipal.DisplayName != nil || emptyPrincipal.AvatarURL != nil {
		t.Fatalf("EnsurePrincipal(empty profile) = %+v, want nil display/avatar", emptyPrincipal)
	}
	reloadedEmpty, found, err := identityRepo.FindPrincipalByID(ctx, appID, emptyPrincipal.ID)
	if err != nil || !found {
		t.Fatalf("FindPrincipalByID(empty) = found:%v err:%v, want true/nil", found, err)
	}
	if reloadedEmpty.DisplayName != nil || reloadedEmpty.AvatarURL != nil {
		t.Fatalf("FindPrincipalByID(empty) = %+v, want nil display/avatar, not empty strings", reloadedEmpty)
	}

	servicePrincipalID := queryID(t, pool, `INSERT INTO principals (app_id, principal_type)
		VALUES ($1::uuid, 'SERVICE') RETURNING id::text`, appID)
	servicePrincipal, found, err := identityRepo.FindPrincipalByID(ctx, upperAppID, strings.ToUpper(servicePrincipalID))
	if err != nil || !found {
		t.Fatalf("FindPrincipalByID(service) = found:%v err:%v, want true/nil", found, err)
	}
	if servicePrincipal.ID != servicePrincipalID || servicePrincipal.AccountID != nil ||
		servicePrincipal.DisplayName != nil || servicePrincipal.AvatarURL != nil {
		t.Fatalf("FindPrincipalByID(service) = %+v, want nil nullable columns", servicePrincipal)
	}

	invalidUUID := "not-a-uuid"
	compactAppID := strings.ReplaceAll(appID, "-", "")
	if _, found, err := identityRepo.FindAppByID(ctx, invalidUUID); err != nil || found {
		t.Fatalf("FindAppByID(invalid) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := identityRepo.FindAppByID(ctx, compactAppID); err != nil || found {
		t.Fatalf("FindAppByID(non-canonical) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := identityRepo.FindAccountByID(ctx, invalidUUID); err != nil || found {
		t.Fatalf("FindAccountByID(invalid) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := identityRepo.FindPrincipalByID(ctx, invalidUUID, principal.ID); err != nil || found {
		t.Fatalf("FindPrincipalByID(invalid app) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := identityRepo.FindPrincipalByID(ctx, appID, invalidUUID); err != nil || found {
		t.Fatalf("FindPrincipalByID(invalid principal) = found:%v err:%v, want false/nil", found, err)
	}
	if allowed, err := sourceRepo.Exists(ctx, invalidUUID, "joymini", "user"); err != nil || allowed {
		t.Fatalf("Exists(invalid) = (%v, %v), want false/nil", allowed, err)
	}
	if err := apiKeyRepo.TouchLastUsedAt(ctx, invalidUUID, usedAt); !errors.Is(err, identitydomain.ErrCredentialDisabled) {
		t.Fatalf("TouchLastUsedAt(invalid) = %v, want ErrCredentialDisabled", err)
	}
	if _, err := identityRepo.EnsurePrincipal(ctx, identitydomain.PrincipalUpsert{
		AppID: invalidUUID, AccountID: account.ID, PrincipalType: identitydomain.PrincipalTypeHuman,
	}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("EnsurePrincipal(invalid app) = %v, want ErrInvalidIdentityInput", err)
	}
	if _, err := identityRepo.EnsurePrincipal(ctx, identitydomain.PrincipalUpsert{
		AppID: appID, AccountID: invalidUUID, PrincipalType: identitydomain.PrincipalTypeHuman,
	}); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
		t.Fatalf("EnsurePrincipal(invalid account) = %v, want ErrInvalidIdentityInput", err)
	}
}

func insertIMMessageWithMetaFixture(
	t *testing.T,
	pool *integrationDB,
	messageID, appID, conversationID string,
	seq int64,
	senderParticipantID *string,
	messageType imdomain.MessageType,
	content, metaJSON string,
	createdAt time.Time,
) {
	t.Helper()
	var sender any
	if senderParticipantID != nil {
		sender = *senderParticipantID
	}
	execSQL(t, pool, `INSERT INTO messages
		(id, app_id, conversation_id, seq, sender_participant_id, type, content, meta, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::uuid, $6, $7, $8::jsonb, $9)`,
		messageID, appID, conversationID, seq, sender, string(messageType), content, metaJSON, createdAt)
}

// Req: IM 消息与时间线; IM 会话与成员
// Type: positive
func TestRepositoryColumnTypes_IMRoundTripAndInvalidUUID(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	appID, actors := createMessagingActors(t, pool, "im-column-types", 2)
	upperAppID := strings.ToUpper(appID)
	base := time.Date(2030, 6, 7, 8, 9, 10, 0, time.UTC)

	transactor := imrepo.NewTransactor(pool.gorm)
	creationRepo := imrepo.NewConversationCreationRepository(pool.gorm)
	queryRepo := imrepo.NewConversationQueryRepository(pool.gorm)
	historyRepo := imrepo.NewMessageHistoryRepository(pool.gorm)
	participantRepo := imrepo.NewParticipantRepository(pool.gorm)

	runCreate := func(input imdomain.ConversationCreate) (imdomain.Conversation, error) {
		var result imdomain.Conversation
		err := transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
			var createErr error
			result, createErr = creationRepo.CreateConversation(txCtx, input)
			return createErr
		})
		return result, err
	}

	conversationA := newTestUUID(t, pool)
	conversationB := newTestUUID(t, pool)
	createdA, err := runCreate(imdomain.ConversationCreate{
		ID:                     strings.ToUpper(conversationA),
		AppID:                  upperAppID,
		Type:                   imdomain.ConversationTypeGroup,
		CreatedByParticipantID: strings.ToUpper(actors[0].ParticipantID),
		MemberParticipantIDs: []string{
			strings.ToUpper(actors[1].ParticipantID),
			actors[1].ParticipantID,
			strings.ToUpper(actors[0].ParticipantID),
		},
		CreatedAt: base,
	})
	if err != nil {
		t.Fatalf("CreateConversation(group) error = %v", err)
	}
	if createdA.ID != conversationA || createdA.AppID != appID ||
		createdA.Type != imdomain.ConversationTypeGroup ||
		createdA.CreatedByParticipantID != actors[0].ParticipantID ||
		createdA.Name != nil || createdA.ExternalRef != nil ||
		createdA.DirectAParticipantID != nil || createdA.DirectBParticipantID != nil {
		t.Fatalf("CreateConversation(group) = %+v, want canonical IDs and nil nullable columns", createdA)
	}

	createdB, err := runCreate(imdomain.ConversationCreate{
		ID:                     strings.ToUpper(conversationB),
		AppID:                  upperAppID,
		Type:                   imdomain.ConversationTypeBusiness,
		ExternalRef:            &imdomain.ExternalReference{Type: "ticket", ID: "T-42"},
		CreatedByParticipantID: strings.ToUpper(actors[0].ParticipantID),
		MemberParticipantIDs:   []string{strings.ToUpper(actors[1].ParticipantID)},
		CreatedAt:              base,
	})
	if err != nil {
		t.Fatalf("CreateConversation(business) error = %v", err)
	}
	if createdB.ID != conversationB || createdB.ExternalRef == nil ||
		createdB.ExternalRef.Type != "ticket" || createdB.ExternalRef.ID != "T-42" ||
		createdB.Name != nil || createdB.DirectAParticipantID != nil {
		t.Fatalf("CreateConversation(business) = %+v, want external reference mapped", createdB)
	}

	imageMessageID := newTestUUID(t, pool)
	insertIMMessageWithMetaFixture(t, pool, imageMessageID, appID, conversationA, 1,
		&actors[0].ParticipantID, imdomain.MessageTypeImage, "synthetic-image",
		`{"width":640,"height":480}`, base.Add(time.Minute))
	systemMessageID := newTestUUID(t, pool)
	insertIMMessageWithMetaFixture(t, pool, systemMessageID, appID, conversationA, 2,
		nil, imdomain.MessageTypeSystem, "synthetic-system", `{}`, base.Add(2*time.Minute))
	textMessageID := newTestUUID(t, pool)
	insertIMMessageWithMetaFixture(t, pool, textMessageID, appID, conversationB, 1,
		&actors[1].ParticipantID, imdomain.MessageTypeText, "synthetic-text", `{}`, base.Add(time.Minute))
	execSQL(t, pool, `UPDATE conversation_sequences SET last_seq = $3, last_activity_at = $4
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid`,
		appID, conversationA, 2, base.Add(2*time.Minute))
	execSQL(t, pool, `UPDATE conversation_sequences SET last_seq = $3, last_activity_at = $4
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid`,
		appID, conversationB, 1, base.Add(time.Minute))

	foundConversation, found, err := queryRepo.FindConversation(ctx, upperAppID, strings.ToUpper(conversationA))
	if err != nil || !found {
		t.Fatalf("FindConversation(upper) = found:%v err:%v, want true/nil", found, err)
	}
	if foundConversation.ID != conversationA || foundConversation.AppID != appID ||
		foundConversation.Name != nil || foundConversation.ExternalRef != nil ||
		foundConversation.DirectAParticipantID != nil || foundConversation.DirectBParticipantID != nil {
		t.Fatalf("FindConversation(upper) = %+v, want lowercase IDs and nil nullable columns", foundConversation)
	}
	businessConversation, found, err := queryRepo.FindConversation(ctx, upperAppID, strings.ToUpper(conversationB))
	if err != nil || !found {
		t.Fatalf("FindConversation(business upper) = found:%v err:%v, want true/nil", found, err)
	}
	if businessConversation.ExternalRef == nil ||
		businessConversation.ExternalRef.Type != "ticket" || businessConversation.ExternalRef.ID != "T-42" {
		t.Fatalf("FindConversation(business upper) ref = %+v, want ticket/T-42", businessConversation.ExternalRef)
	}

	member, found, err := queryRepo.FindMember(ctx, upperAppID, strings.ToUpper(conversationA),
		strings.ToUpper(actors[1].ParticipantID))
	if err != nil || !found {
		t.Fatalf("FindMember(upper) = found:%v err:%v, want true/nil", found, err)
	}
	if member.ConversationID != conversationA || member.ParticipantID != actors[1].ParticipantID ||
		member.AppID != appID || member.Role != imdomain.MemberRoleMember || member.MutedUntil != nil {
		t.Fatalf("FindMember(upper) = %+v, want lowercase IDs, MEMBER role, nil mute", member)
	}
	members, err := queryRepo.ListConversationMembers(ctx, upperAppID, strings.ToUpper(conversationA))
	if err != nil {
		t.Fatalf("ListConversationMembers(upper) error = %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("ListConversationMembers(upper) len = %d, want 2", len(members))
	}
	seenMembers := make(map[string]bool, len(members))
	for _, item := range members {
		if item.ConversationID != conversationA || item.AppID != appID || item.MutedUntil != nil {
			t.Fatalf("ListConversationMembers(upper) item = %+v, want canonical IDs and nil mute", item)
		}
		seenMembers[item.ParticipantID] = true
	}
	if !seenMembers[actors[0].ParticipantID] || !seenMembers[actors[1].ParticipantID] {
		t.Fatalf("ListConversationMembers(upper) participants = %v, want both actors", seenMembers)
	}

	participant, found, err := participantRepo.FindParticipant(ctx, upperAppID, strings.ToUpper(actors[0].PrincipalID))
	if err != nil || !found {
		t.Fatalf("FindParticipant(upper) = found:%v err:%v, want true/nil", found, err)
	}
	if participant.ID != actors[0].ParticipantID || participant.AppID != appID ||
		participant.PrincipalID != actors[0].PrincipalID {
		t.Fatalf("FindParticipant(upper) = %+v, want canonical IDs", participant)
	}

	page, err := queryRepo.ListConversations(ctx, imdomain.ConversationListQuery{
		AppID: upperAppID, ParticipantID: strings.ToUpper(actors[0].ParticipantID), Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListConversations(upper) error = %v", err)
	}
	if page.HasMore || len(page.Items) != 2 {
		t.Fatalf("ListConversations(upper) len/hasMore = %d/%v, want 2/false", len(page.Items), page.HasMore)
	}
	if page.Items[0].Conversation.ID != conversationA || page.Items[0].LastSeq != 2 ||
		!page.Items[0].LastActivityAt.Equal(base.Add(2*time.Minute)) {
		t.Fatalf("ListConversations(upper) first = %+v, want %s seq=2", page.Items[0], conversationA)
	}
	if page.Items[1].Conversation.ID != conversationB || page.Items[1].LastSeq != 1 ||
		!page.Items[1].LastActivityAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("ListConversations(upper) second = %+v, want %s seq=1", page.Items[1], conversationB)
	}
	cursorActivity := base.Add(3 * time.Minute)
	cursorPage, err := queryRepo.ListConversations(ctx, imdomain.ConversationListQuery{
		AppID: upperAppID, ParticipantID: strings.ToUpper(actors[0].ParticipantID),
		BeforeActivityAt: &cursorActivity, BeforeConversationID: strings.ToUpper(conversationA), Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListConversations(upper cursor) error = %v", err)
	}
	if cursorPage.HasMore || len(cursorPage.Items) != 2 {
		t.Fatalf("ListConversations(upper cursor) len/hasMore = %d/%v, want 2/false",
			len(cursorPage.Items), cursorPage.HasMore)
	}

	history, err := historyRepo.ListHistory(ctx, imdomain.MessageHistoryQuery{
		AppID: upperAppID, ConversationID: strings.ToUpper(conversationA), Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListHistory(upper) error = %v", err)
	}
	if history.HasMore || len(history.Messages) != 2 {
		t.Fatalf("ListHistory(upper) len/hasMore = %d/%v, want 2/false", len(history.Messages), history.HasMore)
	}
	image := history.Messages[0]
	if image.ID != imageMessageID || image.AppID != appID || image.ConversationID != conversationA ||
		image.Seq != 1 || image.Type != imdomain.MessageTypeImage ||
		image.SenderParticipantID == nil || *image.SenderParticipantID != actors[0].ParticipantID {
		t.Fatalf("ListHistory(upper) image = %+v, want canonical IDs and sender", image)
	}
	var imageMeta struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	if err := json.Unmarshal(image.Meta, &imageMeta); err != nil {
		t.Fatalf("ListHistory(upper) image meta = %q, want JSON object", image.Meta)
	}
	if imageMeta.Width != 640 || imageMeta.Height != 480 {
		t.Fatalf("ListHistory(upper) image meta = %+v, want 640x480", imageMeta)
	}
	systemMessage := history.Messages[1]
	if systemMessage.ID != systemMessageID || systemMessage.Seq != 2 ||
		systemMessage.Type != imdomain.MessageTypeSystem || systemMessage.SenderParticipantID != nil {
		t.Fatalf("ListHistory(upper) system = %+v, want nil sender and seq 2", systemMessage)
	}
	var systemMeta map[string]any
	if err := json.Unmarshal(systemMessage.Meta, &systemMeta); err != nil {
		t.Fatalf("ListHistory(upper) system meta = %q, want JSON object", systemMessage.Meta)
	}
	if len(systemMeta) != 0 {
		t.Fatalf("ListHistory(upper) system meta = %v, want empty object", systemMeta)
	}

	lastMessages, err := queryRepo.FindLastMessages(ctx, upperAppID, []imdomain.LastMessageRef{
		{ConversationID: strings.ToUpper(conversationA), Seq: 1},
		{ConversationID: strings.ToUpper(conversationB), Seq: 1},
		{ConversationID: conversationA, Seq: 0},
	})
	if err != nil {
		t.Fatalf("FindLastMessages(upper) error = %v", err)
	}
	if len(lastMessages) != 2 {
		t.Fatalf("FindLastMessages(upper) len = %d, want 2", len(lastMessages))
	}
	batchImage, ok := lastMessages[conversationA]
	if !ok || batchImage.ID != imageMessageID || batchImage.SenderParticipantID == nil ||
		*batchImage.SenderParticipantID != actors[0].ParticipantID {
		t.Fatalf("FindLastMessages(upper)[%s] = %+v, want image %s", conversationA, batchImage, imageMessageID)
	}
	var batchImageMeta struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	if err := json.Unmarshal(batchImage.Meta, &batchImageMeta); err != nil ||
		batchImageMeta.Width != 640 || batchImageMeta.Height != 480 {
		t.Fatalf("FindLastMessages(upper) image meta = %s/%v, want 640x480", batchImage.Meta, err)
	}
	batchText, ok := lastMessages[conversationB]
	if !ok || batchText.ID != textMessageID || batchText.SenderParticipantID == nil ||
		*batchText.SenderParticipantID != actors[1].ParticipantID {
		t.Fatalf("FindLastMessages(upper)[%s] = %+v, want text %s", conversationB, batchText, textMessageID)
	}

	invalidUUID := "not-a-uuid"
	if _, found, err := queryRepo.FindConversation(ctx, invalidUUID, conversationA); err != nil || found {
		t.Fatalf("FindConversation(invalid app) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := queryRepo.FindConversation(ctx, appID, invalidUUID); err != nil || found {
		t.Fatalf("FindConversation(invalid conversation) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := queryRepo.FindMember(ctx, invalidUUID, conversationA, actors[0].ParticipantID); err != nil || found {
		t.Fatalf("FindMember(invalid app) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := queryRepo.FindMember(ctx, appID, conversationA, invalidUUID); err != nil || found {
		t.Fatalf("FindMember(invalid participant) = found:%v err:%v, want false/nil", found, err)
	}
	if members, err := queryRepo.ListConversationMembers(ctx, invalidUUID, conversationA); err != nil || len(members) != 0 {
		t.Fatalf("ListConversationMembers(invalid app) = len:%d err:%v, want 0/nil", len(members), err)
	}
	if members, err := queryRepo.ListConversationMembers(ctx, appID, invalidUUID); err != nil || len(members) != 0 {
		t.Fatalf("ListConversationMembers(invalid conversation) = len:%d err:%v, want 0/nil", len(members), err)
	}
	for name, query := range map[string]imdomain.ConversationListQuery{
		"invalid app": {
			AppID: invalidUUID, ParticipantID: actors[0].ParticipantID, Limit: 10,
		},
		"invalid participant": {
			AppID: appID, ParticipantID: invalidUUID, Limit: 10,
		},
		"invalid cursor conversation": {
			AppID: appID, ParticipantID: actors[0].ParticipantID,
			BeforeActivityAt: &cursorActivity, BeforeConversationID: invalidUUID, Limit: 10,
		},
	} {
		if _, err := queryRepo.ListConversations(ctx, query); !errors.Is(err, imdomain.ErrInvalidRequest) {
			t.Fatalf("ListConversations(%s) error = %v, want ErrInvalidRequest", name, err)
		}
	}
	if _, err := queryRepo.FindLastMessages(ctx, invalidUUID, []imdomain.LastMessageRef{
		{ConversationID: conversationA, Seq: 1},
	}); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("FindLastMessages(invalid app) error = %v, want ErrInvalidRequest", err)
	}
	if _, err := queryRepo.FindLastMessages(ctx, appID, []imdomain.LastMessageRef{
		{ConversationID: invalidUUID, Seq: 1},
	}); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("FindLastMessages(invalid ref) error = %v, want ErrInvalidRequest", err)
	}
	emptyLastMessages, err := queryRepo.FindLastMessages(ctx, appID, []imdomain.LastMessageRef{
		{ConversationID: conversationA, Seq: 0},
	})
	if err != nil || len(emptyLastMessages) != 0 {
		t.Fatalf("FindLastMessages(ignored refs) = len:%d err:%v, want 0/nil", len(emptyLastMessages), err)
	}
	if _, err := historyRepo.ListHistory(ctx, imdomain.MessageHistoryQuery{
		AppID: invalidUUID, ConversationID: conversationA, Limit: 2,
	}); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("ListHistory(invalid app) error = %v, want ErrInvalidRequest", err)
	}
	if _, err := historyRepo.ListHistory(ctx, imdomain.MessageHistoryQuery{
		AppID: appID, ConversationID: invalidUUID, Limit: 2,
	}); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("ListHistory(invalid conversation) error = %v, want ErrInvalidRequest", err)
	}
	if _, found, err := participantRepo.FindParticipant(ctx, invalidUUID, actors[0].PrincipalID); err != nil || found {
		t.Fatalf("FindParticipant(invalid app) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := participantRepo.FindParticipant(ctx, appID, invalidUUID); err != nil || found {
		t.Fatalf("FindParticipant(invalid principal) = found:%v err:%v, want false/nil", found, err)
	}
	if _, err := participantRepo.EnsureParticipant(ctx, imdomain.ParticipantProjectionInput{
		AppID: invalidUUID, PrincipalID: actors[0].PrincipalID, ParticipantType: imdomain.ParticipantTypeHuman,
	}); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("EnsureParticipant(invalid app) error = %v, want ErrInvalidRequest", err)
	}
	if _, err := participantRepo.EnsureParticipant(ctx, imdomain.ParticipantProjectionInput{
		AppID: appID, PrincipalID: invalidUUID, ParticipantType: imdomain.ParticipantTypeHuman,
	}); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("EnsureParticipant(invalid principal) error = %v, want ErrInvalidRequest", err)
	}
}

// Req: IM 会话与成员
// Type: positive
func TestParticipantRepository_FindParticipantByID(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	appID, actors := createMessagingActors(t, pool, "im-participant-by-id", 1)
	otherAppID, otherActors := createMessagingActors(t, pool, "im-participant-by-id-other", 1)
	execSQL(t, pool, `UPDATE participants SET status = 'DISABLED'
		WHERE app_id = $1::uuid AND id = $2::uuid`,
		otherAppID, otherActors[0].ParticipantID)

	participantRepo := imrepo.NewParticipantRepository(pool.gorm)
	invalidUUID := "not-a-uuid"

	projection, found, err := participantRepo.FindParticipantByID(
		ctx, strings.ToUpper(appID), strings.ToUpper(actors[0].ParticipantID),
	)
	if err != nil || !found {
		t.Fatalf("FindParticipantByID(upper) = found:%v err:%v, want true/nil", found, err)
	}
	if projection.ID != actors[0].ParticipantID || projection.AppID != appID ||
		projection.PrincipalID != actors[0].PrincipalID ||
		projection.Status != imdomain.ParticipantStatusActive {
		t.Fatalf("FindParticipantByID(upper) = %+v, want canonical ACTIVE participant", projection)
	}

	disabled, found, err := participantRepo.FindParticipantByID(ctx, otherAppID, otherActors[0].ParticipantID)
	if err != nil || !found {
		t.Fatalf("FindParticipantByID(disabled) = found:%v err:%v, want true/nil", found, err)
	}
	if disabled.ID != otherActors[0].ParticipantID ||
		disabled.Status != imdomain.ParticipantStatusDisabled {
		t.Fatalf("FindParticipantByID(disabled) = %+v, want DISABLED status", disabled)
	}

	if _, found, err := participantRepo.FindParticipantByID(ctx, appID, otherActors[0].ParticipantID); err != nil || found {
		t.Fatalf("FindParticipantByID(cross-app) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := participantRepo.FindParticipantByID(ctx, invalidUUID, actors[0].ParticipantID); err != nil || found {
		t.Fatalf("FindParticipantByID(invalid app) = found:%v err:%v, want false/nil", found, err)
	}
	if _, found, err := participantRepo.FindParticipantByID(ctx, appID, invalidUUID); err != nil || found {
		t.Fatalf("FindParticipantByID(invalid participant) = found:%v err:%v, want false/nil", found, err)
	}
}
