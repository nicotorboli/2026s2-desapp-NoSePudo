# 2026-11-30 — Batch position and market-maker order reads during quote refresh

- Status: implemented
- Area: scoring
- Request: turn the per-player position and market-maker order reads in the refresh loop into two batch queries per 500-player chunk, keeping one transaction per chunk and per-player writes.

## Invariants

- A refresh chunk is one transaction owned by `MarketRepository.WithPlayersLocked`, with player rows locked ascending — `backend/internal/persistence/repository/market.go:110-170`.
- The quote insert and the market-maker reprice share that transaction — `backend/internal/service/market_maker.go:197-225`.
- One live market-maker order exists per `(player_id, side)`; the partial unique index guarantees it — `backend/db/init.sql:247-249`.
- A position is unique per `(user_id, player_id)` — `backend/db/init.sql:203-216`.
- A missing position means the market maker has no inventory for that player and the reprice is skipped; a missing live order is re-rested at the new price — `backend/internal/service/market_maker.go:262-285`.
- Repricing releases the resting order's remaining quantity, cancels it, then reserves the available quantity at the new price — `backend/internal/service/market_maker.go:287-326`.
- Writes remain per player: each logical reserve/release updates the position and writes one audit row, and each order cancel/insert writes one audit row — `backend/internal/persistence/repository/market.go:344-390`.
- The whole-credit price policy is unchanged — `backend/internal/model/player_price.go:22-30`.

## Data and constraints

None. No schema, index, column, or constraint change. The existing unique indexes make both batch maps single-valued per player: `backend/db/init.sql:203-216` and `backend/db/init.sql:247-249`.

## Transactions and lock order

- Keep `WithPlayersLocked`: begin one transaction, lock the chunk's player rows ascending, run the operation, commit, and rely on the deferred `tx.Rollback` on failure — `backend/internal/persistence/repository/market.go:110-170`.
- After `session.RecordQuotes`, run one positions query and one live-orders query:
  - `SELECT ... FROM user_positions WHERE user_id = $1 AND player_id = ANY($2) ORDER BY player_id FOR UPDATE`
  - `SELECT ... FROM market_orders WHERE player_id = ANY($1) AND side = $2 AND market_maker AND status IN ('PENDING','PARTIALLY_FILLED') ORDER BY player_id, id FOR UPDATE`
- Lock order: player rows ascending, then all chunk positions ascending, then all chunk live orders ascending, then per-player writes ascending.
- This is safe against single-player market operations because every operation acquires the player row first. A single-player operation either holds its player row and completes, or waits before touching positions and orders. Two concurrent refreshes acquire rows in the same ascending order.
- A failure in either batch read rolls back the entire chunk; earlier chunks stay committed and the request returns 500.

## HTTP contract delta

None. The change is internal to the refresh service and persistence layers; no route, DTO, status, or `backend/api/openapi.yaml` operation changes.

## Authorization matrix

| Actor | Allowed? | Enforced at |
| --- | --- | --- |
| anonymous | no | route `backend/internal/server/routes.go:101-105` |
| authenticated owner | no | route `backend/internal/server/routes.go:101-105` |
| authenticated non-owner | no | route `backend/internal/server/routes.go:101-105` |
| superuser | yes | middleware `backend/internal/middleware/authorization.go:41-52` |

The batch path is only reachable from the existing superuser-only `PUT /scoring/league-coefficients/{league}`.

## Error mapping

| Condition | Sentinel | HTTP status | Mapping site |
| --- | --- | --- | --- |
| batch position read fails | wrapped repository error | 500 | default `backend/internal/httphandler/wrapper.go:47-50`; chunk rolls back |
| batch order read fails | wrapped repository error | 500 | default `backend/internal/httphandler/wrapper.go:47-50`; chunk rolls back |
| player has no position | none, reprice skipped | 200 | service loop |
| player has no live market-maker order | none, rest available inventory | 200 | `backend/internal/service/market_maker.go:315-326` |
| duplicate live market-maker order | wrapped invariant error | 500 | defensive DAO check; index makes it unreachable |
| invalid release/reserve state | existing model error | 500 | default wrapper; chunk rolls back |

No new sentinel. Unmatched errors keep the existing 500 default. `docs/errors.md` does not change.

## Concurrency and idempotency

- Retrying a coefficient PUT remains safe: quotes append, orders are cancelled and re-rested, and the latest reprice wins.
- A concurrent trade on any chunk player waits on that player's row for the duration of the chunk, as today.
- Batch positions and orders are locked after all chunk player rows, so they cannot create a lock cycle with single-player operations.
- Two refreshes lock player rows and then positions/orders in the same ascending player order; they queue instead of deadlocking.

## Migration and rollback

None. Code-only change; no schema migration, no backfill, and no `docker compose down -v`.

## Observability

None. The existing success log `"League coefficient quotes refreshed"` with `league_code`, `strategy_id`, `players`, and `coefficient` remains unchanged — `backend/internal/service/score.go:239`.

## Rejected options

- Bulk writes and audit-log inserts: deferred. It needs new bulk write APIs and a decision about audit ordering and timestamps; the read/lock phase is the remaining N+1.
- One joined query over positions and orders: PostgreSQL does not allow `FOR UPDATE` on the nullable side of an outer join, and it would mix two persistence concerns.
- Increasing the chunk size instead of batching: leaves the 2N read/lock queries and increases the lock footprint.

## File checklist

- [x] `backend/internal/persistence/dao/position_sql.go` — add `LockByUserAndPlayers`, one ordered `FOR UPDATE` query, empty input returns an empty map, nil tx rejected.
- [x] `backend/internal/persistence/dao/order_sql.go` — add `LockLiveMarketMakerByPlayers`, one ordered `FOR UPDATE` query, map rows by player id, nil tx rejected.
- [x] `backend/internal/persistence/repository/market.go` — add `MarketSession.LockPositions` and `MarketSession.LiveMarketMakerOrders` wrappers.
- [x] `backend/internal/service/market_maker.go` — load both maps once in `recordScoreQuotesChunk`; add a shared `repriceLocked` helper; have `repriceInventory` delegate through one-element maps.
- [x] `backend/internal/persistence/dao/position_sql_test.go` — multiple positions, missing position, empty ids, nil tx.
- [x] `backend/internal/persistence/dao/order_sql_test.go` — multiple live market-maker sells, ignores cancelled/user/opposite-side orders, empty ids, nil tx.
- [x] `backend/internal/persistence/repository/market_test.go` — both wrappers inside `WithPlayersLocked`.
- [x] `backend/internal/service/market_maker_test.go` — batch with a player lacking a position; batch with a position but no live order; existing batch and rollback tests unchanged.
- [x] `docs/designs/2026-11-30-coefficient-refresh-batch-reads.md` — this decision.
- No changes in this implementation: `backend/db/init.sql`, `backend/api/openapi.yaml`, DTOs, routes, controllers, frontend, `docs/domain.md`, `docs/errors.md`.

## Out of scope

- Bulk position updates, order cancels/inserts, and audit-log inserts.
- Changing `quoteRefreshBatchSize`, the chunk transaction boundary, or the refresh trigger.
- Asynchronous refresh.
- Schema, HTTP contract, DTO, and frontend changes.
