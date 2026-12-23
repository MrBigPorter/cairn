package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
)

const imVolumeRows = 100_000

func imVolumePoolConfig(cfg *config.DatabaseConfig) {
	cfg.MaxConns = 8
	cfg.MinConns = 1
	cfg.ConnectTimeout = 10 * time.Second
	cfg.StatementTimeout = 60 * time.Second
	cfg.LockTimeout = 10 * time.Second
	cfg.IdleTransactionTimeout = 60 * time.Second
}

func explainIMQuery(t *testing.T, pool *integrationDB, query string, args ...any) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rows, err := pool.gorm.WithContext(ctx).Raw("EXPLAIN (ANALYZE, BUFFERS) "+query, args...).Rows()
	if err != nil {
		t.Fatalf("EXPLAIN failed: %v", err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan EXPLAIN line: %v", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("EXPLAIN rows error: %v", err)
	}
	return strings.Join(lines, "\n")
}

func assertIMPlanUsesIndex(t *testing.T, label, plan, indexName, table string) {
	t.Helper()
	if strings.Contains(plan, "Seq Scan on "+table) {
		t.Fatalf("%s plan performs sequential scan on %s:\n%s", label, table, plan)
	}
	if !strings.Contains(plan, indexName) {
		t.Fatalf("%s plan does not reference index %s:\n%s", label, indexName, plan)
	}
	if !strings.Contains(plan, "Index Scan") && !strings.Contains(plan, "Index Only Scan") {
		t.Fatalf("%s plan has no index scan node:\n%s", label, plan)
	}
}

func assertIMSeqsContiguous(t *testing.T, label string, seqs []int64, wantStart, wantEnd int64) {
	t.Helper()
	wantLen := int(wantEnd-wantStart) + 1
	if len(seqs) != wantLen {
		t.Fatalf("%s seq count = %d, want %d (range %d..%d)", label, len(seqs), wantLen, wantStart, wantEnd)
	}
	for i, seq := range seqs {
		want := wantStart + int64(i)
		if seq != want {
			t.Fatalf("%s seqs[%d] = %d, want %d", label, i, seq, want)
		}
	}
}

