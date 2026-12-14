.PHONY: sync test lint fmt mock i1

sync:
	cd python && uv sync

test:
	cd python && uv run pytest -q

lint:
	cd python && uv run ruff check .

fmt:
	cd python && uv run ruff format . && uv run ruff check --fix .

mock:
	python3 mock/server.py

i1:
	cd python && uv run scripts/01_hello.py "$(Q)"
