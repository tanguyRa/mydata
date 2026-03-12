# mydata

## Dev quick start
- Copy non-secrets: `cp .env.example .env`
- Configure 1Password refs: `cp .env.secrets.op.example .env.secrets.op`
- Build images: `make build`
- Start stack: `make start`
- Backend health: `http://localhost:8080/healthz`
- Frontend: `http://localhost:5173`

## Services
- `postgres`: PostgreSQL 16
- `backend`: Go API with Air hot reload
- `frontend`: SvelteKit/Vite dev server

## Notes
- Initial database schema is in `db/migrations/0001_init.sql`.
- SQL queries for repository generation are in `db/queries/`.
- Generate typed repository code with `make sqlc` (output: `backend/internal/repository/generated`).
- Frontend and backend source directories are bind-mounted for local hot reload.
- `compose.yml` passes env vars explicitly per container.
- Non-secrets live in `.env`; secrets are injected at runtime via `op run` when `.env.secrets.op` is present.
