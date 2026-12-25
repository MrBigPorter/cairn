SHELL := /bin/bash
.DEFAULT_GOAL := help

ifeq ($(wildcard .env),)
COMPOSE_ENV :=
else
COMPOSE_ENV := --env-file .env
endif
COMPOSE := docker compose $(COMPOSE_ENV) -f deploy/docker/compose.yaml
COMPOSE_PROD_ENV ?= .env.prod
COMPOSE_PROD := docker compose --env-file $(COMPOSE_PROD_ENV) -f deploy/docker/compose.prod.yaml

.PHONY: help sync fmt docs-check validate-spec arch-check \
	up-db stop-db build-gateway migrate migrate-local smoke serve-gateway up-gateway stop-gateway \
	prod-config prod-build up-prod prod-migrate stop-prod \
	test-go test-integration test

help:
	@echo "cairn make targets"
	@echo "  make help             Show available targets"
	@echo "  make sync             Install Python dependencies with uv"
	@echo "  make fmt              Format and lint Python code with ruff"
	@echo "  make docs-check       Check relative links, standards files, contract JSON"
	@echo "  make validate-spec    Validate all OpenSpec changes (--strict)"
	@echo "  make arch-check       Check Go file layout and domain rules"
	@echo ""
	@echo "IM profile (Go gateway + PostgreSQL 17)"
	@echo "  make up-db            Start PostgreSQL 17 and wait for health"
	@echo "  make stop-db          Stop PostgreSQL 17 (keeps data volume)"
	@echo "  make build-gateway    Build gateway/migrate container image"
	@echo "  make migrate          Run migrations in a one-shot container"
	@echo "  make migrate-local    Run migrations with local go toolchain (sources .env if present)"
	@echo "  make smoke            Run gateway real-process smoke baseline (sources .env if present)"
	@echo "  make serve-gateway    Run gateway locally with go run (uses gateway.yaml, sources .env if present)"
	@echo "  make up-gateway       Build, migrate, and start gateway container (waits for health)"
	@echo "  make stop-gateway     Stop gateway container"
	@echo "  make prod-config      Validate compose.prod.yaml with .env.prod"
	@echo "  make prod-build       Build the production gateway/migrate image"
	@echo "  make up-prod          Start the production-like stack (migrate then gateway)"
	@echo "  make prod-migrate     Run migrations against the production-like stack"
	@echo "  make stop-prod        Stop the production-like stack (keeps data volume)"
	@echo "  make test-go          Run all Go tests (integration tests skip without TEST_DATABASE_URL)"
	@echo "  make test-integration Run PostgreSQL integration tests (requires TEST_DATABASE_URL)"
	@echo "  make test             Run full Go suite (fails when TEST_DATABASE_URL is unset)"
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

arch-check:
	cd go && go test -race -count=1 ./test/architecture

up-db:
	$(COMPOSE) up -d --wait postgres

stop-db:
	$(COMPOSE) stop postgres

build-gateway:
	$(COMPOSE) build migrate

migrate: build-gateway
	$(COMPOSE) run --rm migrate

migrate-local:
	@set -euo pipefail; \
	if [ -f .env ]; then set -a; source .env; set +a; fi; \
	cd go && go run ./cmd/migrate

smoke:
	@set -euo pipefail; \
	keys=(APP_ENV TEST_DATABASE_URL GATEWAY_DATABASE_URL SMOKE_KEEP_TMP); \
	for k in "$${keys[@]}"; do \
		if [ -n "$${!k+x}" ]; then \
			printf -v "__caller_set_$$k" '%s' 1; \
			printf -v "__caller_val_$$k" '%s' "$${!k}"; \
		else \
			printf -v "__caller_set_$$k" '%s' ''; \
		fi; \
	done; \
	if [ -f .env ]; then set -a; source .env; set +a; fi; \
	for k in "$${keys[@]}"; do \
		setflag="__caller_set_$$k"; \
		if [ -n "$${!setflag:-}" ]; then \
			valvar="__caller_val_$$k"; \
			printf -v "$$k" '%s' "$${!valvar}"; \
			export "$$k"; \
		fi; \
	done; \
	./scripts/smoke/run-gateway-smoke.sh

serve-gateway:
	@set -euo pipefail; \
	if [ -f .env ]; then set -a; source .env; set +a; fi; \
	cd go && go run ./cmd/gateway -config ../deploy/docker/gateway.yaml

up-gateway: build-gateway
	$(COMPOSE) up -d --wait gateway

stop-gateway:
	$(COMPOSE) stop gateway

prod-config:
	$(COMPOSE_PROD) config --quiet

prod-build:
	$(COMPOSE_PROD) build

up-prod: prod-build
	$(COMPOSE_PROD) up -d --wait postgres
	$(COMPOSE_PROD) run --rm migrate
	$(COMPOSE_PROD) up -d --no-build --no-deps --wait gateway

prod-migrate:
	$(COMPOSE_PROD) run --rm migrate

stop-prod:
	$(COMPOSE_PROD) down

test-go:
	cd go && go test -race -count=1 ./...

test-integration:
	@if [ -z "$${TEST_DATABASE_URL:-}" ]; then \
		echo "TEST_DATABASE_URL is required for make test-integration" >&2; exit 1; \
	fi
	cd go && go test -race -count=1 ./test/integration

test:
	@if [ -z "$${TEST_DATABASE_URL:-}" ]; then \
		echo "TEST_DATABASE_URL is required for make test" >&2; exit 1; \
	fi
	cd go && go test -race -count=1 ./...
