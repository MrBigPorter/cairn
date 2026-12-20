SHELL := /bin/bash
.DEFAULT_GOAL := help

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
	@set -e; for dir in $$(find openspec/changes -mindepth 1 -maxdepth 1 -type d ! -name archive | sort); do \
		change=$$(basename "$$dir"); \
		if [ ! -f "$$dir/.openspec.yaml" ] || [ ! -f "$$dir/proposal.md" ] || [ ! -f "$$dir/design.md" ] || [ ! -f "$$dir/tasks.md" ]; then \
			echo "Skipping $$change (incomplete: missing required artifacts)"; continue; \
		fi; \
		if ! grep -qE '^skip_specs:[[:space:]]*true' "$$dir/.openspec.yaml" 2>/dev/null && [ -z "$$(find "$$dir/specs" -name '*.md' -print -quit 2>/dev/null)" ]; then \
			echo "Skipping $$change (incomplete: no spec delta)"; continue; \
		fi; \
		echo "Validating $$change"; openspec validate "$$change" --strict; \
	done
