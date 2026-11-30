# 2026-11-29 — League coefficient propagation and whole-credit prices

- Status: implemented
- Area: scoring
- Request: propagate a league coefficient change to that league's materialized quotes and market-maker orders, price new quotes in whole credits with integer money arithmetic, and reject a non-positive coefficient with `400`.

## Invariants

- `Credits` stays `int64` at scale 10,000; no monetary float arithmetic, and money on the wire remains a four-decimal string — `backend/internal/model/credits.go:3-8`, `backend/internal/dto/credits.go:9-25`.
- A price is `base + scale × score`, never below the base — `backend/internal/model/player_price.go:22-29`; the floor stays, only rounding changes.
- League coefficients are append-only and applied on read; missing means `1.0` — `backend/db/init.sql:143-152`, `backend/internal/service/score.go:331-341`.
- Scores are append-only and idempotent per `(player, strategy, statistics)` — `backend/db/init.sql:126-137`, `backend/internal/service/score.go:395-403`; a coefficient change must not insert scores.
- The current quote is the latest by `created_at, id`; only `strategy = 'initial'` is unique per player — `backend/internal/persistence/dao/quote_sql.go:100-131`, `backend/db/init.sql:304-306`.
- A market-maker ask is repriced from the quote price in the same transaction — `backend/internal/service/market_maker.go:227-256`; trade total stays `price × quantity` — `backend/db/init.sql:264-265`.

## Data and constraints

None. `player_quotes.price` is `BIGINT` scaled credits and `score_id` is nullable — `backend/db/init.sql:291-300`. A whole-credit price is a multiple of `CreditScale`, so no column, check, index or FK changes. Refresh quotes use `score_id = NULL` because no new score row is written — `backend/internal/model/quote.go:18-26`.

## Transactions and lock order

- The coefficient insert is one auto-committed statement — `backend/internal/persistence/dao/league_coefficient_sql.go:20-32`.
- Refresh quotes are written in chunks of up to `quoteRefreshBatchSize = 500` players, sorted by player id — `backend/internal/service/market_maker.go` (`RecordScoreQuotes`).
- Each chunk is one transaction owned by `MarketRepository.WithPlayersLocked` — `backend/internal/persistence/repository/market.go:110-170`: it locks all player rows of the chunk ascending with `PlayerSql.LockPlayers` — `backend/internal/persistence/dao/player_sql.go:242-274` — bulk-inserts the chunk's quotes with `QuoteSql.InsertMany` through `MarketSession.RecordQuotes` — `backend/internal/persistence/dao/quote_sql.go:68-98`, `backend/internal/persistence/repository/market.go:235-237` — and then, for each player, locks the position, cancels the resting market-maker sell order and rests it at the new price — `backend/internal/service/market_maker.go:153-210`.
- A failing chunk rolls back only that chunk through the deferred `tx.Rollback`; earlier chunks stay committed and the loop stops, so the `PUT` answers `500`. This is batch-atomic, not league-atomic.
- The same batch writer serves `ScoreService.recordQuotes` during recalculation and activation — `backend/internal/service/score.go:441-484`. A `ScoreService` mutex serializes coefficient set plus refresh.
- Lock order: player rows ascending, then per player position, then resting sell order. Concurrent batch refreshes lock player sets in the same ascending order.

## HTTP contract delta

| Method | Path | Access level | Request DTO | Response DTO | Units |
| --- | --- | --- | --- | --- | --- |
| PUT | /scoring/league-coefficients/{league} | superuser | `dto.SetLeagueCoefficientRequest` | `dto.LeagueCoefficientResponse` | coefficient is a ratio; prices are whole credits rendered with four decimals |

Shapes and route are unchanged. The documented `400` now also covers a non-positive coefficient through request validation, and the OpenAPI descriptions change for the side effect and the prices — `backend/api/openapi.yaml:590-622`. `PlayerPrice.price` and `PlayerQuoteHistoryItem.price` descriptions state whole-credit quotes rendered with four decimals — `backend/api/openapi.yaml:1819-1838`.

## Authorization matrix

| Actor | Allowed? | Enforced at |
| --- | --- | --- |
| anonymous | no | route `backend/internal/server/routes.go:101-105` |
| authenticated owner | no | route, superuser only |
| authenticated non-owner | no | route, superuser only |
| superuser | yes | route plus middleware `backend/internal/middleware/authorization.go:41-52` |

## Error mapping

| Condition | Sentinel | HTTP status | Mapping site |
| --- | --- | --- | --- |
| coefficient not positive | validation error from the request DTO | 400 | `SetLeagueCoefficientRequest.Validate` in `backend/internal/dto/scoring.go:31-33`, surfaced by `backend/internal/httphandler/utils.go:60-64` |
| no active strategy | none, no-op | 200 | pattern at `backend/internal/service/score.go:194-200` |
| player deactivated before its chunk lock | `repository.ErrPlayerInactive` | 500 | `backend/internal/persistence/repository/market.go:143-147`, default wrapper |
| market-maker superuser missing | wrapped error | 500 | `backend/internal/service/market_maker.go:158-161`, default wrapper |
| coefficient insert or quote write fails | wrapped error | 500 | default wrapper; a failed chunk rolls back only itself and earlier chunks stay committed |

No new sentinel. `docs/errors.md` moves the non-positive coefficient case from `500` to `400`; unmatched errors keep the `500` default, and the service keeps its defensive check for direct callers.

## Concurrency and idempotency

