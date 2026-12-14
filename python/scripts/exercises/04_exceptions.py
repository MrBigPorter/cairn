"""L4 练习：with、try/except、raise from、.get 链。

填完 2 个 TODO，运行：uv run python scripts/exercises/04_exceptions.py
"""


class UpstreamError(RuntimeError):
    """上游服务错误。"""


# TODO 1：触发 ValueError("bad json")，把它包成 UpstreamError("解析失败")，
#         用 from 保留原始异常链
def explain() -> None:
    try:
        raise ValueError("bad json")
    except ValueError as exc:
        raise UpstreamError("解析失败") from exc


# TODO 2：返回 data["items"] 的第一个元素；没有 items 或为空返回 None。
#         用 data.get("items") or []，不要用 data["items"]
def first_item(data: dict) -> dict | None:
    items = data.get("items") or []
    return items[0] if items else None


try:
    explain()
except UpstreamError as exc:
    assert isinstance(exc.__cause__, ValueError), "TODO 1：要用 raise ... from"
    assert "解析失败" in str(exc), "TODO 1"
else:
    raise AssertionError("TODO 1：explain() 应该抛 UpstreamError")

assert first_item({}) is None, "TODO 2"
assert first_item({"items": []}) is None, "TODO 2"
assert first_item({"items": [{"id": 1}]}) == {"id": 1}, "TODO 2"

print("L4 通过 ✅")
