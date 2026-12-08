# Review: backend logging (console + JSON diario, archivo mensual)

- Branch: `persistencia-logging` → `origin/dev` (working tree, sin commit)
- Diff: 6 archivos, +386 / -4 (review diff: 500 líneas)
- Date: 2026-12-08
- Verdict: **merge with P1 tracked** (recomendado corregir los dos P1 antes de commitear)
- Follow-up: ambos P1 fueron corregidos después de esta review (Opción B del refactor para
  P1-1 y validación temprana en `Init` para P1-2). Ver `plans/backend-logging/implementation.md`.

## P0 — fix before merge

None.

## P1 — should fix

### 1. `backend/internal/logger/monthly_archive.go:168` — un `.log.gz.tmp` huérfano se reutiliza y puede corromper el archivo mensual y borrar los originales

- Evidence: `archiveMonth` llama a `copyExistingArchive` (`monthly_archive.go:123`), que retorna sin crear ni truncar el temporal cuando todavía no existe el `.gz` final (`:141-148`). Después `compressDailyLogs` abre el temporal con `O_CREATE|O_WRONLY|O_APPEND` (`:168`). Si el proceso muere a mitad de una compresión previa (por ejemplo `os.Exit(1)` en `cmd/server/main.go:37`, que no ejecuta los `defer`), el temporal queda en disco. En el siguiente arranque del mismo mes, `O_APPEND` agrega un miembro gzip a un stream ya truncado; el `gzip.Reader` corta en el primer miembro inválido.
- Impact: el `.gz` mensual queda ilegible y acto seguido se borran los `.log` diarios (`:133-135`). Es pérdida permanente de los logs de ese mes.
- Fix: eliminar el temporal antes de usarlo (`_ = root.Remove(tmpName)` al inicio de `archiveMonth`) o crearlo siempre con `O_TRUNC`. Opcional: que `Close` espere al archivador con un `WaitGroup`.
- Confidence: high
- Area: contract

### 2. `backend/internal/logger/logger.go:67-79` — el destino de archivo no se valida y los errores de escritura se descartan: el logging a archivo puede quedar apagado sin aviso

- Evidence: `Init` declara devolver `error` y `cmd/server/main.go:86-88` lo maneja, pero ambos retornos de `Init` son `nil`. El directorio/archivo se abren recién en el primer `Write` (`daily_file.go:36-39`). Un `NSP_LOG_DIR` sin permisos, read-only o que no sea directorio hace fallar `MkdirAll`/`OpenFile`, y ese error termina en `zerolog.SlogHandler.Handle`, que ignora el error y retorna `nil` (`zerolog/slog.go:71-72`); `slog` también lo ignora. No queda rastro en consola ni en el exit code.
- Impact: el requisito central ("persistir todos los logs en JSON a un archivo") puede no cumplirse nunca, con el servidor arrancando como si todo estuviera bien y el branch de error de `main.go` muerto.
- Fix: en `Init`, hacer `os.MkdirAll` y una apertura temprana del archivo, y devolver el error (main ya lo envuelve). Además, ante fallas posteriores de `Write`/`open`, emitir un aviso a `stderr` en lugar de devolver un error que nadie consume.
- Confidence: high
- Area: contract

## P2 — backlog

- `backend/internal/logger/monthly_archive.go:55-58` — el primer mes que falla aborta todo el archivado; los meses siguientes esperan a la próxima rotación/arranque.
- `backend/internal/logger/monthly_archive.go:141-158` — el `.gz` existente se copia sin validarlo con `gzip.NewReader`; un archivo ya truncado contamina los meses que se le agreguen.
- `backend/internal/logger/monthly_archive.go:129` — no hay `Sync()` antes del `Rename` y los `.log` se borran enseguida; un corte de energía puede dejar el `.gz` corto sin originales.
- `backend/internal/logger/monthly_archive.go:133-135` — un crash entre `Rename` y el borrado duplica líneas en el próximo archivado.
- `backend/internal/logger/monthly_archive.go:18` vs `configuration.go:26` — `minKeepMonths` y `minLogKeepMonths` duplican el mismo piso en dos capas.
- `backend/internal/configuration/configuration.go:111` — `cmp.Or(..., "./logs")` hace inalcanzable el modo solo-consola (`dir == ""`) desde el server; no hay opt-out de archivo.
- `backend/internal/configuration/configuration.go:181-187` — `NSP_LOG_KEEP_MONTHS` no tiene cota superior (a diferencia de `bcryptCostFromEnv`).
- `backend/internal/logger/daily_file.go:15` — archivos y directorio en `0644`/`0755`: en un host compartido quedan legibles para todos.
- `backend/internal/logger/daily_file.go:92-94` + `logger.go:52-54` — la rotación lanza un goroutine que a su vez lanza otro; inofensivo pero redundante.
- `backend/cmd/server/main.go:37` — los errores fatales posteriores a `Init` (DB inalcanzable, superusuario) van solo a `stderr`, no al JSON.
- `README.md:30-40` — la tabla de variables de entorno no documenta `NSP_LOG_DIR` ni `NSP_LOG_KEEP_MONTHS`.

## Verified OK

- Build y regresión: `go build ./...` OK; `make test` 18 paquetes / 377 tests en verde; `./scripts/pre-commit.sh` (gofmt, `go vet -tags=integration`, golangci-lint v2.14.0) 0 issues.
- Logging: `correlation_id` se inyecta en el mismo handler para consola y archivo (`logger.go:23-30`, `:81-86`); el archivo recibe JSON plano de una línea y la consola mantiene el `ConsoleWriter`. Ningún log nuevo incluye credenciales, tokens ni emails. El access log no registra headers, query string ni body.
- Contrato: no se tocó `api/openapi.yaml`, rutas, DTO, servicios ni middleware; `NewLog()` conserva firma (usado por `server_test.go:144`) y `Init` tiene un único llamador.
- Cálculo del corte: con `keepMonths=2` en 2026-12 el corte es 2026-11-01 (octubre y anteriores se archivan; noviembre y diciembre quedan). Con `keepMonths=1` se archiva noviembre. Zona horaria consistente.
- Concurrencia: dentro de un proceso el archivador nunca borra el archivo abierto (solo el día actual está abierto y su mes nunca es anterior al corte); writer con mutex y archivador con `TryLock`.
- Prohibiciones: sin tests nuevos/editados, sin `go.mod`/`go.sum`, sin cambios en `specs/`/`.specify/`, sin comentarios nuevos, strings y comentarios existentes intactos.

## Gaps

- No se ejercitó un cambio de mes real ni un kill a mitad de archivado; el P1-1 se probó leyendo el código, no ejecutándolo.
- No se validó comportamiento con múltiples instancias compartiendo `NSP_LOG_DIR` (fuera de alcance del plan).
- No se verificó el entorno de despliegue real (si `NSP_LOG_DIR` es escribible y persistente).

## Files to open

1. `backend/internal/logger/monthly_archive.go` — reutilización del temporal y orden rename/delete (P1-1).
2. `backend/internal/logger/logger.go:67-79` y `backend/internal/logger/daily_file.go:31-43` — validación temprana y errores descartados (P1-2).
3. `backend/internal/configuration/configuration.go:98-115,174-190` — knobs nuevos y validación.
