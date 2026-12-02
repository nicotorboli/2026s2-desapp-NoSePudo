# SonarQube backend fixes

Branch: `fixes-sonarqube`

## Issues addressed

- `go:S2077` — dynamically formatted SQL in `PlayerSql.ListPlayers`.
- `go:S8239` — new background contexts in `cmd/server/main.go`.
- `go:S8239` — new background context in `internal/server/server.go`.

## Modifications

### `backend/internal/persistence/dao/player_sql.go`

- Removed the dynamic WHERE builder (`whereClauses`, `argIdx`, `strings.Join`, `fmt.Sprintf`).
- Added two static queries:
  - `countPlayersQuery`: `COUNT(*)` with the same filters.
  - `listPlayersQuery`: player columns, filters, `ORDER BY name ASC`, `LIMIT`/`OFFSET`.
- Filter parameters are now fixed:
  - `$1` — `IncludeInactive` (inactive players are hidden when `false`).
  - `$2` — league (exact `league_code` or `league_name ILIKE`).
  - `$3` — club (`club_name ILIKE '%' || $3 || '%'`).
  - `$4` — position (`position ILIKE '%' || $4 || '%'`).
  - `$5` — search (`name ILIKE '%' || $5 || '%'`).
  - `$6`/`$7` — limit and offset.
- Empty strings mean "filter not applied" (`$n = '' OR ...`), following the pattern already used in `sync_run_sql.go`.
- Removed the now-unused `strings` import.
- `page`/`limit` defaults (`1` and `20`) and pagination behavior are unchanged.
- Other DAO methods are untouched.

### `backend/cmd/server/main.go`

- Moved `signal.NotifyContext` to the top of `startServer`, before any other context is created.
- The startup timeout now derives from `runCtx` instead of `context.Background()`.
- Shutdown timeout now uses `context.WithoutCancel(runCtx)`, so the 10-second grace period survives the signal cancellation triggered by `stop()`.
- Removed the later duplicate `runCtx` creation.

### `backend/internal/server/server.go`

- The graceful shutdown timeout now uses `context.WithoutCancel(ctx)` instead of `context.Background()`. `ctx` is already cancelled in the `<-ctx.Done()` branch, and `WithoutCancel` preserves context values while allowing a fresh 10-second deadline.

## Verification

From `backend/`:

- `gofmt -l cmd internal` — clean.
- `go build ./...` — passes.
- `go vet ./...` — passes.
- Full test suite — all green, including the Docker-backed DAO, repository, service, and e2e tests.

No test files were modified.
