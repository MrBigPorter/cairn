"""L5 练习：sys.argv、返回码、列表推导。

填完 3 个 TODO，运行：uv run python scripts/exercises/05_argv.py
"""


# TODO 1：argv 里出现 "-v" 或 "--verbose" 返回 True
def has_verbose(argv: list[str]) -> bool:
    # for a in argv:
    #     if a == "-v" or a == "--verbose":
    #         return True
    #     return False
    return "-v" in argv or "--verbose" in argv


# TODO 2：过滤掉 -v/--verbose，剩余元素用空格连接成一个字符串
def split_question(argv: list[str]) -> str:
    parts = [a for a in argv if a not in ("-v", "--verbose")]
    return " ".join(parts)


# TODO 3：ok 为 True 返回 0，否则返回 1
def exit_code(ok: bool) -> int:
    return 0 if ok else 1


assert has_verbose(["-v"]) is True, "TODO 1"
assert has_verbose(["--verbose", "x"]) is True, "TODO 1"
assert has_verbose(["x"]) is False, "TODO 1"
assert split_question(["--verbose", "你好", "世界"]) == "你好 世界", "TODO 2"
assert split_question(["--verbose"]) == "", "TODO 2"
assert exit_code(True) == 0, "TODO 3"
assert exit_code(False) == 1, "TODO 3"

print("L5 通过 ✅")
