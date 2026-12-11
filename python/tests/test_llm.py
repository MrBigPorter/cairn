import httpx
import pytest

from agentlab.config import Settings
from agentlab.llm import LLMError, chat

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
                "usage": {"prompt_tokens": 7, "completion_tokens": 3},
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


def test_401_raises_friendly_error() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(401, text="bad key"))

    with pytest.raises(LLMError, match="401"):
        chat([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)


def test_missing_choices_raises() -> None:
    transport = httpx.MockTransport(lambda request: httpx.Response(200, json={}))

    with pytest.raises(LLMError, match="choices"):
        chat([{"role": "user", "content": "hi"}], settings=SETTINGS, transport=transport)
