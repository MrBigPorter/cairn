"""L2 练习：类、pydantic 校验、自定义异常。

填完 3 个 TODO，运行：uv run python scripts/exercises/02_class_and_errors.py
"""

from agentlab.config import ConfigError, Settings


# TODO 1：返回一个 api_key="x" 的 Settings 实例
def make_settings() -> Settings:
    return Settings(api_key="x")


# TODO 2：用 try/except ValueError 检测 Settings(api_key="") 是否报错；报错返回 True，否则 False
def rejects_empty_key() -> bool:
    try:
        Settings(api_key="")
    except ValueError:
        return True
    return False


# TODO 3：定义 TimeoutTooLong(ConfigError)；check_timeout(t) 在 t > 120 时
#          raise TimeoutTooLong("超时不能超过 120 秒")，否则返回 t
class TimeoutTooLong(ConfigError): ...


def check_timeout(t: float) -> float:
    if t > 120:
        raise TimeoutTooLong("超时不能超过 120 秒")
    return t


assert make_settings().api_key == "x", "TODO 1"
assert make_settings().model == "deepseek-chat", "TODO 1"
assert rejects_empty_key() is True, "TODO 2"
assert check_timeout(30) == 30, "TODO 3"
try:
    check_timeout(300)
except TimeoutTooLong as exc:
    assert "120" in str(exc), "TODO 3"
else:
    raise AssertionError("TODO 3：300 应该被拒绝")

print("L2 通过 ✅")
