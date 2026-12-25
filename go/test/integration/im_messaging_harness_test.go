package integration_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	imadapter "github.com/MrBigPorter/cairn/go/internal/modules/im/adapter"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	imrepo "github.com/MrBigPorter/cairn/go/internal/modules/im/repository"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

// imTestClock is a controllable IM Clock for deterministic timestamps and
// mute boundaries. It is safe for concurrent use.
type imTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func newIMTestClock(now time.Time) *imTestClock {
	return &imTestClock{now: now.UTC()}
}

func (c *imTestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *imTestClock) Set(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = now.UTC()
}

func (c *imTestClock) Advance(delta time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(delta)
}

// imTestRecorder records message-created events and optionally injects a
// failure or blocks inside the send transaction.
type imTestRecorder struct {
	mu     sync.Mutex
	events []imdomain.MessageCreatedEvent
	hooks  []func(context.Context, imdomain.MessageCreatedEvent) error
}

func newIMTestRecorder() *imTestRecorder {
	return &imTestRecorder{}
}

func (r *imTestRecorder) RecordMessageCreated(ctx context.Context, event imdomain.MessageCreatedEvent) error {
	r.mu.Lock()
	r.events = append(r.events, event)
	hooks := append([]func(context.Context, imdomain.MessageCreatedEvent) error(nil), r.hooks...)
	r.mu.Unlock()
	for _, hook := range hooks {
		if hook == nil {
			continue
		}
		if err := hook(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

func (r *imTestRecorder) AddHook(hook func(context.Context, imdomain.MessageCreatedEvent) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hooks = append(r.hooks, hook)
}

func (r *imTestRecorder) ClearHooks() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hooks = nil
}

func (r *imTestRecorder) Events() []imdomain.MessageCreatedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]imdomain.MessageCreatedEvent(nil), r.events...)
}

func (r *imTestRecorder) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

// imTestPolicy is a configurable CapabilityPolicy fake for integration tests.
type imTestPolicy struct {
	mu       sync.Mutex
	calls    []imdomain.CapabilityPolicyInput
	decision func(context.Context, imdomain.CapabilityPolicyInput) error
}

func (p *imTestPolicy) Authorize(ctx context.Context, input imdomain.CapabilityPolicyInput) (imdomain.CapabilityPolicyDecision, error) {
	p.mu.Lock()
	p.calls = append(p.calls, input)
	decision := p.decision
	p.mu.Unlock()
	if decision == nil {
		return imdomain.CapabilityPolicyDecision{Allowed: true, PolicyVersion: 1}, nil
	}
	if err := decision(ctx, input); err != nil {
		if errors.Is(err, imdomain.ErrForbidden) {
			return imdomain.CapabilityPolicyDecision{Allowed: false, PolicyVersion: 1}, nil
		}
		return imdomain.CapabilityPolicyDecision{}, err
	}
	return imdomain.CapabilityPolicyDecision{Allowed: true, PolicyVersion: 1}, nil
}

func (p *imTestPolicy) SetDecision(decision func(context.Context, imdomain.CapabilityPolicyInput) error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.decision = decision
}

func (p *imTestPolicy) Calls() []imdomain.CapabilityPolicyInput {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]imdomain.CapabilityPolicyInput(nil), p.calls...)
}

// imServiceStack groups one independent set of IM repository and service
// instances over a database pool.
type imServiceStack struct {
	participants  *imrepo.ParticipantRepository
	conversations *imrepo.ConversationRepository
	creation      *imrepo.ConversationCreationRepository
	queries       *imrepo.ConversationQueryRepository
	messages      *imrepo.MessageRepository
	histories     *imrepo.MessageHistoryRepository
	transactor    *imrepo.Transactor

	conversationService *serviceim.ConversationService
	messageService      *serviceim.MessageService
	historyService      *serviceim.MessageHistoryService
}

type imMessagingEnvOptions struct {
	appCode    string
	actorCount int
	now        time.Time
	poolConfig func(*config.DatabaseConfig)
	policy     imdomain.CapabilityPolicy
	recorder   imdomain.MessageEventRecorder
}

// imMessagingEnv is a real PostgreSQL-backed IM stack with one app and its
// synthetic actors. Tests use it to drive services directly or over HTTP.
type imMessagingEnv struct {
	dbURL string
	pool  *integrationDB
	appID string
	actor []messagingActor

	clock    *imTestClock
	recorder *imTestRecorder
	policy   *imTestPolicy
	ids      imdomain.UUIDv7Generator
	stack    *imServiceStack
}

func setupIMMessagingDatabase(t *testing.T, mutate func(*config.DatabaseConfig)) (string, *integrationDB) {
	t.Helper()
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	pool := openIMMessagingPool(t, dbURL, mutate)
	return dbURL, pool
}