- In one process the coefficient mutex makes set plus refresh atomic against other coefficient PUTs; across replicas there is no distributed lock, and `Current` resolves by `effective_from DESC, id DESC` — `backend/internal/persistence/dao/league_coefficient_sql.go:39-40` — so the last commit wins but a slower refresh can leave quotes at a prior coefficient until the next refresh or sync.
- Retrying a PUT is safe: it appends a coefficient row and new quotes; the latest quote wins. Repricing cancels and re-rests, so runs converge. Players without a percentile for the active strategy keep their previous quote.
- Refresh is batch-atomic per chunk, not league-atomic: a failure leaves earlier chunks refreshed and the rest untouched, and the retry rewrites every chunk from the newest coefficient. Concurrent refreshes lock player rows in the same ascending order, so they queue instead of deadlocking.

## Migration and rollback

- No schema migration and no `docker compose down -v`. Existing quote rows are not backfilled; new quotes are whole credits from this change onward, starting at the next coefficient PUT for that league or the next statistics sync.
- `GET /players/{id}/price` recomputes on read with the new policy — `backend/internal/service/score.go:667-668`; `GET /players/{id}/quotes` keeps old fractional rows as history. Rollback is code-only: integer prices stay valid because the `BIGINT` scale and wire format do not change.

## Observability

- New success log `"League coefficient quotes refreshed"` with `league_code`, `strategy_id`, `players` and `coefficient`, via `InfoContext` so it carries the correlation ID; failures are returned and logged by the HTTP wrapper — `backend/internal/httphandler/wrapper.go:47-50`. No emails, tokens or other PII.

## Rejected options

- Asynchronous refresh: leaves a window where ranking and market orders disagree with `/players/{id}/price`, and adds job tracking.
- Full fixed-point scoring: integer basis points for percentile, coefficient and discount would touch histogram math, schema and DTOs; the score is dimensionless, so only the money boundary needs integers.
- Recalculating scores on coefficient change: percentiles do not depend on the coefficient and `recalculate` skips existing scores, so it writes nothing — `backend/internal/service/score.go:395-403`.
- One transaction per player: 10k players means 10k commits and lock cycles, so the refresh is chunked in batches of 500 instead.
- Keeping four-decimal prices: fails the whole-credit requirement and keeps `math.Round` on a float derived from `Credits` — `backend/internal/model/player_price.go:23`.

## File checklist

- [x] `backend/internal/model/player_price.go` — replace `Scale Credits` with `ScalePoints int64`; compute `Base + CreditsFromUnits(round(score × ScalePoints))` so no `float64` touches `Credits`.
- [x] `backend/internal/model/player_price_test.go` — the `0.125` case becomes 14 credits and the field check becomes `ScalePoints == 100`; the existing test name says “diezmilésima” and is now inaccurate.
- [x] `backend/internal/service/score.go` — build `[]service.ScoreQuote` (`PlayerID`, `Score`, `ScoreID *int64`, `Strategy`) and call the batch writer instead of per-player calls; add the coefficient mutex and `refreshLeagueQuotes`; call it from `SetLeagueCoefficient`.
- [x] `backend/internal/service/market_maker.go` — add `RecordScoreQuotes`, which sorts by player id and chunks by `quoteRefreshBatchSize = 500`, one repository transaction per chunk; keep `RecordScoreQuote` for single callers.
- [x] `backend/internal/persistence/repository/market.go` — add `WithPlayersLocked`, which locks the chunk's player rows ascending and rolls back only that chunk, and `MarketSession.RecordQuotes` over `QuoteSql.InsertMany`.
- [x] `backend/internal/persistence/dao/player_sql.go` — add `LockPlayers` to lock all rows of a chunk ascending in one query.
- [x] `backend/internal/persistence/dao/quote_sql.go` — add `InsertMany` to write every quote of a chunk in one statement.
- [x] `backend/internal/service/score_test.go` — cover refresh, no-active-strategy no-op, nil quote-writer no-op and the batch writer on refresh and activation.
- [x] `backend/internal/service/market_maker_test.go` — cover batch quote write plus reprice, empty batch and full batch rollback.
- [x] `backend/internal/persistence/repository/market_test.go` — cover `WithPlayersLocked` commit, rollback, inactive player, missing player and empty set.
- [x] `backend/internal/persistence/dao/player_lock_test.go` — cover `LockPlayers` on all rows, inactive player, missing player and no transaction.
- [x] `backend/internal/persistence/dao/quote_sql_test.go` — cover `InsertMany` for several players, null `score_id`, empty slice and duplicate initial quote.
- [x] `backend/internal/dto/scoring.go` — add `Validate()` rejecting a non-positive coefficient so `Decode` answers `400`.
- [x] `backend/internal/dto/scoring_test.go` — cover valid, zero and negative coefficients.
- [x] `backend/api/openapi.yaml` — correct the `setLeagueCoefficient` description and the two price descriptions.
- [x] `docs/domain.md` — update the quote-price bullet to whole credits and coefficient-triggered refresh.
- [x] `docs/errors.md` — move the non-positive coefficient mapping from `500` to `400`.
- [x] `docs/designs/2026-11-29-coefficient-price-refresh.md` — this decision.
- No changes: `backend/db/init.sql`, routes, middleware, controllers, `backend/internal/dto/credits.go`.

## Out of scope

- Existing fractional quote history is not normalized or migrated.
- Ranking cache and performance, sync progress, P2P, and operator-configurable price policy.
- Tests are written or adjusted before implementation; any test that still fails after implementation is documented for human review instead of being changed further.
