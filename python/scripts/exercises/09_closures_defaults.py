"""基础补强 S2 练习：闭包、延迟绑定、可变默认参数。

填完 3 个 TODO，运行：uv run python scripts/exercises/09_closures_defaults.py
"""


# TODO 1：写一个返回「加法器」的闭包 make_adder(n)
#   返回的函数接受一个参数 x，返回 n + x
def make_adder(n: int):
    def add(x:int) -> int:
        return n + x
    return add
        


# TODO 2：下面的 lambda 抓的是同一个 i，调用时全都返回 2。
#   改它，让 [f() for f in make_callbacks()] == [0, 1, 2]
def make_callbacks() -> list:
    return [lambda i=i:  i for i in range(3)]


# TODO 3：这里有可变默认参数坑：默认的 bucket=[] 只创建一次，会跨调用累积。
#   改它，使：
#     append_item(1) == [1]
#     append_item(2) == [2]
#     b = []; append_item(3, b) == [3] 且 b == [3]
def append_item(x: int, bucket: list | None = None) -> list:
    if bucket is None:
        bucket = []
    bucket.append(x)
    return bucket


def main() -> None:
    add2 = make_adder(2)
    add5 = make_adder(5)
    assert add2(3) == 5
    assert add5(3) == 8
    assert add2(1) == 3

    callbacks = make_callbacks()
    assert [f() for f in callbacks] == [0, 1, 2], [f() for f in callbacks]

    assert append_item(1) == [1]
    assert append_item(2) == [2]
    b: list[int] = []
    assert append_item(3, b) == [3]
    assert b == [3]

    print("S2 练习通过 ✅")


if __name__ == "__main__":
    main()
