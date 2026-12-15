"""工具注册表与三个内置工具：计算器、read_file、http_get。"""

from __future__ import annotations

import ast
import json
import operator
from collections.abc import Callable
from pathlib import Path
from urllib.parse import urlparse

import httpx

REPO_ROOT = Path(__file__).resolve().parents[3]

_BIN_OPS: dict[type[ast.operator], Callable[[float, float], float]] = {
    ast.Add: operator.add,
    ast.Sub: operator.sub,
    ast.Mult: operator.mul,
    ast.Div: operator.truediv,
    ast.FloorDiv: operator.floordiv,
    ast.Mod: operator.mod,
    ast.Pow: operator.pow,
}
_UNARY_OPS: dict[type[ast.unaryop], Callable[[float], float]] = {
    ast.UAdd: operator.pos,
    ast.USub: operator.neg,
}


class ToolError(RuntimeError):
    """工具执行失败（会变成错误字符串回填给模型）。"""


def _eval_node(node: ast.AST) -> int | float:
    if isinstance(node, ast.Expression):
        return _eval_node(node.body)
    if isinstance(node, ast.Constant):
        if isinstance(node.value, bool) or not isinstance(node.value, (int, float)):
            raise ToolError("只支持数字常量")
        return node.value
    if isinstance(node, ast.UnaryOp) and type(node.op) in _UNARY_OPS:
        return _UNARY_OPS[type(node.op)](_eval_node(node.operand))
    if isinstance(node, ast.BinOp) and type(node.op) in _BIN_OPS:
        left = _eval_node(node.left)
        right = _eval_node(node.right)
        if isinstance(node.op, ast.Pow) and abs(right) > 100:
            raise ToolError("指数过大")
        return _BIN_OPS[type(node.op)](left, right)
    raise ToolError(f"不支持的表达式：{type(node).__name__}")


def calculator(expression: str) -> str:
    try:
        tree = ast.parse(expression, mode="eval")
    except SyntaxError as exc:
        raise ToolError(f"表达式语法错误：{expression}") from exc
    try:
        return str(_eval_node(tree))
    except ZeroDivisionError as exc:
        raise ToolError("除数不能为 0") from exc


def read_file(path: str) -> str:
    target = (REPO_ROOT / path).resolve()
    if not target.is_relative_to(REPO_ROOT):
        raise ToolError("路径超出允许范围")
    if not target.is_file():
        raise ToolError(f"文件不存在：{path}")
    return target.read_text(encoding="utf-8")[:4000]


def http_get(url: str) -> str:
    parsed = urlparse(url)
    if parsed.scheme not in ("http", "https"):
        raise ToolError("只允许 http/https 地址")
    try:
        with httpx.Client(timeout=5, follow_redirects=True) as client:
            response = client.get(url)
    except httpx.HTTPError as exc:
        raise ToolError(f"请求失败：{exc}") from exc
    return f"HTTP {response.status_code}\n{response.text[:2000]}"


_TOOLS: dict[str, Callable[..., str]] = {
    "calculator": calculator,
    "read_file": read_file,
    "http_get": http_get,
}

TOOL_SCHEMAS: list[dict] = [
    {
        "type": "function",
        "function": {
            "name": "calculator",
            "description": "计算数学表达式，支持 + - * / // % ** 和括号",
            "parameters": {
                "type": "object",
                "properties": {
                    "expression": {"type": "string", "description": "数学表达式，例如 2+3*4"}
                },
                "required": ["expression"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "read_file",
            "description": "读取仓库内的文本文件（相对仓库根目录的路径）",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string", "description": "文件路径，例如 README.md"}
                },
                "required": ["path"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "http_get",
            "description": "发送 HTTP GET 请求并返回状态码与正文前 2000 字符",
            "parameters": {
                "type": "object",
                "properties": {"url": {"type": "string", "description": "http/https 地址"}},
                "required": ["url"],
            },
        },
    },
]


def execute_tool(name: str, arguments: str) -> str:
    """执行工具；任何失败都返回 '错误：...' 字符串，不向外抛异常。"""
    if name not in _TOOLS:
        return f"错误：未知工具 {name}"
    try:
        args = json.loads(arguments)
    except ValueError:
        return "错误：参数不是合法 JSON"
    try:
        return _TOOLS[name](**args)
    except Exception as exc:
        return f"错误：{exc}"
