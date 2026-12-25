package integration_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
)

func imConcurrencyPoolConfig(cfg *config.DatabaseConfig) {
	cfg.MaxConns = 8
	cfg.MinConns = 1
	cfg.ConnectTimeout = 10 * time.Second
	cfg.StatementTimeout = 30 * time.Second
	cfg.LockTimeout = 30 * time.Second
	cfg.IdleTransactionTimeout = 30 * time.Second
}

func (e *imMessagingEnv) concurrentStacks(t *testing.T, count int) []*imServiceStack {
	t.Helper()
	stacks := make([]*imServiceStack, 0, count)
	stacks = append(stacks, e.stack)
	for len(stacks) < count {
		pool := openIMMessagingPool(t, e.dbURL, imConcurrencyPoolConfig)
		stacks = append(stacks, e.buildStack(pool, e.policy, e.recorder))
	}
	return stacks
}

// Req: 消息发送、分页与不可变存储
// Type: adversarial
func TestConcurrentSendSeqContiguous(t *testing.T) {
	const (
		workers = 64
		stacks  = 4
	)
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-concurrent-seq",
		actorCount: 3,
		poolConfig: imConcurrencyPoolConfig,
	})
	conversation := env.createGroupConversation(t, env.stack, env.actor[0], env.actor[1], env.actor[2])
	pools := env.concurrentStacks(t, stacks)

	type sendOutcome struct {
		result serviceim.SendMessageResult
		err    error
	}
	outcomes := make([]sendOutcome, workers)
	ready := make(chan struct{}, workers)
	start := make(chan struct{})
	var done sync.WaitGroup
	done.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer done.Done()
			ready <- struct{}{}
			<-start
			actor := env.actor[i%len(env.actor)]
			stack := pools[i%len(pools)]
			result, err := env.sendText(t.Context(), stack, actor, conversation.ID,
				fmt.Sprintf("seq-key-%d", i), fmt.Sprintf("message-%d", i))
			outcomes[i] = sendOutcome{result: result, err: err}
		}(i)
	}
	for i := 0; i < workers; i++ {
		<-ready
	}
	close(start)
	done.Wait()

	seqs := make([]int64, 0, workers)
	messageIDs := make(map[string]struct{}, workers)
	for i, outcome := range outcomes {
		if outcome.err != nil {
			t.Fatalf("worker %d SendMessage() error = %v", i, outcome.err)
		}
		if outcome.result.Replayed {
			t.Fatalf("worker %d SendMessage() replayed = true, want fresh send", i)
		}
		seqs = append(seqs, outcome.result.Message.Seq)
		if outcome.result.Message.ID == "" {
			t.Fatalf("worker %d SendMessage() returned empty message ID", i)
		}
		messageIDs[outcome.result.Message.ID] = struct{}{}
	}
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	if len(messageIDs) != workers {
		t.Fatalf("distinct message IDs = %d, want %d", len(messageIDs), workers)
	}
	for i, seq := range seqs {
		if want := int64(i + 1); seq != want {
			t.Fatalf("sorted seq[%d] = %d, want %d; seqs=%v", i, seq, want, seqs)
		}
	}
	if got := env.sequenceLast(t, conversation.ID); got != workers {
		t.Fatalf("last_seq = %d, want %d", got, workers)
	}
	messages, idempotency := env.conversationRowCounts(t, conversation.ID)
	if messages != workers || idempotency != workers {
		t.Fatalf("row counts messages/idempotency = %d/%d, want %d/%d", messages, idempotency, workers, workers)
	}
	if got := env.recorder.Len(); got != workers {
		t.Fatalf("recorder events = %d, want %d", got, workers)
	}
}

