"""最小 OpenAI 兼容 mock：没有 API key 时先把链路跑通。

启动：python3 mock/server.py
调用：AGENTLAB_BASE_URL=http://127.0.0.1:8787/v1 AGENTLAB_API_KEY=mock

只实现 I1 需要的非流式 /v1/chat/completions。I2 会在这里补 stream 支持。
"""

from __future__ import annotations

import json
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST = "127.0.0.1"
PORT = 8787


def _first_user(messages: list[dict]) -> str:
    for message in messages:
        if message.get("role") == "user":
            return str(message.get("content") or "")
    return ""


def _tool_count(messages: list[dict]) -> int:
    return sum(1 for message in messages if message.get("role") == "tool")


def _final_payload(text: str, model: str) -> dict:
    return {
        "id": "mock-1",
        "object": "chat.completion",
        "model": model,
        "choices": [
            {"index": 0, "message": {"role": "assistant", "content": text}, "finish_reason": "stop"}
        ],
        "usage": {
            "prompt_tokens": 10,
            "completion_tokens": len(text),
            "total_tokens": 10 + len(text),
        },
    }


def _tool_call_payload(n: int, name: str, arguments: dict, model: str) -> dict:
    return {
        "id": "mock-1",
        "object": "chat.completion",
        "model": model,
        "choices": [
            {
                "index": 0,
                "message": {
                    "role": "assistant",
                    "content": None,
                    "tool_calls": [
                        {
                            "id": f"call_{n}",
                            "type": "function",
                            "function": {
                                "name": name,
                                "arguments": json.dumps(arguments, ensure_ascii=False),
                            },
                        }
                    ],
                },
                "finish_reason": "tool_calls",
            }
        ],
        "usage": {"prompt_tokens": 10, "completion_tokens": 10, "total_tokens": 20},
    }


def _tool_scene(messages: list[dict], model: str) -> dict | None:
    """按首个 user 消息的关键词脚本化返回 tool_calls，未命中返回 None。"""
    first = _first_user(messages)
    last = messages[-1] if messages else {}
    n = _tool_count(messages)

    def final() -> dict:
        return _final_payload(f"[mock] 工具结果是：{last.get('content', '')}", model)

    if "然后计算" in first:
        prefix, _, expr = first.partition("然后计算")
        _, _, path = prefix.partition("读")
        path, expr = path.strip(), expr.strip()
        if n == 0:
            return _tool_call_payload(n + 1, "read_file", {"path": path}, model)
        if n == 1:
            return _tool_call_payload(n + 1, "calculator", {"expression": expr}, model)
        return final()

    if "重试" in first:
        if n == 0:
            return _tool_call_payload(n + 1, "calculator", {"expression": "1/0"}, model)
        if n == 1 and str(last.get("content", "")).startswith("错误："):
            return _tool_call_payload(n + 1, "calculator", {"expression": "6*7"}, model)
        return final()

    for keyword, name, arg_key in (
        ("计算", "calculator", "expression"),
        ("读", "read_file", "path"),
        ("抓", "http_get", "url"),
    ):
        if keyword in first:
            if n == 0:
                value = first.split(keyword, 1)[1].strip()
                return _tool_call_payload(n + 1, name, {arg_key: value}, model)
            return final()

    return None


class Handler(BaseHTTPRequestHandler):
    def do_GET(self) -> None:  # noqa: N802
        if self.path == "/health":
            self._send_json(200, {"status": "ok"})
            return
        self._send_json(404, {"error": "not found"})

    def do_POST(self) -> None:  # noqa: N802
        if self.path != "/v1/chat/completions":
            self._send_json(404, {"error": "not found"})
            return

        length = int(self.headers.get("Content-Length") or 0)
        try:
            body = json.loads(self.rfile.read(length) or b"{}")
        except json.JSONDecodeError:
            self._send_json(400, {"error": "invalid json"})
            return

        messages = body.get("messages") or []
        model = body.get("model", "mock")
        first = _first_user(messages)
        if body.get("tools"):
            payload = _tool_scene(messages, model)
            if payload is not None:
                if body.get("stream"):
                    self._send_stream_payload(payload)
                else:
                    self._send_json(200, payload)
                return

        last = messages[-1].get("content", "") if messages else ""
        text = f"[mock] 收到 {len(messages)} 条消息，最后一条是：{last}"

        if body.get("stream"):
            if "慢" in first:
                slow_text = "[mock] 慢速输出：" + "滴" * 120
                self._send_stream(slow_text, delay=0.15)
            else:
                self._send_stream(text)
            return

        self._send_json(
            200,
            {
                "id": "mock-1",
                "object": "chat.completion",
                "model": body.get("model", "mock"),
                "choices": [
                    {
                        "index": 0,
                        "message": {"role": "assistant", "content": text},
                        "finish_reason": "stop",
                    }
                ],
                "usage": {
                    "prompt_tokens": 10,
                    "completion_tokens": len(text),
                    "total_tokens": 10 + len(text),
                },
            },
        )

    def _send_json(self, status: int, payload: dict) -> None:
        data = json.dumps(payload, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _start_sse(self) -> None:
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-cache")
        self.end_headers()

    def _write_data(self, data: object) -> bool:
        """写一条 SSE data；客户端断开时返回 False（停止生成）。"""
        payload = data if data == "[DONE]" else json.dumps(data, ensure_ascii=False)
        try:
            self.wfile.write(f"data: {payload}\n\n".encode())
            self.wfile.flush()
            return True
        except (BrokenPipeError, ConnectionResetError):
            print("[mock] client disconnected, stop streaming")
            return False

    def _send_stream(self, text: str, delay: float = 0.02) -> None:
        self._start_sse()
        for i in range(0, len(text), 4):
            piece = text[i:i + 4]
            event = {"choices": [{"delta": {"content": piece}}]}
            if not self._write_data(event):
                return
            time.sleep(delay)
        self._write_data("[DONE]")

    def _send_stream_payload(self, payload: dict) -> None:
        """把非流式响应转成流式 SSE：tool_calls 分片或文本分片。"""
        message = payload["choices"][0]["message"]
        tool_calls = message.get("tool_calls") or []
        if not tool_calls:
            self._send_stream(message.get("content") or "")
            return

        self._start_sse()
        call = tool_calls[0]
        function = call.get("function") or {}
        name = function.get("name", "")
        arguments = function.get("arguments", "{}")
        half = len(arguments) // 2
        fragments = [
            {
                "choices": [
                    {
                        "delta": {
                            "role": "assistant",
                            "content": None,
                            "tool_calls": [
                                {
                                    "index": 0,
                                    "id": call.get("id", ""),
                                    "type": "function",
                                    "function": {"name": name, "arguments": ""},
                                }
                            ],
                        }
                    }
                ]
            },
            {"choices": [{"delta": {"tool_calls": [{"index": 0, "function": {"arguments": arguments[:half]}}]}}]},
            {"choices": [{"delta": {"tool_calls": [{"index": 0, "function": {"arguments": arguments[half:]}}]}}]},
            {"choices": [{"delta": {}, "finish_reason": "tool_calls"}]},
        ]
        for fragment in fragments:
            if not self._write_data(fragment):
                return
            time.sleep(0.02)
        self._write_data("[DONE]")

    def log_message(self, fmt: str, *args) -> None:
        print(f"[mock] {self.address_string()} {fmt % args}")


def main() -> None:
    server = ThreadingHTTPServer((HOST, PORT), Handler)
    print(f"[mock] listening on http://{HOST}:{PORT}/v1")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\n[mock] bye")
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
