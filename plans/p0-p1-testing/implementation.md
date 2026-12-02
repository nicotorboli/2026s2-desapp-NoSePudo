# P0 + P1 testing implementation

Date: 2026-12-02
Plan: `plans/p0-p1-testing/plan.md`

## Scope delivered

Tests only. No production code, `backend/api/openapi.yaml`, `backend/db/init.sql`, CI or existing test file was modified.

- P0: P2P model, DAO, repository, service, expiry job, controller, e2e, frontend API, session page and App routing.
- P1: market controller, market order e2e, `PlayerTrade`, portfolio order/transaction actions, auth client interceptors and `AuthContext`.

## Files added (19 test files)

### Backend

| File | Covers |
| --- | --- |
| `backend/internal/model/p2p_session_test.go` | P2P state transitions, expiry boundary, self-trade, no mutation on errors |
| `backend/internal/persistence/dao/p2p_session_sql_test.go` | Insert defaults, get/lock/update, pending-expired query |
| `backend/internal/persistence/repository/p2p_fixture_test.go` | P2P repository fixture and seed helpers |
| `backend/internal/persistence/repository/p2p_test.go` | Create/Get/Accept/Cancel/ExpirePending, reservations, balances, ledger, audit, rollback, savepoint isolation |
| `backend/internal/service/p2p_test.go` | Create/Get/Accept/Cancel service rules and error propagation |
| `backend/internal/service/p2p_expiration_test.go` | Expiry job start/stop idempotence, logging, periodic tick |
| `backend/internal/service/p2p_expiration_postgres_test.go` | Immediate tick expiring a real due session and releasing its reservation |
| `backend/internal/controller/p2p_endpoints_test.go` | Get/Accept/Cancel HTTP validation and error mapping |
| `backend/internal/controller/market_test.go` | Buy/sell/list/cancel/portfolio/transactions HTTP layer |
| `backend/test/e2e/p2p_helpers_test.go` | P2P e2e fixture and assertions |
| `backend/test/e2e/p2p_test.go` | P2P create/get/accept/idempotency/cancel/expiry/insufficient funds/inactive player/auth |
| `backend/test/e2e/market_orders_test.go` | Market buy/sell/limit/cancel/list/transactions/auth |

### Frontend

| File | Covers |
| --- | --- |
| `frontend/src/api/p2p.test.ts` | P2P API URLs, methods, bodies and rejection propagation |
| `frontend/src/pages/P2PSessionPage/P2PSessionPage.test.tsx` | Unauthenticated, loading, errors, seller/buyer actions, countdown, completed/cancelled/expired views |
| `frontend/src/App.p2p.test.tsx` | `?token=` routing to the P2P session page |
| `frontend/src/components/PlayerTrade/PlayerTrade.test.tsx` | Buy/sell, market/limit, validation, success/error messages, order book |
| `frontend/src/pages/PortfolioPage/PortfolioPage.actions.test.tsx` | Orders tab, cancel, transactions tab, pagination, error alert |
| `frontend/src/api/client.test.ts` | Token storage, request auth, 401 refresh/retry, single-flight, failure clearing |
| `frontend/src/context/AuthContext.test.tsx` | JWT restore, login/register/logout, expiry/malformed tokens, default context |

## Verification

Run from the repository root unless noted.

| Check | Result |
| --- | --- |
| `git diff --stat` | empty (only untracked test files and `plans/p0-p1-testing/`) |
| `gofmt -l internal test` (backend) | clean |
| `go vet ./...` (backend) | pass |
| `golangci-lint run ./...` (v2.14.0) | `0 issues` |
| `./scripts/pre-commit.sh` | `All backend pre-commit checks passed` |
| `go test ./internal/model/ ./internal/controller/ ./internal/dto/ ./internal/httphandler/ ./internal/middleware/ ./internal/server/ ./internal/configuration/` | pass |
| `go test ./internal/adapters/...` | pass |
| `go test -c ./internal/persistence/dao/` | pass |
| `go test -c ./internal/persistence/repository/` | pass |
| `go test -c ./internal/service/` | pass |
| `go test -c ./test/e2e/` | pass |
| `npx vitest run` (frontend) | 23 files, 172 tests passed |
| `npx tsc --noEmit` | pass |
| `npx eslint .` | pass |
| `npx knip` | pass |

### Coverage

Frontend before: statements 50.98%, branches 40.54%, functions 48.57%, lines 51.55%.
Frontend after: statements 77.37%, branches 72.33%, functions 68.57%, lines 77.71%.

The DAO, repository, service and e2e suites compile but were not executed here because Docker is unavailable in this environment. They must be run with `make test-integration`, `make test-e2e` or `make test-all` on a Docker-capable machine.

## Review remediation

The review agent found one blocker and two high-severity issues. Test-only fixes applied:

1. `service/p2p_test.go` no longer asserts that the injected clock is persisted as `Trade.ExecutedAt`; it asserts a non-zero value, matching the current `TradeSql.Insert` behavior and the repository-level test. The production defect remains documented below.
2. The real-Postgres expiry test moved from `package service` to `package service_test` and now reuses the existing `marketFixture`/shared container instead of starting its own Postgres. The internal file keeps only the fake-repository/loop and nil-DB log tests.
3. `P2PSessionPage` 409/410 accept tests still assert the observable reload and terminal view; the swallowed-message defect remains documented rather than encoded as desired behavior.

## Production findings reported, not fixed

Per the testing-only rule, these were left untouched for follow-up:

1. `TradeSql.Insert` does not persist the injected `ExecutedAt`; the DB default wins.
2. `P2PSession.Accept` returns `ErrP2PSessionExpired` for an already `EXPIRED` session instead of `ErrP2PSessionNotLive`. Tests assert current behaviour.
3. `P2PRepository.Cancel` returns an ad-hoc `errors.New` for a non-seller instead of a sentinel, so callers cannot use `errors.Is`.
4. `P2PRepository.Create` calls `userDao.GetByID` on the pool while its transaction is open; harmless with the default pool, but it could deadlock with `MaxOpenConns=1`.
5. `P2PSessionPage.handleAccept` calls `loadSession()` immediately after setting a 409/410 message; `loadSession` clears the message first, so the user does not see it.
6. `api/auth.ts` logout calls `setAuthToken(null)` without clearing the refresh token. `api/client.ts` only updates refresh state when the second argument is not `undefined`, so `nsp_refresh_token` survives logout.
7. Queued requests retried from `failedQueue` do not set `_retry`; a second 401 can re-enter the refresh flow.
8. `AuthContext` subject-less JWT branch does not remove the stale stored email.
9. `PlayerTrade` sell “insufficient tokens” branch is unreachable because the quantity input clamps to available tokens.
10. Opening the order book calls `loadOrderBook()` twice (click handler and effect).
11. `formatCredits(val, 4)` caps at two decimals while labels claim four; existing shared behaviour.
