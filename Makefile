OP_ENV_FILE := .env.secrets.op
COMPOSE := docker compose --env-file .env -f compose.yml

.PHONY: start stop build restart cleanup test e2e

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


# Go dev tests (ADR-0001): the backend module and the e2e harness's own self-tests.
test:
	cd e2e && go test ./harness/...
	cd backend && go test ./...

# E2E acceptance scenarios (e2e/scenarios) against $$MYDATA_BIN,
# or a fresh build of backend/cmd/mydata when unset. A relative MYDATA_BIN
# is taken from the repository root, not from e2e/.
e2e:
	cd e2e && MYDATA_BIN='$(if $(MYDATA_BIN),$(if $(findstring /,$(MYDATA_BIN)),$(abspath $(MYDATA_BIN)),$(MYDATA_BIN)))' go test -count=1 -run '^TestScenarios$$' .
