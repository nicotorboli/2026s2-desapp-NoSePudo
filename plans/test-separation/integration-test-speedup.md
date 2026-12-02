# Integration test speedup

Date: 2026-12-02

## Cause

`startStatisticsPostgres` started a brand-new Postgres container per test. In
`internal/service` that helper was invoked 53 times across `score_test.go`,
`sync_run_test.go`, `sync_scheduler_test.go`,
`player_statistics_sync_test.go` and `player_statistics_test.go`, which explained
the ~240 s suite duration. The rest of the package already used the shared
container started once in `TestMain`.

## Changes

| File | Change |
| --- | --- |
| `backend/internal/service/player_statistics_sync_test.go` | `startStatisticsPostgres` now returns `sharedPostgres.Fresh(t)`. Removed the per-test `postgres.Run` container, its cleanup, the `PingContext` wait and the now-unused imports (`path/filepath`, `time`, `lib/pq`, `testcontainers-go`, `postgres`, `wait`). |
| `backend/internal/persistence/repository/player_statistics_test.go` | Same change: `startStatisticsPostgres` delegates to `sharedPostgres.Fresh(t)`; removed the per-test container and unused imports (`context`, `path/filepath`, `time`, `lib/pq`, `testcontainers-go`, `postgres`, `wait`). |

Test assertions, seeds and comments were left untouched. Isolation is preserved
because `Fresh` creates a dedicated database per test by cloning the template.

## Expected effect

`internal/service` goes from 53 container startups to 1. `internal/persistence/repository`
goes from 3 to 1. The remaining cost per test is one `CREATE DATABASE ... TEMPLATE`
clone instead of a full container start.

## Verification

Docker is not reachable in this environment (socket permission denied), so the
integration suites could not be executed.

| Check | Result |
| --- | --- |
| `gofmt -l` on both files | clean |
| `go vet ./...` | pass |
| `go vet -tags=integration ./...` | pass |
| `go test -tags=integration -run '^$' ./internal/service ./internal/persistence/repository` | test binaries compile; runtime stops at `TestMain` because Docker is unavailable |
| `make test` | 16 packages, 357 tests, pass |
| `./scripts/pre-commit.sh` | all checks passed, golangci-lint `0 issues` |
