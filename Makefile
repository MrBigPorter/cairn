.PHONY: sync fmt

sync:
	cd python && uv sync

fmt:
	cd python && uv run ruff format . && uv run ruff check --fix .
