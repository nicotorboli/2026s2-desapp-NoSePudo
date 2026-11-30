# Coefficient refresh batch reads — implementation

Source decision: `docs/designs/2026-11-30-coefficient-refresh-batch-reads.md`.
Tests were implemented as a separate task after the production code, per the approved split, and ship in the same change set.

## Production changes

- `backend/internal/persistence/dao/position_sql.go` — added `LockByUserAndPlayers`, one `user_id = $1 AND player_id = ANY($2) ORDER BY player_id FOR UPDATE` query returning a map keyed by player id; rejects a nil transaction and returns an empty map for empty input.
- `backend/internal/persistence/dao/order_sql.go` — added `LockLiveMarketMakerByPlayers`, one `player_id = ANY($1) AND side = $2 AND market_maker AND status IN ('PENDING','PARTIALLY_FILLED') ORDER BY player_id, id FOR UPDATE` query returning a map keyed by player id; rejects a nil transaction, returns an empty map for empty input, and fails defensively if the partial unique index invariant is violated.
- `backend/internal/persistence/repository/market.go` — added `MarketSession.LockPositions` and `MarketSession.LiveMarketMakerOrders` wrappers; `WithPlayersLocked` is unchanged.
- `backend/internal/service/market_maker.go` — `recordScoreQuotesChunk` now loads the positions and live market-maker orders once per chunk after `RecordQuotes` and reprices through the new `repriceLocked` helper; a missing position skips the player, a missing live order rests available inventory. `repriceInventory` delegates through one-element maps so the single-player path shares the same lock order. The reprice loop skips a repeated player id within a chunk so the cached maps can never be used twice.

## Tests added

- `backend/internal/persistence/dao/position_sql_test.go` — `LockByUserAndPlayers` multiple positions, absent positions, empty ids, nil transaction.
- `backend/internal/persistence/dao/order_sql_test.go` — `LockLiveMarketMakerByPlayers` one order per player across `PENDING` and `PARTIALLY_FILLED`, filtering of cancelled/user/opposite-side orders, empty ids, nil transaction.
- `backend/internal/persistence/repository/market_test.go` — both wrappers used inside `WithPlayersLocked`; players without state absent from both maps.
- `backend/internal/service/market_maker_test.go` — batch with a player lacking a position; position without a live order re-rests available inventory.

## Documentation

- `docs/designs/2026-11-30-coefficient-refresh-batch-reads.md` — the decision (already written before implementation; no changes needed).

## Verification

- `go build ./...` — passed.
- `go vet ./...` — passed, including test packages.
- `gofmt -l ./internal` — clean.
- `./scripts/pre-commit.sh` — passed (gofmt, `go vet ./...`, golangci-lint v2.14.0).
- Docker-backed tests (`internal/persistence/dao`, `internal/persistence/repository`, `internal/service`) and `go test -race` could not run in this environment: the Docker socket is root-only and no passwordless sudo is available. They are left for CI or a human run.
