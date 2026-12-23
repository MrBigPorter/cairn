package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/apps/gateway/app"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	imhandler "github.com/MrBigPorter/cairn/go/internal/modules/im/handler"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

func waitIMSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func waitIMValue[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

func decodeIMMessageBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("response is not a JSON object: %v; body=%s", err, body)
	}
	if id, _ := decoded["id"].(string); id == "" {
		t.Fatalf("message id missing in response: %s", body)
	}
	if seq, _ := decoded["seq"].(float64); seq <= 0 {
		t.Fatalf("message seq missing or non-positive in response: %s", body)
	}
	return decoded
}

func requireIMServiceUnavailable(t *testing.T, err error, dbURL string) {
	t.Helper()
	if !errors.Is(err, imdomain.ErrServiceUnavailable) {
		t.Fatalf("error = %v, want ErrServiceUnavailable", err)
	}
	message := err.Error()
	for _, leaked := range []string{"postgres://", "sql:", "database is closed", "connection refused", "password", dbURL} {
		if leaked == "" {
			continue
		}
		if strings.Contains(message, leaked) {
			t.Fatalf("error leaked internal detail %q: %s", leaked, message)
		}
	}
}

func assertIMTextExcludes(t *testing.T, label, text string, markers []string) {
	t.Helper()
	for _, marker := range markers {
		if marker == "" {
			continue
		}
		if strings.Contains(text, marker) {
			t.Fatalf("%s leaked %q: %s", label, marker, text)
		}
	}
}

type imStoredCounts struct {
	messages    int
	idempotency int
	lastSeq     int64
}

