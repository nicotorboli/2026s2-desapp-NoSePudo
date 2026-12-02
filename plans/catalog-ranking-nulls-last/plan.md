# Plan: catalog name sort keeps players without score last

## Goal

In the catalog, the default `sort=name` order must list players with a score
first (alphabetically) and players without a score afterwards (alphabetically),
across the whole result set, not just within one server page. Ordering by score
already behaved this way.

## Changes

- `backend/internal/service/score.go`
  - `listRankingByName`: loads every matching player (`Page = 1`,
    `Limit = rankingMaxPlayers`) instead of one DB page, attaches score and
    price through `rankingItems`, applies `sortRankingByName`, then slices
    `[offset, offset+filter.Limit]`. `Total` is now the number of matching
    players after the full load.
  - Added `sortRankingByName`: stable partition that moves items with a
    non-nil score before items with a nil score. Because the DB already returns
    `name ASC`, the stable sort preserves alphabetical order inside each group.

## Not changed

- Frontend: `PlayerListPage` already requests `sort=name` by default, so it
  inherits the new order without code changes.
- API contract: no route or parameter changes. The `/players/ranking`
  description in `backend/api/openapi.yaml` already states that players without
  a score sort last.
- Tests: no test files added or edited.

## Verification

- `gofmt -l .`: no output
- `go build ./...`: passes
- `go vet ./...`: passes
- `make test`: 365 unit tests pass
- `./scripts/pre-commit.sh`: passes, golangci-lint v2.14.0 reports 0 issues
- `make test-integration` / `make test-e2e`: not run (Docker unavailable)

## Notes

- The name order now costs the same full load as the score order, bounded by
  `rankingMaxPlayers` (50000). The existing ranking-cache debt documented in
  `plans/scoring-system/frontend-scoring.md` also applies to this path.
- The page where the groups meet is mixed: the last players with a score are
  followed by the first players without one.
