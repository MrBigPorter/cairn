"""L3 练习：dataclass、类型注解、默认值。

填完 2 个 TODO，运行：uv run python scripts/exercises/03_dataclass_usage.py
"""

from dataclasses import dataclass


# TODO 1：定义 dataclass Usage，字段：
#         prompt_tokens: int、completion_tokens: int、total_tokens: int = 0
@dataclass
class Usage:
    prompt_tokens: int
    completion_tokens: int
    total_tokens: int = 0


# TODO 2：逐字段相加两个 Usage，返回新的 Usage（total_tokens 也要相加）
def add_usage(a: Usage, b: Usage) -> Usage:
    return Usage(
        prompt_tokens=a.prompt_tokens + b.prompt_tokens,
        completion_tokens=a.completion_tokens + b.completion_tokens,
        total_tokens=a.total_tokens + b.total_tokens,
    )


u1 = Usage(prompt_tokens=3, completion_tokens=2, total_tokens=5)
u2 = Usage(prompt_tokens=2, completion_tokens=3, total_tokens=5)

assert u1.total_tokens == 5, "TODO 1"
assert Usage(prompt_tokens=1, completion_tokens=1).total_tokens == 0, "TODO 1：默认值"
assert add_usage(u1, u2) == Usage(prompt_tokens=5, completion_tokens=5, total_tokens=10), "TODO 2"
assert add_usage(u1, u2) is not u1, "TODO 2：要返回新对象"

print("L3 通过 ✅")
