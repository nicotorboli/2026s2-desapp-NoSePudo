# Review — responsive ledger tables

Scope: uncommitted working tree against `docs/designs/2026-11-28-responsive-tables.md`.
Verdict after fixes: ready to merge; one unmeasured acceptance target remains.

## Blockers

### 1. Mobile cards overflowed on phones (fixed)

The 12rem credit/Rendimiento chip minimum plus a non-wrapping flex cell made the catalog and
portfolio cards wider than a 320–430px viewport.

Fix: chip minimums now apply only inside `@media (min-width: 768px)`, card cells use
`flex-wrap: wrap` with the value right-aligned (`justify-content: flex-end` plus
`margin-right: auto` on the label). The design's desktop 12rem metric is preserved.

## Should-fix

### 1. Clipped header left invisible tab stops (fixed)

The clipped catalog/ranking `thead` kept the sort buttons focusable but visually hidden.

Fix: `.player-table thead` is `visibility: hidden` below 768 and `visibility: visible` in the 768
query. It is still clipped, not `display: none`; `data-label` supplies the field names on cards.
Coefficient/sync headers have no controls and remain clipped only.

### 2. 850px catalog target is unmeasured (accepted)

Static width arithmetic suggests the six-column catalog may still scroll slightly at 850px with the
seeded data. The design flags 850px as an estimate and explicitly allows scrolling inside
`ledger-wrap` between 768 and 850. No action hidden (catalog rows only navigate). Revisit after a
browser measurement; tighten padding before the 12rem chip.

## Nitpicks / notes

- `docs/ui.md` now documents `portfolio-table--actions`; the padding/white-space citations are
  correct (`PortfolioPage.css:456`, `:463`).
- The pinned odd-row cell uses solid `--paper` over the sheet halftone, a faint seam accepted by the
  design ("repeats the row background").
- `table.`-qualified `:nth-child(n)` rules exist only to beat `index.css`; they are deliberate but
  opaque.
- The design's header counts ("six stylesheets / four components") are off by one; the checklist
  and code are complete. The design document was not edited.

## Verified

- All checklist files and `data-label` values (48 total) are present and verbatim.
- Floors: catalog 640, portfolio 760, coefficients 640, sync 920.
- Sticky columns only on positions, orders and coefficients; transactions excluded.
- Wrapper frames only at 768+; no double framing.
- No new tokens, hex literals, comments, tests, behavior, copy, routes, or `src/api` changes.
- `typecheck`, `lint`, `knip`, `build`, and 64 tests pass.
