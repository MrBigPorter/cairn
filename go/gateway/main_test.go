package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func startGateway(t *testing.T, cfg Config) (baseURL string) {
	t.Helper()
	srv := httptest.NewServer(NewGateway(cfg).Handler())
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestProxyStreamsSSEAndKeepsRequestID(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat" {
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
		}
		if got := r.Header.Get("X-Request-Id"); got != "client-42" {
			t.Errorf("upstream X-Request-Id = %q, want client-42", got)
		}
		var body struct {
			Question string `json:"question"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.Question != "hi" {
			t.Errorf("question = %q, want hi", body.Question)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = io.WriteString(w, "event: delta\ndata: {\"text\":\"你\"}\n\n")
		flusher.Flush()
		_, _ = io.WriteString(w, "event: done\ndata: {\"text\":\"你好\",\"rounds\":1}\n\n")
		flusher.Flush()
	}))
	t.Cleanup(upstream.Close)

	gatewayURL := startGateway(t, Config{Upstream: upstream.URL, Timeout: 5 * time.Second})
	req, _ := http.NewRequest(http.MethodPost, gatewayURL+"/v1/chat", strings.NewReader(`{"question":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", "client-42")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("X-Request-Id"); got != "client-42" {
		t.Errorf("response X-Request-Id = %q, want client-42", got)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	data, _ := io.ReadAll(resp.Body)
	body := string(data)
	for _, want := range []string{"event: delta", "event: done", `"你好"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %s", want, body)
		}
	}
}

func TestGeneratesRequestIDWhenMissing(t *testing.T) {
	var seenID string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenID = r.Header.Get("X-Request-Id")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: done\ndata: {\"text\":\"ok\",\"rounds\":1}\n\n")
	}))
	t.Cleanup(upstream.Close)

	gatewayURL := startGateway(t, Config{Upstream: upstream.URL, Timeout: 5 * time.Second})
	resp, err := http.Post(gatewayURL+"/v1/chat", "application/json", strings.NewReader(`{"question":"hi"}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(resp.Body)

	headerID := resp.Header.Get("X-Request-Id")
	if headerID == "" {
		t.Fatal("response missing X-Request-Id")
	}
	if seenID != headerID {
		t.Errorf("upstream saw %q, response header %q", seenID, headerID)
	}
}

func TestBadRequests(t *testing.T) {
	gatewayURL := startGateway(t, Config{Upstream: "http://127.0.0.1:1", Timeout: time.Second})

	cases := []struct {
		name   string
		method string
		body   string
		want   int
	}{
		{"invalid json", http.MethodPost, `{`, http.StatusBadRequest},
		{"empty question", http.MethodPost, `{"question":"   "}`, http.StatusBadRequest},
		{"wrong method", http.MethodGet, "", http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(tc.method, gatewayURL+"/v1/chat", strings.NewReader(tc.body))
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("do: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestOptionalAuth(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: done\ndata: {\"text\":\"ok\",\"rounds\":1}\n\n")
	}))
	t.Cleanup(upstream.Close)
	gatewayURL := startGateway(t, Config{Upstream: upstream.URL, Timeout: time.Second, APIKey: "secret"})

	resp, err := http.Post(gatewayURL+"/v1/chat", "application/json", strings.NewReader(`{"question":"hi"}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without key status = %d, want 401", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, gatewayURL+"/v1/chat", strings.NewReader(`{"question":"hi"}`))
	req.Header.Set("Authorization", "Bearer secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post with key: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("with key status = %d, want 200", resp.StatusCode)
	}
}

func TestClientDisconnectCancelsUpstream(t *testing.T) {
	upstreamCanceled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = io.WriteString(w, "event: delta\ndata: {\"text\":\"first\"}\n\n")
		flusher.Flush()
		<-r.Context().Done()
		close(upstreamCanceled)
	}))
	t.Cleanup(upstream.Close)

	gatewayURL := startGateway(t, Config{Upstream: upstream.URL, Timeout: 10 * time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, gatewayURL+"/v1/chat",
		bytes.NewBufferString(`{"question":"slow"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	buf := make([]byte, 64)
	_, _ = resp.Body.Read(buf)
	cancel()
	resp.Body.Close()

	select {
	case <-upstreamCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream context was not canceled after client disconnect")
	}
}

func TestGatewayTimeoutEmitsErrorEvent(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = io.WriteString(w, "event: delta\ndata: {\"text\":\"first\"}\n\n")
		flusher.Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(upstream.Close)

	gatewayURL := startGateway(t, Config{Upstream: upstream.URL, Timeout: 150 * time.Millisecond})
	start := time.Now()
	resp, err := http.Post(gatewayURL+"/v1/chat", "application/json",
		strings.NewReader(`{"question":"slow"}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	elapsed := time.Since(start)

	body := string(data)
	if !strings.Contains(body, "event: error") || !strings.Contains(body, "gateway timeout") {
		t.Errorf("body missing gateway timeout error event: %q", body)
	}
	if elapsed > 2*time.Second {
		t.Errorf("timeout took too long: %s", elapsed)
	}
	if !strings.Contains(body, "event: delta") {
		t.Errorf("body missing first delta: %q", body)
	}
}

func TestUpstreamUnreachableReturns502(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	upstreamURL := upstream.URL
	upstream.Close()

	gatewayURL := startGateway(t, Config{Upstream: upstreamURL, Timeout: time.Second})
	resp, err := http.Post(gatewayURL+"/v1/chat", "application/json",
		strings.NewReader(`{"question":"hi"}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", resp.StatusCode)
	}
}
