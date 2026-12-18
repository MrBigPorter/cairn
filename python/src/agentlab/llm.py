"""最小 LLM 客户端：一次非流式 chat completions 调用。

这是 I1 的全部"Agent 能力"：把 messages 发出去，拿回一段文本。
I2 会把它改造成流式，I3 会在它上面长出工具循环。
"""

from __future__ import annotations

import json
from collections.abc import AsyncIterator
from dataclasses import dataclass, field

import httpx

from .config import Settings


class LLMError(RuntimeError):
    """调用模型失败（网络、鉴权、限流、响应格式）。"""


@dataclass
class ChatResult:
    text: str
    prompt_tokens: int = 0
    completion_tokens: int = 0
    total_tokens: int = 0
    tool_calls: list[dict] = field(default_factory=list)
    message: dict = field(default_factory=dict)


@dataclass
class StreamDelta:
    """流式过程中的一个文本增量。"""

    text: str


@dataclass
class StreamDone:
    """流结束：带可回填历史的 assistant 消息与组装好的 tool_calls。"""

    message: dict
    text: str
    tool_calls: list[dict] = field(default_factory=list)


def chat(
    messages: list[dict],
    settings: Settings | None = None,
    *,
    tools: list[dict] | None = None,
    transport: httpx.BaseTransport | None = None,
) -> ChatResult:
    """发送一轮对话。transport 参数只为测试注入 mock，业务代码不用传。"""
    settings = settings or Settings.from_env()
    url = f"{settings.base_url.rstrip('/')}/chat/completions"
    payload = {
        "model": settings.model,
        "messages": messages,
        "stream": False,
    }
    if tools:
        payload["tools"] = tools
    headers = {
        "Authorization": f"Bearer {settings.api_key}",
        "Content-Type": "application/json",
    }

    try:
        with httpx.Client(timeout=settings.timeout, transport=transport) as client:
            response = client.post(url, json=payload, headers=headers)
    except httpx.TimeoutException as exc:
        raise LLMError(f"请求超时（{settings.timeout}s）：{url}") from exc
    except httpx.HTTPError as exc:
        raise LLMError(f"网络请求失败：{exc}") from exc

    if response.status_code == 401:
        raise LLMError("鉴权失败（401）：检查 DEEPSEEK_API_KEY 是否正确、是否过期。")
    if response.status_code == 429:
        raise LLMError("被限流（429）：稍后重试，或检查账户额度。")
    if response.status_code >= 500:
        body = response.text[:300]
        raise LLMError(f"模型服务端错误（{response.status_code}）：{body}")
    if response.status_code >= 400:
        body = response.text[:300]
        raise LLMError(f"模型返回 HTTP {response.status_code}：{body}")

    try:
        data = response.json()
    except ValueError as exc:
        raise LLMError(f"响应不是合法 JSON：{response.text[:300]}") from exc

    choices = data.get("choices") or []
    if not choices:
        raise LLMError(f"响应里没有 choices：{str(data)[:300]}")

    message = choices[0].get("message") or {}
    content = message.get("content")
    tool_calls = message.get("tool_calls") or []
    if (content is not None and not isinstance(content, str)) or (
        content is None and not tool_calls
    ):
        raise LLMError(f"无法从响应中取出 message.content：{str(data)[:300]}")

    usage = data.get("usage") or {}
    return ChatResult(
        text=content if isinstance(content, str) else "",
        prompt_tokens=int(usage.get("prompt_tokens", 0)),
        completion_tokens=int(usage.get("completion_tokens", 0)),
        total_tokens=int(usage.get("total_tokens", 0)),
        tool_calls=tool_calls,
        message=message,
    )


