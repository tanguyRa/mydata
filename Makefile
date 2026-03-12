OP_ENV_FILE := .env.secrets.op
COMPOSE := docker compose --env-file .env -f compose.yml
SQLC_CONFIG := sqlc.yaml

.PHONY: start stop build restart cleanup sqlc

start:
	@if [ -f "$(OP_ENV_FILE)" ]; then \
		op run --env-file="$(OP_ENV_FILE)" -- $(COMPOSE) up -d; \
	else \
		$(COMPOSE) up -d; \
	fi

stop:
	@if [ -f "$(OP_ENV_FILE)" ]; then \
		op run --env-file="$(OP_ENV_FILE)" -- $(COMPOSE) stop; \
	else \
		$(COMPOSE) stop; \
	fi

build:
	@if [ -f "$(OP_ENV_FILE)" ]; then \
		op run --env-file="$(OP_ENV_FILE)" -- $(COMPOSE) build; \
	else \
		$(COMPOSE) build; \
	fi

restart:
	@if [ -f "$(OP_ENV_FILE)" ]; then \
		op run --env-file="$(OP_ENV_FILE)" -- $(COMPOSE) down; \
		op run --env-file="$(OP_ENV_FILE)" -- $(COMPOSE) up -d; \
	else \
		$(COMPOSE) down; \
		$(COMPOSE) up -d; \
	fi

cleanup:
	@if [ -f "$(OP_ENV_FILE)" ]; then \
		op run --env-file="$(OP_ENV_FILE)" -- $(COMPOSE) down -v --remove-orphans; \
	else \
		$(COMPOSE) down -v --remove-orphans; \
	fi

sqlc:
	@if command -v sqlc >/dev/null 2>&1; then \
		sqlc generate -f $(SQLC_CONFIG); \
	else \
		docker run --rm -v "$(PWD):/src" -w /src sqlc/sqlc generate -f $(SQLC_CONFIG); \
	fi
