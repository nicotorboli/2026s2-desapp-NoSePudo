# Backend logging: implementation notes

Implements `/home/dagestan/.opencode/plan/backend-logging.md`: human-readable console logs
plus JSON-lines persistence split by day, with monthly gzip archiving of months older
than the last 2. No ELK/Filebeat/Kibana was added.

## Files created

- `backend/internal/logger/daily_file.go` — `dailyFileWriter`, a `sync.Mutex`-guarded
  `io.Writer` that lazily opens/rotates `<dir>/backend-YYYY-MM-DD.log` on local date
  change, creates the directory (`0755`), files (`0644`), uses `os.Root` for safe
  relative access, and exposes `Close()`.
- `backend/internal/logger/monthly_archive.go` — `archiveExpiredMonths(dir, keepMonths, now)`
  groups daily logs by month, sorts days chronologically, computes the cutoff from the
  first day of the current month minus `keepMonths-1`, gzip-compresses expired months to
  `backend-YYYY-MM.log.gz.tmp`, renames to `.gz` and then removes the daily files. If the
  final `.gz` exists, its bytes are copied into the temp first so a new gzip member is
  appended (multistream). Unrelated names are ignored and failures leave originals intact.
- `plans/backend-logging/implementation.md` — this record.

## Files modified

- `backend/internal/logger/logger.go` — `Init(level, dir, keepMonths) (*slog.Logger, io.Closer, error)`
  now writes `zerolog.MultiLevelWriter(fileWriter, consoleWriter)`; `dir == ""` keeps
  console-only with a no-op closer. `NewLog()` stays console-only so tests create no files.
  The existing `contextHandler` (`correlation_id`) is preserved. An `archiver` value owns
  the mutex guard and runs `archiveExpiredMonths` in a goroutine at `Init` and after each
  daily rotation, reporting errors to `stderr`.
- `backend/internal/configuration/configuration.go` — added `Cfg.LogDir` (`NSP_LOG_DIR`,
  default `./logs`) and `Cfg.LogKeepMonths` (`NSP_LOG_KEEP_MONTHS`, default `2`, min `1`).
- `backend/cmd/server/main.go` — uses `logger.Init(slog.LevelInfo, cfg.LogDir, cfg.LogKeepMonths)`
  and defers the returned closer.
- `.gitignore` — ignores `*.log.gz` and `backend/logs/`.

## Follow-up fixes (post-review)

- `backend/internal/logger/monthly_archive.go` — **Opción B** para P1-1: `archiveMonth` abre el
  temporal una sola vez con `O_TRUNC`, copia dentro el `.gz` existente (si hay), agrega un
  nuevo miembro gzip con los `.log` diarios, hace `Sync`, cierra, renombra y recién entonces
  borra los originales. Se eliminó el doble `OpenFile` (`copyExistingArchive` creaba con
  `O_TRUNC` y `compressDailyLogs` reabría con `O_APPEND`). Un temporal huérfano de un crash
  ya no puede corromper el archivo mensual ni provocar el borrado de los diarios.
- `backend/internal/logger/daily_file.go` — se agregó `ensureOpen(date)` para abrir el
  archivo del día de forma explícita bajo el mutex.
- `backend/internal/logger/logger.go` — P1-2: `Init` hace `os.MkdirAll` y `ensureOpen`
  antes de devolver el logger, y devuelve un error real si el destino no se puede usar. El
  branch de error de `cmd/server/main.go` deja de ser código muerto.

Verificación del follow-up: `gofmt`, `go build ./...`, `./scripts/pre-commit.sh` (0 issues),
`make test` (377 tests en verde) y un test efímero por `go test -overlay` (sin agregar
archivos al repo) que cubrió: temporal basura previo, append sobre un `.gz` existente,
`keepMonths=1` en cambio de mes y `Init` con un `NSP_LOG_DIR` inválido (los cuatro pasaron).

## Verification

Run from the repo root/`backend/`:

- `gofmt -w` on the changed Go files — clean.
- `go build ./...` — success.
- `./scripts/pre-commit.sh` — gofmt + `go vet -tags=integration ./...` + golangci-lint
  v2.14.0, `0 issues`.
- `make test` (regression only; no tests created or edited) — see final report for result.
- Rotation, monthly archive (keep 2 / keep 1), existing-`.gz` append (multistream) and
  empty-directory cases were checked with a throwaway `go test -overlay` file outside the
  repo, so no test files were added.
