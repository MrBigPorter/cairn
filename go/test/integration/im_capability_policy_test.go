package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/goleak"

	"github.com/MrBigPorter/cairn/go/internal/apps/gateway/app"
	auditadapter "github.com/MrBigPorter/cairn/go/internal/modules/audit/adapter"
	auditrepo "github.com/MrBigPorter/cairn/go/internal/modules/audit/repository"
	imadapter "github.com/MrBigPorter/cairn/go/internal/modules/im/adapter"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	imrepo "github.com/MrBigPorter/cairn/go/internal/modules/im/repository"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

const capabilityPolicyTestConversationID = "019a4d8e-0000-7000-8000-000000000010"

// capabilityPolicyEnv is a real PostgreSQL-backed policy stack with one app
// and two synthetic actors.
type capabilityPolicyEnv struct {
	dbURL   string
	pool    *integrationDB
	appID   string
	actor   []messagingActor
	clock   *imTestClock
	repo    *imrepo.CapabilityPolicyRepository
	audit   *auditrepo.AuditEventRepository
	admin   *serviceim.ScopePolicyAdminAuthorizer
	service *serviceim.CapabilityPolicyService
}

func newCapabilityPolicyEnv(t *testing.T, mutate func(*config.DatabaseConfig)) *capabilityPolicyEnv {
	t.Helper()
	return newCapabilityPolicyEnvWithApp(t, "im-policy-test", mutate)
}

