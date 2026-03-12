# DataBlock Federated Edition - Roadmap

## 1) Product Scope (MVP)
- Core focus: basic data storage, replication, and sharing across federated instances.
- Included in MVP:
  - Local blob storage with file version history.
  - Node tree navigation and permissions (`read`, `edit`).
  - Federated sharing (`user@instance` style addressing).
  - Minimal web UI for browsing, upload/edit text files, share links/handles.
  - Contributor metadata on revisions.
- Deferred after MVP:
  - Full CRDT live collaboration.
  - Advanced conflict auto-resolution.
  - Rich file types beyond text.

## 2) Confirmed Technical Decisions
- Backend: Go.
- Frontend: SvelteKit (minimal UI).
- Database: PostgreSQL.
- Dev environment:
  - Runs fully local.
  - Hot reload for backend and frontend.
  - Docker Compose for easy start/stop.
- Permission model:
  - `read` and `edit` only.
  - Sharing capability is implicit and capped by caller's own access.
  - Owner has `edit` by default.
- Non-CRDT conflict handling:
  - Divergent edits produce multiple versions.
  - Resolution is manual/automated later.
- Versioning:
  - Historical versions are retained.
  - Each version carries contributor metadata.

## 3) Proposed Identity & Federation Model (Recommendation)
This fills the open point on identity verification.

- Instance identity:
  - Each instance has a long-lived Ed25519 keypair.
  - Public key published at a well-known endpoint.
  - Federation requests are signed by the instance private key.
- User identity:
  - Canonical handle: `username@instance`.
  - Local authentication can be passkey (WebAuthn) or local account.
- Sharing to email:
  - Create invitation bound to email and scoped permission.
  - Recipient claims invitation using WebAuthn passkey.
  - On claim, invitation maps to a local user and can later link to `user@instance`.
- Trust bootstrap:
  - First contact with remote instance stores pinned public key (trust-on-first-use).
  - Key rotation supported via signed rotation statement.

## 4) Architecture Workstreams
- Storage and Versioning Layer
  - Content-addressed blob store (SHA-256).
  - Revision graph per file node.
  - Ref counting and GC safety rules.
- Node and Permission Layer
  - User-local node trees.
  - Ancestor-based permission resolution with local cap for federated nodes.
- Federation Layer
  - Signed request protocol between instances.
  - Remote pointer lifecycle (grant, access, revoke).
  - Replication jobs for shared content/metadata.
- Auth and Identity Layer
  - Local auth + WebAuthn registration/login flows.
  - Invitation claim flows for email recipients.
- API + UI Layer
  - Minimal file browser and editor for text files.
  - Share dialog (handle/email + permission).
  - Version history and conflict visibility.
- DevEx and Operations
  - Docker Compose local stack.
  - Hot reload and seeded sample data.
  - Basic telemetry and audit events.

## 5) Milestones

### M0 - Foundation (Week 1)
- Deliverables:
  - Monorepo structure for `backend/`, `frontend/`, `docs/`.
  - Docker Compose with Postgres, backend, frontend.
  - Hot reload setup for Go and SvelteKit.
  - Initial SQL migrations framework.
  - CI checks (build + tests + lint baseline).
- Exit criteria:
  - `docker compose up` launches full dev environment.
  - Frontend talks to backend health endpoint.

### M1 - Local Storage + Versioned Files (Weeks 2-3)
- Deliverables:
  - Blob ingest/read via SHA-256 content addressing.
  - File node model with revision history.
  - Contributor metadata on each revision.
  - Conflict branch creation when base revision mismatch is detected.
- Exit criteria:
  - Upload/edit/read text file locally.
  - Concurrent stale edit creates separate revision branch.
  - Revision history query API returns contributors.

### M2 - Local Sharing + Permissions (Week 4)
- Deliverables:
  - Node tree + ancestor permission resolution.
  - `read`/`edit` enforcement end-to-end.
  - Local sharing endpoints and UI workflow.
- Exit criteria:
  - Shared folder/file enforces permission caps.
  - Access changes are reflected immediately for local users.

### M3 - Federation Handshake + Remote Shares (Weeks 5-6)
- Deliverables:
  - Instance keypair management and signed federation requests.
  - Remote handle discovery and trust-on-first-use key pinning.
  - Create/accept federated share pointers.
  - Remote permission cap enforcement.
- Exit criteria:
  - Two local instances can share and access text files.
  - Signature verification and pinned-key trust are enforced.

### M4 - Email Invite + Passkey Claim (Week 7)
- Deliverables:
  - Share-by-email invitation flow.
  - WebAuthn passkey registration and claim process.
  - Mapping invitation identity to local user and node access.
- Exit criteria:
  - Email invite can be claimed with passkey and grants expected access.

### M5 - Replication + Revocation Semantics (Weeks 8-9)
- Deliverables:
  - Background replication jobs for shared content and metadata.
  - Revocation propagation and immediate remote invalidation.
  - Audit trail for revisions and contributor attribution.
- Exit criteria:
  - Revoked remote access is denied consistently.
  - Replication and audit logs are observable in local dev.

## 6) Initial Data Model (MVP)
- `users`
  - local user identity, handle, auth metadata.
- `instances`
  - remote instance URL, pinned public key, trust state.
- `nodes`
  - per-user tree entries and naming.
- `node_permissions`
  - direct rules by subject and right (`read`/`edit`).
- `blobs`
  - hash, size, storage location, integrity metadata.
- `file_revisions`
  - revision id, node id, blob hash, parent revision(s), contributor, timestamps.
- `federated_links`
  - remote pointer references and grant metadata.
- `invitations`
  - email invite records, status, claim metadata.
- `audit_events`
  - security and content action trail.

## 7) API Surface (MVP Draft)
- Auth:
  - `POST /auth/passkey/register/start|finish`
  - `POST /auth/passkey/login/start|finish`
- Files and revisions:
  - `POST /files`
  - `PUT /files/{id}`
  - `GET /files/{id}`
  - `GET /files/{id}/revisions`
- Sharing:
  - `POST /shares/local`
  - `POST /shares/federated`
  - `POST /shares/email`
  - `POST /shares/invitations/{token}/claim`
  - `DELETE /shares/{id}`
- Federation:
  - `GET /.well-known/mydata-instance`
  - `POST /federation/handshake`
  - `POST /federation/shares`
  - `POST /federation/content/fetch`

## 8) Risks and Mitigations
- Key management complexity:
  - Mitigation: strict key lifecycle docs + rotation protocol tests.
- Permission bugs in ancestor folding:
  - Mitigation: property-based and matrix tests for permission resolver.
- Revision graph inconsistency:
  - Mitigation: DB constraints + transactional revision writes.
- Federation debugging difficulty:
  - Mitigation: structured request signing logs and trace IDs.

## 9) Implementation Start Plan (Next 3 Working Sessions)
- Session 1:
  - Bootstrap monorepo layout, Compose stack, backend/frontend hot reload.
- Session 2:
  - Implement core schema migrations (`users`, `nodes`, `blobs`, `file_revisions`).
  - Add local file upload/read/edit with revision creation.
- Session 3:
  - Implement permission resolver and local share endpoints + minimal UI wiring.

## 10) Open Questions to Finalize Before M3
- Confirm trust model:
  - Is trust-on-first-use acceptable for initial federation, or do you want DNS-backed key verification from day one?
- Confirm handle policy:
  - Should `username@instance` be mutable display identity with immutable internal user ID?
- Confirm email invite delivery:
  - Should MVP include actual SMTP integration, or generate claim links in dev console/logs first?
