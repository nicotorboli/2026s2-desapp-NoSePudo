# Coefficient propagation and whole-credit prices — implementation

Source decision: `docs/designs/2026-11-29-coefficient-price-refresh.md`.
Tests were written first, then the production code was implemented.

## Production changes

- `backend/internal/model/player_price.go` — `PricePolicy.Scale` became `ScalePoints int64`; `Price` now rounds `score * ScalePoints` to whole credits before adding the base, so no `float64` touches `Credits`.
- `backend/internal/dto/scoring.go` — added `SetLeagueCoefficientRequest.Validate`, rejecting a non-positive coefficient so `httphandler.Decode` answers `400`.
- `backend/internal/persistence/dao/player_sql.go` — added `LockPlayers`, one ascending `FOR UPDATE` query for a batch of player rows.
- `backend/internal/persistence/dao/quote_sql.go` — added `InsertMany`, one multi-row insert for a batch of quotes with nullable `score_id`.
- `backend/internal/persistence/repository/market.go` — added `WithPlayersLocked` (dedupe/sort ids, one transaction, lock all players, run the operation, commit) and `MarketSession.RecordQuotes`.
- `backend/internal/service/market_maker.go` — added `ScoreQuote` and `RecordScoreQuotes`; quotes are processed in chunks of `quoteRefreshBatchSize = 500`, sorted by player id, one transaction per chunk (bulk quote insert + per-player reprice). `RecordScoreQuote` delegates to the batch method.
- `backend/internal/service/score.go` — added `QuoteWriter.RecordScoreQuotes`, the coefficient mutex, `refreshLeagueQuotes`, and switched `recordQuotes` to the batch writer. `SetLeagueCoefficient` now stores the coefficient and refreshes that league's quotes.

## Contract and documentation

- `backend/api/openapi.yaml` — corrected the `setLeagueCoefficient` description and the whole-credit price descriptions for `PlayerPrice`, `PlayerQuoteHistoryItem`, and `PlayerRankingItem`.
- `docs/domain.md` — quote prices are whole credits and a coefficient change refreshes quotes and market-maker orders; re-anchored line references.
- `docs/errors.md` — non-positive coefficient is now `400` through DTO validation; unknown strategy remains `500`; re-anchored line references.
- `docs/designs/2026-11-29-coefficient-price-refresh.md` — amended for chunked batch transactions, batch-atomic failure semantics, new persistence/service APIs, rejected per-player transactions, and a completed checklist.

## Tests added or updated

- `backend/internal/model/player_price_test.go` — 0.125 now yields 14 credits; `ScalePoints` assertions; whole-credit multiples.
- `backend/internal/dto/scoring_test.go` — valid, zero, and negative coefficient validation.
- `backend/internal/service/score_test.go` — coefficient refresh, no-active-strategy no-op, nil-writer no-op, one batch call for refresh and for activation.
- `backend/internal/service/market_maker_test.go` — batch quote write per player, batch reprice, empty batch no-op, chunk rollback when a player is inactive.
- `backend/internal/persistence/dao/player_lock_test.go` — `LockPlayers` active, inactive, missing, and no-transaction cases.
- `backend/internal/persistence/dao/quote_sql_test.go` — `InsertMany` multiple players, null `score_id`, empty slice, duplicate initial quote.
- `backend/internal/persistence/repository/market_test.go` — `WithPlayersLocked` commit, rollback, inactive player, missing player, empty set.

## Verification

- `./scripts/pre-commit.sh` — passed (gofmt, `go vet`, golangci-lint).
- `go build ./...` — passed.
- `go test ./internal/model/... ./internal/dto/...` — passed.
- `go test ./internal/server/...` — passed (contract/docs).
- Docker-backed tests (`internal/persistence/...`, `internal/service/...`, e2e) were intentionally not run; they are left for human review.
