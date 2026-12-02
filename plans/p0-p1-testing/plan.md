# P0 + P1 testing plan

Scope: P0 = P2P end-to-end. P1 = trading UI and frontend auth plumbing.

Hard rule: this is a testing task. No production code, `api/openapi.yaml`, `db/init.sql`, CI or existing test file is modified. Every test goes in a new file. If a test exposes an implementation bug, report it; do not fix production code in this task.

## Testing rules

| Layer | Allowed test style |
| --- | --- |
| `internal/model` | Pure unit tests, no Docker. |
| `internal/persistence/dao`, `repository`, `service` | Testcontainers against real `db/init.sql`; no DB/persistence mocks. |
| `internal/controller` | Unit tests with fake service interfaces, matching existing controller tests. |
| `test/e2e` | Real server + real Postgres through the existing `stack`/testcontainers harness. |
| Frontend API | Mock `api/client` with `vi.spyOn`; assert URL/method/body. |
| Frontend pages/components | Mock `useAuth` and `api/` modules; Testing Library + Vitest. |

- Docker is required for DAO, repository, service and e2e tests. Missing Docker must fail loudly; existing `TestMain` enforces it.
- New helper symbols get a task prefix (`p2pRepo`, `p2pE2E`, `marketOrders`, etc.) to avoid package-level collisions between parallel agents.
- Existing helpers are read-only and reused: `startPostgres`, `seedUser`, `seedPlayer`, `beginTx`, `marketFixture`, `anActor`, `newStack`, `registerAndLogin`, `seedPlayers`, `Bootstrap`, `post`, `get`, `countRows`, `unbalancedSettlements`.
- Test names follow each module's existing language: Spanish for P2P backend and market service-style tests; local style for frontend files.
- No coverage gate exists. Targets below are review targets, not CI gates.

## Task board

| ID | Task | New files only | Depends on | Parallelizable with |
| --- | --- | --- | --- | --- |
| T0a | P2P repository fixture | `backend/internal/persistence/repository/p2p_fixture_test.go` | - | everything |
| T0b | P2P e2e fixture | `backend/test/e2e/p2p_helpers_test.go` | - | everything |
| P0-1 | P2P model | `backend/internal/model/p2p_session_test.go` | - | everything |
| P0-2 | P2P DAO | `backend/internal/persistence/dao/p2p_session_sql_test.go` | - | everything |
| P0-3 | P2P repository | `backend/internal/persistence/repository/p2p_test.go` | T0a | all except T0a |
| P0-4 | P2P service + expiry job | `backend/internal/service/p2p_test.go`, `backend/internal/service/p2p_expiration_test.go` | - | everything |
| P0-5 | P2P controller endpoints | `backend/internal/controller/p2p_endpoints_test.go` | - | everything |
| P0-6 | P2P e2e | `backend/test/e2e/p2p_test.go` | T0b | all except T0b |
| P0-7 | P2P frontend API | `frontend/src/api/p2p.test.ts` | - | everything |
| P0-8 | P2P session page | `frontend/src/pages/P2PSessionPage/P2PSessionPage.test.tsx` | - | everything |
| P0-9 | P2P App routing (optional) | `frontend/src/App.p2p.test.tsx` | - | everything |
| P1-1 | Market controller | `backend/internal/controller/market_test.go` | - | everything |
| P1-2 | Market e2e | `backend/test/e2e/market_orders_test.go` | - | everything |
| P1-3 | PlayerTrade component | `frontend/src/components/PlayerTrade/PlayerTrade.test.tsx` | - | everything |
| P1-4 | Portfolio actions | `frontend/src/pages/PortfolioPage/PortfolioPage.actions.test.tsx` | - | everything |
| P1-5 | Auth client/interceptors | `frontend/src/api/client.test.ts` | - | everything |
| P1-6 | AuthContext | `frontend/src/context/AuthContext.test.tsx` | - | everything |

T0a and T0b are owned by the same agent that writes P0-3/P0-6, so there is no cross-agent blocking.

## Test cases per task

### P0-1 P2P model (`model/p2p_session_test.go`)

Pure table tests, package `model_test`.

- `TotalAmount` with normal and zero values.
- `IsLive`: `PENDING` true; `COMPLETED`, `CANCELLED`, `EXPIRED`, empty false.
- `IsExpired`: before, exactly at, and after `ExpiresAt`; terminal statuses always false.
- `Accept`: pending valid; exact expiry; already expired/terminal; completed; cancelled/empty; self-trade. Assert no mutation on error.
- `Cancel`: pending -> cancelled + timestamp; terminal/empty -> `ErrP2PSessionNotLive`, no mutation.
- `Expire`: pending -> expired + timestamp; terminal/empty -> `ErrP2PSessionNotLive`.

