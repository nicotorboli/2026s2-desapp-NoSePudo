# Review: redesign-front

- Branch: `redesign-front` → `origin/dev`
- Diff: 32 files, +3355 / -2109 (5464 changed lines — reviewed in 3 batches at the user's request; the 600-line/20-file gate was exceeded)
- Date: 2026-11-27
- Verdict: **merge with P1 tracked**

## P0 — fix before merge

None. Backend `go build ./...`, frontend `npm run typecheck` and a Vite production build all pass.

## P1 — should fix

### 1. `frontend/src/pages/PortfolioPage/PortfolioPage.tsx:173` — no loading gate; a false "empty portfolio" shows during the first load

- Evidence: `isLoading` is set at `:24`/`:28`/`:41` but only read to disable pager buttons (`:374`, `:382`). `positions` falls back to `[]` (`:97`), so both the positions tab (`:173`) and orders (`:251`) hit their empty branch before the three parallel requests resolve. No loading block exists in the TSX or CSS; this branch makes the false state loud (`__empty` dashed frame, display-size title).
- Impact: the user is told "Aún no poseés tokens" with a button that navigates away, for the whole first load.
- Fix: gate the three tab bodies on `isLoading` and render the existing spinner pattern before the empty branch.
- Confidence: high · Area: frontend · **pre-existing TSX, amplified by the restyle**

### 2. `frontend/src/components/AuthModal/AuthModal.tsx:104` — `aria-modal` dialog without focus trap, Escape handler, or scroll lock

- Evidence: the dialog has `role="dialog" aria-modal="true"` but no `keydown` listener and no containment; `useEffect` (`:24-31`) only resets the tab. `body` is never locked. The backdrop became fully opaque (`AuthModal.css:17`), so Tab still walks into Navbar/catalog controls that are no longer visible.
- Impact: keyboard users lose the visible focus target inside a modal; touch users scroll the page under the dialog.
- Fix: lock `body` overflow, trap Tab/Shift+Tab, close on Escape, restore focus on unmount.
- Confidence: high · Area: frontend · **pre-existing, aggravated by the opaque backdrop**

### 3. `frontend/src/components/admin/CoefficientSection/CoefficientSection.css:105` — disabled coefficient inputs look enabled

- Evidence: `.coefficient-section__input` sets `background: var(--paper)` and `color: var(--ink)` for every state, and the file has no input `:disabled` rule (only the button has one, `:139`). `CoefficientSection.tsx:164` disables all inputs while any row saves.
- Impact: clicks and keystrokes are silently ignored on fields that still look editable; the user cannot tell which rows are locked. Same gap exists on `origin/dev`.
- Fix: add `.coefficient-section__input:disabled { background: var(--paper-deep); border-color: var(--ink-muted); color: var(--ink-muted); cursor: not-allowed; }`.
- Confidence: high · Area: frontend · **pre-existing**

## P2 — backlog

1. **Page sheet shell copied 5–7×** — `PlayerListPage.css:1-14`, `PlayerDetailPage.css:1-14`, `RankingPage.css:1-14`, `PortfolioPage.css:1-14`, `AdminPage.css:1-14`, `P2PCreatePage.css:1-13`, and on `.p2p-session__card` (`P2PSessionPage.css:8-16`). Two shadows already in use (`6px 6px 0 color-mix(...)` vs `var(--shadow-hard)`). Fix: one `.page-sheet` + `--shadow-press` token in `index.css`.
2. **Ledger/table CSS re-implemented** — `RankingPage.css:98-163` and `:184-212` mirror `PlayerTable.css:1-87`/`:89-116` and have already drifted (cell rule `paper-edge` vs `rule-thin`; name weight 700 vs 600). Detail ledgers are triplicated (`PlayerScore.css:74-102`, `PlayerStatistics.css:128-160`, `PlayerQuote.css:89-127`); admin ledgers are byte-identical (`CoefficientSection.css:44-86`, `SyncSection.css:271-313`). Fix: one `.ledger` base in `index.css`; reuse `player-table*` in RankingPage.
3. **Stamp button / spinner / state blocks duplicated** — press-stamp recipe at `Pagination.css:21-49`, `PlayerFilter.css:55`, `AuthModal.css:183`, `PlayerQuote.css:165`, `PlayerTrade.css:120`/`:374`, `Navbar.css:115` (7 copies, already divergent: `var(--rule)` vs literal). `@keyframes spin` defined twice (`PlayerListPage.css:81`, `PlayerDetailPage.css:63`) plus `ranking-page-spin` (`RankingPage.css:64`). Empty-state blocks diverge: `player-list-page__empty-title/__empty-desc` vs bare `p` (`RankingPage.css:92`, `PortfolioPage.css:283`). Fix: shared `.stamp-button`/`.sheet-empty`/one keyframes in `index.css`.
4. **Type base re-declared and tokens bypassed** — ~12 heading rules repeat `font-family: var(--font-display); font-weight: 400; line-height: 1; letter-spacing` already set on `h1-h3` (`index.css:49-55`): e.g. `SyncSection.css:18-20`, `:71-73`, `:194-196`, `:254-256`, `CoefficientSection.css:18-20`, `StrategySection.css:18-20`, `AdminPage.css:29-31`, `P2PCreatePage.css:30-32`. Literals re-encode tokens (`border: 2px solid var(--ink)` at `Pagination.css:25`, `PlayerFilter.css:58`, `PlayerTrade.css:123`; `border-radius: 0` at `Pagination.css:26`, `PlayerFilter.css:8/33/60`; `gap: 2px/4px` at `PlayerCard.css:29/81`, `AuthModal.css:129`, `SyncSection.css:120`). Four documented tokens are never used: `--t8`, `--s6`, `--gutter`, `--split-rev` (`index.css:6-8`, docs/ui.md:43-44).
5. **Dead and unmatched selectors** — four dead Navbar rules still restyled (`Navbar.css:43`, `:110`, `:159`, `:166`); `player-list-page__table-wrapper`/`--loading` (`PlayerListPage.css:20-28`) have no consumer; three rendered classes have no rule: `navbar__user-email` (`Navbar.tsx:89`), `player-detail-page__content` (`PlayerDetailPage.tsx:120`), `player-table__row--header` (`PlayerTable.tsx:31`).
6. **Hover repaints the active tab** — `.auth-modal__tab:hover` (0,2,0) beats `.auth-modal__tab--active` (0,1,0) at `AuthModal.css:108/113`; same at `PortfolioPage.css:128/133`. Fix: `:hover:not(.…--active)`, as `PlayerStatistics.css:59` already does.
7. **Portfolio empty/pager inside the table frame** — the dashed `__empty` renders inside the bordered, `overflow-x` wrapper (`PortfolioPage.tsx:172/252/322`; `PortfolioPage.css:152-162`, `:276-281`), producing a box-in-box; the pager (`:366`) also lives inside that scroller, so with the 900px `min-width` the "Página X de Y" controls slide out of view below ~940px.
8. **Responsive squeezes** — `PlayerDetailPage.css:127` pins the trade column at `minmax(360px,1fr)`, leaving ~275px for the quote card whose ledger has `nowrap` cells and no scroller (`PlayerQuote.css:89-117`); `P2PSessionPage.css:163` keeps a fixed 3-column participants grid at 360px, splitting labels mid-word; `AdminPage.css:95` sticky nav + `scroll-margin-top: var(--s5)` (`:144`) parks anchor targets under the wrapped mobile nav; `RankingPage.css:5`/`PortfolioPage.css:5` never step their padding at 768px like the catalog and detail sheets do.
9. **States not visually distinct / contrast** — admin banners are the same paper strip differing only by a 6px edge (green 2.9:1, teal 2.6:1 on paper; `AdminFeedback.css:17-27`) while the design doc (`:285`) asks for stamped fills; sync `--partial` is gold only, 1.69:1 (`SyncSection.css:342`); `::selection` is paper on press, 3.48:1 (`index.css:57-60`) against the ink-on-press rule; the score bar fill is press on paper-deep, ~2.9:1; read-only share link is indistinguishable (`P2PCreatePage.css:117-131`); `SyncSection.css:129` leaks `letter-spacing: 0.06em` into its numeric input because `:138` resets `text-transform` but not tracking.
10. **No `prefers-reduced-motion` anywhere** — `grep` is empty, while the design doc (`:161`) says hover lifts are wrapped. Unconditional: `Navbar.css:130`, `P2PCreatePage.css:74-80`, `AdminPage.css:85-93`, and three infinite spinners.
11. **Focus halo defeated** — verified in the built CSS: global `:focus-visible` (`index.css:62`, offset ~3.2 KB) is overridden by later equal-specificity `box-shadow` on `.pagination__button` (`:32`), `.auth-modal__submit-btn` (`:183`), `.player-trade__submit-btn` (`:380`); outline survives, halo does not. Ranking rows (`RankingPage.css:100` scroll container, `RankingPage.tsx:112` focusable `<tr>`) additionally get the ring clipped.
12. **Docs drift** — `docs/ui.md:197`/`:214-216` claim `P2PCreatePage` renders no loading UI, but `P2PCreatePage.tsx:208` renders a `role="status"` block and this branch adds `.p2p-create__loading`; `docs/ui.md:152`/`:171` cite `PlayerTrade.css:555` (actual `:562`); P2PCreatePage state refs `:52/:132/:134` are stale (`:61/:149/:155`).

## Verified OK

- Build: backend `go build ./...`, frontend `npm run typecheck`, `vite build` all clean.
- Contract/data: no backend file touched; no route, DTO, migration or schema change in the diff.
- Frontend: `axios` only under `src/api/`; no URL strings in components; only `ScoreBar.tsx:20` uses `style={{`; no `!important`, no `outline: none`.
- Frontend: every class renamed in CSS was renamed in TSX in the same commit — no class dropped by the redesign is still referenced (verified mechanically over all `.tsx`).
- Frontend: no hex literal outside `index.css:5`; no legacy aliases, no Merriweather/Rubik/Courier left; six media queries, all `min-width: 768px`, one per file.
- Frontend: loading/empty/error/unauthorized blocks still exist for catalog, detail, ranking, P2P create/session, admin and trade; countdown/poll timeouts are cleared on unmount.
- Prohibitions: no test file, `package.json`, lockfile, `specs/` or `.specify/` change; no dependency change; Spanish copy and existing comments untouched; no comment added.

## Gaps

- No browser or emulator: responsive findings (grid squeeze, sticky-nav height, scroller clipping) and contrast/layout are computed from declared values, not rendered.
- `plans/constructivist-album/plan.md` and `docs/designs/2026-11-26-constructivist-album.md` were read as intent, not audited against every claim.
- Dynamic class names (`…position--${...}`, `…status--${...}`) were checked against the DTO unions; an API value outside those unions would leave a state unstyled.
- One reviewer hit its step limit and could not run shell checks; their findings were re-verified here where marked high confidence.

## Files to open

1. `frontend/src/pages/PortfolioPage/PortfolioPage.tsx` — the false empty state (P1-1) and the pager placement (P2-7).
2. `frontend/src/components/AuthModal/AuthModal.tsx` + `.css` — missing focus containment and the hover/active tab defect (P1-2, P2-6).
3. `frontend/src/components/admin/CoefficientSection/CoefficientSection.css` — disabled input state (P1-3).
4. `frontend/src/index.css` — tokens, `:focus-visible`, `::selection`; the duplication targets that should move here.
5. `frontend/src/pages/RankingPage/RankingPage.css` next to `frontend/src/components/PlayerTable/PlayerTable.css` — the clearest duplication case (P2-2).
