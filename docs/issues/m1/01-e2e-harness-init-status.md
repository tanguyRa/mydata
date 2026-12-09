# 01 — E2E harness, `init` and `status`

- **Type:** AFK
- **Blocked by:** none
- **User stories:** 1, 30 (empty-store part), 31 (convention)

## What to build

The language-agnostic e2e acceptance harness from ADR-0001, proven by the thinnest possible slice of the product: initialising a main storage and reporting its status.

Harness:
- Scenarios are data files (proposal: YAML under `e2e/scenarios/`), independent of Go.
- The harness locates the binary under test from config (env var or flag), defaulting to building `backend/cmd/mydata`, so another implementation can be swapped in.
- Each scenario declares devices; each device gets its own temporary data directory. Steps run a CLI command on a device with args, stdin, env (including `MYDATA_FAKE_NOW` and `EDITOR`), and assert on exit code, stdout (exact, contains, regex), `--json` fields (by path), and files written.
- Steps can capture values from JSON output (for example an item ID) and reuse them in later steps.
- Fixture files (input files, folders) live next to scenarios and are copied into a working directory.
- Device processes and link cutting come with M3; the scenario format leaves room for them (a `device:` key on each step).
- `make e2e` runs the whole suite; `make test` runs the Go dev tests.

Product:
- `mydata init` creates a main storage in the data directory (`--data-dir` / `MYDATA_HOME`). Running it twice fails with a clear error and a non-zero exit code.
- `mydata status` prints the storage path, item count (0) and bytes used. Running any command on an uninitialised directory fails clearly.
- `--json` is a global flag; every command prints one JSON document on stdout when it's set, and errors as `{"error": {"code": …, "message": …}}` with a non-zero exit code.
- Replace the HTTP-only `main.go` with a CLI entry point (keep the `/healthz` router package for later).

## Acceptance criteria

- [ ] `make e2e` runs scenarios from data files against a binary chosen by config.
- [ ] Scenario: `init` on an empty dir exits 0; `status --json` reports `items: 0`.
- [ ] Scenario: `init` twice exits non-zero with `error.code` = `already_initialised`.
- [ ] Scenario: `status` on a dir with no store exits non-zero with `error.code` = `not_initialised`.
- [ ] Scenario: two devices in one scenario have separate data dirs (initialising one doesn't initialise the other).
- [ ] A short `e2e/README.md` documents the scenario format and how to point the harness at another binary.
