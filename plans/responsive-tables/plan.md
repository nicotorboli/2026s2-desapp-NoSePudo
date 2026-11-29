# Responsive ledger tables — implementation plan

Implements `docs/designs/2026-11-28-responsive-tables.md`. Presentation only; no behavior, copy,
route, request, state, `src/api`, dependency, or test change.

## Pass 1 — catalog and ranking

- `frontend/src/index.css`
  - `.ledger-wrap` no longer carries `border` / `box-shadow` in the base rule; both are added inside
    the existing `@media (min-width: 768px)` block. No new query.
- `frontend/src/components/PlayerTable/PlayerTable.css`
  - Base label/value card form: clipped `thead`, block `table`/`tbody`/`tr`, flex `td` with
    `td::before { content: attr(data-label) }`, `--rule-thin` paper cards on `--s2` rhythm and
    `--paper-edge` separators.
  - `@media (min-width: 768px)` restores `display: table`, floor `640px`, `var(--s2) var(--s1)` cells,
    zebra rows and hover.
  - `player-table__cell--score` centered in both header and cell; `.player-table__position` 8.5rem;
    `.player-table__credits` 12rem at 768px and up.
  - `table.` qualifiers on row rules and `.player-table__cell` guards on cell rules for cascade
    correctness (component CSS is bundled before `index.css`).
  - Card cells wrap (`flex-wrap`) and keep the value right-aligned.
  - Clipped `thead` is `visibility: hidden` below 768 (restored at 768) so the clipped sort buttons
    are not invisible tab stops.
- `frontend/src/components/PlayerTable/PlayerTable.tsx` — six `data-label`s, score class on header
  and cell.
- `frontend/src/pages/RankingPage/RankingPage.tsx` — five `data-label`s, score class on header and
  cell.
- `frontend/src/components/ScoreBar/ScoreBar.css` — `min-width: 8.5rem`.

## Pass 2 — portfolio and coefficients

- `frontend/src/pages/PortfolioPage/PortfolioPage.css`
  - Card form for `.portfolio-table` (all three tabs), wrapper frame only at 768px.
  - Floor `760px`, wrapping headers, `var(--s2) var(--s2)` cells, restored zebra/hover.
  - `portfolio-table--actions` scopes `position: sticky; right: 0` plus matching paper/paper-deep/
    hover/ink backgrounds and `inset 2px 0 0 var(--ink)` to the positions and orders tables.
  - Rendimiento chips 12rem at 768px and up; cards wrap on phones.
- `frontend/src/pages/PortfolioPage/PortfolioPage.tsx` — 25 `data-label`s; `portfolio-table--actions`
  on the positions and orders tables only.
- `frontend/src/components/admin/CoefficientSection/CoefficientSection.css` — card form, floor
  `640px` at 768px, pinned action column, restored zebra/hover.
- `frontend/src/components/admin/CoefficientSection/CoefficientSection.tsx` — five `data-label`s.

## Pass 3 — sync log

- `frontend/src/components/admin/SyncSection/SyncSection.css` — card form for
  `.sync-section__table`, floor `920px` and table display restored at 768px.
- `frontend/src/components/admin/SyncSection/SyncSection.tsx` — seven `data-label`s.

## Pass 4 — polish and documentation

- `frontend/src/pages/P2PSessionPage/P2PSessionPage.css` — receipt cap `960px`.
- `frontend/src/components/PlayerCard/PlayerCard.css` — card-to-score gap `var(--s4)`.
- `docs/ui.md` — responsive section: twelve `min-width: 768px` queries, fresh `grep` listing, mobile
  card form, 768px floors, pinned action column, chip-width note.

## Deviations from the design text

- `portfolio-table--actions` table modifier added (positions/orders only) so the transactions table
  is not pinned. The design required the scoping but did not name a class.
- The 12rem credit/Rendimiento chip minimum applies at 768px and up only; below 768 the card value
  wraps, so phones do not scroll horizontally.
- The catalog/ranking `thead` is additionally `visibility: hidden` below 768 (still clipped, not
  `display: none`), preventing invisible keyboard stops on the sort buttons. `data-label` carries
  the field names on cards.
- `table.`/`.player-table__cell` specificity qualifiers compensate for the bundle order of
  `index.css`.

## Verification

- `npm run typecheck`, `npm run lint`, `npm run knip`: pass.
- `npm run build`: pass.
- `npm run test`: 16 files / 64 tests pass (no test files changed).
