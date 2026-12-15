from agentlab.tools import TOOL_SCHEMAS, execute_tool


def test_calculator_evaluates_safe_expression() -> None:
    assert execute_tool("calculator", '{"expression": "2+3*4"}') == "14"


def test_calculator_rejects_division_by_zero() -> None:
    result = execute_tool("calculator", '{"expression": "1/0"}')
    assert result.startswith("错误：")


def test_calculator_rejects_code_injection() -> None:
    result = execute_tool(
        "calculator", '{"expression": "__import__(\\"os\\").system(\\"echo hi\\")"}'
    )
    assert result.startswith("错误：")


def test_calculator_rejects_huge_power() -> None:
    result = execute_tool("calculator", '{"expression": "9**999999"}')
    assert result.startswith("错误：")


def test_read_file_reads_inside_repo() -> None:
    result = execute_tool("read_file", '{"path": "README.md"}')
    assert "AI Agent Lab" in result


def test_read_file_rejects_escape() -> None:
    assert execute_tool("read_file", '{"path": "../etc/passwd"}').startswith("错误：")
    assert execute_tool("read_file", '{"path": "/etc/passwd"}').startswith("错误：")


def test_http_get_rejects_non_http_scheme() -> None:
    result = execute_tool("http_get", '{"url": "file:///etc/passwd"}')
    assert result.startswith("错误：")


def test_unknown_tool_and_bad_json_become_error_strings() -> None:
    assert execute_tool("nope", "{}").startswith("错误：")
    assert execute_tool("calculator", "not json").startswith("错误：")


def test_tool_schemas_expose_three_tools() -> None:
    names = {s["function"]["name"] for s in TOOL_SCHEMAS}
    assert names == {"calculator", "read_file", "http_get"}
    for schema in TOOL_SCHEMAS:
        assert schema["type"] == "function"
        assert "parameters" in schema["function"]
