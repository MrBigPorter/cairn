"""配置：从 .env / 环境变量读取模型接入参数。

Go 对照：相当于一个带默认值校验的 Config struct，由 LoadConfig() 填充。
"""

from __future__ import annotations

import os
from pathlib import Path

from dotenv import load_dotenv
from pydantic import BaseModel, Field

# config.py -> agentlab -> src -> python；python/.env
ENV_FILE = Path(__file__).resolve().parents[2] / ".env"


class ConfigError(RuntimeError):
    """配置缺失或非法，给使用者可操作的提示。"""


class Settings(BaseModel):
    """一次运行所需的全部配置。pydantic 会在构造时做类型/非空校验。"""

    api_key: str = Field(min_length=1)
    base_url: str = "https://api.deepseek.com/v1"
    model: str = "deepseek-chat"
    timeout: float = 60.0

    @classmethod
    def from_env(cls) -> "Settings":
        """读取 .env 与环境变量；已存在的环境变量优先（override=False）。"""
        load_dotenv(ENV_FILE, override=False)

        api_key = os.getenv("DEEPSEEK_API_KEY") or os.getenv("AGENTLAB_API_KEY")
        base_url = os.getenv("AGENTLAB_BASE_URL", "https://api.deepseek.com/v1")
        model = os.getenv("AGENTLAB_MODEL", "deepseek-chat")

        if not api_key:
            raise ConfigError(
                "没有找到 API key。\n"
                f"  1) cp {ENV_FILE.parent}/.env.example {ENV_FILE}\n"
                "  2) 填入 DEEPSEEK_API_KEY=...\n"
                "  或先跑 mock：python3 mock/server.py，"
                "并在 .env 里设 AGENTLAB_API_KEY=mock、"
                "AGENTLAB_BASE_URL=http://127.0.0.1:8787/v1"
            )

        timeout_raw = os.getenv("AGENTLAB_TIMEOUT")
        try:
            timeout = float(timeout_raw) if timeout_raw is not None else 60.0
        except ValueError as exc:
            raise ConfigError(
                f"AGENTLAB_TIMEOUT 必须是数字，当前是：{timeout_raw!r}\n  例：AGENTLAB_TIMEOUT=30"
            ) from exc

        return cls(api_key=api_key, base_url=base_url, model=model, timeout=timeout)