func newCapabilityPolicyEnvWithApp(
	t *testing.T,
	appCode string,
	mutate func(*config.DatabaseConfig),
) *capabilityPolicyEnv {
	t.Helper()
	dbURL, pool := setupIMMessagingDatabase(t, mutate)
	appID, actors := createMessagingActors(t, pool, appCode, 2)

	clock := newIMTestClock(time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
	repo := imrepo.NewCapabilityPolicyRepository(pool.gorm)
	transactor := imrepo.NewTransactor(pool.gorm)
	auditRepo := auditrepo.NewAuditEventRepository(pool.gorm)
	admin, err := serviceim.NewScopePolicyAdminAuthorizer()
	if err != nil {
		t.Fatalf("NewScopePolicyAdminAuthorizer() error = %v", err)
	}
	service := serviceim.NewCapabilityPolicyService(
		repo,
		transactor,
		auditadapter.NewPolicyAuditAdapter(auditRepo),
		admin,
		clock,
	)
	return &capabilityPolicyEnv{
		dbURL:   dbURL,
		pool:    pool,
		appID:   appID,
		actor:   actors,
		clock:   clock,
		repo:    repo,
		audit:   auditRepo,
		admin:   admin,
		service: service,
	}
}

func (e *capabilityPolicyEnv) identity(actor messagingActor) requestcontext.Identity {
	return requestcontext.Identity{
		AppID:         e.appID,
		PrincipalID:   actor.PrincipalID,
		PrincipalType: "HUMAN",
		Scopes:        []string{"im", "im_admin"},
		ParticipantID: actor.ParticipantID,
	}
}

func (e *capabilityPolicyEnv) adminUpdateInput(
	expectedVersion int64,
	snapshot imdomain.CapabilityPolicySnapshot,
	requestID string,
) imdomain.CapabilityPolicyUpdateInput {
	return e.updateInputFor(e.appID, e.actor[0].PrincipalID, expectedVersion, snapshot, requestID)
}

func (e *capabilityPolicyEnv) updateInputFor(
	appID, principalID string,
	expectedVersion int64,
	snapshot imdomain.CapabilityPolicySnapshot,
	requestID string,
) imdomain.CapabilityPolicyUpdateInput {
	return imdomain.CapabilityPolicyUpdateInput{
		AppID:           appID,
		PrincipalID:     principalID,
		PrincipalType:   imdomain.ParticipantTypeHuman,
		Scopes:          []string{"im", "im_admin"},
		RequestID:       requestID,
		ExpectedVersion: expectedVersion,
		Snapshot:        snapshot,
	}
}

func (e *capabilityPolicyEnv) authorizeInput(
	appID string,
	actor messagingActor,
	feature imdomain.CapabilityFeature,
) imdomain.CapabilityPolicyInput {
	input := imdomain.CapabilityPolicyInput{
		AppID:         appID,
		PrincipalID:   actor.PrincipalID,
		ParticipantID: actor.ParticipantID,
		PrincipalType: imdomain.ParticipantTypeHuman,
		Feature:       feature,
	}
	switch feature {
	case imdomain.CapabilityFeatureMessageSend:
		input.ConversationID = capabilityPolicyTestConversationID
		input.ConversationRole = imdomain.MemberRoleMember
		input.ConversationType = imdomain.ConversationTypeGroup
		input.MessageType = imdomain.MessageTypeText
	case imdomain.CapabilityFeatureConversationCreate:
		input.ConversationType = imdomain.ConversationTypeGroup
	}
	return input
}

func (e *capabilityPolicyEnv) messagingEnv() *imMessagingEnv {
	messaging := &imMessagingEnv{
		dbURL:    e.dbURL,
		pool:     e.pool,
		appID:    e.appID,
		actor:    e.actor,
		clock:    e.clock,
		recorder: newIMTestRecorder(),
		ids:      imadapter.NewUUIDv7Generator(),
	}
	messaging.stack = messaging.buildStack(e.pool, e.service, messaging.recorder)
	return messaging
}

func capabilityPolicyDenyMessageSendSnapshot() imdomain.CapabilityPolicySnapshot {
	snapshot := imdomain.NewDefaultPolicySnapshot()
	feature := snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	feature.DefaultEffect = imdomain.CapabilityPolicyEffectDeny
	snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	return snapshot
}

// capabilityPolicyVariantSnapshot returns distinct valid snapshots that differ
// from the baseline default snapshot for concurrent update tests.
func capabilityPolicyVariantSnapshot(index int) imdomain.CapabilityPolicySnapshot {
	snapshot := imdomain.NewDefaultPolicySnapshot()
	feature := snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	actors := []imdomain.ParticipantType{
		imdomain.ParticipantTypeHuman,
		imdomain.ParticipantTypeBot,
		imdomain.ParticipantTypeAgent,
		imdomain.ParticipantTypeOperator,
		imdomain.ParticipantTypeService,
	}
	feature.AllowedActorTypes = append([]imdomain.ParticipantType(nil), actors[:1+index%4]...)
	if index%2 == 1 {
		feature.DefaultEffect = imdomain.CapabilityPolicyEffectDeny
	}
	snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	return snapshot
}

func capabilityPolicyUpdateRequestBody(
	t *testing.T,
	expectedVersion int64,
	snapshot imdomain.CapabilityPolicySnapshot,
) string {
	t.Helper()
	payload := struct {
		ExpectedVersion int64                                       `json:"expected_version"`
		SchemaVersion   int                                         `json:"schema_version"`
		Features        map[string]imdomain.CapabilityPolicyFeature `json:"features"`
	}{
		ExpectedVersion: expectedVersion,
		SchemaVersion:   snapshot.SchemaVersion,
		Features:        snapshot.Features,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return string(raw)
}

type capabilityPolicyCounts struct {
	versions    int
	headVersion int64
	headFound   bool
	audits      int
}

func queryCapabilityPolicyCounts(pool *integrationDB, appID string) (capabilityPolicyCounts, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var counts capabilityPolicyCounts
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM im_capability_policy_versions WHERE app_id = $1::uuid`, appID,
	).Scan(&counts.versions); err != nil {
		return counts, fmt.Errorf("count policy versions: %w", err)
	}
	err := pool.QueryRow(ctx,
		`SELECT current_version FROM im_capability_policy_heads WHERE app_id = $1::uuid`, appID,
	).Scan(&counts.headVersion)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return counts, fmt.Errorf("read policy head: %w", err)
	default:
		counts.headFound = true
	}
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM audit_events
		 WHERE app_id = $1::uuid AND event_type = 'im_capability_policy_updated'`, appID,
	).Scan(&counts.audits); err != nil {
		return counts, fmt.Errorf("count policy audits: %w", err)
	}
	return counts, nil
}

func capabilityPolicyCountsFor(t *testing.T, pool *integrationDB, appID string) capabilityPolicyCounts {
	t.Helper()
	counts, err := queryCapabilityPolicyCounts(pool, appID)
	if err != nil {
		t.Fatalf("query capability policy counts: %v", err)
	}
	return counts
}

func waitCapabilityPolicyGroup(t *testing.T, wg *sync.WaitGroup, what string) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func runCapabilityPolicyMixedLoad(
	t *testing.T,
	env *capabilityPolicyEnv,
	updateCount int64,
	readerCount int,
	readsPerReader int,
) {
	t.Helper()
	if _, err := env.service.GetCurrentPolicy(t.Context(), env.appID); err != nil {
		t.Fatalf("GetCurrentPolicy() baseline error = %v", err)
	}
	deny := capabilityPolicyDenyMessageSendSnapshot()
	errCh := make(chan error, readerCount+1)
	start := make(chan struct{})
	var wg sync.WaitGroup

	for r := 0; r < readerCount; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < readsPerReader; i++ {
				decision, err := env.service.Authorize(
					t.Context(),
					env.authorizeInput(env.appID, env.actor[0], imdomain.CapabilityFeatureMessageSend),
				)
				if err != nil {
					errCh <- fmt.Errorf("reader Authorize() error = %w", err)
					return
				}
				if decision.Allowed != (decision.PolicyVersion%2 == 0) {
					errCh <- fmt.Errorf(
						"decision version=%d allowed=%t mixes policy versions",
						decision.PolicyVersion, decision.Allowed,
					)
					return
				}
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for next := int64(1); next <= updateCount; next++ {
			snapshot := deny
			if next%2 == 0 {
				snapshot = imdomain.NewDefaultPolicySnapshot()
			}
			if _, err := env.service.UpdatePolicy(
				t.Context(),
				env.adminUpdateInput(next-1, snapshot, fmt.Sprintf("req-mixed-policy-%d", next)),
			); err != nil {
				errCh <- fmt.Errorf("writer UpdatePolicy(version=%d) error = %w", next, err)
				return
			}
		}
	}()

	close(start)
	waitCapabilityPolicyGroup(t, &wg, "mixed policy updates and decisions")
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("mixed load: %v", err)
		}
	}
	want := capabilityPolicyCounts{
		versions:    int(updateCount) + 1,
		headVersion: updateCount,
		headFound:   true,
		audits:      int(updateCount),
	}
	if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != want {
		t.Fatalf("stored policy counts = %+v, want %+v", got, want)
	}
}

// Req: 策略版本化与并发更新; 基线版本与判定结果
// Type: adversarial
func TestCapabilityPolicyRepository_CreateBaselineIfAbsentConcurrentCreatesOneVersion(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	baseline := imdomain.NewDefaultPolicySnapshot()
	_, hash, err := imdomain.ValidateAndHashPolicySnapshot(baseline)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}

	const workers = 4
	start := make(chan struct{})
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errCh <- env.repoBaselineTransaction(t.Context(), baseline, hash, env.clock.Now())
		}()
	}
	close(start)
	waitCapabilityPolicyGroup(t, &wg, "concurrent baseline creation")
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("CreateBaselineIfAbsent() error = %v", err)
		}
	}

	want := capabilityPolicyCounts{versions: 1, headVersion: 0, headFound: true, audits: 0}
	if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != want {
		t.Fatalf("stored policy counts = %+v, want %+v", got, want)
	}
	current, err := env.service.GetCurrentPolicy(t.Context(), env.appID)
	if err != nil {
		t.Fatalf("GetCurrentPolicy() error = %v", err)
	}
	if current.Version != 0 {
		t.Fatalf("current version = %d, want 0", current.Version)
	}
}

