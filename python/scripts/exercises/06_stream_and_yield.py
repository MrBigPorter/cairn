"""I2 练习：while、生成器 yield、SSE 解析。

填完 2 个 TODO，运行：uv run python scripts/exercises/06_stream_and_yield.py
"""

import json


# TODO 1：解析 SSE 行列表，返回所有 delta.content 文本（跳过 [DONE] 与杂音行）
def parse_sse(lines: list[str]) -> list[str]:
    msgs = []
    for line in lines:
        if not line.startswith("data:"):
            continue
        data = line[len("data:") :].strip()
        if data == "[DONE]":
            continue
        chunk = json.loads(data)
        choices = chunk.get("choices") or []
        if not choices:
            continue
        content = (choices[0].get("delta") or {}).get("content")
        if isinstance(content, str) and content:
            msgs.append(content)
    return msgs


# TODO 2：生成器 countdown(n)：从 n 数到 1，逐个 yield
def countdown(n: int): 
    for i in range(n,0,-1):
        yield i


assert parse_sse(
    [
        'data: {"choices":[{"delta":{"content":"你"}}]}',
        'data: {"choices":[{"delta":{"content":"好"}}]}',
        "data: [DONE]",
        "",
    ]
) == ["你", "好"]
assert list(countdown(3)) == [3, 2, 1]
assert list(countdown(0)) == []

print("I2 练习通过 ✅")
