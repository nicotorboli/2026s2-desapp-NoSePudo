# SonarQube frontend fixes

Branch: `fixes-sonarqube`

## Issues addressed

- `tssecurity:S8476` — Client-Side Request Forgery via unsanitized user input.
- `tssecurity:S7044` — API Traversal via unsanitized user input.
- `typescript:S8786` — super-linear regex backtracking in `frontend/src/utils/format.ts`.

## Modifications

### `frontend/src/api/players.ts`

- Added `playerPath(id, suffix)`: coerces the id with `Number(id)`, rejects values that are not safe integers or are below 1, then builds `/players/<numeric id><suffix>`.
- Routed every player endpoint URL through `playerPath`:
  - `getPlayerById`
  - `getPlayerStatistics`
  - `getPlayerScore`
  - `getPlayerScores`
  - `getPlayerQuotes`
  - `getPlayerPrice`
- Left `getPlayersRanking` unchanged (static path).
- Left the `date` option of `getPlayerPrice` as an axios query param.

This breaks the taint flow `API response -> player.id -> PlayerQuote/PlayerDetailPage -> axios URL` reported by S8476 and S7044.

### `frontend/src/utils/format.ts`

- Added `trimTrailingZeros(value)`, a linear string scan.
- Replaced the backtracking regexes in `formatCredits` (`/(\.\d*?[1-9])0+$/`, `/\.0+$/`) and `formatCreditDecimal` (`/0+$/`) with `trimTrailingZeros`.
- Behavior is unchanged for the existing inputs and outputs.

No test files were modified.

## Verification

From `frontend/`:

- `npm run typecheck` — passes.
- `npm run lint` — passes.
- `npm run knip` — passes.
- `npm run test` — 16 files, 64 tests passed.
