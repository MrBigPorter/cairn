"""I3 交付物：手写工具循环 CLI。

用法（在 python/ 目录下）：
    uv run scripts/03_tool_agent.py "计算 2+3*4"
    uv run scripts/03_tool_agent.py -v "读 README.md 然后计算 1+1"
"""

from __future__ import annotations

import argparse
import sys

from agentlab.agent import run_agent
from agentlab.config import ConfigError
from agentlab.llm import LLMError


def main() -> int:
    parser = argparse.ArgumentParser(description="手写工具循环")
    parser.add_argument("question", help="要问模型的问题")
    parser.add_argument("-v", "--verbose", action="store_true", help="打印每轮 trace 到 stderr")
    args = parser.parse_args()

    try:
        answer = run_agent(args.question, verbose=args.verbose)
    except ConfigError as exc:
        print(f"配置错误：\n{exc}", file=sys.stderr)
        return 1
    except LLMError as exc:
        print(f"调用失败：{exc}", file=sys.stderr)
        return 1

    print(answer)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
