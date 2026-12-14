from pathlib import Path

import pytest

from agentlab import config
from agentlab.config import ConfigError, Settings


def test_from_env_reads_values(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("DEEPSEEK_API_KEY", "sk-test")
    monkeypatch.setenv("AGENTLAB_BASE_URL", "http://127.0.0.1:8787/v1")
    monkeypatch.setenv("AGENTLAB_MODEL", "mock")

    settings = Settings.from_env()

    assert settings.api_key == "sk-test"
    assert settings.base_url == "http://127.0.0.1:8787/v1"
    assert settings.model == "mock"


def test_missing_key_raises_actionable_error(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("DEEPSEEK_API_KEY", raising=False)
    monkeypatch.delenv("AGENTLAB_API_KEY", raising=False)
    monkeypatch.setattr(config, "ENV_FILE", Path("/nonexistent/.env"))

    with pytest.raises(ConfigError) as exc_info:
        Settings.from_env()

    assert ".env.example" in str(exc_info.value)
    assert "mock" in str(exc_info.value)


def test_timeout_read_from_env(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("DEEPSEEK_API_KEY", "sk-test")
    monkeypatch.setenv("AGENTLAB_TIMEOUT", "5")
    assert Settings.from_env().timeout == 5.0


def test_invalid_timeout_raises_actionable_error(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("DEEPSEEK_API_KEY", "sk-test")
    monkeypatch.setenv("AGENTLAB_TIMEOUT", "abc")
    with pytest.raises(ConfigError, match="AGENTLAB_TIMEOUT"):
        Settings.from_env()