// Req: 策略版本化与并发更新; 策略输入校验
// Type: adversarial
func TestCapabilityPolicyRepository_RejectsMismatchedHashAndSkippedVersion(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	if _, err := env.service.GetCurrentPolicy(t.Context(), env.appID); err != nil {
		t.Fatalf("GetCurrentPolicy() baseline error = %v", err)
	}
	snapshot := capabilityPolicyVariantSnapshot(0)
	_, hash, err := imdomain.ValidateAndHashPolicySnapshot(snapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	principalID := env.actor[0].PrincipalID
	principalType := imdomain.ParticipantTypeHuman
	requestID := "req-repository-invariant"
	now := env.clock.Now()
	recordFor := func(version int64, snapshotHash [32]byte) imdomain.CapabilityPolicyVersionRecord {
		return imdomain.CapabilityPolicyVersionRecord{
			AppID:                  env.appID,
			Version:                version,
			Snapshot:               snapshot,
			SnapshotHash:           snapshotHash,
			CreatedByPrincipalID:   &principalID,
			CreatedByPrincipalType: &principalType,
			RequestID:              &requestID,
			CreatedAt:              now,
		}
	}

	mismatchedHash := hash
	mismatchedHash[0] ^= 0xff
	if err := env.repo.CreateVersionAndUpdateHead(t.Context(), recordFor(1, mismatchedHash), 0, now); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("CreateVersionAndUpdateHead(mismatched hash) error = %v, want ErrInvalidRequest", err)
	}
	if err := env.repo.CreateVersionAndUpdateHead(t.Context(), recordFor(2, hash), 0, now); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("CreateVersionAndUpdateHead(skipped version) error = %v, want ErrInvalidRequest", err)
	}
	want := capabilityPolicyCounts{versions: 1, headVersion: 0, headFound: true, audits: 0}
	if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != want {
		t.Fatalf("stored policy counts after rejected writes = %+v, want %+v", got, want)
	}
}

func (e *capabilityPolicyEnv) repoBaselineTransaction(
	ctx context.Context,
	snapshot imdomain.CapabilityPolicySnapshot,
	hash [32]byte,
	createdAt time.Time,
) error {
	return imrepo.NewTransactor(e.pool.gorm).WithinTransaction(ctx, func(txCtx context.Context) error {
		return e.repo.CreateBaselineIfAbsent(txCtx, e.appID, snapshot, hash, createdAt)
	})
}

// Req: 策略版本化与并发更新; 基线版本与判定结果
// Type: adversarial
func TestCapabilityPolicyRepository_ConcurrentUpdatesSameExpectedOnlyOneSucceeds(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	if _, err := env.service.GetCurrentPolicy(t.Context(), env.appID); err != nil {
		t.Fatalf("GetCurrentPolicy() baseline error = %v", err)
	}

	const workers = 100
	inputs := make([]imdomain.CapabilityPolicyUpdateInput, workers)
	for i := range inputs {
		inputs[i] = env.adminUpdateInput(
			0,
			capabilityPolicyVariantSnapshot(i),
			fmt.Sprintf("req-concurrent-update-%d", i),
		)
	}

	type outcome struct {
		index  int
		result imdomain.CapabilityPolicyUpdateResult
		err    error
	}
	outcomes := make(chan outcome, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range inputs {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			result, err := env.service.UpdatePolicy(t.Context(), inputs[index])
			outcomes <- outcome{index: index, result: result, err: err}
		}(i)
	}
	close(start)
	waitCapabilityPolicyGroup(t, &wg, "concurrent policy updates with same expected version")
	close(outcomes)

	successes := 0
	conflicts := 0
	var winner outcome
	for got := range outcomes {
		switch {
		case got.err == nil:
			successes++
			winner = got
		case errors.Is(got.err, imdomain.ErrConflict):
			conflicts++
		default:
			t.Errorf("UpdatePolicy[%d] error = %v, want nil or ErrConflict", got.index, got.err)
		}
	}
	if successes != 1 || conflicts != workers-1 {
		t.Fatalf("update outcomes = %d success, %d conflict; want 1, %d", successes, conflicts, workers-1)
	}
	if winner.result.Version != 1 {
		t.Fatalf("winning version = %d, want 1", winner.result.Version)
	}
	wantCounts := capabilityPolicyCounts{versions: 2, headVersion: 1, headFound: true, audits: 1}
	if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != wantCounts {
		t.Fatalf("stored policy counts = %+v, want %+v", got, wantCounts)
	}

	current, err := env.service.GetCurrentPolicy(t.Context(), env.appID)
	if err != nil {
		t.Fatalf("GetCurrentPolicy() after concurrent updates error = %v", err)
	}
	if current.Version != 1 {
		t.Fatalf("current version = %d, want 1", current.Version)
	}
	_, currentHash, err := imdomain.ValidateAndHashPolicySnapshot(current.Snapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot(current) error = %v", err)
	}
	if currentHash != winner.result.SnapshotHash {
		t.Fatal("stored snapshot hash does not match the single winning update")
	}

	var versionRequestID, auditRequestID string
	if err := env.pool.QueryRow(t.Context(),
		`SELECT request_id FROM im_capability_policy_versions WHERE app_id = $1::uuid AND version = 1`,
		env.appID,
	).Scan(&versionRequestID); err != nil {
		t.Fatalf("query version request_id: %v", err)
	}
	if versionRequestID != inputs[winner.index].RequestID {
		t.Fatalf("version request_id = %q, want %q", versionRequestID, inputs[winner.index].RequestID)
	}
	if err := env.pool.QueryRow(t.Context(),
		`SELECT request_id FROM audit_events
		 WHERE app_id = $1::uuid AND event_type = 'im_capability_policy_updated'`,
		env.appID,
	).Scan(&auditRequestID); err != nil {
		t.Fatalf("query audit request_id: %v", err)
	}
	if auditRequestID != inputs[winner.index].RequestID {
		t.Fatalf("audit request_id = %q, want %q", auditRequestID, inputs[winner.index].RequestID)
	}
}