### P0-2 P2P DAO (`dao/p2p_session_sql_test.go`)

Testcontainers, package `dao_test`.

- `Insert`: defaults to `PENDING`; default five-minute expiry; explicit created/expires preserved; returns ID + token.
- `GetByToken`: full round-trip with and without buyer/`completedAt`; unknown token -> `ErrP2PSessionNotFound`.
- `LockByToken`: works in transaction; nil transaction rejected.
- `UpdateStatus`: persists status/buyer/completedAt; missing row -> `ErrP2PSessionNotFound`.
- `ListPendingExpired`: only `PENDING` with `expires_at <= now`, ordered by `expires_at ASC`, excludes future/terminal, nil transaction rejected.
- Do not add a flaky `SKIP LOCKED` concurrency assertion.

### P0-3 P2P repository (`repository/p2p_test.go` + T0a fixture)

Testcontainers, package `repository_test`, using `startPostgres`, existing `seedMarket*` helpers and a new `p2pRepoNew`.

Create:
- reserves seller tokens and inserts `PENDING` session with five-minute window;
- writes `PLACE` audit and populates seller email;
- unknown/inactive player errors; missing position/insufficient tokens roll back;
- nil audit DAO still works.

GetByToken:
- existing session with emails; unknown token -> `ErrP2PSessionNotFound`.

Accept:
- happy path: reserved tokens delivered, buyer position created/merged, balances moved, session `COMPLETED`, trade row with `P2PSessionID`, balanced ledger, `ACCEPT` audit;
- idempotent same-buyer retry returns same trade without double movement;
- other buyer -> `ErrP2PSessionAlreadyTaken`; self-trade -> `ErrP2PSessionSelfTrade`;
- pending past expiry -> `ErrP2PSessionExpired` with no movement; cancelled/expired terminal -> `ErrP2PSessionNotLive`;
- insufficient funds -> `ErrInsufficientFunds` and full rollback;
- both lock-order branches (buyer ID lower/higher than seller);
- existing buyer position merges quantities and cost basis.

Cancel:
- seller cancels pending -> reservation released, `CANCELLED`, timestamp, audit;
- non-seller error; terminal -> `ErrP2PSessionNotLive`; unknown token -> `ErrP2PSessionNotFound`.

ExpirePending:
- expires only due `PENDING`, releases reservation, sets `EXPIRED`, writes audit;
- skips future/terminal; second run no-op;
- missing seller position does not prevent expiry;
- savepoint isolation: corrupt one seller reservation so release fails, second due session still expires, error returned;
- ledger remains balanced.

### P0-4 P2P service + expiry job

`service/p2p_test.go` (package `service_test`) reuses `marketFixture` and a local `newP2PServiceFixture`.

- Create: rejects quantity <= 0 and price <= 0 before repo; unknown/inactive player translations; happy path sets seller/player/quantity/price/`PENDING` and injected clock + 5 minutes.
- Get: existing session + player; unknown token -> `ErrP2PSessionNotFound`.
- Accept: delegates with injected `now`/actor; propagates expired/already-taken/self-trade.
- Cancel: non-seller -> `ErrP2PForbidden` before repository; seller cancels; terminal/missing propagate.

`service/p2p_expiration_test.go` (package `service`, internal, so `tick` is adjustable):

- constructor defaults for `now` and tick;
- first `Start` ticks immediately and expires due session against real repository;
- second `Start` is idempotent;
- `Stop` before `Start` no-op; after `Start` terminates; double `Stop` safe;
- `tickOnce` logs repository failure; use a real repository with nil DB (`ErrP2PDatabaseNil`), not a persistence mock;
- periodic loop assertion generous to avoid flakiness.

### P0-5 P2P controller (`controller/p2p_endpoints_test.go`)

Package `controller_test`; reuse `anActor`; local `fakeP2PEndpointsService` and general request helper.

Get:
- valid UUID -> 200 with session/player/sessionUrl;
- missing/malformed token -> 400 before service;
- not found/inactive -> 404; returned `EXPIRED` session still 200.

Accept:
- missing actor -> 401; invalid token -> 400 before service;
- happy -> 200 trade DTO;
- mapping: already taken/self-trade/not-live -> 409; expired -> 410; insufficient funds/tokens/position -> 422; not found -> 404; invalid quantity/price -> 400;
- actor ID and `user/<id>` reach service.

