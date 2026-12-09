OP_ENV_FILE := .env.secrets.op
COMPOSE := docker compose --env-file .env -f compose.yml

.PHONY: start stop build restart cleanup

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