// Req: 能力策略判定模型; 基线版本与判定结果; 策略版本化与并发更新
// Type: adversarial
func TestCapabilityPolicyRepository_ConcurrentDecisionsNeverMixVersions(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	runCapabilityPolicyMixedLoad(t, env, 10, 3, 60)
}

// Req: 能力策略判定模型; 策略版本化与并发更新
// Type: adversarial
func TestCapabilityPolicyRepository_UpdateDoesNotDeadlockWithDecisions(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	runCapabilityPolicyMixedLoad(t, env, 15, 3, 40)
}

// Req: 能力判定端口与消息发送接入; 会话创建与后续能力接入
// Type: positive
func TestCapabilityPolicy_RealServiceAllowsMessagingThenDeniesUpdatedRule(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	messaging := env.messagingEnv()
	conversation := messaging.createDirectConversation(t, messaging.stack, messaging.actor[0], messaging.actor[1])
	baselineCurrent, err := env.service.GetCurrentPolicy(t.Context(), env.appID)
	if err != nil {
		t.Fatalf("GetCurrentPolicy() baseline error = %v", err)
	}
	if baselineCurrent.Version != 0 {
		t.Fatalf("baseline version = %d, want 0", baselineCurrent.Version)
	}
	if _, err := messaging.sendText(
		t.Context(),
		messaging.stack,
		messaging.actor[0],
		conversation.ID,
		"baseline-allowed-send",
		"hello",
	); err != nil {
		t.Fatalf("baseline send error = %v, want nil", err)
	}

	denyMember := imdomain.NewDefaultPolicySnapshot()
	feature := denyMember.Features[string(imdomain.CapabilityFeatureMessageSend)]
	role := imdomain.MemberRoleMember
	feature.Rules = []imdomain.CapabilityPolicyRule{{
		Role:   &role,
		Effect: imdomain.CapabilityPolicyEffectDeny,
	}}
	denyMember.Features[string(imdomain.CapabilityFeatureMessageSend)] = feature
	updated, err := env.service.UpdatePolicy(
		t.Context(),
		env.adminUpdateInput(0, denyMember, "req-real-service-deny-member"),
	)
	if err != nil {
		t.Fatalf("UpdatePolicy() error = %v", err)
	}
	if updated.Version != 1 {
		t.Fatalf("updated version = %d, want 1", updated.Version)
	}

	before := messaging.snapshotResidue(t, conversation.ID)
	_, err = messaging.sendText(
		t.Context(),
		messaging.stack,
		messaging.actor[0],
		conversation.ID,
		"updated-rule-denied-send",
		"hello",
	)
	if !errors.Is(err, imdomain.ErrForbidden) {
		t.Fatalf("send after deny rule error = %v, want ErrForbidden", err)
	}
	after := messaging.snapshotResidue(t, conversation.ID)
	assertResidueUnchanged(t, before, after)
}

// Req: 能力判定端口与消息发送接入; 策略版本化与并发更新
// Type: adversarial
func TestCapabilityPolicyRepository_ConcurrentSendsPolicyDeniedNoResidue(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	if _, err := env.service.UpdatePolicy(
		t.Context(),
		env.adminUpdateInput(0, capabilityPolicyDenyMessageSendSnapshot(), "req-deny-concurrent-sends"),
	); err != nil {
		t.Fatalf("UpdatePolicy() deny snapshot error = %v", err)
	}
	messaging := env.messagingEnv()
	conversation := messaging.createDirectConversation(t, messaging.stack, messaging.actor[0], messaging.actor[1])
	before := messaging.snapshotResidue(t, conversation.ID)

	const workers = 4
	start := make(chan struct{})
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			_, err := messaging.sendText(
				t.Context(),
				messaging.stack,
				messaging.actor[0],
				conversation.ID,
				fmt.Sprintf("denied-concurrent-%d", index),
				"hello",
			)
			switch {
			case err == nil:
				errCh <- fmt.Errorf("send %d succeeded, want ErrForbidden", index)
			case !errors.Is(err, imdomain.ErrForbidden):
				errCh <- fmt.Errorf("send %d error = %v, want ErrForbidden", index, err)
			default:
				errCh <- nil
			}
		}(i)
	}
	close(start)
	waitCapabilityPolicyGroup(t, &wg, "concurrent policy-denied sends")
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent denied send: %v", err)
		}
	}

	after := messaging.snapshotResidue(t, conversation.ID)
	assertResidueUnchanged(t, before, after)
	if got := messaging.recorder.Len(); got != 0 {
		t.Fatalf("recorder events = %d, want 0", got)
	}
	messages, idempotency := messaging.conversationRowCounts(t, conversation.ID)
	if messages != 0 || idempotency != 0 {
		t.Fatalf("message/idempotency rows = %d/%d, want 0/0", messages, idempotency)
	}
	want := capabilityPolicyCounts{versions: 2, headVersion: 1, headFound: true, audits: 1}
	if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != want {
		t.Fatalf("stored policy counts = %+v, want %+v", got, want)
	}
}

