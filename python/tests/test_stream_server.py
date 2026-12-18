import asyncio
import json

import httpx
import pytest
from fastapi.testclient import TestClient

from agentlab.agent import run_agent_stream
from agentlab.config import Settings
from agentlab.llm import LLMError, StreamDelta, StreamDone, chat_stream_async
from agentlab.server import create_app

SETTINGS = Settings(api_key="test-key", base_url="http://mock/v1", model="mock")

TOOL_CALL_SSE = (
    'data: {"choices":[{"delta":{"role":"assistant","content":null,"tool_calls":'
    '[{"index":0,"id":"call_1","type":"function","function":{"name":"calculator","arguments":""}}]}}]}\n\n'
    'data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\\"ex"}}]}}]}\n\n'
    'data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"pression\\":\\"2+3*4\\"}"}}]}}]}\n\n'
    'data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}\n\n'
    "data: [DONE]\n\n"
)

TEXT_SSE = (
    'data: {"choices":[{"delta":{"content":"答案是 "}}]}\n\n'
    'data: {"choices":[{"delta":{"content":"14"}}]}\n\n'
    'data: {"choices":[{"delta":{},"finish_reason":"stop"}]}\n\n'
    "data: [DONE]\n\n"
)


def _parse_sse(text: str) -> list[tuple[str, dict]]:
    events: list[tuple[str, dict]] = []
    for block in text.strip().split("\n\n"):
        event_name = ""
        data = ""
        for line in block.splitlines():
            if line.startswith("event:"):
                event_name = line[len("event:") :].strip()
            elif line.startswith("data:"):
                data += line[len("data:") :].strip()
        if event_name:
            events.append((event_name, json.loads(data)))
    return events


def test_chat_stream_async_accumulates_tool_call_fragments() -> None:
    seen: dict = {}

    async def handler(request: httpx.Request) -> httpx.Response:
        seen["body"] = json.loads(request.content)
        return httpx.Response(200, text=TOOL_CALL_SSE)

    async def collect():
        return [
            event
            async for event in chat_stream_async(
                [{"role": "user", "content": "算"}],
                settings=SETTINGS,
                tools=[{"type": "function", "function": {"name": "calculator"}}],
                transport=httpx.MockTransport(handler),
            )
        ]

    events = asyncio.run(collect())
    assert len(events) == 1
    done = events[0]
    assert isinstance(done, StreamDone)
    assert done.text == ""
    assert done.tool_calls == [
        {
            "id": "call_1",
            "type": "function",
            "function": {"name": "calculator", "arguments": '{"expression":"2+3*4"}'},
        }
    ]
    assert done.message["role"] == "assistant"
    assert done.message["content"] is None
    assert seen["body"]["tools"] == [{"type": "function", "function": {"name": "calculator"}}]
    assert seen["body"]["stream"] is True


def test_chat_stream_async_yields_deltas() -> None:
    async def handler(request: httpx.Request) -> httpx.Response:
        return httpx.Response(200, text=TEXT_SSE)

    async def collect():
        return [
            event
            async for event in chat_stream_async(
                [{"role": "user", "content": "hi"}],
                settings=SETTINGS,
                transport=httpx.MockTransport(handler),
            )
        ]

    events = asyncio.run(collect())
    assert [e.text for e in events if isinstance(e, StreamDelta)] == ["答案是 ", "14"]
    done = events[-1]
    assert isinstance(done, StreamDone)
    assert done.text == "答案是 14"
    assert done.message == {"role": "assistant", "content": "答案是 14"}


def test_chat_stream_async_maps_http_error() -> None:
    async def handler(request: httpx.Request) -> httpx.Response:
        return httpx.Response(500, text="boom")

    async def collect():
        return [
            event
            async for event in chat_stream_async(
                [{"role": "user", "content": "hi"}],
                settings=SETTINGS,
                transport=httpx.MockTransport(handler),
            )
        ]

    with pytest.raises(LLMError, match="500"):
        asyncio.run(collect())


