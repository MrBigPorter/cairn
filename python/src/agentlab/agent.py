"""手写工具循环：模型要工具 → 执行 → 结果回填 → 再调模型，直到给出最终回答。"""

from __future__ import annotations

import json
import sys

import httpx

from .config import Settings
from .llm import LLMError, chat
from .tools import TOOL_SCHEMAS, execute_tool


def run_agent(
    question: str,
    settings: Settings | None = None,
    *,
    transport: httpx.BaseTransport | None = None,
    verbose: bool = False,
    max_rounds: int = 8,
) -> str:
    messages: list[dict] = [{"role": "user", "content": question}]

    for round_no in range(1, max_rounds + 1):
        result = chat(messages, settings, tools=TOOL_SCHEMAS, transport=transport)
        messages.append(result.message)
        if verbose:
            print(f"[round {round_no}] " + json.dumps(result.message, ensure_ascii=False), file=sys.stderr)

        if not result.tool_calls:
            return result.text

        for call in result.tool_calls:
            function = call.get("function") or {}
            name = function.get("name", "")
            arguments = function.get("arguments", "{}")
            content = execute_tool(name, arguments)
            messages.append({"role": "tool", "tool_call_id": call.get("id", ""), "content": content})
            if verbose:
                trace = {"tool": name, "arguments": arguments, "content": content}
                print("[tool] " + json.dumps(trace, ensure_ascii=False), file=sys.stderr)

    raise LLMError(f"工具调用轮数超过上限（{max_rounds}）")
