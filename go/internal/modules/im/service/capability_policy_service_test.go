package im

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

type fakeCapabilityPolicyRepository struct {
	log *serviceCallLog

	versions     map[string][]imdomain.CapabilityPolicyVersionRecord
	heads        map[string]int64
	getErr       error
	lockErr      error
	createErr    error
	createVerErr error
	updateErr    error
	baselineErr  error
}

func newFakeCapabilityPolicyRepository(t *testing.T, log *serviceCallLog) *fakeCapabilityPolicyRepository {
	t.Helper()
	return &fakeCapabilityPolicyRepository{
		log:      log,
		versions: map[string][]imdomain.CapabilityPolicyVersionRecord{},
		heads:    map[string]int64{},
	}
}

func (f *fakeCapabilityPolicyRepository) CreateBaselineIfAbsent(ctx context.Context, appID string, snapshot imdomain.CapabilityPolicySnapshot, hash [32]byte, createdAt time.Time) error {
	f.log.add(ctx, "CreateBaselineIfAbsent")
	if f.baselineErr != nil {
		return f.baselineErr
	}
	if _, ok := f.heads[appID]; ok {
		return nil
	}
	f.versions[appID] = append(f.versions[appID], imdomain.CapabilityPolicyVersionRecord{
		AppID:        appID,
		Version:      imdomain.CapabilityPolicyBaselineVersion,
		Snapshot:     snapshot,
		SnapshotHash: hash,
		CreatedAt:    createdAt,
	})
	f.heads[appID] = imdomain.CapabilityPolicyBaselineVersion
	return nil
}

func (f *fakeCapabilityPolicyRepository) GetCurrentVersionForUpdate(ctx context.Context, appID string) (int64, bool, error) {
	f.log.add(ctx, "GetCurrentVersionForUpdate")
	if f.lockErr != nil {
		return 0, false, f.lockErr
	}
	version, ok := f.heads[appID]
	return version, ok, nil
}

func (f *fakeCapabilityPolicyRepository) GetCurrentVersion(ctx context.Context, appID string) (imdomain.CapabilityPolicyVersionRecord, bool, error) {
	f.log.add(ctx, "GetCurrentVersion")
	if f.getErr != nil {
		return imdomain.CapabilityPolicyVersionRecord{}, false, f.getErr
	}
	head, ok := f.heads[appID]
	if !ok {
		return imdomain.CapabilityPolicyVersionRecord{}, false, nil
	}
	for _, record := range f.versions[appID] {
		if record.Version == head {
			return record, true, nil
		}
	}
	return imdomain.CapabilityPolicyVersionRecord{}, false, nil
}

func (f *fakeCapabilityPolicyRepository) CreateVersionAndUpdateHead(ctx context.Context, record imdomain.CapabilityPolicyVersionRecord, expectedVersion int64, updatedAt time.Time) error {
	f.log.add(ctx, "CreateVersionAndUpdateHead")
	if f.createVerErr != nil {
		return f.createVerErr
	}
	head, ok := f.heads[record.AppID]
	if !ok || head != expectedVersion {
		return imdomain.ErrConflict
	}
	f.versions[record.AppID] = append(f.versions[record.AppID], record)
	f.heads[record.AppID] = record.Version
	return nil
}

func (f *fakeCapabilityPolicyRepository) snapshot() (map[string][]imdomain.CapabilityPolicyVersionRecord, map[string]int64) {
	versions := make(map[string][]imdomain.CapabilityPolicyVersionRecord, len(f.versions))
	for appID, records := range f.versions {
		versions[appID] = append([]imdomain.CapabilityPolicyVersionRecord(nil), records...)
	}
	heads := make(map[string]int64, len(f.heads))
	for appID, version := range f.heads {
		heads[appID] = version
	}
	return versions, heads
}

func (f *fakeCapabilityPolicyRepository) restore(versions map[string][]imdomain.CapabilityPolicyVersionRecord, heads map[string]int64) {
	f.versions = versions
	f.heads = heads
}

type fakePolicyTransactor struct {
	repo      *fakeCapabilityPolicyRepository
	calls     int
	commits   int
	rollbacks int
}

func (f *fakePolicyTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	versions, heads := f.repo.snapshot()
	txCtx := context.WithValue(ctx, serviceTxMarkerKey{}, true)
	if err := fn(txCtx); err != nil {
		f.repo.restore(versions, heads)
		f.rollbacks++
		return err
	}
	f.commits++
	return nil
}

