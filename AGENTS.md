# AGENTS.md

Monorepo for **NoSePudo**: Go backend in `backend/`, React + TypeScript + Vite frontend in `frontend/`.

This file is the operative guidance for working in this repo and supersedes `.specify/memory/constitution.md` — do not rely on the constitution to implement features.

## Language

Agent-facing artifacts — `docs/`, `.opencode/`, new `plans/` files, skills, review reports, and this file — are written in English. Product strings, UI copy, existing test names, and existing code comments stay in Spanish and must never be translated. Existing Spanish docs and plans are left untouched.

## Spec-kit (co-workers only)

`specs/` and `.specify/` are input documentation maintained by other contributors. Read at most `specs/<feature>/spec.md`; never `plan.md`, `tasks.md`, or `research.md`. Do not invoke `speckit-*` skills, create `specs/NNN-*` directories, or write under `.specify/`. Working state lives in `plans/<task>/`.

## Agent workflow

- Review a branch before merge: skill `review-changes`, checklist in `docs/review.md`.
- Working state and reports: `plans/<task>/plan.md`, `plans/<task>/review.md`.
- Designing a backend change: skill `design-backend`, decision doc in `docs/designs/<YYYY-MM-DD>-<topic>.md`.
- Designing a frontend change: skill `design-frontend`, same output location.

## Architecture (backend)

- Strict layered structure: `cmd/` (wires concrete implementations only) + `internal/{server,middleware,httphandler,logger,controller,service,model,persistence/{repository,dao},adapters,dto}`. Flow: controller → service → repository → dao → adapters.
- Stdlib only for the core: `net/http` and `database/sql`. No ORMs or web frameworks.
- Constructor DI everywhere (`New...`), no global state; `context.Context` must be the first parameter of every I/O function.
- Models never carry `json` tags; conversions live in `internal/dto` via `DesdeModelo`/`AModelo`. All JSON encode/decode goes through `internal/httphandler`.
- `backend/api/openapi.yaml` is the maintained API contract. A contract test (`internal/server/contract_test.go`) fails the build if a route lacks `x-access-level` or mismatches the code — any new or changed endpoint must update the OpenAPI spec in the same commit.

## Conventions

- **Auth**: JWT HS256 (`golang-jwt/jwt/v5`) + bcrypt. `internal/middleware` extracts and injects the actor and privilege level into `context.Context`; every route must declare an explicit access level (absence is an error, never a public endpoint). Validate inputs at the controller/middleware; authorize against domain data in the service.
- **Logging**: structured JSON via `log/slog` with the Zerolog handler, centralized in `internal/logger`; propagate `correlation_id`; never log credentials, tokens, or PII.
- **Persistence**: wrap multi-statement operations in `db.BeginTx` transactions; FK/unique constraints live in `db/init.sql`.
- **Testing**: prefer integration tests against real Postgres via testcontainers; mocks are allowed only for external services, never for the database or persistence. Layer scoping: `model` = pure in-memory unit tests, `service`/`repository` = testcontainers, `adapters` = stubs/fixtures.
- **Features and tests must not be mixed.** A feature implementation plan must NOT create or edit existing tests unless explicitly commanded; tests are run only to check for regressions. A testing plan must NOT modify implementation code to relax or make tests pass unless explicitly commanded.
- **Strings and comments are frozen.** Do not modify, paraphrase, or delete user-provided strings or comments. Do not add comments unless explicitly requested.
- **Post-implementation mini plan**: after implementing a feature, write one or more short files under `plans/[plan_name]/` listing every modification made.
- **Frontend**: all HTTP calls must go through `frontend/src/api/` (one typed function per endpoint); importing `axios` anywhere else is forbidden. Styles use BEM classes in per-page/component CSS files.

## Commands

Backend (from `backend/`):

```bash
docker compose up -d        # Postgres on port 5433 (devuser/devpassword/nsp_db)
go run ./cmd/server         # refuses to start without NSPPSQLDS, NSP_JWT_SECRET (>=32 bytes), or missing DB tables
go build ./...
make test                   # unit tests only (no integration build tag, no Docker)
make test-integration       # tests behind the "integration" build tag (Docker required)
make test-e2e               # e2e package only (Docker required)
make test-all               # unit + integration + e2e in one run (Docker required)
```

Frontend (from `frontend/`): `npm run typecheck`, `npm run lint`, `npm run knip`, `npm run test`, `npm run test:coverage`, `npm run dev`.

Full backend check identical to CI: `./scripts/pre-commit.sh` from the repo root (gofmt + `go vet` + golangci-lint at the version pinned in `.golangci-version`).

## Gotchas

- **Pre-commit hook** (`.githooks/pre-commit`) auto-formats staged Go files (`gofmt -w`, `golangci-lint --fix`, including `fieldalignment` struct-field reordering) and re-stages them; it may leave unstaged collateral edits in other files.
- **Integration tests use the `integration` build tag** and e2e tests live in `backend/test/e2e`. Docker is required for both (testcontainers), and the `make test-integration` / `make test-e2e` targets fail loudly when Docker is unavailable. Tests must NOT silently skip and report `ok` when Docker is missing.
- `go test -race` needs cgo (a C compiler); on Windows without one, run without `-race`. CI runs with `-race` on Linux.
- **Schema changes**: `db/init.sql` only runs on an empty Postgres volume. After editing it: `docker compose down -v && docker compose up -d`.
- golangci-lint is pinned in `.golangci-version` and enforced by `pre-commit.sh` (exact version match); notable rules: `gocyclo` max complexity 15, `fieldalignment` (order struct fields by type size).

## CI

`.github/workflows/ci.yml` runs backend (`./scripts/pre-commit.sh`, unit tests without the integration tag, then `go test -v -race -tags=integration -coverpkg=./...` with coverage) and frontend (`npm ci`, typecheck, lint, knip, `test:coverage`) jobs; both upload coverage artifacts consumed by a separate SonarQube job (`sonar-project.properties`). Local verification should match these steps.
