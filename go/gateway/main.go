// I4 Go SSE 网关：唯一对外入口，负责 request id、超时、取消传播与 SSE 透传。
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// Config 是网关配置；测试可直接构造，生产从环境变量加载。
type Config struct {
	Addr     string
	Upstream string
	Timeout  time.Duration
	APIKey   string
}

func loadConfig() Config {
	timeout := 30 * time.Second
	if raw := os.Getenv("GATEWAY_TIMEOUT"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			log.Fatalf("GATEWAY_TIMEOUT 非法（例：30s、5s、500ms）：%v", err)
		}
		timeout = parsed
	}
	return Config{
		Addr:     envOr("GATEWAY_ADDR", "127.0.0.1:8080"),
		Upstream: envOr("AGENTLAB_PY_URL", "http://127.0.0.1:8000"),
		Timeout:  timeout,
		APIKey:   os.Getenv("GATEWAY_API_KEY"),
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// Gateway 把 /v1/chat 转发到 Python 服务，逐行透传 SSE。
type Gateway struct {
	cfg    Config
	client *http.Client
}

func NewGateway(cfg Config) *Gateway {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &Gateway{
		cfg: cfg,
		client: &http.Client{
			// 不设 Client.Timeout：流式响应由每次请求的 context 控制超时。
			Transport: &http.Transport{
				MaxIdleConns:        100,
				IdleConnTimeout:     90 * time.Second,
				TLSHandshakeTimeout: 10 * time.Second,
			},
		},
	}
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/v1/chat", g.handleChat)
	return mux
}

func (g *Gateway) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reqID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
	if reqID == "" {
		reqID = newRequestID()
	}
	w.Header().Set("X-Request-Id", reqID)
	log.Printf("[%s] gateway request from %s", reqID, r.RemoteAddr)

	if g.cfg.APIKey != "" && r.Header.Get("Authorization") != "Bearer "+g.cfg.APIKey {
		log.Printf("[%s] unauthorized", reqID)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var body struct {
		Question string `json:"question"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&body); err != nil {
		log.Printf("[%s] invalid json: %v", reqID, err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体不是合法 JSON"})
		return
	}
	body.Question = strings.TrimSpace(body.Question)
	if body.Question == "" {
		log.Printf("[%s] empty question", reqID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "question 不能为空"})
		return
	}
	payload, err := json.Marshal(map[string]string{"question": body.Question})
	if err != nil {
		log.Printf("[%s] marshal error: %v", reqID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	// 客户端断开时 r.Context() 取消；加上网关超时后派生出上游请求的 ctx。
	ctx, cancel := context.WithTimeout(r.Context(), g.cfg.Timeout)
	defer cancel()

	upstreamURL := strings.TrimRight(g.cfg.Upstream, "/") + "/v1/chat"
	upReq, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(payload))
	if err != nil {
		log.Printf("[%s] build upstream request: %v", reqID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("X-Request-Id", reqID)

	log.Printf("[%s] forwarding to %s", reqID, upstreamURL)
	resp, err := g.client.Do(upReq)
	if err != nil {
		switch {
		case r.Context().Err() != nil:
			log.Printf("[%s] client disconnected before upstream response", reqID)
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			log.Printf("[%s] upstream timeout: %v", reqID, err)
			writeJSON(w, http.StatusGatewayTimeout, map[string]string{
				"error": fmt.Sprintf("upstream timeout after %s", g.cfg.Timeout),
			})
		default:
			log.Printf("[%s] upstream unreachable: %v", reqID, err)
			writeJSON(w, http.StatusBadGateway, map[string]string{
				"error": "upstream unreachable: " + err.Error(),
			})
		}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("[%s] upstream returned %d", reqID, resp.StatusCode)
		contentType := resp.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/json; charset=utf-8"
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, io.LimitReader(resp.Body, 1<<16))
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	reader := bufio.NewReader(resp.Body)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			if _, writeErr := w.Write(line); writeErr != nil {
				log.Printf("[%s] client write failed, stop: %v", reqID, writeErr)
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr == nil {
			continue
		}
		if errors.Is(readErr, io.EOF) {
			log.Printf("[%s] stream done", reqID)
			return
		}
		if r.Context().Err() != nil {
			log.Printf("[%s] client disconnected, cancel upstream", reqID)
			return
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			log.Printf("[%s] upstream timeout during stream", reqID)
			writeSSEError(w, flusher, fmt.Sprintf("gateway timeout after %s", g.cfg.Timeout))
			return
		}
		log.Printf("[%s] upstream read error: %v", reqID, readErr)
		writeSSEError(w, flusher, "upstream stream error")
		return
	}
}

func writeSSEError(w http.ResponseWriter, flusher http.Flusher, message string) {
	data, _ := json.Marshal(map[string]string{"message": message})
	_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", data)
	if flusher != nil {
		flusher.Flush()
	}
}

func writeJSON(w http.ResponseWriter, status int, payload map[string]string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func newRequestID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}

func main() {
	cfg := loadConfig()
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           NewGateway(cfg).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("gateway listening on http://%s -> %s (timeout=%s)", cfg.Addr, cfg.Upstream, cfg.Timeout)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("gateway: %v", err)
	}
}