// Req: 消息发送、分页与不可变存储
// Type: supplementary
func TestHistoryExplain100k(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		actorCount: 2,
		poolConfig: imVolumePoolConfig,
	})
	conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	base := env.clock.Now()
	if err := env.pool.Exec(ctx, `INSERT INTO messages
		(id, app_id, conversation_id, seq, sender_participant_id, type, content, meta, created_at)
		SELECT gen_random_uuid(), $1::uuid, $2::uuid, g, $3::uuid, 'TEXT',
			'bulk message ' || g, '{}'::jsonb, $4::timestamptz + (g * interval '1 millisecond')
		FROM generate_series(1, $5) AS g`,
		env.appID, conversation.ID, env.actor[0].ParticipantID, base, imVolumeRows); err != nil {
		t.Fatalf("bulk insert messages: %v", err)
	}
	if err := env.pool.Exec(ctx, `UPDATE conversation_sequences
		SET last_seq = $3::bigint, last_activity_at = $4::timestamptz + ($3::bigint * interval '1 millisecond')
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid`,
		env.appID, conversation.ID, imVolumeRows, base); err != nil {
		t.Fatalf("update conversation sequence: %v", err)
	}
	if err := env.pool.Exec(ctx, `ANALYZE messages`); err != nil {
		t.Fatalf("ANALYZE messages: %v", err)
	}

	columns := `SELECT m.id, m.app_id, m.conversation_id, m.seq, m.sender_participant_id,
		m.type, m.content, m.meta, m.created_at FROM messages m
		WHERE m.app_id = $1 AND m.conversation_id = $2`
	plans := []struct {
		name  string
		query string
		args  []any
	}{
		{
			name:  "default latest page",
			query: columns + ` ORDER BY m.seq DESC LIMIT $3`,
			args:  []any{env.appID, conversation.ID, 51},
		},
		{
			name:  "after cursor page",
			query: columns + ` AND m.seq > $3 ORDER BY m.seq ASC LIMIT $4`,
			args:  []any{env.appID, conversation.ID, 50_000, 101},
		},
		{
			name:  "before cursor page",
			query: columns + ` AND m.seq < $3 ORDER BY m.seq DESC LIMIT $4`,
			args:  []any{env.appID, conversation.ID, 50_001, 101},
		},
	}
	for _, tc := range plans {
		t.Run(tc.name, func(t *testing.T) {
			plan := explainIMQuery(t, env.pool, tc.query, tc.args...)
			assertIMPlanUsesIndex(t, tc.name, plan, "messages_conversation_seq_uq", "messages")
		})
	}

	t.Run("service pages and response bound at 100k", func(t *testing.T) {
		defaultPage, err := env.stack.historyService.ListHistory(t.Context(), serviceim.ListHistoryInput{
			AppID:          env.appID,
			ParticipantID:  env.actor[0].ParticipantID,
			ConversationID: conversation.ID,
		})
		if err != nil {
			t.Fatalf("default ListHistory() error = %v", err)
		}
		if len(defaultPage.Items) != 50 || !defaultPage.HasMore {
			t.Fatalf("default page = (len=%d, has_more=%t), want (50, true)", len(defaultPage.Items), defaultPage.HasMore)
		}
		if got := defaultPage.Items[0].Message.Seq; got != imVolumeRows-49 {
			t.Fatalf("default page first seq = %d, want %d", got, imVolumeRows-49)
		}
		if got := defaultPage.Items[len(defaultPage.Items)-1].Message.Seq; got != imVolumeRows {
			t.Fatalf("default page last seq = %d, want %d", got, imVolumeRows)
		}

		after := int64(50_000)
		afterPage, err := env.stack.historyService.ListHistory(t.Context(), serviceim.ListHistoryInput{
			AppID:          env.appID,
			ParticipantID:  env.actor[0].ParticipantID,
			ConversationID: conversation.ID,
			AfterSeq:       &after,
			Limit:          100,
		})
		if err != nil {
			t.Fatalf("after ListHistory() error = %v", err)
		}
		if len(afterPage.Items) != 100 || !afterPage.HasMore {
			t.Fatalf("after page = (len=%d, has_more=%t), want (100, true)", len(afterPage.Items), afterPage.HasMore)
		}
		if got := afterPage.Items[0].Message.Seq; got != 50_001 {
			t.Fatalf("after page first seq = %d, want 50001", got)
		}
		if got := afterPage.Items[99].Message.Seq; got != 50_100 {
			t.Fatalf("after page last seq = %d, want 50100", got)
		}

		before := int64(50_001)
		beforePage, err := env.stack.historyService.ListHistory(t.Context(), serviceim.ListHistoryInput{
			AppID:          env.appID,
			ParticipantID:  env.actor[0].ParticipantID,
			ConversationID: conversation.ID,
			BeforeSeq:      &before,
			Limit:          100,
		})
		if err != nil {
			t.Fatalf("before ListHistory() error = %v", err)
		}
		if len(beforePage.Items) != 100 || !beforePage.HasMore {
			t.Fatalf("before page = (len=%d, has_more=%t), want (100, true)", len(beforePage.Items), beforePage.HasMore)
		}
		if got := beforePage.Items[0].Message.Seq; got != 49_901 {
			t.Fatalf("before page first seq = %d, want 49901", got)
		}
		if got := beforePage.Items[99].Message.Seq; got != 50_000 {
			t.Fatalf("before page last seq = %d, want 50000", got)
		}

		identity := env.identity(env.actor[0])
		engine, _ := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		rec := doIMHTTP(t, engine, http.MethodGet,
			"/v1/im/conversations/"+conversation.ID+"/messages?before_seq=50001&limit=100", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("HTTP history status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if rec.Body.Len() >= 1<<20 {
			t.Fatalf("HTTP history body = %d bytes, want < 1 MiB", rec.Body.Len())
		}
		var body struct {
			Items   []json.RawMessage `json:"items"`
			HasMore bool              `json:"has_more"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode HTTP history body: %v", err)
		}
		if len(body.Items) != 100 || !body.HasMore {
			t.Fatalf("HTTP history page = (len=%d, has_more=%t), want (100, true)", len(body.Items), body.HasMore)
		}
	})
}

func imBulkConversationID(sequence int) string {
	return fmt.Sprintf("00000000-0000-0000-0000-%012x", sequence)
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储
// Type: supplementary
func TestConversationListKeyset100k(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		actorCount: 1,
		poolConfig: imVolumePoolConfig,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	base := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := env.pool.Exec(ctx, `INSERT INTO conversations
		(id, app_id, type, name, created_by_participant_id, created_at, updated_at)
		SELECT ('00000000-0000-0000-0000-' || lpad(to_hex(g), 12, '0'))::uuid,
			$1::uuid, 'GROUP', 'Bulk ' || g, $2::uuid,
			$3::timestamptz + make_interval(secs => g),
			$3::timestamptz + make_interval(secs => g)
		FROM generate_series(1, $4) AS g`,
		env.appID, env.actor[0].ParticipantID, base, imVolumeRows); err != nil {
		t.Fatalf("bulk insert conversations: %v", err)
	}
	if err := env.pool.Exec(ctx, `INSERT INTO conversation_members
		(conversation_id, participant_id, app_id, role, joined_at)
		SELECT ('00000000-0000-0000-0000-' || lpad(to_hex(g), 12, '0'))::uuid,
			$2::uuid, $1::uuid, 'OWNER', $3::timestamptz + make_interval(secs => g)
		FROM generate_series(1, $4) AS g`,
		env.appID, env.actor[0].ParticipantID, base, imVolumeRows); err != nil {
		t.Fatalf("bulk insert conversation members: %v", err)
	}
	if err := env.pool.Exec(ctx, `INSERT INTO conversation_sequences
		(conversation_id, app_id, last_seq, last_activity_at)
		SELECT ('00000000-0000-0000-0000-' || lpad(to_hex(g), 12, '0'))::uuid,
			$1::uuid, 0, $2::timestamptz + make_interval(secs => g)
		FROM generate_series(1, $3) AS g`,
		env.appID, base, imVolumeRows); err != nil {
		t.Fatalf("bulk insert conversation sequences: %v", err)
	}
	if err := env.pool.Exec(ctx, `ANALYZE conversations; ANALYZE conversation_members; ANALYZE conversation_sequences`); err != nil {
		t.Fatalf("ANALYZE conversation tables: %v", err)
	}

	columns := `SELECT c.id, c.app_id, c.type, c.status, c.name, c.external_ref_type,
		c.external_ref_id, c.direct_a_participant_id, c.direct_b_participant_id,
		c.is_mute_all, c.created_by_participant_id, c.created_at, c.updated_at,
		cs.last_seq AS last_seq, cs.last_activity_at AS last_activity_at
		FROM conversation_members cm
		JOIN conversations c ON c.app_id = cm.app_id AND c.id = cm.conversation_id
		JOIN conversation_sequences cs ON cs.app_id = c.app_id AND cs.conversation_id = c.id
		WHERE cm.app_id = $1 AND cm.participant_id = $2 AND c.status = 'ACTIVE'`
	cursor := base.Add(50_000 * time.Second)

	t.Run("first page", func(t *testing.T) {
		plan := explainIMQuery(t, env.pool, columns+` ORDER BY cs.last_activity_at DESC, cs.conversation_id DESC LIMIT $3`,
			env.appID, env.actor[0].ParticipantID, 101)
		assertIMPlanUsesIndex(t, "conversation list first page", plan, "idx_conversation_sequences_app_activity", "conversations")
		if strings.Contains(plan, "Seq Scan") {
			t.Fatalf("conversation list first page performs a sequential scan:\n%s", plan)
		}
	})

	t.Run("cursor page", func(t *testing.T) {
		plan := explainIMQuery(t, env.pool,
			columns+` AND (cs.last_activity_at, cs.conversation_id) < ($3, $4)
			ORDER BY cs.last_activity_at DESC, cs.conversation_id DESC LIMIT $5`,
			env.appID, env.actor[0].ParticipantID, cursor, imBulkConversationID(50_000), 101)
		assertIMPlanUsesIndex(t, "conversation list cursor page", plan, "idx_conversation_sequences_app_activity", "conversations")
		if strings.Contains(plan, "Seq Scan") {
			t.Fatalf("conversation list cursor page performs a sequential scan:\n%s", plan)
		}
	})

	t.Run("service keyset pages and response bound at 100k", func(t *testing.T) {
		first, err := env.stack.conversationService.ListConversations(t.Context(), serviceim.ListConversationsInput{
			AppID:         env.appID,
			ParticipantID: env.actor[0].ParticipantID,
			Limit:         100,
		})
		if err != nil {
			t.Fatalf("first ListConversations() error = %v", err)
		}
		if len(first.Items) != 100 || !first.HasMore {
			t.Fatalf("first page = (len=%d, has_more=%t), want (100, true)", len(first.Items), first.HasMore)
		}
		if got := first.Items[0].Conversation.ID; got != imBulkConversationID(imVolumeRows) {
			t.Fatalf("first page first conversation = %s, want %s", got, imBulkConversationID(imVolumeRows))
		}
		lastFirst := first.Items[len(first.Items)-1]
		if got := lastFirst.Conversation.ID; got != imBulkConversationID(imVolumeRows-99) {
			t.Fatalf("first page last conversation = %s, want %s", got, imBulkConversationID(imVolumeRows-99))
		}

		cursorAt := lastFirst.LastActivityAt
		cursorID := lastFirst.Conversation.ID
		second, err := env.stack.conversationService.ListConversations(t.Context(), serviceim.ListConversationsInput{
			AppID:                env.appID,
			ParticipantID:        env.actor[0].ParticipantID,
			BeforeActivityAt:     &cursorAt,
			BeforeConversationID: cursorID,
			Limit:                100,
		})
		if err != nil {
			t.Fatalf("second ListConversations() error = %v", err)
		}
		if len(second.Items) != 100 || !second.HasMore {
			t.Fatalf("second page = (len=%d, has_more=%t), want (100, true)", len(second.Items), second.HasMore)
		}
		if got := second.Items[0].Conversation.ID; got != imBulkConversationID(imVolumeRows-100) {
			t.Fatalf("second page first conversation = %s, want %s", got, imBulkConversationID(imVolumeRows-100))
		}
		if got := second.Items[len(second.Items)-1].Conversation.ID; got != imBulkConversationID(imVolumeRows-199) {
			t.Fatalf("second page last conversation = %s, want %s", got, imBulkConversationID(imVolumeRows-199))
		}
		for i, item := range second.Items {
			if item.Conversation.ID == lastFirst.Conversation.ID {
				t.Fatalf("second page item %d repeated cursor conversation %s", i, item.Conversation.ID)
			}
		}

		identity := env.identity(env.actor[0])
		engine, _ := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		rec := doIMHTTP(t, engine, http.MethodGet, "/v1/im/conversations?limit=100", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("HTTP list status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if rec.Body.Len() >= 1<<20 {
			t.Fatalf("HTTP list body = %d bytes, want < 1 MiB", rec.Body.Len())
		}
		var body struct {
			Items   []json.RawMessage `json:"items"`
			HasMore bool              `json:"has_more"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode HTTP list body: %v", err)
		}
		if len(body.Items) != 100 || !body.HasMore {
			t.Fatalf("HTTP list page = (len=%d, has_more=%t), want (100, true)", len(body.Items), body.HasMore)
		}
	})
}

