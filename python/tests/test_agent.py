import json

import httpx
import pytest

from agentlab.agent import run_agent
from agentlab.config import Settings
from agentlab.llm import LLMError

SETTINGS = Settings(api_key="test-key", base_url="http://mock/v1", model="mock")


def _tool_call_response(calls: list[dict]) -> httpx.Response:
    return httpx.Response(
        200,
        json={
            "choices": [
                {
                    "message": {"role": "assistant", "content": None, "tool_calls": calls},
                    "finish_reason": "tool_calls",
                }
            ]
        },
    )


def test_agent_runs_tool_loop_and_returns_final_text() -> None:
    requests: list[dict] = []

    def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        requests.append(body)
        if len(requests) == 1:
            return _tool_call_response(
                [
                    {
                        "id": "call_1",
                        "type": "function",
                        "function": {"name": "calculator", "arguments": '{"expression": "2+3*4"}'},
                    }
                ]
            )
        return httpx.Response(200, json={"choices": [{"message": {"content": "答案是 14"}}]})

    answer = run_agent("计算 2+3*4", settings=SETTINGS, transport=httpx.MockTransport(handler))

    assert answer == "答案是 14"
    second_messages = requests[1]["messages"]
    assert second_messages[-1] == {"role": "tool", "tool_call_id": "call_1", "content": "14"}
    assert second_messages[-2]["tool_calls"][0]["id"] == "call_1"


def test_agent_executes_all_tool_calls_in_one_response() -> None:
    requests: list[dict] = []

    def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        requests.append(body)
        if len(requests) == 1:
            return _tool_call_response(
                [
                    {
                        "id": "call_1",
                        "type": "function",
                        "function": {"name": "calculator", "arguments": '{"expression": "1+1"}'},
                    },
                    {
                        "id": "call_2",
                        "type": "function",
                        "function": {"name": "calculator", "arguments": '{"expression": "2*2"}'},
                    },
                ]
            )
        return httpx.Response(200, json={"choices": [{"message": {"content": "好了"}}]})

    assert run_agent("算两个", settings=SETTINGS, transport=httpx.MockTransport(handler)) == "好了"
    tool_messages = [m for m in requests[1]["messages"] if m["role"] == "tool"]
    assert tool_messages == [
        {"role": "tool", "tool_call_id": "call_1", "content": "2"},
        {"role": "tool", "tool_call_id": "call_2", "content": "4"},
    ]


def test_agent_feeds_tool_error_back_to_model() -> None:
    requests: list[dict] = []

    def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        requests.append(body)
        if len(requests) == 1:
            return _tool_call_response(
                [
                    {
                        "id": "call_1",
                        "type": "function",
                        "function": {"name": "calculator", "arguments": '{"expression": "1/0"}'},
                    }
                ]
            )
        return httpx.Response(200, json={"choices": [{"message": {"content": "出错了"}}]})

    assert run_agent("算", settings=SETTINGS, transport=httpx.MockTransport(handler)) == "出错了"
    assert requests[1]["messages"][-1]["content"].startswith("错误：")


def test_agent_raises_after_max_rounds() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        return _tool_call_response(
            [
                {
                    "id": "call_1",
                    "type": "function",
                    "function": {"name": "calculator", "arguments": '{"expression": "1+1"}'},
                }
            ]
        )

    with pytest.raises(LLMError, match="轮数"):
        run_agent("死循环", settings=SETTINGS, transport=httpx.MockTransport(handler), max_rounds=2)


def test_agent_verbose_traces_to_stderr(capsys: pytest.CaptureFixture[str]) -> None:
    requests: list[dict] = []

    def handler(request: httpx.Request) -> httpx.Response:
        requests.append(json.loads(request.content))
        if len(requests) == 1:
            return _tool_call_response(
                [
                    {
                        "id": "call_1",
                        "type": "function",
                        "function": {"name": "calculator", "arguments": '{"expression": "1+1"}'},
                    }
                ]
            )
        return httpx.Response(200, json={"choices": [{"message": {"content": "2"}}]})

    run_agent("算", settings=SETTINGS, transport=httpx.MockTransport(handler), verbose=True)
    err = capsys.readouterr().err
    assert "[round 1]" in err
    assert "calculator" in err
