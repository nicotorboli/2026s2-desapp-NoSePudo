# Integration/unit test separation implementation

Date: 2026-12-02

## Scope

Test infrastructure only. No production code, tests' assertions, OpenAPI contract,
database schema or frontend files were changed. Integration tests are now selected
with the Go build tag `integration`; e2e tests remain a separate package with their
own Make target.

## Build tags added (42 files)

All files received `//go:build integration` as the first line, followed by a blank
line and the existing `package` clause.

### `backend/internal/persistence/dao` (12)

`account_sql_test.go`, `ledger_sql_test.go`, `market_schema_test.go`,
`order_sql_test.go`, `p2p_session_sql_test.go`, `player_lock_test.go`,
`position_sql_test.go`, `postgres_test.go`, `quote_sql_test.go`,
`sync_run_sql_test.go`, `sync_schedule_sql_test.go`, `trade_sql_test.go`.

Untagged unit test kept: `player_sql_test.go`.

### `backend/internal/persistence/repository` (15)

`league_coefficient_test.go`, `market_test.go`, `p2p_fixture_test.go`,
`p2p_test.go`, `player_score_test.go`, `player_statistics_test.go`,
`portfolio_test.go`, `postgres_test.go`, `refresh_token_test.go`,
`score_histogram_test.go`, `scoring_strategy_test.go`,
`strategy_activation_test.go`, `sync_run_test.go`, `sync_schedule_test.go`,
`user_test.go`.

Untagged unit test kept: `player_test.go`.

### `backend/internal/service` (15)

`auth_account_test.go`, `market_concurrency_test.go`,
`market_invariant_test.go`, `market_maker_test.go`, `market_postgres_test.go`,
`market_test.go`, `p2p_expiration_postgres_test.go`, `p2p_test.go`,
`player_statistics_sync_test.go`, `player_statistics_test.go`,
`player_sync_market_test.go`, `portfolio_test.go`, `score_test.go`,
`sync_run_test.go`, `sync_scheduler_test.go`.

Untagged unit tests kept: `auth_test.go`, `auth_session_test.go`,
`p2p_expiration_test.go`, `player_test.go`, `sync_scheduler_internal_test.go`.

### E2E

`backend/test/e2e` was left unchanged: no build tag, separate package and target.

## Other modifications

| File | Change |
| --- | --- |
| `backend/Makefile` | Removed the import-based `UNIT`/`INTEGRATION` heuristic. Added `PACKAGES` (all test packages except e2e). `test` runs without tags; `test-integration` uses `-tags=integration`; `test-all` uses `-tags=integration ./...`; `test-packages` classifies packages by the build tag. Added `coverage-integration` and `coverage-e2e`; `coverage` merges unit, integration and e2e profiles; `coverage-ci` uses `-tags=integration`. Docker-requiring targets keep `require-docker`. |
| `backend/.golangci.yml` | Added `run.build-tags: [integration]` so tagged test files are linted. |
| `scripts/pre-commit.sh` | `go vet ./...` became `go vet -tags=integration ./...` so no test file is skipped. |
| `.github/workflows/ci.yml` | Added a unit-only step (`go test -race ./internal/...`) and added `-tags=integration` to the full coverage run. |
| `AGENTS.md` | Replaced `go test -race ./...` with the new make targets and documented the build tag and e2e split. |

## Resulting classification

- Unit (no Docker): 16 packages, including the previously excluded unit tests of
  `internal/service`, `internal/persistence/dao` and
  `internal/persistence/repository`.
- Integration (Docker, `integration` tag): `internal/persistence/dao`,
  `internal/persistence/repository`, `internal/service`.
- E2E (Docker, separate package): `test/e2e`.

## Verification

Docker was not running in this environment, so integration and e2e suites could
not be executed; they were compile-checked instead.

| Check | Result |
| --- | --- |
| `gofmt -l internal` (backend) | clean |
| `go vet ./...` (no tags) | pass |
| `go vet -tags=integration ./...` | pass |
| `make test` (Docker down) | 16 packages, 357 tests, pass |
| `make test-packages` | unit/integration/e2e classification shown correctly |
| `make test-integration` (Docker down) | fails loudly via `require-docker`, as intended |
| `./scripts/pre-commit.sh` | all checks passed, golangci-lint `0 issues` |