// Req: 策略版本化与并发更新; 策略变更审计
// Type: exception
func TestCapabilityPolicyCancelAndTimeout(t *testing.T) {
	t.Run("canceled authorize fails closed without baseline writes", func(t *testing.T) {
		env := newCapabilityPolicyEnv(t, nil)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		decision, err := env.service.Authorize(
			ctx,
			env.authorizeInput(env.appID, env.actor[0], imdomain.CapabilityFeatureMessageSend),
		)
		if decision.Allowed || decision.PolicyVersion != 0 {
			t.Fatalf("canceled decision = %+v, want denied version 0", decision)
		}
		requireIMServiceUnavailable(t, err, env.dbURL)
		want := capabilityPolicyCounts{versions: 0, headFound: false, audits: 0}
		if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != want {
			t.Fatalf("stored policy counts after canceled authorize = %+v, want %+v", got, want)
		}
	})

	t.Run("timed out update while head is locked rolls back completely", func(t *testing.T) {
		env := newCapabilityPolicyEnv(t, nil)
		if _, err := env.service.GetCurrentPolicy(t.Context(), env.appID); err != nil {
			t.Fatalf("GetCurrentPolicy() baseline error = %v", err)
		}

		lockTx := env.pool.gorm.WithContext(context.Background()).Begin()
		if lockTx.Error != nil {
			t.Fatalf("Begin() error = %v", lockTx.Error)
		}
		locked := true
		defer func() {
			if locked {
				_ = lockTx.Rollback().Error
			}
		}()
		if err := lockTx.Exec(
			`SELECT current_version FROM im_capability_policy_heads WHERE app_id = $1::uuid FOR UPDATE`,
			env.appID,
		).Error; err != nil {
			t.Fatalf("lock policy head: %v", err)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		defer cancel()
		snapshot := capabilityPolicyVariantSnapshot(0)
		_, err := env.service.UpdatePolicy(ctx, env.adminUpdateInput(0, snapshot, "req-timeout-update"))
		requireIMServiceUnavailable(t, err, env.dbURL)

		wantBefore := capabilityPolicyCounts{versions: 1, headVersion: 0, headFound: true, audits: 0}
		if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != wantBefore {
			t.Fatalf("stored policy counts after timed out update = %+v, want %+v", got, wantBefore)
		}

		if err := lockTx.Rollback().Error; err != nil {
			t.Fatalf("release policy head lock: %v", err)
		}
		locked = false

		result, err := env.service.UpdatePolicy(
			t.Context(),
			env.adminUpdateInput(0, snapshot, "req-after-timeout-update"),
		)
		if err != nil {
			t.Fatalf("UpdatePolicy() after release error = %v", err)
		}
		if result.Version != 1 {
			t.Fatalf("UpdatePolicy() version after release = %d, want 1", result.Version)
		}
		wantAfter := capabilityPolicyCounts{versions: 2, headVersion: 1, headFound: true, audits: 1}
		if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != wantAfter {
			t.Fatalf("stored policy counts after retry = %+v, want %+v", got, wantAfter)
		}
	})
}

type capabilityPolicySignalService struct {
	service *serviceim.CapabilityPolicyService
	entered chan struct{}
	once    sync.Once
}

func (s *capabilityPolicySignalService) GetCurrentPolicy(
	ctx context.Context,
	appID string,
) (imdomain.CapabilityPolicyCurrent, error) {
	return s.service.GetCurrentPolicy(ctx, appID)
}

func (s *capabilityPolicySignalService) UpdatePolicy(
	ctx context.Context,
	input imdomain.CapabilityPolicyUpdateInput,
) (imdomain.CapabilityPolicyUpdateResult, error) {
	s.once.Do(func() { close(s.entered) })
	return s.service.UpdatePolicy(ctx, input)
}

func newCapabilityPolicyGatewayServer(
	t *testing.T,
	env *capabilityPolicyEnv,
	actor messagingActor,
	policy imhandler.CapabilityPolicyService,
	cfg config.Config,
	out *lockedBuffer,
	closeResources func(),
) *app.Server {
	t.Helper()
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  out,
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	authorizer, err := serviceim.NewScopePolicyAdminAuthorizer()
	if err != nil {
		t.Fatalf("NewScopePolicyAdminAuthorizer() error = %v", err)
	}
	identity := env.identity(actor)
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(requestcontext.WithIdentity(c.Request.Context(), identity))
		c.Next()
	}
	register := func(group *gin.RouterGroup) {
		imhandler.NewCapabilityPolicyHandler(policy, authorizer).Register(group)
	}
	srv, err := app.NewServerWithOptions(cfg, logger, imReadyProbe{}, closeResources, app.ServerOptions{
		ProtectedAuth:   auth,
		ProtectedRoutes: []func(*gin.RouterGroup){register},
	})
	if err != nil {
		t.Fatalf("NewServerWithOptions() error = %v", err)
	}
	return srv
}

func startCapabilityPolicyPutRequest(client *http.Client, addr, body string) <-chan imHTTPOutcome {
	outcomes := make(chan imHTTPOutcome, 1)
	go func() {
		req, err := http.NewRequestWithContext(
			context.Background(),
			http.MethodPut,
			"http://"+addr+"/v1/im/capability-policy",
			strings.NewReader(body),
		)
		if err != nil {
			outcomes <- imHTTPOutcome{err: err}
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			outcomes <- imHTTPOutcome{err: err}
			return
		}
		defer resp.Body.Close()
		payload, readErr := io.ReadAll(resp.Body)
		outcomes <- imHTTPOutcome{status: resp.StatusCode, body: string(payload), err: readErr}
	}()
	return outcomes
}

