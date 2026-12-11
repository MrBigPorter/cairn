.PHONY: sync test mock i1

sync:
	cd python && uv sync

test:
	cd python && uv run pytest -q

mock:
	python3 mock/server.py

i1:
	cd python && uv run scripts/01_hello.py "$(Q)"
