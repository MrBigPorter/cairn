"""I2 交付物：多轮流式 REPL。

用法（在 python/ 目录下）：
    uv run scripts/02_chat.py
    uv run scripts/02_chat.py --no-stream
    uv run scripts/02_chat.py --max-history 10
"""

from __future__ import annotations

import argparse
import sys

from agentlab.config import ConfigError
from agentlab.llm import LLMError, chat, chat_stream


def trim(messages: list[dict], max_len: int) -> list[dict]:
    """超过上限时丢弃最旧的 user/assistant 对。"""
    while len(messages) > max_len and len(messages) >= 2:
        messages = messages[2:]
    return messages


def main() -> int:
    parser = argparse.ArgumentParser(description="多轮流式对话")
    parser.add_argument("--no-stream", action="store_true", help="关闭流式输出")
    parser.add_argument("--max-history", type=int, default=20, help="最多保留的消息条数")
    args = parser.parse_args()

    messages: list[dict] = []
    try:
        while True:
            try:
                user = input("你> ")
            except EOFError:
                break
            except KeyboardInterrupt:
                print()
                break

            if user.strip().lower() in ("exit", "quit"):
                break
            if not user.strip():
                continue

            messages.append({"role": "user", "content": user})
            print("AI> ", end="", flush=True)

            try:
                if args.no_stream:
                    result = chat(messages)
                    print(result.text)
                    messages.append({"role": "assistant", "content": result.text})
                else:
                    parts: list[str] = []
                    for piece in chat_stream(messages):
                        parts.append(piece)
                        print(piece, end="", flush=True)
                    print()
                    messages.append({"role": "assistant", "content": "".join(parts)})
            except ConfigError as exc:
                print(f"\n配置错误：\n{exc}", file=sys.stderr)
                return 1
            except LLMError as exc:
                print(f"\n调用失败：{exc}", file=sys.stderr)
                return 1
            except KeyboardInterrupt:
                print("\n[已中断本轮]")

            messages = trim(messages, args.max_history)
    finally:
        print("\n再见")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
