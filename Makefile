.PHONY: sync test lint fmt mock i1 serve-py serve-go i4

sync:
	cd python && uv sync

test:
	cd python && uv run pytest -q
	go test ./...

lint:
	cd python && uv run ruff check .
	go vet ./...

fmt:
	cd python && uv run ruff format . && uv run ruff check --fix .

mock:
	python3 mock/server.py

i1:
	cd python && uv run scripts/01_hello.py "$(Q)"

serve-py:
	cd python && uv run uvicorn agentlab.server:app --host 127.0.0.1 --port 8000

serve-go:
	go run ./go/gateway

i4:
	curl -sN -H "Content-Type: application/json" -H "X-Request-Id: demo-$$RANDOM" -d '{"question": "$(Q)"}' http://127.0.0.1:8080/v1/chat