type imHistoryReadSnapshot struct {
	seqs    []int64
	maxPage int
}

func readIMHistoryAfter(
	env *imMessagingEnv,
	conversationID string,
	writersDone <-chan struct{},
	appended <-chan struct{},
) (imHistoryReadSnapshot, error) {
	var snapshot imHistoryReadSnapshot
	seen := make(map[int64]struct{})
	cursor := int64(1)
	writersFinished := false
	for {
		page, err := env.stack.historyService.ListHistory(context.Background(), serviceim.ListHistoryInput{
			AppID:          env.appID,
			ParticipantID:  env.actor[0].ParticipantID,
			ConversationID: conversationID,
			AfterSeq:       &cursor,
			Limit:          25,
		})
		if err != nil {
			return snapshot, fmt.Errorf("after page: %w", err)
		}
		if len(page.Items) > snapshot.maxPage {
			snapshot.maxPage = len(page.Items)
		}
		for _, item := range page.Items {
			seq := item.Message.Seq
			if seq <= cursor {
				return snapshot, fmt.Errorf("after page seq %d not greater than cursor %d", seq, cursor)
			}
			if _, duplicate := seen[seq]; duplicate {
				return snapshot, fmt.Errorf("after page duplicate seq %d", seq)
			}
			seen[seq] = struct{}{}
			snapshot.seqs = append(snapshot.seqs, seq)
			cursor = seq
		}
		if page.HasMore {
			continue
		}
		if writersFinished {
			return snapshot, nil
		}
		select {
		case <-writersDone:
			writersFinished = true
		case <-appended:
		}
	}
}

