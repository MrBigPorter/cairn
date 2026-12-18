"""基础补强 S3 练习：TypedDict、Protocol、Optional/Union、泛型。

填完 3 个 TODO，运行：uv run python scripts/exercises/10_typing_basics.py
"""

from typing import NotRequired, Protocol, TypedDict  # noqa: F401


# TODO 1：定义一个 TypedDict 叫 Message：
#   role: str、content: str、tool_calls: NotRequired[list[dict]]
#   再写 make_user_message(text: str) -> Message，返回 {"role": "user", "content": text}
class Message(TypedDict):
    role: str
    content: str
    tool_calls: NotRequired[list[dict]]


def make_user_message(text: str) -> Message:
    return {"role": "user", "content": text}


# TODO 2：定义 Protocol Greeter，含方法 greet(self, name: str) -> str
#   写 greet_all(greeter, names: list[str]) -> list[str]：对每个 name 调用 greeter.greet(name)
#   下面的 Dog 没有继承 Greeter，也应该能传进去
class Greeter(Protocol):
    def greet(self, name: str) -> str: ...


class Dog:
    def greet(self, name: str) -> str:
        return f"汪 {name}"


def greet_all(greeter: Greeter, names: list[str]) -> list[str]:
    return [greeter.greet(name) for name in names]


# TODO 3：写 display_name(name: str | None) -> str：None 返回 "匿名"，否则返回 name
#   再写泛型函数 first[T](items: list[T]) -> T：返回第一个元素
def display_name(name: str | None) -> str:
   if name is None:
       return "匿名"
   else:
       return name


def first[T](items: list[T]) -> T:
    return items[0]


def main() -> None:
    msg = make_user_message("你好")
    assert msg == {"role": "user", "content": "你好"}
    assert "tool_calls" not in msg

    assert greet_all(Dog(), ["小明", "小红"]) == ["汪 小明", "汪 小红"]

    assert display_name(None) == "匿名"
    assert display_name("小明") == "小明"
    assert first([1, 2, 3]) == 1
    assert first(["a", "b"]) == "a"
    assert first([{"x": 1}]) == {"x": 1}

    print("S3 练习通过 ✅")


if __name__ == "__main__":
    main()
