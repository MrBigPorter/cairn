package integration_test

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"
)

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestIMMessagingLeavesNoGoroutines(t *testing.T) {
	t.Run("service and handler stack", func(t *testing.T) {
		baseline := goleak.IgnoreCurrent()
		t.Cleanup(func() { goleak.VerifyNone(t, baseline) })

		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])
		identity := env.identity(env.actor[0])
		engine, _ := newIMHTTPEngine(t, env.stack, imHTTPEngineOptions{identity: &identity})
		path := "/v1/im/conversations/" + conversation.ID + "/messages"
		headers := map[string][]string{"Idempotency-Key": {"lifecycle-stack-key"}}

		send := doIMHTTP(t, engine, http.MethodPost, path, `{"type":"TEXT","content":"hello"}`, headers)
		if send.Code != http.StatusCreated {
			t.Fatalf("send status = %d, want 201; body=%s", send.Code, send.Body.String())
		}
		history := doIMHTTP(t, engine, http.MethodGet, path, "", nil)
		if history.Code != http.StatusOK {
			t.Fatalf("history status = %d, want 200; body=%s", history.Code, history.Body.String())
		}
		detail := doIMHTTP(t, engine, http.MethodGet, "/v1/im/conversations/"+conversation.ID, "", nil)
		if detail.Code != http.StatusOK {
			t.Fatalf("detail status = %d, want 200; body=%s", detail.Code, detail.Body.String())
		}
	})

	t.Run("gateway server graceful shutdown", func(t *testing.T) {
		baseline := goleak.IgnoreCurrent()
		t.Cleanup(func() { goleak.VerifyNone(t, baseline) })

		env := newIMMessagingEnv(t, imMessagingEnvOptions{actorCount: 2})
		observer := openIMMessagingPool(t, env.dbURL, nil)
		conversation := env.createDirectConversation(t, env.stack, env.actor[0], env.actor[1])

		closedCh := make(chan struct{})
		var closeOnce sync.Once
		closeResources := func() {
			env.pool.Close()
			closeOnce.Do(func() { close(closedCh) })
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

		transport := &http.Transport{DisableKeepAlives: true}
		t.Cleanup(transport.CloseIdleConnections)
		client := &http.Client{Timeout: 5 * time.Second, Transport: transport}
		outcomes := startIMSendRequest(client, listener.Addr().String(), conversation.ID, "lifecycle-gateway-key", "hello")
		outcome := waitIMValue(t, outcomes, "gateway lifecycle HTTP response")
		if outcome.err != nil {
			t.Fatalf("HTTP request error = %v", outcome.err)
		}
		if outcome.status != http.StatusCreated {
			t.Fatalf("HTTP status = %d, want 201; body=%s", outcome.status, outcome.body)
		}
		message := decodeIMMessageBody(t, []byte(outcome.body))
		if message["seq"] != float64(1) {
			t.Fatalf("message seq = %v, want 1", message["seq"])
		}

		cancelServer()
		if err := waitIMValue(t, serveErr, "gateway server Serve return"); err != nil {
			t.Fatalf("Serve() error = %v, want nil", err)
		}
		waitIMSignal(t, closedCh, "gateway closeResources")
		assertIMStoredCounts(t, observer, env.appID, conversation.ID, imStoredCounts{messages: 1, idempotency: 1, lastSeq: 1})
	})
}