type fakePolicyAuditEventCreator struct {
	log    *serviceCallLog
	events []imdomain.PolicyAuditEvent
	err    error
}

func (f *fakePolicyAuditEventCreator) CreatePolicyAuditEvent(ctx context.Context, event imdomain.PolicyAuditEvent) error {
	f.log.add(ctx, "CreatePolicyAuditEvent")
	f.events = append(f.events, event)
	return f.err
}

type fakePolicyAdminAuthorizer struct {
	called bool
	input  imdomain.PolicyAdminInput
	err    error
}

func (f *fakePolicyAdminAuthorizer) AuthorizePolicyAdmin(_ context.Context, input imdomain.PolicyAdminInput) error {
	f.called = true
	f.input = input
	return f.err
}

type capabilityPolicyServiceFixture struct {
	service    *CapabilityPolicyService
	log        *serviceCallLog
	repo       *fakeCapabilityPolicyRepository
	transactor *fakePolicyTransactor
	audit      *fakePolicyAuditEventCreator
	admin      *fakePolicyAdminAuthorizer
	clock      *fakeServiceClock
	now        time.Time
}

func newCapabilityPolicyServiceFixture(t *testing.T) *capabilityPolicyServiceFixture {
	t.Helper()
	now := time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC)
	log := &serviceCallLog{}
	repo := newFakeCapabilityPolicyRepository(t, log)
	transactor := &fakePolicyTransactor{repo: repo}
	audit := &fakePolicyAuditEventCreator{log: log}
	admin := &fakePolicyAdminAuthorizer{}
	clock := &fakeServiceClock{now: now}
	return &capabilityPolicyServiceFixture{
		service:    NewCapabilityPolicyService(repo, transactor, audit, admin, clock),
		log:        log,
		repo:       repo,
		transactor: transactor,
		audit:      audit,
		admin:      admin,
		clock:      clock,
		now:        now,
	}
}

func defaultPolicyTestSnapshot() imdomain.CapabilityPolicySnapshot {
	return imdomain.NewDefaultPolicySnapshot()
}

func changedMessageSendPolicySnapshot(t *testing.T) imdomain.CapabilityPolicySnapshot {
	t.Helper()
	snapshot := imdomain.NewDefaultPolicySnapshot()
	policy := snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	policy.DefaultEffect = imdomain.CapabilityPolicyEffectDeny
	snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = policy
	return snapshot
}

func defaultPolicyTestInput(feature imdomain.CapabilityFeature) imdomain.CapabilityPolicyInput {
	return imdomain.CapabilityPolicyInput{
		AppID:            testAppID,
		PrincipalID:      testPrincipalID,
		ParticipantID:    testParticipantID,
		PrincipalType:    imdomain.ParticipantTypeHuman,
		ConversationID:   testConversationID,
		ConversationRole: imdomain.MemberRoleMember,
		ConversationType: imdomain.ConversationTypeGroup,
		Feature:          feature,
		MessageType:      imdomain.MessageTypeText,
	}
}

func policyUpdateTestInput(t *testing.T, snapshot imdomain.CapabilityPolicySnapshot) imdomain.CapabilityPolicyUpdateInput {
	t.Helper()
	return imdomain.CapabilityPolicyUpdateInput{
		AppID:           testAppID,
		PrincipalID:     testPrincipalID,
		PrincipalType:   imdomain.ParticipantTypeHuman,
		Scopes:          []string{"im", "im_admin"},
		RequestID:       "req-policy-update-1",
		ExpectedVersion: 0,
		Snapshot:        snapshot,
	}
}

func seedDefaultPolicyBaseline(t *testing.T, repo *fakeCapabilityPolicyRepository) {
	t.Helper()
	baseline := defaultPolicyTestSnapshot()
	_, hash, err := imdomain.ValidateAndHashPolicySnapshot(baseline)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	repo.versions[testAppID] = []imdomain.CapabilityPolicyVersionRecord{{
		AppID:        testAppID,
		Version:      imdomain.CapabilityPolicyBaselineVersion,
		Snapshot:     baseline,
		SnapshotHash: hash,
		CreatedAt:    time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
	}}
	repo.heads[testAppID] = imdomain.CapabilityPolicyBaselineVersion
}

