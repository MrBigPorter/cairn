"""基础补强 S1 练习：async/await、gather、超时、取消。

填完 3 个 TODO，运行：uv run python scripts/exercises/08_async_basics.py
"""

import asyncio
import time


async def slow(name: str, seconds: float, value: str) -> str:
    await asyncio.sleep(seconds)
    return f"{name}:{value}"


# TODO 1：用 asyncio.gather 同时跑三个 slow：
#   slow("a", 0.2, "A")、slow("b", 0.2, "B")、slow("c", 0.2, "C")
#   返回结果列表；注意结果顺序和传入顺序一致
async def gather_values() -> list[str]:
  result = await asyncio.gather(slow("a", 0.2, "A"),slow("b", 0.2, "B"),slow("c", 0.2, "C"))
  return result


# TODO 2：用 asyncio.wait_for 给协程加超时；
#   超时返回 "超时"，否则返回协程的结果
async def wait_with_timeout(coro, seconds: float) -> str:
    try:
        return await asyncio.wait_for(coro,timeout=seconds)
    except TimeoutError:
        return "超时"


# TODO 3：用 asyncio.create_task 启动 slow("x", 10, "X")；
#   等 0.01s 后 cancel 它；await 该 task 时捕获 CancelledError，返回 "已取消"
async def stop_early() -> str:
    task = asyncio.create_task(slow("x", 10, "x"))
    await asyncio.sleep(0.01)
    task.cancel()
    try:
        await task
    except asyncio.CancelledError:
        return "已取消"


async def main() -> None:
    start = time.perf_counter()
    values = await gather_values()
    elapsed = time.perf_counter() - start
    assert values == ["a:A", "b:B", "c:C"], values
    assert elapsed < 0.45, f"三个 0.2s 应该并发跑，实际耗时 {elapsed:.2f}s"

    assert await wait_with_timeout(slow("fast", 0.01, "OK"), 1.0) == "fast:OK"
    assert await wait_with_timeout(slow("slow", 10, "NO"), 0.05) == "超时"

    assert await stop_early() == "已取消"

    print("S1 练习通过 ✅")


if __name__ == "__main__":
    asyncio.run(main())