def test_run_agent_stream_emits_tool_call_then_deltas_and_done() -> None:
    requests: list[dict] = []

    async def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        requests.append(body)
        if len(requests) == 1:
            return httpx.Response(200, text=TOOL_CALL_SSE)
        return httpx.Response(200, text=TEXT_SSE)

    async def collect():
        return [
            event
            async for event in run_agent_stream(
                "计算 2+3*4",
                settings=SETTINGS,
                transport=httpx.MockTransport(handler),
            )
        ]

    events = asyncio.run(collect())
    names = [name for name, _ in events]
    assert names == ["tool_call", "delta", "delta", "done"]
    tool_call = events[0][1]
    assert tool_call == {
        "id": "call_1",
        "name": "calculator",
        "arguments": '{"expression":"2+3*4"}',
        "result": "14",
    }
    assert events[-1][1] == {"text": "答案是 14", "rounds": 2}

    second_messages = requests[1]["messages"]
    assert second_messages[-1] == {"role": "tool", "tool_call_id": "call_1", "content": "14"}
    assert second_messages[-2]["tool_calls"][0]["id"] == "call_1"


def test_server_streams_sse_and_logs_request_id(caplog: pytest.LogCaptureFixture) -> None:
    requests: list[dict] = []

    async def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        requests.append(body)
        if len(requests) == 1:
            return httpx.Response(200, text=TOOL_CALL_SSE)
        return httpx.Response(200, text=TEXT_SSE)

    app = create_app(settings=SETTINGS, transport=httpx.MockTransport(handler))
    with caplog.at_level("INFO"), TestClient(app) as client:
        with client.stream(
            "POST",
            "/v1/chat",
            headers={"X-Request-Id": "req-1"},
            json={"question": "计算 2+3*4"},
        ) as response:
            assert response.status_code == 200
            assert response.headers["content-type"].startswith("text/event-stream")
            assert response.headers["x-request-id"] == "req-1"
            body_text = "".join(response.iter_text())

    events = _parse_sse(body_text)
    assert [name for name, _ in events] == ["tool_call", "delta", "delta", "done"]
    assert events[-1][1]["text"] == "答案是 14"
    assert "[req-1] chat start" in caplog.text
    assert "[req-1] event=done" in caplog.text


def test_server_validation_errors_return_400() -> None:
    app = create_app(settings=SETTINGS, transport=httpx.MockTransport(lambda r: httpx.Response(200)))
    with TestClient(app) as client:
        resp = client.post("/v1/chat", json={"question": "   "})
        assert resp.status_code == 400
        assert "error" in resp.json()

        resp = client.post("/v1/chat", content=b"{", headers={"Content-Type": "application/json"})
        assert resp.status_code == 400


def test_server_emits_error_event_on_llm_failure() -> None:
    async def handler(request: httpx.Request) -> httpx.Response:
        return httpx.Response(500, text="upstream down")

    app = create_app(settings=SETTINGS, transport=httpx.MockTransport(handler))
    with TestClient(app) as client:
        resp = client.post("/v1/chat", json={"question": "hi"})
    assert resp.status_code == 200
    events = _parse_sse(resp.text)
    assert events[0][0] == "error"
    assert "500" in events[0][1]["message"]


class _SlowStream(httpx.AsyncByteStream):
    def __init__(self) -> None:
        self.closed = False
        self.sent = 0
        self.started = asyncio.Event()

    async def __aiter__(self):
        try:
            self.started.set()
            while True:
                self.sent += 1
                yield b'data: {"choices":[{"delta":{"content":"x"}}]}\n\n'
                await asyncio.sleep(0.05)
        finally:
            self.closed = True

    async def aclose(self) -> None:
        self.closed = True


def test_cancellation_closes_upstream_stream() -> None:
    async def scenario() -> tuple[int, bool]:
        stream = _SlowStream()

        async def handler(request: httpx.Request) -> httpx.Response:
            return httpx.Response(200, stream=stream)

        async def consume() -> None:
            async for _event in run_agent_stream(
                "慢", settings=SETTINGS, transport=httpx.MockTransport(handler)
            ):
                pass

        task = asyncio.create_task(consume())
        await stream.started.wait()
        await asyncio.sleep(0.1)
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task
        return stream.sent, stream.closed

    sent, closed = asyncio.run(scenario())
    assert sent >= 1
    assert closed
