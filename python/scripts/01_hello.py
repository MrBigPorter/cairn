"""I1 交付物：单轮对话 CLI。

用法（在 python/ 目录下）：
    uv run scripts/01_hello.py "用一句话介绍你自己"
"""

from __future__ import annotations

import json
import sys
import time

from agentlab.config import ConfigError
from agentlab.llm import LLMError, chat


def main() -> int:
    argv = sys.argv[1:]
    verbose = "-v" in argv or "--verbose" in argv
    question_parts = [a for a in argv if a not in ("-v", "--verbose")]

    if not question_parts:
        print('用法: uv run scripts/01_hello.py [-v|--verbose] "你的问题"', file=sys.stderr)
        return 2

    question = " ".join(question_parts).strip()
    messages = [{"role": "user", "content": question}]

    if verbose:
        print("[messages] " + json.dumps(messages, ensure_ascii=False), file=sys.stderr)

    start = time.perf_counter()
    try:
        result = chat(messages)
        end = time.perf_counter() - start
        print(f"\n[耗时] {end:.2f}s", file=sys.stderr)
    except ConfigError as exc:
        print(f"配置错误：\n{exc}", file=sys.stderr)
        return 1
    except LLMError as exc:
        print(f"调用失败：{exc}", file=sys.stderr)
        return 1

    print(result.text)
    print(
        f"\n[tokens] prompt={result.prompt_tokens} completion={result.completion_tokens}",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
