# Implementation log — P2 backlog from review

Branch: `redesign-front`. Scope: `plans/redesign-front/review.md` P2 items 1–12 only. No test,
dependency, lockfile, backend, `specs/`, or `.specify/` change.

## Shared primitives and tokens

- `frontend/src/index.css`
  - Added `--shadow-press`, `--s0`, `--hair`, `--motion`, `--lift`, `--focus-halo`.
  - Deleted unused `--t8`, `--s6`, `--split-rev`; `.page-sheet` uses `--gutter`.
  - Added `.page-sheet` (surface, width, margin, responsive padding), `.ledger-wrap`,
    `.ledger-scroll`, `.ledger`, `.ledger--compact`, `.ledger--nowrap`, `.ledger--paper-head`,
    `.stamp-button` with hover/active/disabled/focus states, `.spinner` with the single
    `@keyframes spin`, and `.sheet-empty`/`__title`/`__desc`.
  - `::selection` is now ink on press; `:focus-visible` uses `--focus-halo`; a
    `button:focus-visible` fallback preserves the halo under later `box-shadow` rules.
  - Added the single `@media (min-width: 768px)` sheet-padding step and the
    `prefers-reduced-motion: reduce` token/spinner override.

## P2-1 — page sheet

- Added `page-sheet` to the roots of `PlayerListPage`, `PlayerDetailPage`, `RankingPage`,
  `PortfolioPage`, `AdminPage`, `P2PCreatePage`, and every `P2PSessionPage` card.
- Removed the duplicated sheet background/border/shadow/margin/padding from those stylesheets;
  kept max-width, P2P overrides, and page-specific layout.
- Normalized all sheet shadows to `--shadow-press`.

## P2-2 — tables

- `PlayerTable.tsx` and `RankingPage.tsx` now use the same `player-table*` structure plus
  `ledger`/`ledger-wrap`.
- `.player-table__cell--name` is 700 for both; row rule is the thinner `--rule-thin`.
- Removed the ranking table/cell/position implementations and its `paper-edge` drift.
- `PlayerScore`, `PlayerStatistics`, and `PlayerQuote` history tables use
  `ledger ledger--compact` inside `ledger-scroll`; `PlayerQuote` gained the missing scroller.
- `CoefficientSection` and `SyncSection` tables use `ledger ledger--compact` inside
  `ledger-wrap`; their duplicated table CSS was removed.

## P2-3 — stamps, spinners, empty states

- Applied `stamp-button` to pagination, filter reset, auth submit, quote search, trade unauth and
  submit controls, Navbar auth, and the catalog retry/reset buttons.
- Replaced the four page spinners with `spinner`; removed three duplicate keyframes.
- Standardized data empties on `sheet-empty`, `sheet-empty__title`, `sheet-empty__desc` in
  `PlayerListPage`, `RankingPage`, the three `PortfolioPage` tabs, and `P2PCreatePage`.
  The portfolio unauthorized card stays on `portfolio-page__empty`.

## P2-4 — type and token hygiene

- Removed repeated `font-family: var(--font-display)` / `font-weight: 400` from `h1`–`h3` rules
  across pages, detail cards, auth, and admin sections.
- Replaced literal `2px solid var(--ink)` with `var(--rule)`, `border-radius: 0` with
  `var(--radius)`, and `2px`/`4px` gaps/paddings with `var(--hair)`/`var(--s0)`.
- Removed the unused type/spacing/grid tokens instead of documenting them as reserved.

## P2-5 — selectors

- Removed dead Navbar rules (`.navbar__logo`, `.navbar__user-badge`, `.navbar__nav`,
  `.navbar__link`).
- Removed the unused `player-list-page__table-wrapper*` rules, the `player-detail-page__content`
  class, and the `player-table__row--header` class.
- Added a rule for the rendered `.navbar__user-email`.

## P2-6 — active tabs

- `AuthModal.css` and `PortfolioPage.css` now use `:hover:not(.…--active)`.

## P2-7 — portfolio empties and pager

- `PortfolioPage.tsx`: empty states render outside the bordered table wrapper; the transactions
  pager is a sibling after the wrapper, so the 900px table no longer pushes it out of view.
- Added top spacing to the pager now that it is outside the frame.

## P2-8 — responsive

- Detail grid trade column changed from `minmax(360px, 1fr)` to `minmax(0, 1fr)`; the quote
  ledger scrolls.
- P2P participants stack below 768px and return to three columns at 768px.
- Admin nav is static below 768px and sticky with `scroll-margin-top` above it.
- Ranking and portfolio inherit the `.page-sheet` padding step.

## P2-9 — states and contrast

- Admin success/error/info banners are stamped green/press/teal fills with ink text.
- Sync `--partial` is a gold fill with ink text; the numeric input resets letter-spacing.
- Selection is ink on press; score fill uses `--press-ink`.
- The read-only P2P link input gets a paper-deep/muted treatment.

## P2-10 — reduced motion

- Added `prefers-reduced-motion: reduce` to zero `--motion`, zero `--lift`, and stop `.spinner`.
- Navbar hover lift uses `--lift`; page/admin transitions use `--motion`.

## P2-11 — focus halo

- Global focus keeps the paper halo. `button:focus-visible` provides a fallback against later
  local `box-shadow` rules; `.stamp-button:focus-visible` keeps the hard shadow plus halo.
- Ranking rows and catalog rows draw the focus ring inside the scroll container.

## P2-12 — docs

- `docs/ui.md`: updated the token block, shared primitives, media-query count and list
  (8 layout + 1 reduced-motion), responsive behavior, empty-state facts, and the touched
  `path:line` citations.

## Verification

| Command | Result |
| --- | --- |
| `cd frontend && npm run typecheck` | pass |
| `cd frontend && npm run lint` | pass |
| `cd frontend && npm run test` | pass — 16 files, 64 tests |
| `cd frontend && npm run build` | pass — 137 modules transformed |
| `cd frontend && npm run knip` | fails on the three pre-existing unused API types in `src/api/orders.ts`; not touched |
| static greps | no `!important`, no `outline: none`, no hex outside `index.css`, one `@keyframes spin`, no `gap: 2px/4px`, no `border-radius: 0` |

No browser/emulator was available, so responsive, contrast, and focus behavior were verified from
the CSS and the production build rather than visually.