// Req: 基线版本与判定结果; 能力判定端口与消息发送接入
// Type: positive
func TestCapabilityPolicyService_AuthorizeEnsuresBaselineAndReturnsVersion(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	decision, err := f.service.Authorize(t.Context(), defaultPolicyTestInput(imdomain.CapabilityFeatureMessageSend))
	if err != nil {
		t.Fatalf("Authorize() error = %v", err)
	}
	if !decision.Allowed || decision.PolicyVersion != imdomain.CapabilityPolicyBaselineVersion {
		t.Fatalf("Authorize() decision = %+v, want allowed version 0", decision)
	}
	wantCalls := []string{"GetCurrentVersion", "CreateBaselineIfAbsent", "GetCurrentVersion"}
	if !slices.Equal(f.log.names, wantCalls) {
		t.Fatalf("repo call order = %v, want %v", f.log.names, wantCalls)
	}
	if len(f.log.nonTx) != 0 {
		t.Fatalf("repo calls outside transaction = %v", f.log.nonTx)
	}
	if f.transactor.commits != 1 || f.transactor.rollbacks != 0 {
		t.Fatalf("transactor commits=%d rollbacks=%d, want 1/0", f.transactor.commits, f.transactor.rollbacks)
	}
	if got := f.repo.heads[testAppID]; got != imdomain.CapabilityPolicyBaselineVersion {
		t.Fatalf("head version = %d, want 0", got)
	}
}

// Req: 基线版本与判定结果
// Type: positive
func TestCapabilityPolicyService_GetCurrentPolicyEnsuresBaseline(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	current, err := f.service.GetCurrentPolicy(t.Context(), testAppID)
	if err != nil {
		t.Fatalf("GetCurrentPolicy() error = %v", err)
	}
	if current.AppID != testAppID || current.Version != imdomain.CapabilityPolicyBaselineVersion {
		t.Fatalf("GetCurrentPolicy() = %+v, want app %s version 0", current, testAppID)
	}
	_, wantHash, err := imdomain.ValidateAndHashPolicySnapshot(defaultPolicyTestSnapshot())
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	if current.SnapshotHash != wantHash {
		t.Fatalf("GetCurrentPolicy() snapshot hash = %x, want %x", current.SnapshotHash, wantHash)
	}
	if !slices.Equal(f.log.names, []string{"GetCurrentVersion", "CreateBaselineIfAbsent", "GetCurrentVersion"}) {
		t.Fatalf("repo call order = %v", f.log.names)
	}
	if f.transactor.commits != 1 {
		t.Fatalf("transactor commits = %d, want 1", f.transactor.commits)
	}
}