// Req: 消息请求幂等
// Type: adversarial
func TestConcurrentIdempotencySameKey(t *testing.T) {
	const (
		workers = 64
		stacks  = 4
	)
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-concurrent-same-key",
		actorCount: 2,
		poolConfig: imConcurrencyPoolConfig,
	})
	conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
	pools := env.concurrentStacks(t, stacks)

	const idempotencyKey = "same-key-concurrent-request"
	const content = "the same idempotent payload"
	outcomes := make([]struct {
		result serviceim.SendMessageResult
		err    error
	}, workers)
	ready := make(chan struct{}, workers)
	start := make(chan struct{})
	var done sync.WaitGroup
	done.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer done.Done()
			ready <- struct{}{}
			<-start
			result, err := env.sendText(t.Context(), pools[i%len(pools)], env.actor[0],
				conversation.ID, idempotencyKey, content)
			outcomes[i].result = result
			outcomes[i].err = err
		}(i)
	}
	for i := 0; i < workers; i++ {
		<-ready
	}
	close(start)
	done.Wait()

	firstCount := 0
	var firstMessageID string
	var firstSeq int64
	for i, outcome := range outcomes {
		if outcome.err != nil {
			t.Fatalf("worker %d SendMessage() error = %v", i, outcome.err)
		}
		message := outcome.result.Message
		if !outcome.result.Replayed {
			firstCount++
		}
		if i == 0 {
			firstMessageID = message.ID
			firstSeq = message.Seq
		}
		if message.ID != firstMessageID || message.Seq != firstSeq {
			t.Fatalf("worker %d message = %s/%d, want %s/%d", i, message.ID, message.Seq, firstMessageID, firstSeq)
		}
		if message.Content != content || message.Type != imdomain.MessageTypeText {
			t.Fatalf("worker %d message = %s/%q, want TEXT/%q", i, message.Type, message.Content, content)
		}
	}
	if firstCount != 1 {
		t.Fatalf("fresh sends = %d, want exactly 1", firstCount)
	}
	if firstSeq != 1 {
		t.Fatalf("seq = %d, want 1", firstSeq)
	}
	if got := env.sequenceLast(t, conversation.ID); got != 1 {
		t.Fatalf("last_seq = %d, want 1", got)
	}
	messages, idempotency := env.conversationRowCounts(t, conversation.ID)
	if messages != 1 || idempotency != 1 {
		t.Fatalf("row counts messages/idempotency = %d/%d, want 1/1", messages, idempotency)
	}
	if got := env.recorder.Len(); got != 1 {
		t.Fatalf("recorder events = %d, want 1", got)
	}
}