type capabilityPolicyCloseOutcome struct {
	counts capabilityPolicyCounts
	err    error
}

// Req: 策略版本化与并发更新; 策略变更审计; 生命周期
// Type: adversarial
func TestShutdownInFlightPolicyUpdate(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	observer := openIMMessagingPool(t, env.dbURL, nil)
	if _, err := env.service.GetCurrentPolicy(t.Context(), env.appID); err != nil {
		t.Fatalf("GetCurrentPolicy() baseline error = %v", err)
	}
	entered := make(chan struct{})
	signalService := &capabilityPolicySignalService{service: env.service, entered: entered}

	closedCh := make(chan struct{})
	closedResult := make(chan capabilityPolicyCloseOutcome, 1)
	closeResources := func() {
		env.pool.Close()
		counts, err := queryCapabilityPolicyCounts(observer, env.appID)
		closedResult <- capabilityPolicyCloseOutcome{counts: counts, err: err}
		close(closedCh)
	}

	var logs lockedBuffer
	srv := newCapabilityPolicyGatewayServer(
		t,
		env,
		env.actor[0],
		signalService,
		imGatewayServerConfig(),
		&logs,
		closeResources,
	)
	rawListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	listener := newIMSignalListener(rawListener)
	t.Cleanup(func() { _ = listener.Close() })

	serverCtx, cancelServer := context.WithCancel(context.Background())
	defer cancelServer()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(serverCtx, listener) }()

	lockTx := observer.gorm.WithContext(context.Background()).Begin()
	if lockTx.Error != nil {
		t.Fatalf("Begin() error = %v", lockTx.Error)
	}
	locked := true
	defer func() {
		if locked {
			_ = lockTx.Rollback().Error
		}
	}()
	if err := lockTx.Exec(
		`SELECT current_version FROM im_capability_policy_heads WHERE app_id = $1::uuid FOR UPDATE`,
		env.appID,
	).Error; err != nil {
		t.Fatalf("lock policy head: %v", err)
	}

	transport := &http.Transport{DisableKeepAlives: true}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Timeout: 10 * time.Second, Transport: transport}
	body := capabilityPolicyUpdateRequestBody(t, 0, capabilityPolicyVariantSnapshot(0))
	outcomes := startCapabilityPolicyPutRequest(client, listener.Addr().String(), body)
	waitIMSignal(t, entered, "in-flight policy update to enter service")

	cancelServer()
	waitIMSignal(t, listener.closed, "listener close during graceful policy shutdown")
	select {
	case err := <-serveErr:
		t.Fatalf("Serve() returned before in-flight policy update completed: %v", err)
	default:
	}
	select {
	case <-closedCh:
		t.Fatal("closeResources called before in-flight policy update completed")
	default:
	}

	if err := lockTx.Rollback().Error; err != nil {
		t.Fatalf("release policy head lock: %v", err)
	}
	locked = false

	outcome := waitIMValue(t, outcomes, "in-flight policy update HTTP response")
	if outcome.err != nil {
		t.Fatalf("in-flight request error = %v", outcome.err)
	}
	if outcome.status != http.StatusOK {
		t.Fatalf("in-flight status = %d, want 200; body=%s", outcome.status, outcome.body)
	}
	var responseBody map[string]any
	if err := json.Unmarshal([]byte(outcome.body), &responseBody); err != nil {
		t.Fatalf("response is not a JSON object: %v; body=%s", err, outcome.body)
	}
	if responseBody["version"] != float64(1) {
		t.Fatalf("in-flight response version = %v, want 1", responseBody["version"])
	}
	if err := waitIMValue(t, serveErr, "Serve() return after graceful shutdown"); err != nil {
		t.Fatalf("Serve() error = %v, want nil", err)
	}
	waitIMSignal(t, closedCh, "closeResources after graceful shutdown")
	closed := waitIMValue(t, closedResult, "policy counts at resource close")
	if closed.err != nil {
		t.Fatalf("query policy counts at close: %v", closed.err)
	}
	want := capabilityPolicyCounts{versions: 2, headVersion: 1, headFound: true, audits: 1}
	if closed.counts != want {
		t.Fatalf("policy counts at close = %+v, want %+v", closed.counts, want)
	}
	assertIMTextExcludes(t, "logs", logs.String(), []string{
		env.dbURL,
		"postgres://",
		"password",
		"allowed_actor_types",
		"default_effect",
	})
}

// Req: 迁移/权限/生命周期
// Type: adversarial
func TestCapabilityPolicyLeavesNoGoroutines(t *testing.T) {
	baseline := goleak.IgnoreCurrent()
	t.Cleanup(func() { goleak.VerifyNone(t, baseline) })

	env := newCapabilityPolicyEnv(t, nil)
	if _, err := env.service.GetCurrentPolicy(t.Context(), env.appID); err != nil {
		t.Fatalf("GetCurrentPolicy() error = %v", err)
	}
	if _, err := env.service.UpdatePolicy(
		t.Context(),
		env.adminUpdateInput(0, capabilityPolicyVariantSnapshot(0), "req-goleak-update"),
	); err != nil {
		t.Fatalf("UpdatePolicy() error = %v", err)
	}
	decision, err := env.service.Authorize(
		t.Context(),
		env.authorizeInput(env.appID, env.actor[0], imdomain.CapabilityFeatureMessageSend),
	)
	if err != nil {
		t.Fatalf("Authorize() error = %v", err)
	}
	if !decision.Allowed || decision.PolicyVersion != 1 {
		t.Fatalf("Authorize() decision = %+v, want allowed version 1", decision)
	}
}