// Req: 策略版本化与并发更新; 策略变更审计
// Type: positive
func TestCapabilityPolicyService_UpdatePolicyCreatesVersionAndAudit(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	seedDefaultPolicyBaseline(t, f.repo)
	snapshot := changedMessageSendPolicySnapshot(t)
	result, err := f.service.UpdatePolicy(t.Context(), policyUpdateTestInput(t, snapshot))
	if err != nil {
		t.Fatalf("UpdatePolicy() error = %v", err)
	}
	if result.Version != 1 {
		t.Fatalf("UpdatePolicy() version = %d, want 1", result.Version)
	}
	_, wantHash, err := imdomain.ValidateAndHashPolicySnapshot(snapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	if result.SnapshotHash != wantHash {
		t.Fatalf("UpdatePolicy() hash = %x, want %x", result.SnapshotHash, wantHash)
	}
	if !f.admin.called || f.admin.input.AppID != testAppID || f.admin.input.PrincipalID != testPrincipalID ||
		!slices.Equal(f.admin.input.Scopes, []string{"im", "im_admin"}) {
		t.Fatalf("authorizer input = %+v (called=%t)", f.admin.input, f.admin.called)
	}
	if len(f.audit.events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(f.audit.events))
	}
	event := f.audit.events[0]
	if event.AppID != testAppID || event.ActorPrincipalID != testPrincipalID ||
		event.PreviousVersion != 0 || event.Version != 1 ||
		event.SnapshotHash != wantHash || event.RequestID != "req-policy-update-1" {
		t.Fatalf("audit event = %+v", event)
	}
	if !slices.Equal(event.ChangedFeatures, []imdomain.CapabilityFeature{imdomain.CapabilityFeatureMessageSend}) {
		t.Fatalf("changed features = %v, want [im.message.send]", event.ChangedFeatures)
	}
	if event.CreatedAt != f.now {
		t.Fatalf("audit createdAt = %v, want %v", event.CreatedAt, f.now)
	}
	records := f.repo.versions[testAppID]
	if len(records) != 2 {
		t.Fatalf("stored versions = %d, want 2", len(records))
	}
	created := records[1]
	if created.CreatedByPrincipalID == nil || *created.CreatedByPrincipalID != testPrincipalID ||
		created.CreatedByPrincipalType == nil || *created.CreatedByPrincipalType != imdomain.ParticipantTypeHuman ||
		created.RequestID == nil || *created.RequestID != "req-policy-update-1" {
		t.Fatalf("created version metadata = %+v", created)
	}
	if len(f.log.nonTx) != 0 {
		t.Fatalf("calls outside transaction = %v", f.log.nonTx)
	}
	if f.transactor.commits != 1 || f.transactor.rollbacks != 0 {
		t.Fatalf("transactor commits=%d rollbacks=%d, want 1/0", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 能力策略判定模型; 能力判定端口与消息发送接入
// Type: positive
func TestCapabilityPolicyService_AuthorizePassesContextWithoutMembershipLookup(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	snapshot := defaultPolicyTestSnapshot()
	policy := snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)]
	policy.DefaultEffect = imdomain.CapabilityPolicyEffectDeny
	adminRole := imdomain.MemberRoleAdmin
	groupType := imdomain.ConversationTypeGroup
	policy.Rules = []imdomain.CapabilityPolicyRule{{
		Role:             &adminRole,
		ConversationType: &groupType,
		Effect:           imdomain.CapabilityPolicyEffectAllow,
	}}
	snapshot.Features[string(imdomain.CapabilityFeatureMessageSend)] = policy
	seedDefaultPolicyBaseline(t, f.repo)
	_, hash, err := imdomain.ValidateAndHashPolicySnapshot(snapshot)
	if err != nil {
		t.Fatalf("ValidateAndHashPolicySnapshot() error = %v", err)
	}
	record := f.repo.versions[testAppID][0]
	record.Snapshot = snapshot
	record.SnapshotHash = hash
	f.repo.versions[testAppID][0] = record

	tests := []struct {
		name     string
		role     imdomain.MemberRole
		convType imdomain.ConversationType
		want     bool
	}{
		{name: "admin in group allowed", role: imdomain.MemberRoleAdmin, convType: imdomain.ConversationTypeGroup, want: true},
		{name: "member in group denied", role: imdomain.MemberRoleMember, convType: imdomain.ConversationTypeGroup, want: false},
		{name: "admin in direct denied", role: imdomain.MemberRoleAdmin, convType: imdomain.ConversationTypeDirect, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := defaultPolicyTestInput(imdomain.CapabilityFeatureMessageSend)
			input.ConversationRole = tt.role
			input.ConversationType = tt.convType
			decision, err := f.service.Authorize(t.Context(), input)
			if err != nil {
				t.Fatalf("Authorize() error = %v", err)
			}
			if decision.Allowed != tt.want {
				t.Fatalf("Authorize() allowed = %t, want %t", decision.Allowed, tt.want)
			}
			if slices.Contains(f.log.names, "FindMember") {
				t.Fatalf("policy evaluation queried conversation membership: %v", f.log.names)
			}
		})
	}
}