func readIMHistoryBefore(env *imMessagingEnv, conversationID string, before int64) (imHistoryReadSnapshot, error) {
	var snapshot imHistoryReadSnapshot
	seen := make(map[int64]struct{})
	var previousPageFirst int64
	for {
		page, err := env.stack.historyService.ListHistory(context.Background(), serviceim.ListHistoryInput{
			AppID:          env.appID,
			ParticipantID:  env.actor[0].ParticipantID,
			ConversationID: conversationID,
			BeforeSeq:      &before,
			Limit:          25,
		})
		if err != nil {
			return snapshot, fmt.Errorf("before page: %w", err)
		}
		if len(page.Items) > snapshot.maxPage {
			snapshot.maxPage = len(page.Items)
		}
		if len(page.Items) == 0 {
			if page.HasMore {
				return snapshot, errors.New("before page empty but has_more=true")
			}
			sort.Slice(snapshot.seqs, func(i, j int) bool { return snapshot.seqs[i] < snapshot.seqs[j] })
			return snapshot, nil
		}
		var previous int64
		for _, item := range page.Items {
			seq := item.Message.Seq
			if seq >= before {
				return snapshot, fmt.Errorf("before page seq %d not less than cursor %d", seq, before)
			}
			if previous != 0 && seq <= previous {
				return snapshot, fmt.Errorf("before page seq %d not ascending after %d", seq, previous)
			}
			if _, duplicate := seen[seq]; duplicate {
				return snapshot, fmt.Errorf("before page duplicate seq %d", seq)
			}
			seen[seq] = struct{}{}
			previous = seq
			snapshot.seqs = append(snapshot.seqs, seq)
		}
		if previousPageFirst != 0 && page.Items[len(page.Items)-1].Message.Seq >= previousPageFirst {
			return snapshot, fmt.Errorf("before page max seq %d not before previous page min %d",
				page.Items[len(page.Items)-1].Message.Seq, previousPageFirst)
		}
		previousPageFirst = page.Items[0].Message.Seq
		before = page.Items[0].Message.Seq
		if !page.HasMore {
			sort.Slice(snapshot.seqs, func(i, j int) bool { return snapshot.seqs[i] < snapshot.seqs[j] })
			return snapshot, nil
		}
	}
}

