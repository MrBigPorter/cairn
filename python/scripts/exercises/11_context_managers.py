"""基础补强 S4 练习：with、__enter__/__exit__、@contextmanager、异常抑制。

填完 3 个 TODO，运行：uv run python scripts/exercises/11_context_managers.py
"""

from contextlib import contextmanager


# TODO 1：给 Trace 补上 __enter__ 和 __exit__：
#   __enter__：往 events 追加 f"enter:{name}"，并返回 self
#   __exit__：往 events 追加 f"exit:{name}"，返回 False（不吞异常）
class Trace:
    def __enter__(self):
        self.events.append(f"enter:{self.name}")
        return self

    def __exit__(self,exc_type,exc,tb):
        self.events.append(f"exit:{self.name}")
        return False
    
    def __init__(self, events: list[str], name: str):
        self.events = events
        self.name = name


# TODO 2：用 @contextmanager 实现 span(events, name)：
#   进入时追加 f"enter:{name}"；yield name 作为 as 的值；
#   退出时（finally 里）追加 f"exit:{name}"；异常不应被吞掉
@contextmanager
def span(events: list[str], name: str):
    events.append(f"enter:{name}")
    try:
        yield name
    finally:
        events.append(f"exit:{name}")


# TODO 3：实现 IgnoreErrors 上下文管理器：
#   __enter__ 返回 self；__exit__ 在发生的异常是 exc_type 的实例时返回 True（吞掉），
#   否则返回 False（继续往上抛）
class IgnoreErrors:
    def __init__(self, exc_type: type[Exception]):
        self.exc_type = exc_type

    def __enter__(self):
        return self

    def __exit__(self, exc_type, exc, tb):
        if exc_type is None:
            return False
        return issubclass(exc_type, self.exc_type)


def main() -> None:
    events: list[str] = []
    trace = Trace(events, "a")
    with trace as t:
        assert t is trace
    assert events == ["enter:a", "exit:a"], events

    events = []
    try:
        with Trace(events, "b"):
            raise ValueError("boom")
    except ValueError:
        pass
    else:
        raise AssertionError("ValueError 应该继续抛出")
    assert events == ["enter:b", "exit:b"], events

    events = []
    with span(events, "s") as value:
        assert value == "s"
    assert events == ["enter:s", "exit:s"], events

    events = []
    try:
        with span(events, "err"):
            raise RuntimeError("炸了")
    except RuntimeError:
        pass
    else:
        raise AssertionError("RuntimeError 应该继续抛出")
    assert events == ["enter:err", "exit:err"], events

    with IgnoreErrors(ValueError):
        raise ValueError("忽略我")

    with IgnoreErrors(ValueError):
        pass

    try:
        with IgnoreErrors(ValueError):
            raise TypeError("不能吞")
    except TypeError:
        pass
    else:
        raise AssertionError("TypeError 不应被吞")

    print("S4 练习通过 ✅")


if __name__ == "__main__":
    main()