// Req: 策略版本化与并发更新
// Type: negative
func TestCapabilityPolicyService_UpdatePolicyRejectsStaleExpectedVersion(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	seedDefaultPolicyBaseline(t, f.repo)
	input := policyUpdateTestInput(t, changedMessageSendPolicySnapshot(t))
	input.ExpectedVersion = 7
	if _, err := f.service.UpdatePolicy(t.Context(), input); !errors.Is(err, imdomain.ErrConflict) {
		t.Fatalf("UpdatePolicy() error = %v, want ErrConflict", err)
	}
	if len(f.repo.versions[testAppID]) != 1 || f.repo.heads[testAppID] != 0 {
		t.Fatalf("stale update wrote versions=%d head=%d", len(f.repo.versions[testAppID]), f.repo.heads[testAppID])
	}
	if len(f.audit.events) != 0 {
		t.Fatalf("audit events = %d, want 0", len(f.audit.events))
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transactor commits=%d rollbacks=%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 策略输入校验
// Type: negative
func TestCapabilityPolicyService_UpdatePolicyRejectsInvalidBeforeLock(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	seedDefaultPolicyBaseline(t, f.repo)
	snapshot := changedMessageSendPolicySnapshot(t)
	snapshot.SchemaVersion = 99
	if _, err := f.service.UpdatePolicy(t.Context(), policyUpdateTestInput(t, snapshot)); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("UpdatePolicy() error = %v, want ErrInvalidRequest", err)
	}
	if len(f.log.names) != 0 {
		t.Fatalf("repo calls for invalid snapshot = %v, want none", f.log.names)
	}
	if len(f.audit.events) != 0 {
		t.Fatalf("audit events = %d, want 0", len(f.audit.events))
	}
}

// Req: 策略输入校验
// Type: negative
func TestCapabilityPolicyService_UpdatePolicyRejectsUnchangedSnapshot(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	seedDefaultPolicyBaseline(t, f.repo)
	if _, err := f.service.UpdatePolicy(t.Context(), policyUpdateTestInput(t, defaultPolicyTestSnapshot())); !errors.Is(err, imdomain.ErrInvalidRequest) {
		t.Fatalf("UpdatePolicy() error = %v, want ErrInvalidRequest", err)
	}
	if len(f.repo.versions[testAppID]) != 1 || f.repo.heads[testAppID] != 0 {
		t.Fatalf("unchanged update wrote versions=%d head=%d", len(f.repo.versions[testAppID]), f.repo.heads[testAppID])
	}
	if len(f.audit.events) != 0 {
		t.Fatalf("audit events = %d, want 0", len(f.audit.events))
	}
}

// Req: 策略管理授权与租户隔离
// Type: negative
func TestCapabilityPolicyService_UpdatePolicyRejectsUnauthorizedWithoutWrites(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	seedDefaultPolicyBaseline(t, f.repo)
	f.admin.err = imdomain.ErrForbidden
	if _, err := f.service.UpdatePolicy(t.Context(), policyUpdateTestInput(t, changedMessageSendPolicySnapshot(t))); !errors.Is(err, imdomain.ErrForbidden) {
		t.Fatalf("UpdatePolicy() error = %v, want ErrForbidden", err)
	}
	if len(f.log.names) != 0 {
		t.Fatalf("repo calls for unauthorized update = %v, want none", f.log.names)
	}
	if len(f.audit.events) != 0 {
		t.Fatalf("audit events = %d, want 0", len(f.audit.events))
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transactor commits=%d rollbacks=%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 基线版本与判定结果; 能力判定端口与消息发送接入
// Type: negative
func TestCapabilityPolicyService_AuthorizeFailsClosedOnCorruptSnapshot(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	seedDefaultPolicyBaseline(t, f.repo)
	record := f.repo.versions[testAppID][0]
	record.SnapshotHash = sha256.Sum256([]byte("corrupt"))
	f.repo.versions[testAppID][0] = record
	decision, err := f.service.Authorize(t.Context(), defaultPolicyTestInput(imdomain.CapabilityFeatureMessageSend))
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("Authorize() error = %v, want ErrServiceUnavailable", err)
	}
	if decision.Allowed {
		t.Fatalf("Authorize() decision = %+v, want zero decision", decision)
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transactor commits=%d rollbacks=%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 策略变更审计
// Type: negative
func TestCapabilityPolicyService_UpdatePolicyRollsBackOnAuditFailure(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	seedDefaultPolicyBaseline(t, f.repo)
	f.audit.err = errors.New("audit insert failed")
	result, err := f.service.UpdatePolicy(t.Context(), policyUpdateTestInput(t, changedMessageSendPolicySnapshot(t)))
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("UpdatePolicy() error = %v, want ErrServiceUnavailable", err)
	}
	if result.Version != 0 || result.SnapshotHash != [32]byte{} {
		t.Fatalf("UpdatePolicy() result = %+v, want zero result", result)
	}
	if len(f.repo.versions[testAppID]) != 1 || f.repo.heads[testAppID] != 0 {
		t.Fatalf("audit failure left versions=%d head=%d", len(f.repo.versions[testAppID]), f.repo.heads[testAppID])
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transactor commits=%d rollbacks=%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}

// Req: 策略版本化与并发更新
// Type: negative
func TestCapabilityPolicyService_AuthorizePropagatesRepositoryFailure(t *testing.T) {
	f := newCapabilityPolicyServiceFixture(t)
	repoErr := errors.New("repository unavailable")
	f.repo.getErr = repoErr
	decision, err := f.service.Authorize(t.Context(), defaultPolicyTestInput(imdomain.CapabilityFeatureMessageSend))
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("Authorize() error = %v, want ErrServiceUnavailable", err)
	}
	if decision.Allowed {
		t.Fatalf("Authorize() = (%+v, %v), want denied zero decision", decision, err)
	}
	if f.transactor.rollbacks != 1 || f.transactor.commits != 0 {
		t.Fatalf("transactor commits=%d rollbacks=%d, want 0/1", f.transactor.commits, f.transactor.rollbacks)
	}
}