// Req: 策略版本化与并发更新; 数据量
// Type: supplementary
func TestCapabilityPolicyCurrentLookup100kVersions(t *testing.T) {
	env := newCapabilityPolicyEnv(t, imVolumePoolConfig)
	baseline := imdomain.NewDefaultPolicySnapshot()
	canonical, hash, err := imdomain.ValidateAndHashPolicySnapshot(baseline)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	const lastVersion = 99999

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := env.pool.Exec(ctx, `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		SELECT $1::uuid, g, $2::jsonb, $3::bytea, $4::timestamptz + (g * interval '1 second')
		FROM generate_series(0, $5) AS g`,
		env.appID, string(canonical), hash[:], env.clock.Now(), lastVersion); err != nil {
		t.Fatalf("bulk insert policy versions: %v", err)
	}
	if err := env.pool.Exec(ctx, `INSERT INTO im_capability_policy_heads
		(app_id, current_version, updated_at)
		VALUES ($1::uuid, $2, $3::timestamptz)`,
		env.appID, lastVersion, env.clock.Now()); err != nil {
		t.Fatalf("insert policy head: %v", err)
	}
	if err := env.pool.Exec(ctx, `ANALYZE im_capability_policy_versions`); err != nil {
		t.Fatalf("ANALYZE im_capability_policy_versions: %v", err)
	}
	if err := env.pool.Exec(ctx, `ANALYZE im_capability_policy_heads`); err != nil {
		t.Fatalf("ANALYZE im_capability_policy_heads: %v", err)
	}

	query := `SELECT v.app_id, v.version, v.snapshot, v.snapshot_hash,
		       v.created_by_principal_id, v.created_by_principal_type,
		       v.request_id, v.created_at
		FROM im_capability_policy_heads h
		JOIN im_capability_policy_versions v
		  ON v.app_id = h.app_id
		 AND v.version = h.current_version
		WHERE h.app_id = $1::uuid`
	plan := explainIMQuery(t, env.pool, query, env.appID)
	assertIMPlanUsesIndex(
		t,
		"current capability policy lookup",
		plan,
		"im_capability_policy_versions_pk",
		"im_capability_policy_versions",
	)

	record, found, err := env.repo.GetCurrentVersion(t.Context(), env.appID)
	if err != nil {
		t.Fatalf("GetCurrentVersion() error = %v", err)
	}
	if !found || record.Version != lastVersion {
		t.Fatalf("GetCurrentVersion() = (found=%t, version=%d), want (true, %d)", found, record.Version, lastVersion)
	}
	_, recordHash, err := imdomain.ValidateAndHashPolicySnapshot(record.Snapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	if recordHash != hash {
		t.Fatal("current snapshot hash does not match stored baseline hash")
	}
	decision, err := env.service.Authorize(
		t.Context(),
		env.authorizeInput(env.appID, env.actor[0], imdomain.CapabilityFeatureMessageSend),
	)
	if err != nil {
		t.Fatalf("Authorize() error = %v", err)
	}
	if !decision.Allowed || decision.PolicyVersion != lastVersion {
		t.Fatalf("Authorize() decision = %+v, want allowed version %d", decision, lastVersion)
	}
}

// Req: 策略管理授权与租户隔离; 策略版本化与并发更新
// Type: security
func TestCapabilityPolicy_CrossAppIsolation(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	otherAppID, otherActors := createMessagingActors(t, env.pool, "im-policy-other", 1)
	deny := capabilityPolicyDenyMessageSendSnapshot()
	if _, err := env.service.UpdatePolicy(
		t.Context(),
		env.adminUpdateInput(0, deny, "req-app-a-deny"),
	); err != nil {
		t.Fatalf("UpdatePolicy(app A) error = %v", err)
	}

	otherCurrent, err := env.service.GetCurrentPolicy(t.Context(), otherAppID)
	if err != nil {
		t.Fatalf("GetCurrentPolicy(other app) error = %v", err)
	}
	if otherCurrent.AppID != otherAppID || otherCurrent.Version != 0 {
		t.Fatalf("other app baseline = %+v, want app %q version 0", otherCurrent, otherAppID)
	}
	otherDecision, err := env.service.Authorize(
		t.Context(),
		env.authorizeInput(otherAppID, otherActors[0], imdomain.CapabilityFeatureMessageSend),
	)
	if err != nil {
		t.Fatalf("Authorize(other app) error = %v", err)
	}
	if !otherDecision.Allowed || otherDecision.PolicyVersion != 0 {
		t.Fatalf("other app decision = %+v, want allowed version 0 (unaffected by app A)", otherDecision)
	}
	appADecision, err := env.service.Authorize(
		t.Context(),
		env.authorizeInput(env.appID, env.actor[0], imdomain.CapabilityFeatureMessageSend),
	)
	if err != nil {
		t.Fatalf("Authorize(app A) error = %v", err)
	}
	if appADecision.Allowed || appADecision.PolicyVersion != 1 {
		t.Fatalf("app A decision = %+v, want denied version 1", appADecision)
	}

	variant := capabilityPolicyVariantSnapshot(0)
	resultOther, err := env.service.UpdatePolicy(
		t.Context(),
		env.updateInputFor(otherAppID, otherActors[0].PrincipalID, 0, variant, "req-app-b-update"),
	)
	if err != nil {
		t.Fatalf("UpdatePolicy(other app) error = %v", err)
	}
	if resultOther.Version != 1 {
		t.Fatalf("other app updated version = %d, want 1", resultOther.Version)
	}
	afterOtherDecision, err := env.service.Authorize(
		t.Context(),
		env.authorizeInput(otherAppID, otherActors[0], imdomain.CapabilityFeatureMessageSend),
	)
	if err != nil {
		t.Fatalf("Authorize(other app) after update error = %v", err)
	}
	if !afterOtherDecision.Allowed || afterOtherDecision.PolicyVersion != 1 {
		t.Fatalf("other app decision after update = %+v, want allowed version 1", afterOtherDecision)
	}

	currentA, err := env.service.GetCurrentPolicy(t.Context(), env.appID)
	if err != nil {
		t.Fatalf("GetCurrentPolicy(app A) error = %v", err)
	}
	if currentA.Version != 1 {
		t.Fatalf("app A version after app B update = %d, want 1", currentA.Version)
	}
	if got := currentA.Snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)].DefaultEffect; got != imdomain.CapabilityPolicyEffectDeny {
		t.Fatalf("app A message send default_effect = %q, want DENY (app B update must not affect app A)", got)
	}
	appADecisionAfter, err := env.service.Authorize(
		t.Context(),
		env.authorizeInput(env.appID, env.actor[0], imdomain.CapabilityFeatureMessageSend),
	)
	if err != nil {
		t.Fatalf("Authorize(app A) after other app update error = %v", err)
	}
	if appADecisionAfter.Allowed || appADecisionAfter.PolicyVersion != 1 {
		t.Fatalf("app A decision after other app update = %+v, want denied version 1", appADecisionAfter)
	}

	want := capabilityPolicyCounts{versions: 2, headVersion: 1, headFound: true, audits: 1}
	for _, appID := range []string{env.appID, otherAppID} {
		if got := capabilityPolicyCountsFor(t, env.pool, appID); got != want {
			t.Fatalf("app %s stored policy counts = %+v, want %+v", appID, got, want)
		}
		var resourceID string
		if err := env.pool.QueryRow(t.Context(),
			`SELECT resource_id::text FROM audit_events
			 WHERE app_id = $1::uuid AND event_type = 'im_capability_policy_updated'`,
			appID,
		).Scan(&resourceID); err != nil {
			t.Fatalf("query audit resource_id for app %s: %v", appID, err)
		}
		if resourceID != appID {
			t.Fatalf("audit resource_id for app %s = %q, want %q", appID, resourceID, appID)
		}
	}
}