// Req: 消息发送、分页与不可变存储
// Type: adversarial
func TestHistoryConcurrentAppendStable(t *testing.T) {
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		actorCount: 2,
		poolConfig: imConcurrencyPoolConfig,
	})
	conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const seedCount = 250
	base := env.clock.Now()
	if err := env.pool.Exec(ctx, `INSERT INTO messages
		(id, app_id, conversation_id, seq, sender_participant_id, type, content, meta, created_at)
		SELECT gen_random_uuid(), $1::uuid, $2::uuid, g, $3::uuid, 'TEXT',
			'seed-' || g, '{}'::jsonb, $4::timestamptz + (g * interval '1 millisecond')
		FROM generate_series(1, $5) AS g`,
		env.appID, conversation.ID, env.actor[0].ParticipantID, base, seedCount); err != nil {
		t.Fatalf("seed messages: %v", err)
	}
	if err := env.pool.Exec(ctx, `UPDATE conversation_sequences
		SET last_seq = $3::bigint, last_activity_at = $4::timestamptz + ($3::bigint * interval '1 millisecond')
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid`,
		env.appID, conversation.ID, seedCount, base); err != nil {
		t.Fatalf("seed sequence: %v", err)
	}

	const writers = 8
	const perWriter = 30
	const limit = 25
	appended := make(chan struct{}, writers)
	env.recorder.AddHook(func(context.Context, imdomain.MessageCreatedEvent) error {
		select {
		case appended <- struct{}{}:
		default:
		}
		return nil
	})

	writersDone := make(chan struct{})
	beforeResult := make(chan imHistoryReadSnapshot, 1)
	afterResult := make(chan imHistoryReadSnapshot, 1)
	var beforeErr, afterErr error

	var readersWG sync.WaitGroup
	readersWG.Add(2)
	go func() {
		defer readersWG.Done()
		snapshot, err := readIMHistoryBefore(env, conversation.ID, seedCount+1)
		beforeErr = err
		beforeResult <- snapshot
	}()
	go func() {
		defer readersWG.Done()
		snapshot, err := readIMHistoryAfter(env, conversation.ID, writersDone, appended)
		afterErr = err
		afterResult <- snapshot
	}()

	var errOnce sync.Once
	var firstErr error
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errOnce.Do(func() { firstErr = err })
	}
	var ready sync.WaitGroup
	ready.Add(writers)
	start := make(chan struct{})
	var writersWG sync.WaitGroup
	writersWG.Add(writers)
	for w := 0; w < writers; w++ {
		go func(worker int) {
			defer writersWG.Done()
			ready.Done()
			<-start
			for i := 0; i < perWriter; i++ {
				key := fmt.Sprintf("writer-%d-%d", worker, i)
				content := fmt.Sprintf("payload-%d-%d", worker, i)
				result, err := env.sendText(context.Background(), env.stack, env.actor[0], conversation.ID, key, content)
				if err != nil {
					recordErr(fmt.Errorf("writer %d message %d: %w", worker, i, err))
					return
				}
				if result.Replayed {
					recordErr(fmt.Errorf("writer %d message %d unexpected replay", worker, i))
					return
				}
			}
		}(w)
	}
	ready.Wait()
	close(start)
	writersWG.Wait()
	close(writersDone)
	readersWG.Wait()

	if firstErr != nil {
		t.Fatalf("writer error: %v", firstErr)
	}
	if beforeErr != nil {
		t.Fatalf("before paging error: %v", beforeErr)
	}
	if afterErr != nil {
		t.Fatalf("after paging error: %v", afterErr)
	}
	before := <-beforeResult
	after := <-afterResult
	if before.maxPage > limit || after.maxPage > limit {
		t.Fatalf("page sizes = (before=%d, after=%d), want <= %d", before.maxPage, after.maxPage, limit)
	}
	assertIMSeqsContiguous(t, "before pages", before.seqs, 1, seedCount)
	assertIMSeqsContiguous(t, "after pages", after.seqs, 2, seedCount+writers*perWriter)
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM messages
		WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, env.appID, conversation.ID); got != seedCount+writers*perWriter {
		t.Fatalf("message rows = %d, want %d", got, seedCount+writers*perWriter)
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM message_idempotency
		WHERE app_id = $1::uuid`, env.appID); got != writers*perWriter {
		t.Fatalf("idempotency rows = %d, want %d", got, writers*perWriter)
	}
	if got := env.sequenceLast(t, conversation.ID); got != seedCount+writers*perWriter {
		t.Fatalf("last_seq = %d, want %d", got, seedCount+writers*perWriter)
	}
}