// Req: 消息请求幂等
// Type: adversarial
func TestConcurrentIdempotencyConflict(t *testing.T) {
	t.Run("concurrent different request hashes produce one message", func(t *testing.T) {
		const (
			workers = 32
			stacks  = 4
		)
		env := newIMMessagingEnv(t, imMessagingEnvOptions{
			appCode:    "im-concurrent-conflict",
			actorCount: 2,
			poolConfig: imConcurrencyPoolConfig,
		})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		pools := env.concurrentStacks(t, stacks)

		const idempotencyKey = "conflicting-key"
		contents := make([]string, workers)
		for i := range contents {
			contents[i] = fmt.Sprintf("content-%d", i)
		}
		outcomes := make([]struct {
			result  serviceim.SendMessageResult
			err     error
			content string
		}, workers)
		ready := make(chan struct{}, workers)
		start := make(chan struct{})
		var done sync.WaitGroup
		done.Add(workers)
		for i := 0; i < workers; i++ {
			go func(i int) {
				defer done.Done()
				ready <- struct{}{}
				<-start
				result, err := env.sendText(t.Context(), pools[i%len(pools)], env.actor[0],
					conversation.ID, idempotencyKey, contents[i])
				outcomes[i].result = result
				outcomes[i].err = err
				outcomes[i].content = contents[i]
			}(i)
		}
		for i := 0; i < workers; i++ {
			<-ready
		}
		close(start)
		done.Wait()

		successes := 0
		conflicts := 0
		winnerContent := ""
		winnerMessageID := ""
		for i, outcome := range outcomes {
			switch {
			case outcome.err == nil:
				successes++
				if outcome.result.Replayed {
					t.Fatalf("worker %d succeeded as replay, want exactly one fresh send", i)
				}
				winnerContent = outcome.content
				winnerMessageID = outcome.result.Message.ID
			case errors.Is(outcome.err, imdomain.ErrConflict):
				conflicts++
			default:
				t.Fatalf("worker %d SendMessage() error = %v, want ErrConflict or success", i, outcome.err)
			}
		}
		if successes != 1 || conflicts != workers-1 {
			t.Fatalf("successes/conflicts = %d/%d, want 1/%d", successes, conflicts, workers-1)
		}
		if got := env.sequenceLast(t, conversation.ID); got != 1 {
			t.Fatalf("last_seq = %d, want 1", got)
		}
		messages, idempotency := env.conversationRowCounts(t, conversation.ID)
		if messages != 1 || idempotency != 1 {
			t.Fatalf("row counts messages/idempotency = %d/%d, want 1/1", messages, idempotency)
		}
		var storedContent, storedID string
		if err := env.pool.QueryRow(t.Context(), `SELECT id::text, content FROM messages
			WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, env.appID, conversation.ID).
			Scan(&storedID, &storedContent); err != nil {
			t.Fatalf("query stored message: %v", err)
		}
		if storedID != winnerMessageID || storedContent != winnerContent {
			t.Fatalf("stored message = %s/%q, want %s/%q", storedID, storedContent, winnerMessageID, winnerContent)
		}
		if got := env.recorder.Len(); got != 1 {
			t.Fatalf("recorder events = %d, want 1", got)
		}
	})

	t.Run("different principal and operation scopes are isolated", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{
			appCode:    "im-idempotency-scope",
			actorCount: 2,
		})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		const sharedKey = "shared-key-across-scopes"
		first, err := env.sendText(t.Context(), env.stack, env.actor[0], conversation.ID, sharedKey, "first principal")
		if err != nil {
			t.Fatalf("first principal SendMessage() error = %v", err)
		}
		second, err := env.sendText(t.Context(), env.stack, env.actor[1], conversation.ID, sharedKey, "second principal")
		if err != nil {
			t.Fatalf("second principal SendMessage() error = %v", err)
		}
		if second.Replayed {
			t.Fatal("second principal SendMessage() replayed = true, want independent fresh send")
		}
		if second.Message.ID == first.Message.ID || second.Message.Seq != first.Message.Seq+1 {
			t.Fatalf("second principal message = %s/%d, want new message after %s/%d",
				second.Message.ID, second.Message.Seq, first.Message.ID, first.Message.Seq)
		}
		if messages, idempotency := env.conversationRowCounts(t, conversation.ID); messages != 2 || idempotency != 2 {
			t.Fatalf("row counts messages/idempotency = %d/%d, want 2/2", messages, idempotency)
		}

		fixtureMessageIDs := []string{newTestUUID(t, env.pool), newTestUUID(t, env.pool)}
		for i, messageID := range fixtureMessageIDs {
			insertIMMessageFixture(t, env.pool, messageID, env.appID, conversation.ID,
				int64(100+i), &env.actor[0].ParticipantID, imdomain.MessageTypeText, "scope fixture", env.clock.Now())
		}
		keyHash := make([]byte, 32)
		keyHash[0] = 0x7a
		requestHash := make([]byte, 32)
		requestHash[0] = 0x11
		err = env.stack.transactor.WithinTransaction(t.Context(), func(txCtx context.Context) error {
			record, inserted, err := env.stack.messages.InsertIdempotency(txCtx, imdomain.MessageIdempotencyInsert{
				AppID:              env.appID,
				PrincipalID:        env.actor[0].PrincipalID,
				Operation:          "SEND_MESSAGE",
				IdempotencyKeyHash: keyHash,
				RequestHash:        requestHash,
				MessageID:          fixtureMessageIDs[0],
				CreatedAt:          env.clock.Now(),
			})
			if err != nil {
				return err
			}
			if !inserted || record.MessageID != fixtureMessageIDs[0] {
				t.Fatalf("operation SEND_MESSAGE insert = inserted %v message %s, want new %s", inserted, record.MessageID, fixtureMessageIDs[0])
			}
			other := requestHash
			other[0] = 0x22
			record, inserted, err = env.stack.messages.InsertIdempotency(txCtx, imdomain.MessageIdempotencyInsert{
				AppID:              env.appID,
				PrincipalID:        env.actor[0].PrincipalID,
				Operation:          "INTERNAL_SYSTEM",
				IdempotencyKeyHash: keyHash,
				RequestHash:        other,
				MessageID:          fixtureMessageIDs[1],
				CreatedAt:          env.clock.Now(),
			})
			if err != nil {
				return err
			}
			if !inserted || record.MessageID != fixtureMessageIDs[1] {
				t.Fatalf("operation INTERNAL_SYSTEM insert = inserted %v message %s, want new %s", inserted, record.MessageID, fixtureMessageIDs[1])
			}
			record, inserted, err = env.stack.messages.InsertIdempotency(txCtx, imdomain.MessageIdempotencyInsert{
				AppID:              env.appID,
				PrincipalID:        env.actor[0].PrincipalID,
				Operation:          "SEND_MESSAGE",
				IdempotencyKeyHash: keyHash,
				RequestHash:        requestHash,
				MessageID:          newTestUUID(t, env.pool),
				CreatedAt:          env.clock.Now(),
			})
			if err != nil {
				return err
			}
			if inserted || record.MessageID != fixtureMessageIDs[0] {
				t.Fatalf("duplicate SEND_MESSAGE insert = inserted %v message %s, want existing %s", inserted, record.MessageID, fixtureMessageIDs[0])
			}
			return nil
		})
		if err != nil {
			t.Fatalf("InsertIdempotency operation scope check error = %v", err)
		}
	})
}

// Req: 会话基础与单聊唯一性
// Type: adversarial
func TestConcurrentDirectGetOrCreate(t *testing.T) {
	const (
		workers = 64
		stacks  = 4
	)
	env := newIMMessagingEnv(t, imMessagingEnvOptions{
		appCode:    "im-concurrent-direct",
		actorCount: 2,
		poolConfig: imConcurrencyPoolConfig,
	})
	pools := env.concurrentStacks(t, stacks)

	conversationIDs := make([]string, workers)
	errs := make([]error, workers)
	ready := make(chan struct{}, workers)
	start := make(chan struct{})
	var done sync.WaitGroup
	done.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer done.Done()
			ready <- struct{}{}
			<-start
			caller, target := env.actor[0], env.actor[1]
			if i%2 == 1 {
				caller, target = target, caller
			}
			conversation, err := pools[i%len(pools)].conversationService.GetOrCreateDirectConversation(
				t.Context(), serviceim.GetOrCreateDirectConversationInput{
					AppID:               env.appID,
					PrincipalID:         caller.PrincipalID,
					ParticipantID:       caller.ParticipantID,
					PrincipalType:       imdomain.ParticipantTypeHuman,
					TargetParticipantID: target.ParticipantID,
				})
			if err != nil {
				errs[i] = err
				return
			}
			conversationIDs[i] = conversation.ID
		}(i)
	}
	for i := 0; i < workers; i++ {
		<-ready
	}
	close(start)
	done.Wait()

	firstID := conversationIDs[0]
	if firstID == "" {
		t.Fatal("conversation ID is empty")
	}
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d GetOrCreateDirectConversation() error = %v", i, errs[i])
		}
		if conversationIDs[i] != firstID {
			t.Fatalf("worker %d conversation ID = %s, want %s", i, conversationIDs[i], firstID)
		}
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM conversations WHERE app_id = $1::uuid AND type = 'DIRECT' AND status = 'ACTIVE'`, env.appID); got != 1 {
		t.Fatalf("direct conversation count = %d, want 1", got)
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM conversation_members WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, env.appID, firstID); got != 2 {
		t.Fatalf("member count = %d, want 2", got)
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM conversation_members WHERE app_id = $1::uuid AND conversation_id = $2::uuid AND role <> 'MEMBER'`, env.appID, firstID); got != 0 {
		t.Fatalf("non-MEMBER member count = %d, want 0", got)
	}
	if got := imCountRows(t, env.pool, `SELECT count(*) FROM conversation_sequences WHERE app_id = $1::uuid AND conversation_id = $2::uuid AND last_seq = 0`, env.appID, firstID); got != 1 {
		t.Fatalf("sequence row count = %d, want 1", got)
	}

	repeat := env.createDirectConversation(t, env.stack, env.actor[1], env.actor[0])
	if repeat.ID != firstID {
		t.Fatalf("sequential repeat conversation ID = %s, want %s", repeat.ID, firstID)
	}
}
