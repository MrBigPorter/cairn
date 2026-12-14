"""L1 练习：import 与 pathlib.Path。

填完 4 个 TODO，运行：uv run python scripts/exercises/01_imports_paths.py
"""

from pathlib import Path

from agentlab.config import ENV_FILE

# TODO 1：从 agentlab.config 导入 ENV_FILE，把下面这行换成 import
# ENV_FILE = None


# TODO 2：返回 path 的 POSIX 字符串（用 str 或 as_posix）
def posix(path: Path) -> str:
    return path.as_posix()


# TODO 3：返回 path 的上一级目录名（用 .parent 和 .name）
def parent_name(path: Path) -> str:
    return path.parent.name


# TODO 4：返回 base 目录下的 ".env" 路径（用 / 运算符）
def env_file_for(base: Path) -> Path:
    return base / ".env"


assert ENV_FILE is not None, "TODO 1：还没导入 ENV_FILE"
assert ENV_FILE.name == ".env", "TODO 1：导入的 ENV_FILE 不对"
assert posix(ENV_FILE).endswith("/python/.env"), "TODO 2"
assert parent_name(ENV_FILE) == "python", "TODO 3"
assert env_file_for(Path("/tmp")) == Path("/tmp/.env"), "TODO 4"

print("L1 通过 ✅")
