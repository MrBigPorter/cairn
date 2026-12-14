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
