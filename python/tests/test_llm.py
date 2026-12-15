import json

import httpx
import pytest

from agentlab.config import Settings
from agentlab.llm import LLMError, chat, chat_stream

SETTINGS = Settings(api_key="test-key", base_url="http://mock/v1", model="mock")


def _client_with(handler, **kwargs) -> httpx.Client:
    return httpx.Client(transport=httpx.MockTransport(handler), **kwargs)


def test_chat_returns_text_and_usage() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path == "/v1/chat/completions"
        assert request.headers["Authorization"] == "Bearer test-key"
        return httpx.Response(
            200,
            json={
                "choices": [{"message": {"role": "assistant", "content": "你好！"}}],
                "usage": {"prompt_tokens": 7, "completion_tokens": 3, "total_tokens": 10},
            },
        )

    result = chat(
        [{"role": "user", "content": "hi"}],
        settings=SETTINGS,
        transport=httpx.MockTransport(handler),
    )

    assert result.text == "你好！"
    assert result.prompt_tokens == 7
    assert result.completion_tokens == 3
    assert result.total_tokens == 10


def test_401_raises_friendly_error() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(401, text="bad key"))

    with pytest.raises(LLMError, match="401"):
        chat([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)


def test_missing_choices_raises() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(200, json={}))

    with pytest.raises(LLMError, match="choices"):
        chat([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)


def test_chat_stream_yields_deltas() -> None:
    sse = (
        'data: {"choices":[{"delta":{"content":"你"}}]}\n\n'
        'data: {"choices":[{"delta":{"content":"好"}}]}\n\n'
        "data: [DONE]\n\n"
    )
    transport = httpx.MockTransport(lambda request: httpx.Response(200, text=sse))

    chunks = list(
        chat_stream([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)
    )

    assert chunks == ["你", "好"]


def test_chat_stream_401_raises_friendly_error() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(401, text="bad key"))

    with pytest.raises(LLMError, match="401"):
        list(
            chat_stream([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)
        )


def test_5xx_mentions_server_side() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(503, text="down"))

    with pytest.raises(LLMError, match="服务端"):
        chat([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)


def test_chat_passes_tools_and_parses_tool_calls() -> None:
    seen: dict = {}
    tool_calls = [
        {
            "id": "call_1",
            "type": "function",
            "function": {"name": "calculator", "arguments": '{"expression": "2+3"}'},
        }
    ]

    def handler(request: httpx.Request) -> httpx.Response:
        seen["body"] = json.loads(request.content)
        return httpx.Response(
            200,
            json={
                "choices": [
                    {
                        "message": {
                            "role": "assistant",
                            "content": None,
                            "tool_calls": tool_calls,
                        },
                        "finish_reason": "tool_calls",
                    }
                ]
            },
        )

    schema = {"type": "function", "function": {"name": "calculator", "parameters": {}}}
    result = chat(
        [{"role": "user", "content": "算 2+3"}],
        settings=SETTINGS,
        tools=[schema],
        transport=httpx.MockTransport(handler),
    )

    assert seen["body"]["tools"] == [schema]
    assert result.text == ""
    assert result.tool_calls == tool_calls
    assert result.message["tool_calls"] == tool_calls


def test_chat_without_tools_omits_tools_field() -> None:
    seen: dict = {}

    def handler(request: httpx.Request) -> httpx.Response:
        seen["body"] = json.loads(request.content)
        return httpx.Response(200, json={"choices": [{"message": {"content": "ok"}}]})

    chat(
        [{"role": "user", "content": "hi"}],
        settings=SETTINGS,
        transport=httpx.MockTransport(handler),
    )

    assert "tools" not in seen["body"]
