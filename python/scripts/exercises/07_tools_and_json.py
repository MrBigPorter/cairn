"""I3 练习：**kwargs、JSON 往返、异常变字符串。

填完 3 个 TODO，运行：uv run python scripts/exercises/07_tools_and_json.py
"""

import json  # noqa: F401  （TODO 2 会用到）


# TODO 1：用 **properties 拼出 OpenAI function schema：
#   {"type": "function", "function": {"name": ..., "description": ...,
#     "parameters": {"type": "object",
#                    "properties": {键: {"type": 值}},
#                    "required": list(properties)}}}
def build_schema(name: str, description: str, **properties: str) -> dict: 
    return {
        "type":"function",
        "function":{
            "name":name,
            "description":description,
            "parameters":{
                "type":"object",
                "properties": { key :{"type":value} for key, value in properties.items()},
                "required":list(properties)
            }
        }
    }


# TODO 2：把 obj 做一次 JSON 往返（dumps 再 loads）后返回
def round_trip(obj): 
    return json.loads(json.dumps(obj))


# TODO 3：调用 fn(**kwargs)；成功返回 "ok: <结果>"，
#         抛异常时返回 "错误：<异常信息>"（不能崩）
def safe_call(fn, **kwargs) -> str: 
    try:
        result = fn(**kwargs)
    except Exception as exc:
        return f"错误：{exc}"
    return f"ok: {result}"



assert build_schema("calculator", "算数", expression="string") == {
    "type": "function",
    "function": {
        "name": "calculator",
        "description": "算数",
        "parameters": {
            "type": "object",
            "properties": {"expression": {"type": "string"}},
            "required": ["expression"],
        },
    },
}
assert round_trip({"a": [1, 2], "中文": "好"}) == {"a": [1, 2], "中文": "好"}
assert safe_call(lambda x: x * 2, x=3) == "ok: 6"
assert safe_call(lambda x: 1 / x, x=0).startswith("错误：")

print("I3 练习通过 ✅")