func openIMMessagingPool(t *testing.T, dbURL string, mutate func(*config.DatabaseConfig)) *integrationDB {
	t.Helper()
	cfg := testDatabaseConfig(dbURL)
	if mutate != nil {
		mutate(&cfg)
	}
	db, closeFn, err := database.Open(cfg, "im-messaging-test")
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	pool := &integrationDB{gorm: db, closeFn: closeFn}
	t.Cleanup(pool.Close)
	return pool
}

func newIMMessagingEnv(t *testing.T, opts imMessagingEnvOptions) *imMessagingEnv {
	t.Helper()
	if opts.appCode == "" {
		opts.appCode = "im-messaging-test"
	}
	if opts.actorCount == 0 {
		opts.actorCount = 2
	}
	if opts.now.IsZero() {
		opts.now = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	}
	dbURL, pool := setupIMMessagingDatabase(t, opts.poolConfig)
	appID, actors := createMessagingActors(t, pool, opts.appCode, opts.actorCount)

	env := &imMessagingEnv{
		dbURL:    dbURL,
		pool:     pool,
		appID:    appID,
		actor:    actors,
		clock:    newIMTestClock(opts.now),
		recorder: newIMTestRecorder(),
		policy:   &imTestPolicy{},
		ids:      imadapter.NewUUIDv7Generator(),
	}
	var recorder imdomain.MessageEventRecorder = env.recorder
	if opts.recorder != nil {
		recorder = opts.recorder
	}
	var policy imdomain.CapabilityPolicy = env.policy
	if opts.policy != nil {
		policy = opts.policy
	}
	env.stack = env.buildStack(pool, policy, recorder)
	return env
}

func (e *imMessagingEnv) buildStack(
	pool *integrationDB,
	policy imdomain.CapabilityPolicy,
	recorder imdomain.MessageEventRecorder,
) *imServiceStack {
	participants := imrepo.NewParticipantRepository(pool.gorm)
	conversations := imrepo.NewConversationRepository(pool.gorm)
	creation := imrepo.NewConversationCreationRepository(pool.gorm)
	queries := imrepo.NewConversationQueryRepository(pool.gorm)
	messages := imrepo.NewMessageRepository(pool.gorm)
	histories := imrepo.NewMessageHistoryRepository(pool.gorm)
	transactor := imrepo.NewTransactor(pool.gorm)

	return &imServiceStack{
		participants:  participants,
		conversations: conversations,
		creation:      creation,
		queries:       queries,
		messages:      messages,
		histories:     histories,
		transactor:    transactor,
		conversationService: serviceim.NewConversationService(
			participants, conversations, creation, queries, transactor, policy, e.clock, e.ids,
		),
		messageService: serviceim.NewMessageService(
			messages, queries, transactor, policy, recorder, e.clock, e.ids,
		),
		historyService: serviceim.NewMessageHistoryService(histories, queries),
	}
}

func (e *imMessagingEnv) identity(actor messagingActor) requestcontext.Identity {
	return requestcontext.Identity{
		AppID:         e.appID,
		PrincipalID:   actor.PrincipalID,
		PrincipalType: "HUMAN",
		Scopes:        []string{"im"},
		ParticipantID: actor.ParticipantID,
	}
}

func (e *imMessagingEnv) createDirectConversation(
	t *testing.T,
	stack *imServiceStack,
	caller, target messagingActor,
) imdomain.Conversation {
	t.Helper()
	conversation, err := stack.conversationService.GetOrCreateDirectConversation(t.Context(), serviceim.GetOrCreateDirectConversationInput{
		AppID:               e.appID,
		PrincipalID:         caller.PrincipalID,
		ParticipantID:       caller.ParticipantID,
		PrincipalType:       imdomain.ParticipantTypeHuman,
		TargetParticipantID: target.ParticipantID,
	})
	if err != nil {
		t.Fatalf("GetOrCreateDirectConversation() error = %v", err)
	}
	return conversation
}

func (e *imMessagingEnv) createGroupConversation(
	t *testing.T,
	stack *imServiceStack,
	caller messagingActor,
	members ...messagingActor,
) imdomain.Conversation {
	t.Helper()
	memberIDs := make([]string, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.ParticipantID)
	}
	conversation, err := stack.conversationService.CreateConversation(t.Context(), serviceim.CreateConversationInput{
		AppID:                e.appID,
		PrincipalID:          caller.PrincipalID,
		ParticipantID:        caller.ParticipantID,
		PrincipalType:        imdomain.ParticipantTypeHuman,
		Type:                 imdomain.ConversationTypeGroup,
		Name:                 stringPointer("Test Group"),
		MemberParticipantIDs: memberIDs,
	})
	if err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	return conversation
}

