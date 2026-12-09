# mydata

A personal, self-hosted Drive: your files, notes and emails in one searchable space, deduplicated, tagged instead of foldered, encrypted, and replicated across your own devices over WireGuard.

- **Main storages** hold full replicas (trusted ones can decrypt, index and search; untrusted ones hold ciphertext only).
- **Access points** (CLI first, then a web UI) browse, cache, pin offline and write while offline.
- The first connector archives Gmail automatically.

## Docs
- [PRD](docs/PRD.md): problem, user stories, implementation and testing decisions
- [Roadmap](docs/ROADMAP.md): milestones M1–M6
- [CONTEXT.md](CONTEXT.md): domain vocabulary
- [ADRs](docs/adr/): architecture decisions

## Layout
- `backend/`: Go module; `cmd/mydata` is the single `mydata` binary (main storage daemon and CLI)
- `frontend/`: SvelteKit web UI, built as a static single-page app

## Dev quick start
- Copy non-secrets: `cp .env.example .env`
- Optionally configure 1Password refs: `cp .env.secrets.op.example .env.secrets.op`
- Build images: `make build`
- Start stack: `make start`
- Backend health: `http://localhost:8080/healthz`
- Frontend: `http://localhost:5173`

## Notes
- Frontend and backend source directories are bind-mounted for hot reload (Air for Go, Vite for the frontend).
- `compose.yml` passes env vars explicitly per container.
- Non-secrets live in `.env`; secrets are injected at runtime via `op run` when `.env.secrets.op` is present.
- Tests come in two levels (ADR-0001): Go dev tests, and language-agnostic e2e acceptance scenarios.