def chat_stream(
    messages: list[dict],
    settings: Settings | None = None,
    *,
    transport: httpx.BaseTransport | None = None,
):
    """流式发送一轮对话，逐块 yield 文本增量（SSE）。"""
    settings = settings or Settings.from_env()
    url = f"{settings.base_url.rstrip('/')}/chat/completions"
    payload = {
        "model": settings.model,
        "messages": messages,
        "stream": True,
    }
    headers = {
        "Authorization": f"Bearer {settings.api_key}",
        "Content-Type": "application/json",
    }

    try:
        with httpx.Client(timeout=settings.timeout, transport=transport) as client:
            with client.stream("POST", url, json=payload, headers=headers) as response:
                if response.status_code == 401:
                    raise LLMError("鉴权失败（401）：检查 DEEPSEEK_API_KEY 是否正确、是否过期。")
                if response.status_code == 429:
                    raise LLMError("被限流（429）：稍后重试，或检查账户额度。")
                if response.status_code >= 500:
                    raise LLMError(f"模型服务端错误（{response.status_code}）")
                if response.status_code >= 400:
                    raise LLMError(f"模型返回 HTTP {response.status_code}")

                for line in response.iter_lines():
                    if not line.startswith("data:"):
                        continue
                    data = line[len("data:") :].strip()
                    if data == "[DONE]":
                        break
                    try:
                        chunk = json.loads(data)
                    except ValueError as exc:
                        raise LLMError(f"流式响应不是合法 JSON：{data[:100]}") from exc
                    choices = chunk.get("choices") or []
                    if not choices:
                        continue
                    content = (choices[0].get("delta") or {}).get("content")
                    if isinstance(content, str) and content:
                        yield content
    except httpx.TimeoutException as exc:
        raise LLMError(f"请求超时（{settings.timeout}s）：{url}") from exc
    except httpx.HTTPError as exc:
        raise LLMError(f"网络请求失败：{exc}") from exc


def _status_error(status: int, body: str = "") -> LLMError:
    if status == 401:
        return LLMError("鉴权失败（401）：检查 DEEPSEEK_API_KEY 是否正确、是否过期。")
    if status == 429:
        return LLMError("被限流（429）：稍后重试，或检查账户额度。")
    if status >= 500:
        return LLMError(f"模型服务端错误（{status}）：{body}")
    return LLMError(f"模型返回 HTTP {status}：{body}")


async def chat_stream_async(
    messages: list[dict],
    settings: Settings | None = None,
    *,
    tools: list[dict] | None = None,
    transport: httpx.AsyncBaseTransport | None = None,
) -> AsyncIterator[StreamDelta | StreamDone]:
    """异步流式调用：文本增量即时产出，结束时产出组装好的完整消息。

    工具调用的 delta 片段按 index 累加 id / name / arguments，结束时合并成完整 tool_calls。
    """
    settings = settings or Settings.from_env()
    url = f"{settings.base_url.rstrip('/')}/chat/completions"
    payload = {
        "model": settings.model,
        "messages": messages,
        "stream": True,
    }
    if tools:
        payload["tools"] = tools
    headers = {
        "Authorization": f"Bearer {settings.api_key}",
        "Content-Type": "application/json",
    }

    parts: list[str] = []
    tool_call_slots: dict[int, dict] = {}

    try:
        async with httpx.AsyncClient(timeout=settings.timeout, transport=transport) as client:
            async with client.stream("POST", url, json=payload, headers=headers) as response:
                if response.status_code >= 400:
                    await response.aread()
                    raise _status_error(response.status_code, response.text[:300])

                async for line in response.aiter_lines():
                    if not line.startswith("data:"):
                        continue
                    data = line[len("data:") :].strip()
                    if data == "[DONE]":
                        break
                    try:
                        chunk = json.loads(data)
                    except ValueError as exc:
                        raise LLMError(f"流式响应不是合法 JSON：{data[:100]}") from exc
                    choices = chunk.get("choices") or []
                    if not choices:
                        continue
                    delta = choices[0].get("delta") or {}

                    content = delta.get("content")
                    if isinstance(content, str) and content:
                        parts.append(content)
                        yield StreamDelta(text=content)

                    for fragment in delta.get("tool_calls") or []:
                        index = int(fragment.get("index", 0))
                        slot = tool_call_slots.setdefault(
                            index,
                            {"id": "", "type": "function", "function": {"name": "", "arguments": ""}},
                        )
                        if fragment.get("id"):
                            slot["id"] = fragment["id"]
                        if fragment.get("type"):
                            slot["type"] = fragment["type"]
                        function = fragment.get("function") or {}
                        if function.get("name"):
                            slot["function"]["name"] += function["name"]
                        if function.get("arguments"):
                            slot["function"]["arguments"] += function["arguments"]
    except httpx.TimeoutException as exc:
        raise LLMError(f"请求超时（{settings.timeout}s）：{url}") from exc
    except httpx.HTTPError as exc:
        raise LLMError(f"网络请求失败：{exc}") from exc

    text = "".join(parts)
    tool_calls = [tool_call_slots[i] for i in sorted(tool_call_slots)]
    if not text and not tool_calls:
        raise LLMError("流式响应里既没有文本也没有工具调用")

    message: dict = {"role": "assistant", "content": text if text else None}
    if tool_calls:
        message["tool_calls"] = tool_calls
    yield StreamDone(message=message, text=text, tool_calls=tool_calls)