Cancel:
- happy -> 204 empty;
- invalid token -> 400; forbidden -> 403; not found -> 404; not-live -> 409;
- actor ID and audit string reach service.

### P0-6 P2P e2e (`test/e2e/p2p_test.go` + T0b fixture)

Real stack; bootstrap market; seller buys tokens from market maker. Cover:
- create -> 201 `PENDING`, buyer null, sessionUrl `/...?token=...`, totals;
- get as seller/buyer/third -> 200; malformed -> 400; unknown UUID -> 404;
- buyer accepts -> 200; balances/tokens move; session `COMPLETED`; trade row; settlement groups balance;
- same buyer re-accepts -> same trade, no double movement;
- third accepts -> 409; self-accept on new session -> 409;
- seller cancels -> 204, `CANCELLED`, tokens released; non-seller -> 403; cancel again -> 409;
- expired offer via SQL -> accept 410;
- insufficient credits -> 422, no trade;
- inactive player -> 404 create;
- routes without credential -> 401.

### P0-7 P2P frontend API (`api/p2p.test.ts`)

Mock `client` and assert:
- create: `POST /p2p/sessions` with body;
- get: `GET /p2p/sessions/<token>`;
- accept: `POST /p2p/sessions/<token>/accept` with `{}`;
- cancel: `POST /p2p/sessions/<token>/cancel` with `{}`;
- rejections propagate.

### P0-8 P2P session page (`P2PSessionPage.test.tsx`)

Mock `useAuth` and `api/p2p`.
- unauthenticated: login prompt, callbacks; API not called;
- loading; pending offer renders seller/buyer/player/quantity/price/total and countdown;
- load errors 404/410/generic;
- seller cancel confirmation false -> no call; true -> cancel + reload; failure message;
- buyer accept success trade card and optional portfolio button; 409/410/422/generic messages and reload where implemented;
- expired status and countdown reaching zero -> expired view;
- completed view for buyer/seller/third party; cancelled view;
- submitting disables action;
- fake timers, restore and assert interval cleanup.

### P0-9 App P2P routing (optional, `App.p2p.test.tsx`)

With `?token=<uuid>`, App renders session page; without it, catalog.

### P1-1 Market controller (`controller/market_test.go`)

Package `controller_test`; reuse `anActor`; local fakes for `MarketService`/`PortfolioService`.

- Buy/sell: missing actor 401; malformed/missing/invalid body 400 without service; price converted to scaled credits; buy `SideBuy`, sell `SideSell`; happy 201.
- Error mapping: not found/inactive/account missing 404; forbidden/not-owner 403; no liquidity/order final 409; insufficient funds/tokens/position 422; invalid quantity/price/side 400.
- ListOpenOrders: defaults; `playerId` pointer; invalid 400; `market=true&playerId` calls `ListMarketOrders`; `market=true` without playerId falls back; covers `OrderListResponseDesdeModelo`.
- CancelOrder: invalid id 400; happy 200; actor/order ID; error mapping.
- Portfolio: invalid id 400; requester ID/privilege/active; happy 200; authorization 403.
- Transactions: default page/limit; explicit; invalid 400; happy page.

### P1-2 Market e2e (`test/e2e/market_orders_test.go`)

Use existing stack helpers; no edits to `market_test.go`.
- market buy against market maker -> 201 FILLED; portfolio/cash/tokens; ledger balanced;
- limit buy below book -> PENDING with reserved credits; GET /orders; cancel with releasedCredits; reservation released;
- sell flow: buyer buys tokens, another rests buy, seller market sells -> FILLED; ledger balanced;
- sell without tokens -> 422;
- limit sell above book rests with reserved tokens; cancel releases;
- GET /orders only own orders; playerId filter;
- cancel non-owner 403; cancel twice 409; unknown 404;
- transactions pagination/authorization: own OK, other 403, superuser OK;
- auth required for sell/cancel/list; invalid bodies 400.

### P1-3 PlayerTrade (`PlayerTrade.test.tsx`)

Mock `useAuth`, `api/orders`, `api/portfolio`.
- unauthenticated prompt; login/register callbacks;
- portfolio load cash/tokens/reserved/quote; failure fallback;
- tab switching resets quantity and feedback;
- quantity input empty/non-numeric/clamps/max buttons;
- price input comma->dot/max 4 decimals/empty;
- validation zero, >100, insufficient cash, insufficient tokens incl. reserved, zero limit price;
- market FOK and limit GTC + price four decimals; success messages FILLED/PARTIALLY_FILLED/PENDING; reset, reload portfolio, onTradeExecuted, order book only if visible;
- errors 401 opens auth, 409 side-specific, API message, generic/connection;
- order book toggle/loading/lists/own badge/empty/error;
- sell disabled and label variants.

