SHELL := /bin/bash
.DEFAULT_GOAL := help

CHANGES := add-tool-core add-core-loop-closure add-minimal-rag add-multiformat-rag add-long-task-deploy

.PHONY: help sync fmt docs-check validate-spec

help:
	@echo "cairn make targets"
	@echo "  make help             Show available targets"
	@echo "  make sync             Install Python dependencies with uv"
	@echo "  make fmt              Format and lint Python code with ruff"
	@echo "  make docs-check       Check relative links, standards files, contract JSON"
	@echo "  make validate-spec    Validate all OpenSpec changes (--strict)"
	@echo ""
	@echo "Planned quality gates (I5 task 6.3): make check, make check-matrix, make check-tests, make check-report, make verify"

sync:
	cd python && uv sync

fmt:
	cd python && uv run ruff format . && uv run ruff check --fix .

docs-check:
	./scripts/docs/check-docs.sh

validate-spec:
	@set -e; for change in $(CHANGES); do echo "Validating $$change"; openspec validate "$$change" --strict; done