func (e *imMessagingEnv) sendText(
	ctx context.Context,
	stack *imServiceStack,
	actor messagingActor,
	conversationID, idempotencyKey, content string,
) (serviceim.SendMessageResult, error) {
	return stack.messageService.SendMessage(ctx, serviceim.SendMessageInput{
		AppID:          e.appID,
		PrincipalID:    actor.PrincipalID,
		ParticipantID:  actor.ParticipantID,
		PrincipalType:  imdomain.ParticipantTypeHuman,
		ConversationID: conversationID,
		IdempotencyKey: idempotencyKey,
		Type:           imdomain.MessageTypeText,
		Content:        content,
	})
}

func (e *imMessagingEnv) sequenceLast(t *testing.T, conversationID string) int64 {
	t.Helper()
	var lastSeq int64
	if err := e.pool.QueryRow(t.Context(), `SELECT last_seq FROM conversation_sequences
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, e.appID, conversationID).Scan(&lastSeq); err != nil {
		t.Fatalf("query conversation sequence: %v", err)
	}
	return lastSeq
}

func (e *imMessagingEnv) conversationRowCounts(t *testing.T, conversationID string) (messages, idempotency int) {
	t.Helper()
	messages = imCountRows(t, e.pool, `SELECT count(*) FROM messages
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, e.appID, conversationID)
	idempotency = imCountRows(t, e.pool, `SELECT count(*) FROM message_idempotency
		WHERE app_id = $1::uuid`, e.appID)
	return messages, idempotency
}

func (e *imMessagingEnv) tableCounts(t *testing.T) map[string]int {
	t.Helper()
	return map[string]int{
		"conversations":          imCountRows(t, e.pool, `SELECT count(*) FROM conversations WHERE app_id = $1::uuid`, e.appID),
		"conversation_members":   imCountRows(t, e.pool, `SELECT count(*) FROM conversation_members WHERE app_id = $1::uuid`, e.appID),
		"conversation_sequences": imCountRows(t, e.pool, `SELECT count(*) FROM conversation_sequences WHERE app_id = $1::uuid`, e.appID),
		"messages":               imCountRows(t, e.pool, `SELECT count(*) FROM messages WHERE app_id = $1::uuid`, e.appID),
		"message_idempotency":    imCountRows(t, e.pool, `SELECT count(*) FROM message_idempotency WHERE app_id = $1::uuid`, e.appID),
	}
}

func (e *imMessagingEnv) insertInactiveParticipant(t *testing.T, status string) messagingActor {
	t.Helper()
	accountID := queryID(t, e.pool, `INSERT INTO accounts DEFAULT VALUES RETURNING id::text`)
	principalID := queryID(t, e.pool, `INSERT INTO principals (app_id, account_id, principal_type, display_name)
		VALUES ($1::uuid, $2::uuid, 'HUMAN', 'Inactive User') RETURNING id::text`, e.appID, accountID)
	participantID := queryID(t, e.pool, `INSERT INTO participants (app_id, principal_id, participant_type, status)
		VALUES ($1::uuid, $2::uuid, 'HUMAN', $3) RETURNING id::text`, e.appID, principalID, status)
	return messagingActor{PrincipalID: principalID, ParticipantID: participantID}
}

func (e *imMessagingEnv) otherAppActor(t *testing.T) messagingActor {
	t.Helper()
	_, actors := createMessagingActors(t, e.pool, e.appCode(t)+"-other", 1)
	return actors[0]
}

func (e *imMessagingEnv) appCode(t *testing.T) string {
	t.Helper()
	var code string
	if err := e.pool.QueryRow(t.Context(), `SELECT code FROM apps WHERE id = $1::uuid`, e.appID).Scan(&code); err != nil {
		t.Fatalf("query app code: %v", err)
	}
	return code
}

// lockedBuffer is a concurrency-safe log sink.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type imHTTPEngineOptions struct {
	identity       *requestcontext.Identity
	bodyLimit      int64
	loggerOut      *lockedBuffer
	requestTimeout time.Duration
}

func newIMHTTPEngine(t *testing.T, stack *imServiceStack, opts imHTTPEngineOptions) (*gin.Engine, *lockedBuffer) {
	t.Helper()
	out := opts.loggerOut
	if out == nil {
		out = &lockedBuffer{}
	}
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  out,
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	engine := httpx.NewEngine()
	engine.Use(middleware.Recovery(logger), middleware.RequestID, middleware.AccessLog(logger))
	if opts.requestTimeout > 0 {
		engine.Use(middleware.Timeout(logger, opts.requestTimeout))
	}
	limit := opts.bodyLimit
	if limit == 0 {
		limit = 1 << 20
	}
	engine.Use(middleware.BodyLimit(limit))
	if opts.identity != nil {
		identity := *opts.identity
		engine.Use(func(c *gin.Context) {
			c.Request = c.Request.WithContext(requestcontext.WithIdentity(c.Request.Context(), identity))
			c.Next()
		})
	}
	imhandler.NewHandler(stack.conversationService, stack.messageService, stack.historyService).Register(engine)
	return engine, out
}

func stringPointer(value string) *string { return &value }