// Req: 策略管理授权与租户隔离; 策略输入校验; 策略变更审计
// Type: security
func TestCapabilityPolicy_SQLInjectionParameters(t *testing.T) {
	env := newCapabilityPolicyEnv(t, nil)
	const injectionRequestID = `req-inject'); DROP TABLE im_capability_policy_versions; --`
	snapshot := capabilityPolicyVariantSnapshot(0)
	result, err := env.service.UpdatePolicy(
		t.Context(),
		env.adminUpdateInput(0, snapshot, injectionRequestID),
	)
	if err != nil {
		t.Fatalf("UpdatePolicy() with injection-shaped request id error = %v", err)
	}
	if result.Version != 1 {
		t.Fatalf("UpdatePolicy() version = %d, want 1", result.Version)
	}

	var versionRequestID, auditRequestID string
	if err := env.pool.QueryRow(t.Context(),
		`SELECT request_id FROM im_capability_policy_versions WHERE app_id = $1::uuid AND version = 1`,
		env.appID,
	).Scan(&versionRequestID); err != nil {
		t.Fatalf("query version request_id: %v", err)
	}
	if versionRequestID != injectionRequestID {
		t.Fatalf("stored version request_id = %q, want literal %q", versionRequestID, injectionRequestID)
	}
	if err := env.pool.QueryRow(t.Context(),
		`SELECT request_id FROM audit_events
		 WHERE app_id = $1::uuid AND event_type = 'im_capability_policy_updated'`,
		env.appID,
	).Scan(&auditRequestID); err != nil {
		t.Fatalf("query audit request_id: %v", err)
	}
	if auditRequestID != injectionRequestID {
		t.Fatalf("stored audit request_id = %q, want literal %q", auditRequestID, injectionRequestID)
	}

	const injectionAppID = `00000000-0000-7000-8000-000000000001' OR '1'='1`
	if _, found, err := env.repo.GetCurrentVersion(t.Context(), injectionAppID); !errors.Is(err, imdomain.ErrInvalidRequest) || found {
		t.Fatalf("GetCurrentVersion(injection app id) = (found=%t, err=%v), want (false, ErrInvalidRequest)", found, err)
	}
	if _, _, err := env.repo.GetCurrentVersionForUpdate(t.Context(), injectionAppID); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("GetCurrentVersionForUpdate(injection app id) error = %v, want ErrInvalidRequest", err)
	}
	_, hash, err := imdomain.ValidateAndHashPolicySnapshot(snapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	if err := env.repo.CreateBaselineIfAbsent(t.Context(), injectionAppID, snapshot, hash, env.clock.Now()); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("CreateBaselineIfAbsent(injection app id) error = %v, want ErrInvalidRequest", err)
	}

	maliciousPrincipal := env.adminUpdateInput(1, capabilityPolicyVariantSnapshot(1), "req-inject-principal")
	maliciousPrincipal.PrincipalID = `019a4d8e-0000-7000-8000-000000000002'; UPDATE audit_events SET event_type='pwned'; --`
	if _, err := env.service.UpdatePolicy(t.Context(), maliciousPrincipal); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("UpdatePolicy(injection principal id) error = %v, want ErrInvalidRequest", err)
	}

	want := capabilityPolicyCounts{versions: 2, headVersion: 1, headFound: true, audits: 1}
	if got := capabilityPolicyCountsFor(t, env.pool, env.appID); got != want {
		t.Fatalf("stored policy counts after injection attempts = %+v, want %+v", got, want)
	}
	current, err := env.service.GetCurrentPolicy(t.Context(), env.appID)
	if err != nil {
		t.Fatalf("GetCurrentPolicy() after injection attempts error = %v", err)
	}
	if current.Version != 1 {
		t.Fatalf("current version after injection attempts = %d, want 1", current.Version)
	}
}
