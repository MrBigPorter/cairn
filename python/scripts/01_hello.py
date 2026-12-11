"""I1 交付物：单轮对话 CLI。

用法（在 python/ 目录下）：
    uv run scripts/01_hello.py "用一句话介绍你自己"
"""

from __future__ import annotations

import sys

from agentlab.config import ConfigError
from agentlab.llm import LLMError, chat


def main() -> int:
    if len(sys.argv) < 2:
        print('用法: uv run scripts/01_hello.py "你的问题"', file=sys.stderr)
        return 2

    question = " ".join(sys.argv[1:]).strip()
    messages = [{"role": "user", "content": question}]

    try:
        result = chat(messages)
    except ConfigError as exc:
        print(f"配置错误：\n{exc}", file=sys.stderr)
        return 1
    except LLMError as exc:
        print(f"调用失败：{exc}", file=sys.stderr)
        return 1

    print(result.text)
    print(
        f"\n[tokens] prompt={result.prompt_tokens} "
        f"completion={result.completion_tokens}",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
