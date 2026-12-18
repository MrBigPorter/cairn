"""I4：把流式工具循环包装成 FastAPI 服务，对外用 SSE 推送事件。

启动：cd python && uv run uvicorn agentlab.server:app --host 127.0.0.1 --port 8000
"""

from __future__ import annotations

import asyncio
import json
import logging
import uuid
from collections.abc import AsyncIterator

import httpx
import uvicorn
from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse, StreamingResponse
from pydantic import BaseModel, Field, field_validator

from .agent import run_agent_stream
from .config import ConfigError, Settings
from .llm import LLMError

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s [%(name)s] %(message)s")
logger = logging.getLogger("agentlab.server")
logger.setLevel(logging.INFO)


class ChatRequest(BaseModel):
    question: str = Field(min_length=1)

    @field_validator("question")
    @classmethod
    def question_not_blank(cls, value: str) -> str:
        value = value.strip()
        if not value:
            raise ValueError("question 不能为空")
        return value


def encode_sse(event: str, data: dict) -> str:
    return f"event: {event}\ndata: {json.dumps(data, ensure_ascii=False)}\n\n"


def create_app(
    settings: Settings | None = None,
    transport: httpx.AsyncBaseTransport | None = None,
) -> FastAPI:
    """工厂函数：测试可注入 Settings 与 httpx transport；生产用默认模块级 app。"""
    app = FastAPI(title="agentlab", version="0.1.0")
    app.state.settings = settings
    app.state.transport = transport

    @app.exception_handler(RequestValidationError)
    async def validation_error_handler(
        _request: Request, _exc: RequestValidationError
    ) -> JSONResponse:
        return JSONResponse(status_code=400, content={"error": "请求体非法：question 必填且不能为空"})

    @app.get("/health")
    async def health() -> dict:
        return {"status": "ok"}

    @app.post("/v1/chat")
    async def post_chat(request: ChatRequest, http_request: Request):
        req_id = http_request.headers.get("X-Request-Id") or uuid.uuid4().hex
        logger.info("[%s] chat start question_len=%d", req_id, len(request.question))

        runtime_settings = app.state.settings
        if runtime_settings is None:
            try:
                runtime_settings = Settings.from_env()
            except ConfigError as exc:
                logger.error("[%s] config error: %s", req_id, exc)
                return JSONResponse(status_code=500, content={"error": str(exc)})

        async def event_stream() -> AsyncIterator[str]:
            try:
                async for event_name, data in run_agent_stream(
                    request.question,
                    runtime_settings,
                    transport=app.state.transport,
                ):
                    logger.info("[%s] event=%s", req_id, event_name)
                    yield encode_sse(event_name, data)
            except asyncio.CancelledError:
                logger.info("[%s] client disconnected, generation stopped", req_id)
                raise
            except LLMError as exc:
                logger.error("[%s] llm error: %s", req_id, exc)
                yield encode_sse("error", {"message": str(exc)})
            except Exception as exc:
                logger.exception("[%s] unexpected error", req_id)
                yield encode_sse("error", {"message": f"内部错误：{exc}"})
            finally:
                logger.info("[%s] stream closed", req_id)

        return StreamingResponse(
            event_stream(),
            media_type="text/event-stream",
            headers={
                "Cache-Control": "no-cache",
                "X-Accel-Buffering": "no",
                "X-Request-Id": req_id,
            },
        )

    return app


app = create_app()


if __name__ == "__main__":
    uvicorn.run("agentlab.server:app", host="127.0.0.1", port=8000, log_level="info")