func queryIMStoredCounts(pool *integrationDB, appID, conversationID string) (imStoredCounts, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var counts imStoredCounts
	if err := pool.gorm.WithContext(ctx).
		Raw(`SELECT count(*) FROM messages WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, appID, conversationID).
		Row().Scan(&counts.messages); err != nil {
		return counts, fmt.Errorf("count messages: %w", err)
	}
	if err := pool.gorm.WithContext(ctx).
		Raw(`SELECT count(*) FROM message_idempotency WHERE app_id = $1::uuid`, appID).
		Row().Scan(&counts.idempotency); err != nil {
		return counts, fmt.Errorf("count idempotency: %w", err)
	}
	if err := pool.gorm.WithContext(ctx).
		Raw(`SELECT last_seq FROM conversation_sequences WHERE app_id = $1::uuid AND conversation_id = $2::uuid`, appID, conversationID).
		Row().Scan(&counts.lastSeq); err != nil {
		return counts, fmt.Errorf("read sequence: %w", err)
	}
	return counts, nil
}

func assertIMStoredCounts(t *testing.T, pool *integrationDB, appID, conversationID string, want imStoredCounts) {
	t.Helper()
	got, err := queryIMStoredCounts(pool, appID, conversationID)
	if err != nil {
		t.Fatalf("query stored counts: %v", err)
	}
	if got != want {
		t.Fatalf("stored counts = %+v, want %+v", got, want)
	}
}

// Req: 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestSendTransactionRollbackOnEventFailure(t *testing.T) {
	const marker = "EVENT_RECORDER_MARKER_7f3a"

	t.Run("service unavailable rolls back sequence and idempotency key", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		env.recorder.AddHook(func(context.Context, imdomain.MessageCreatedEvent) error {
			return fmt.Errorf("%w: %s", imdomain.ErrServiceUnavailable, marker)
		})

		_, err := env.sendText(t.Context(), env.stack, env.actor[0], conversation.ID, "event-fail-key", "hello")
		requireIMServiceUnavailable(t, err, env.dbURL)
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{})
		if got := env.recorder.Len(); got != 1 {
			t.Fatalf("recorder attempts = %d, want 1", got)
		}

		env.recorder.ClearHooks()
		result, err := env.sendText(t.Context(), env.stack, env.actor[0], conversation.ID, "event-fail-key", "hello")
		if err != nil {
			t.Fatalf("retry SendMessage() error = %v", err)
		}
		if result.Replayed {
			t.Fatal("retry SendMessage() Replayed = true, want false")
		}
		if result.Message.Seq != 1 {
			t.Fatalf("retry seq = %d, want 1 (failed transaction must not consume a sequence)", result.Message.Seq)
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
		if got := env.recorder.Len(); got != 2 {
			t.Fatalf("recorder attempts after retry = %d, want 2", got)
		}
	})

	t.Run("http service unavailable hides cause and allows retry", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		env.recorder.AddHook(func(context.Context, imdomain.MessageCreatedEvent) error {
			return fmt.Errorf("%w: %s", imdomain.ErrServiceUnavailable, marker)
		})
		identity := env.identity(env.actor[0])
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		path := "/v1/im/conversations/" + conversation.ID + "/messages"
		headers := map[string][]string{"Idempotency-Key": {"http-event-503"}}
		body := `{"type":"TEXT","content":"hello"}`

		rec := doIMHTTP(t, engine, http.MethodPost, path, body, headers)
		envelope := assertIMErrorResponse(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
		if retryable, _ := envelope["retryable"].(bool); !retryable {
			t.Fatalf("retryable = %v, want true; body=%s", envelope["retryable"], rec.Body.String())
		}
		assertIMTextExcludes(t, "response", rec.Body.String(), []string{marker, env.dbURL, "postgres://", "stack", "sql"})
		assertIMTextExcludes(t, "logs", logs.String(), []string{marker, env.dbURL, "postgres://", "stack", "sql"})
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{})

		env.recorder.ClearHooks()
		retry := doIMHTTP(t, engine, http.MethodPost, path, body, headers)
		if retry.Code != http.StatusCreated {
			t.Fatalf("retry status = %d, want 201; body=%s", retry.Code, retry.Body.String())
		}
		message := decodeIMMessageBody(t, retry.Body.Bytes())
		if message["seq"] != float64(1) {
			t.Fatalf("retry seq = %v, want 1", message["seq"])
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})

	t.Run("http generic recorder error hides cause and allows retry", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		env.recorder.AddHook(func(context.Context, imdomain.MessageCreatedEvent) error {
			return errors.New(marker + " goroutine stack trace")
		})
		identity := env.identity(env.actor[0])
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		path := "/v1/im/conversations/" + conversation.ID + "/messages"
		headers := map[string][]string{"Idempotency-Key": {"http-event-500"}}
		body := `{"type":"TEXT","content":"hello"}`

		rec := doIMHTTP(t, engine, http.MethodPost, path, body, headers)
		envelope := assertIMErrorResponse(t, rec, http.StatusInternalServerError, "INTERNAL_ERROR")
		if retryable, _ := envelope["retryable"].(bool); retryable {
			t.Fatalf("retryable = %v, want false; body=%s", envelope["retryable"], rec.Body.String())
		}
		assertIMTextExcludes(t, "response", rec.Body.String(), []string{marker, "goroutine", "stack", env.dbURL, "sql"})
		assertIMTextExcludes(t, "logs", logs.String(), []string{marker, "goroutine", "stack", env.dbURL, "sql"})
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{})

		env.recorder.ClearHooks()
		retry := doIMHTTP(t, engine, http.MethodPost, path, body, headers)
		if retry.Code != http.StatusCreated {
			t.Fatalf("retry status = %d, want 201; body=%s", retry.Code, retry.Body.String())
		}
		message := decodeIMMessageBody(t, retry.Body.Bytes())
		if message["seq"] != float64(1) {
			t.Fatalf("retry seq = %v, want 1", message["seq"])
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})
}

// Req: 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestSendRollbackOnCancel(t *testing.T) {
	t.Run("service cancellation rolls back", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		entered := make(chan struct{})
		hookErr := make(chan error, 1)
		env.recorder.AddHook(func(ctx context.Context, _ imdomain.MessageCreatedEvent) error {
			close(entered)
			<-ctx.Done()
			hookErr <- ctx.Err()
			return ctx.Err()
		})
		ctx, cancel := context.WithCancel(t.Context())
		type outcome struct {
			result serviceim.SendMessageResult
			err    error
		}
		outcomes := make(chan outcome, 1)
		go func() {
			result, err := env.sendText(ctx, env.stack, env.actor[0], conversation.ID, "cancel-key", "hello")
			outcomes <- outcome{result: result, err: err}
		}()
		waitIMSignal(t, entered, "recorder hook entry before cancellation")
		cancel()
		got := waitIMValue(t, outcomes, "canceled SendMessage result")
		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf("SendMessage() error = %v, want context.Canceled", got.err)
		}
		if err := waitIMValue(t, hookErr, "hook cancellation error"); !errors.Is(err, context.Canceled) {
			t.Fatalf("hook ctx error = %v, want context.Canceled", err)
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{})

		env.recorder.ClearHooks()
		retry, err := env.sendText(t.Context(), env.stack, env.actor[0], conversation.ID, "cancel-key", "hello")
		if err != nil {
			t.Fatalf("retry SendMessage() error = %v", err)
		}
		if retry.Replayed || retry.Message.Seq != 1 {
			t.Fatalf("retry result = (replayed=%t, seq=%d), want (false, 1)", retry.Replayed, retry.Message.Seq)
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})

	t.Run("service deadline exceeded rolls back", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		entered := make(chan struct{})
		env.recorder.AddHook(func(ctx context.Context, _ imdomain.MessageCreatedEvent) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, err := env.sendText(ctx, env.stack, env.actor[0], conversation.ID, "deadline-key", "hello")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("SendMessage() error = %v, want context.DeadlineExceeded", err)
		}
		waitIMSignal(t, entered, "recorder hook entry before deadline")
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{})

		env.recorder.ClearHooks()
		retry, err := env.sendText(t.Context(), env.stack, env.actor[0], conversation.ID, "deadline-key", "hello")
		if err != nil {
			t.Fatalf("retry SendMessage() error = %v", err)
		}
		if retry.Replayed || retry.Message.Seq != 1 {
			t.Fatalf("retry result = (replayed=%t, seq=%d), want (false, 1)", retry.Replayed, retry.Message.Seq)
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})

	t.Run("http client cancellation maps to 499 and rolls back", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		entered := make(chan struct{})
		env.recorder.AddHook(func(ctx context.Context, _ imdomain.MessageCreatedEvent) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		})
		identity := env.identity(env.actor[0])
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		path := "/v1/im/conversations/" + conversation.ID + "/messages"
		headers := map[string][]string{"Idempotency-Key": {"http-cancel-key"}}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"type":"TEXT","content":"CANCEL_BODY_MARKER"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "http-cancel-key")
		ctx, cancel := context.WithCancel(t.Context())
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			engine.ServeHTTP(rec, req)
			close(done)
		}()
		waitIMSignal(t, entered, "recorder hook entry before HTTP cancellation")
		cancel()
		waitIMSignal(t, done, "canceled HTTP handler completion")

		assertIMErrorResponse(t, rec, 499, "CANCELLED")
		assertIMTextExcludes(t, "response", rec.Body.String(), []string{"CANCEL_BODY_MARKER", env.dbURL, "stack"})
		assertIMTextExcludes(t, "logs", logs.String(), []string{"CANCEL_BODY_MARKER", env.dbURL, "postgres://", "stack"})
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{})

		env.recorder.ClearHooks()
		retry := doIMHTTP(t, engine, http.MethodPost, path, `{"type":"TEXT","content":"hello"}`, headers)
		if retry.Code != http.StatusCreated {
			t.Fatalf("retry status = %d, want 201; body=%s", retry.Code, retry.Body.String())
		}
		message := decodeIMMessageBody(t, retry.Body.Bytes())
		if message["seq"] != float64(1) {
			t.Fatalf("retry seq = %v, want 1", message["seq"])
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})

	t.Run("http timeout middleware maps to 504 and rolls back", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		entered := make(chan struct{})
		env.recorder.AddHook(func(ctx context.Context, _ imdomain.MessageCreatedEvent) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		})
		identity := env.identity(env.actor[0])
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{
			identity:       &identity,
			requestTimeout: time.Second,
		})
		path := "/v1/im/conversations/" + conversation.ID + "/messages"
		headers := map[string][]string{"Idempotency-Key": {"http-timeout-key"}}

		rec := doIMHTTP(t, engine, http.MethodPost, path, `{"type":"TEXT","content":"TIMEOUT_BODY_MARKER"}`, headers)
		envelope := assertIMErrorResponse(t, rec, http.StatusGatewayTimeout, "UPSTREAM_TIMEOUT")
		if retryable, _ := envelope["retryable"].(bool); !retryable {
			t.Fatalf("retryable = %v, want true; body=%s", envelope["retryable"], rec.Body.String())
		}
		waitIMSignal(t, entered, "recorder hook entry before request timeout")
		assertIMTextExcludes(t, "response", rec.Body.String(), []string{"TIMEOUT_BODY_MARKER", env.dbURL, "stack", "sql"})
		assertIMTextExcludes(t, "logs", logs.String(), []string{"TIMEOUT_BODY_MARKER", env.dbURL, "postgres://", "stack", "sql"})
		if !strings.Contains(logs.String(), `"msg":"request_timeout"`) {
			t.Fatalf("logs missing request_timeout event: %s", logs.String())
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{})

		env.recorder.ClearHooks()
		retry := doIMHTTP(t, engine, http.MethodPost, path, `{"type":"TEXT","content":"hello"}`, headers)
		if retry.Code != http.StatusCreated {
			t.Fatalf("retry status = %d, want 201; body=%s", retry.Code, retry.Body.String())
		}
		message := decodeIMMessageBody(t, retry.Body.Bytes())
		if message["seq"] != float64(1) {
			t.Fatalf("retry seq = %v, want 1", message["seq"])
		}
		assertIMStoredCounts(t, env.pool, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储
// Type: negative
func TestPersistenceUnavailable(t *testing.T) {
	t.Run("closed pool returns service unavailable and leaves no residue", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		observer := openIMMessagingPool(t, env.dbURL, nil)
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		env.pool.Close()

		_, sendErr := env.sendText(t.Context(), env.stack, env.actor[0], conversation.ID, "unavailable-key", "hello")
		requireIMServiceUnavailable(t, sendErr, env.dbURL)
		_, detailErr := env.stack.conversationService.GetConversation(t.Context(), serviceim.GetConversationInput{
			AppID:          env.appID,
			ConversationID: conversation.ID,
			ParticipantID:  env.actor[0].ParticipantID,
		})
		requireIMServiceUnavailable(t, detailErr, env.dbURL)
		_, historyErr := env.stack.historyService.ListHistory(t.Context(), serviceim.ListHistoryInput{
			AppID:          env.appID,
			ParticipantID:  env.actor[0].ParticipantID,
			ConversationID: conversation.ID,
		})
		requireIMServiceUnavailable(t, historyErr, env.dbURL)
		_, listErr := env.stack.conversationService.ListConversations(t.Context(), serviceim.ListConversationsInput{
			AppID:         env.appID,
			ParticipantID: env.actor[0].ParticipantID,
		})
		requireIMServiceUnavailable(t, listErr, env.dbURL)
		assertIMStoredCounts(t, observer, env.appID, conversation.ID, imStoredCounts{})

		retryStack := env.buildStack(observer, env.policy, env.recorder)
		result, err := env.sendText(t.Context(), retryStack, env.actor[0], conversation.ID, "unavailable-key", "hello")
		if err != nil {
			t.Fatalf("retry SendMessage() error = %v", err)
		}
		if result.Replayed || result.Message.Seq != 1 {
			t.Fatalf("retry result = (replayed=%t, seq=%d), want (false, 1)", result.Replayed, result.Message.Seq)
		}
		assertIMStoredCounts(t, observer, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})

	t.Run("http closed pool maps to 503 without internal details", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		observer := openIMMessagingPool(t, env.dbURL, nil)
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		env.pool.Close()

		identity := env.identity(env.actor[0])
		engine, logs := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		path := "/v1/im/conversations/" + conversation.ID + "/messages"
		headers := map[string][]string{"Idempotency-Key": {"http-unavailable-key"}}
		body := `{"type":"TEXT","content":"hello"}`

		rec := doIMHTTP(t, engine, http.MethodPost, path, body, headers)
		envelope := assertIMErrorResponse(t, rec, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
		if retryable, _ := envelope["retryable"].(bool); !retryable {
			t.Fatalf("retryable = %v, want true; body=%s", envelope["retryable"], rec.Body.String())
		}
		internalDetails := []string{env.dbURL, "postgres://", "sql:", "database is closed", "connection refused", "goroutine", "stack"}
		assertIMTextExcludes(t, "response", rec.Body.String(), internalDetails)
		assertIMTextExcludes(t, "logs", logs.String(), internalDetails)
		assertIMStoredCounts(t, observer, env.appID, conversation.ID, imStoredCounts{})

		retryStack := env.buildStack(observer, env.policy, env.recorder)
		retryEngine, _ := newIMHTTPEngine(t, retryStack, imHTTPEngineOptions{identity: &identity})
		retry := doIMHTTP(t, retryEngine, http.MethodPost, path, body, headers)
		if retry.Code != http.StatusCreated {
			t.Fatalf("retry status = %d, want 201; body=%s", retry.Code, retry.Body.String())
		}
		message := decodeIMMessageBody(t, retry.Body.Bytes())
		if message["seq"] != float64(1) {
			t.Fatalf("retry seq = %v, want 1", message["seq"])
		}
		assertIMStoredCounts(t, observer, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})
}

type imReadyProbe struct{}

func (imReadyProbe) Check(context.Context) error { return nil }

func imGatewayServerConfig() config.Config {
	return config.Config{
		AppEnv:      "test",
		ServiceName: "gateway",
		Version:     "0.1.0",
		LogLevel:    "debug",
		HTTP: config.HTTPConfig{
			Addr:              "127.0.0.1:0",
			ReadHeaderTimeout: 2 * time.Second,
			ReadTimeout:       4 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       8 * time.Second,
			RequestTimeout:    4 * time.Second,
			MaxBodyBytes:      1 << 20,
			RateLimitRPS:      1000,
			RateLimitBurst:    1000,
		},
		Auth: config.AuthConfig{
			SigningKey:   "im-gateway-test-signing-key-32-bytes!!",
			SigningKeyID: "test-1",
			TokenTTL:     15 * time.Minute,
		},
		ReadinessTimeout: 2 * time.Second,
		ShutdownTimeout:  3 * time.Second,
	}
}

func newIMGatewayServer(
	t *testing.T,
	env *imMessagingEnv,
	actor messagingActor,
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
	identity := env.identity(actor)
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(requestcontext.WithIdentity(c.Request.Context(), identity))
		c.Next()
	}
	register := func(group *gin.RouterGroup) {
		imhandler.NewHandler(
			env.stack.conversationService,
			env.stack.messageService,
			env.stack.historyService,
		).Register(group)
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

type imSignalListener struct {
	net.Listener
	closeOnce sync.Once
	closed    chan struct{}
}

func newIMSignalListener(inner net.Listener) *imSignalListener {
	return &imSignalListener{Listener: inner, closed: make(chan struct{})}
}

func (l *imSignalListener) Close() error {
	l.closeOnce.Do(func() { close(l.closed) })
	return l.Listener.Close()
}

type imHTTPOutcome struct {
	status int
	body   string
	err    error
}

func startIMSendRequest(
	client *http.Client,
	addr, conversationID, idempotencyKey, content string,
) <-chan imHTTPOutcome {
	outcomes := make(chan imHTTPOutcome, 1)
	go func() {
		payload := fmt.Sprintf(`{"type":"TEXT","content":%q}`, content)
		req, err := http.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"http://"+addr+"/v1/im/conversations/"+conversationID+"/messages",
			strings.NewReader(payload),
		)
		if err != nil {
			outcomes <- imHTTPOutcome{err: err}
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", idempotencyKey)
		resp, err := client.Do(req)
		if err != nil {
			outcomes <- imHTTPOutcome{err: err}
			return
		}
		defer resp.Body.Close()
		body, readErr := io.ReadAll(resp.Body)
		outcomes <- imHTTPOutcome{status: resp.StatusCode, body: string(body), err: readErr}
	}()
	return outcomes
}

type imCloseOutcome struct {
	counts imStoredCounts
	err    error
}

// Req: IM 运行时、迁移与生产安全基线; 消息发送、分页与不可变存储
// Type: adversarial
func TestShutdownInFlightSend(t *testing.T) {
	t.Run("graceful shutdown drains in-flight send before closing resources", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		observer := openIMMessagingPool(t, env.dbURL, nil)
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		entered := make(chan struct{})
		release := make(chan struct{})
		env.recorder.AddHook(func(ctx context.Context, _ imdomain.MessageCreatedEvent) error {
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		closedCh := make(chan struct{})
		closedResult := make(chan imCloseOutcome, 1)
		closeResources := func() {
			env.pool.Close()
			counts, err := queryIMStoredCounts(observer, env.appID, conversation.ID)
			closedResult <- imCloseOutcome{counts: counts, err: err}
			close(closedCh)
		}
		var logs lockedBuffer
		srv := newIMGatewayServer(t, env, env.actor[0], imGatewayServerConfig(), &logs, closeResources)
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

		client := &http.Client{Timeout: 10 * time.Second}
		outcomes := startIMSendRequest(client, listener.Addr().String(), conversation.ID, "shutdown-graceful-key", "shutdown hello")
		waitIMSignal(t, entered, "in-flight send to reach recorder hook")
		cancelServer()
		waitIMSignal(t, listener.closed, "listener close during graceful shutdown")
		select {
		case err := <-serveErr:
			t.Fatalf("Serve() returned before in-flight send completed: %v", err)
		default:
		}
		select {
		case <-closedCh:
			t.Fatal("closeResources called before in-flight send completed")
		default:
		}

		close(release)
		outcome := waitIMValue(t, outcomes, "in-flight HTTP response")
		if outcome.err != nil {
			t.Fatalf("in-flight request error = %v", outcome.err)
		}
		if outcome.status != http.StatusCreated {
			t.Fatalf("in-flight status = %d, want 201; body=%s", outcome.status, outcome.body)
		}
		message := decodeIMMessageBody(t, []byte(outcome.body))
		if message["seq"] != float64(1) {
			t.Fatalf("in-flight seq = %v, want 1", message["seq"])
		}
		if err := waitIMValue(t, serveErr, "Serve() return after graceful shutdown"); err != nil {
			t.Fatalf("Serve() error = %v, want nil", err)
		}
		waitIMSignal(t, closedCh, "closeResources after graceful shutdown")
		closed := waitIMValue(t, closedResult, "stored counts at resource close")
		if closed.err != nil {
			t.Fatalf("query stored counts at close: %v", closed.err)
		}
		if closed.counts != (imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1}) {
			t.Fatalf("stored counts at close = %+v, want 1 message, 1 idempotency row, last_seq 1", closed.counts)
		}
		assertIMTextExcludes(t, "logs", logs.String(), []string{env.dbURL, "postgres://", "password"})
	})

	t.Run("forced shutdown timeout rolls back and releases resources", func(t *testing.T) {
		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		observer := openIMMessagingPool(t, env.dbURL, nil)
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		entered := make(chan struct{})
		env.recorder.AddHook(func(ctx context.Context, _ imdomain.MessageCreatedEvent) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		})
		closedCh := make(chan struct{})
		closedResult := make(chan imCloseOutcome, 1)
		closeResources := func() {
			env.pool.Close()
			counts, err := queryIMStoredCounts(observer, env.appID, conversation.ID)
			closedResult <- imCloseOutcome{counts: counts, err: err}
			close(closedCh)
		}
		cfg := imGatewayServerConfig()
		cfg.HTTP.RequestTimeout = 900 * time.Millisecond
		cfg.HTTP.WriteTimeout = 2 * time.Second
		cfg.ShutdownTimeout = 100 * time.Millisecond
		var logs lockedBuffer
		srv := newIMGatewayServer(t, env, env.actor[0], cfg, &logs, closeResources)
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

		client := &http.Client{Timeout: 10 * time.Second}
		outcomes := startIMSendRequest(client, listener.Addr().String(), conversation.ID, "shutdown-forced-key", "shutdown timeout hello")
		waitIMSignal(t, entered, "in-flight send to reach recorder hook")
		cancelServer()
		waitIMSignal(t, listener.closed, "listener close during forced shutdown")

		serveResult := waitIMValue(t, serveErr, "Serve() return after forced shutdown")
		if !errors.Is(serveResult, context.DeadlineExceeded) {
			t.Fatalf("Serve() error = %v, want context.DeadlineExceeded", serveResult)
		}
		waitIMSignal(t, closedCh, "closeResources after forced shutdown")
		closed := waitIMValue(t, closedResult, "stored counts at forced close")
		if closed.err != nil {
			t.Fatalf("query stored counts at forced close: %v", closed.err)
		}
		if closed.counts != (imStoredCounts{}) {
			t.Fatalf("stored counts at forced close = %+v, want all zero (transaction must roll back)", closed.counts)
		}
		clientOutcome := waitIMValue(t, outcomes, "client outcome after forced shutdown")
		if clientOutcome.err == nil && clientOutcome.status == http.StatusCreated {
			t.Fatalf("request succeeded after forced shutdown: status=%d body=%s", clientOutcome.status, clientOutcome.body)
		}
		if !strings.Contains(logs.String(), `"msg":"graceful_shutdown_timeout"`) {
			t.Fatalf("logs missing graceful_shutdown_timeout event: %s", logs.String())
		}
		assertIMTextExcludes(t, "logs", logs.String(), []string{env.dbURL, "postgres://", "password", "sql:", "database is closed"})

		env.recorder.ClearHooks()
		retryStack := env.buildStack(observer, env.policy, env.recorder)
		retry, err := env.sendText(t.Context(), retryStack, env.actor[0], conversation.ID, "shutdown-forced-key", "retry after rollback")
		if err != nil {
			t.Fatalf("retry SendMessage() error = %v", err)
		}
		if retry.Replayed || retry.Message.Seq != 1 {
			t.Fatalf("retry result = (replayed=%t, seq=%d), want (false, 1)", retry.Replayed, retry.Message.Seq)
		}
		assertIMStoredCounts(t, observer, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})
}