### P1-4 Portfolio actions (`PortfolioPage.actions.test.tsx`)

- orders tab badge/list/empty;
- cancel success with released credits/tokens and reload; failure;
- transactions tab rows/badges/empty;
- pagination disabled states and refetch;
- load failure alert;
- Operar/player buttons call callback.

### P1-5 Auth client (`api/client.test.ts`)

Custom `client.defaults.adapter`; spy on `axios.post`; reset `setAuthToken(null, null)` and localStorage.
- setAuthToken writes/removes storage and default header;
- request interceptor attaches token / no header;
- 401 refresh with `Bearer <refresh>`, update, retry;
- 401 without refresh rejects and clears;
- no refresh for `/auth/login` and `/auth/refresh`;
- `_retry` prevents second refresh;
- refresh failure clears and rejects;
- single-flight: two 401s -> one refresh, both retry.

### P1-6 AuthContext (`AuthContext.test.tsx`)

Mock `api/auth` and `getAuthToken`/`setAuthToken`.
- no token unauthenticated;
- valid stored JWT restores id/privilege/email;
- expired/malformed/subject-less JWT clears;
- login sets token/user/email; rejection keeps state and propagates;
- registerAndLogin registers then logs in; register failure skips login;
- logout clears on success and failure;
- isAuthenticated requires token + user;
- default context outside provider has nulls/no-ops.

## Parallelization

Dependency graph:

```text
T0a -> P0-3
T0b -> P0-6
everything else independent
```

Recommended agent packing:

| Agent | Tasks | Owns |
| --- | --- | --- |
| A | T0a + P0-2 + P0-3 | P2P persistence: DAO, repository, fixture |
| B | P0-1 + P0-4 + P0-5 | P2P model, service/expiry, controller |
| C | T0b + P0-6 + P1-2 | All e2e |
| D | P0-7 + P0-8 + P0-9 | P2P frontend |
| E | P1-1 + P1-3 + P1-4 | Market HTTP + trading UI |
| F | P1-5 + P1-6 | Frontend auth |

Agents B and E share `internal/controller` but write different files; local helper names must be prefixed `p2p` and `market`. No two agents edit the same file.

## Verification

Per task:

```bash
# backend
gofmt -l <changed files>
go vet ./...
go test ./internal/model/ -run P2P
go test -c ./internal/persistence/dao/ -o /tmp/p2p-dao.test
go test -c ./internal/persistence/repository/ -o /tmp/p2p-repo.test
go test -c ./internal/service/ -o /tmp/p2p-service.test
go test ./internal/controller/ -run 'P2P|Market'
go test -c ./test/e2e/ -o /tmp/p2p-e2e.test

# frontend
npx vitest run src/api/p2p.test.ts src/pages/P2PSessionPage src/components/PlayerTrade src/pages/PortfolioPage src/api/client.test.ts src/context/AuthContext.test.tsx
npm run typecheck
npm run lint
```

Final acceptance on a Docker-capable machine:

```bash
cd backend
make test
make test-integration
make test-e2e
make test-all
cd ..
./scripts/pre-commit.sh

cd frontend
npm run typecheck
npm run lint
npm run knip
npm run test:coverage
```

Acceptance criteria:
- all new tests pass; no production diff;
- `git diff --stat` only `_test.go`, `*.test.ts(x)` and plan/implementation docs;
- no test skips because Docker is missing;
- no existing test weakened/deleted/bypassed;
- review targets (not gates): P2P model/repository/service no longer 0%; `P2PSessionPage`, `PlayerTrade` ~80% lines; `client.ts`, `AuthContext.tsx` ~80%; market controller ~85%.

## Risks and decisions

- `SKIP LOCKED` race tests are flaky; cover query semantics + savepoint isolation, document lock-window review.
- If tests expose P2P defects, report them; do not fix implementation here.
- `client.ts` has module-level token/refresh state; reset per test.
- Countdown tests need fake timers and cleanup.
- Stub `window.confirm` for seller cancellation.
- E2E seller tokens come from buying after `Bootstrap`, not direct position edits.
- Match local test language.

## Deliverables

- All test files listed above, all new.
- `plans/p0-p1-testing/implementation.md` after the work, listing files added, commands run, and implementation bugs found but not fixed.
