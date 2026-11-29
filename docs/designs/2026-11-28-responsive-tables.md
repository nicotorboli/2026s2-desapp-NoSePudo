# 2026-11-28 — Responsive ledger tables and detail-page spacing

Stop tables from overflowing at laptop widths and from hiding row actions, turn every ledger into
label/value cards below 768px, equalize the position and credit chips, center the Score column,
widen the P2P receipt off the ink margin, and open a gap between the player card and the score
card. Presentation only: no behavior, request, state, copy, route, or test change.

## Route and placement

No route change. The `View` union stays at `frontend/src/App.tsx:13` and the `?token=` read at
`App.tsx:22-29` is untouched.

The change lives in six existing stylesheets and four existing components: catalog and ranking
(`PlayerTable.css`, imported by `RankingPage.tsx:5`), portfolio tables (`PortfolioPage.css`),
admin coefficient table (`CoefficientSection.css`), admin sync log (`SyncSection.css`), the P2P
receipt (`P2PSessionPage.css`), the score bar (`ScoreBar.css`), and the detail-page stacking
(`PlayerCard.css`).

The reported cause of the overflow is measurable: the orders table is not bound by its 900px floor
(`PortfolioPage.css:158`) but by ten `white-space: nowrap` headers (`PortfolioPage.css:175`) plus
21px side padding per cell (`PortfolioPage.css:169`, `:179`), which needs about 1200px at a 1200px
viewport.

## Component tree (reuse vs create)

```text
PlayerTable                 reuse, frontend/src/components/PlayerTable/PlayerTable.tsx:28
├── ScoreBar                reuse, frontend/src/components/ScoreBar/ScoreBar.tsx:8
RankingPage                 reuse, frontend/src/pages/RankingPage/RankingPage.tsx:93
PortfolioPage               reuse, frontend/src/pages/PortfolioPage/PortfolioPage.tsx:210
CoefficientSection          reuse, frontend/src/components/admin/CoefficientSection/CoefficientSection.tsx:130
SyncSection                 reuse, frontend/src/components/admin/SyncSection/SyncSection.tsx:348
P2PSessionPage              reuse, frontend/src/pages/P2PSessionPage/P2PSessionPage.tsx:290
PlayerCard / PlayerScore    reuse, frontend/src/pages/PlayerDetailPage/PlayerDetailPage.tsx:145-146
```

| Node | Reuse or create | File | Reason |
| --- | --- | --- | --- |
| all tables, cards, receipt | reuse | cited above | CSS rules plus `data-label` attributes; no component is created, extracted, or removed |

## State ownership (local/context/URL)

No state is added, moved, or removed. No timer, interval, or request is introduced, so there is
nothing to clean up.

| State | Owner | Why |
| --- | --- | --- |
| table sort, page, filters | existing pages | unchanged |
| session user | `AuthContext` | unchanged |

## src/api functions

None. No function, endpoint, or URL string changes. `ScoreBar.tsx:20` stays the only inline style
in `frontend/src`.

## States matrix

Markup and copy keep their current shape in every state; only column metrics and the mobile card
form change.

| State | Render | Copy or behavior | Citation |
| --- | --- | --- | --- |
| loading | unchanged spinner or text block | unchanged | `PlayerListPage.tsx:111`, `PortfolioPage.tsx:188` |
| empty | unchanged `sheet-empty` blocks | unchanged | `PortfolioPage.tsx:197`, `:275`, `:345` |
| error | unchanged alert blocks | unchanged | `PortfolioPage.tsx:109`, `PlayerListPage.tsx:118` |
| unauthorized | unchanged gates | unchanged | `PortfolioPage.tsx:74`, `P2PSessionPage.tsx:80` |
| expired | unchanged | unchanged | `P2PSessionPage.tsx:129` |
| success | same rows, cards on mobile, pinned action on desktop | unchanged | `PlayerTable.tsx:67`, `PortfolioPage.tsx:225` |

## BEM blocks and tokens

One new element class, owned by `frontend/src/components/PlayerTable/PlayerTable.css`:
`player-table__cell--score` on the Score header and cell of both tables (`PlayerTable.tsx:44`,
`:77`, `RankingPage.tsx:100`, `:140`), with `text-align: center`. `ScoreBar` is `inline-flex`, so
it centers without markup change.

Extended rules, all existing blocks:

- Mobile card form, below 768px, repeated per table block (`.player-table`, `.portfolio-table`,
  `.coefficient-section__table`, `.sync-section__table`): the `thead` is clipped, not
  `display: none`; `table`, `tbody`, `tr`, `td` become `display: block`; each `tr` is a
  `--rule-thin` paper card with `--s2` vertical rhythm; each `td` is a flex line with
  `td::before { content: attr(data-label) }` in `--t1` uppercase `--ink-muted` on the left and the
  value on the right, separated by `--paper-edge` rules. The wrappers (`ledger-wrap`,
  `.portfolio-page__table-wrapper`, `.coefficient-section__table-wrapper`,
  `.sync-section__table-wrapper`) drop their border and hard shadow below 768px so cards are not
  double-framed.
- At 768px and up the table display is restored with the floors and the pinned column:
  `.player-table` `780px` → `640px` (`PlayerTable.css:6`) with catalog cells at
  `var(--s2) var(--s1)` instead of `var(--s2) var(--s3)` (`index.css:100`), `.portfolio-table`
  `900px` → `760px` (`PortfolioPage.css:158`) with wrapping headers (`PortfolioPage.css:175`) and
  `var(--s2) var(--s2)` cell padding (`:169`, `:179`), `.coefficient-section__table` `720px` →
  `640px` (`CoefficientSection.css:38`).
- Sticky action column, only in the three tables that own a row button: portfolio positions
  (`PortfolioPage.tsx:255-263`), portfolio orders (`:326-334`), coefficients
  (`CoefficientSection.tsx:167-177`). Not the transactions table. Each pinned cell repeats the row
  background (`--paper` on odd rows, `--paper-deep` on `nth-child(even)` and the `--press` tint on
  hover, matching `index.css:110-116`) and carries `box-shadow: inset 2px 0 0 var(--ink)` as its
  edge. The containers already scroll (`index.css:66-72`, `PortfolioPage.css:148-154`).
- `.player-table__position` gains `min-width: 8.5rem` and `text-align: center`
  (`PlayerTable.css:62`); `Mediocampista` is the longest label (`translations.ts:4`).
- `.player-table__credits` and `.portfolio-table__badge--positive` / `--negative` gain
  `min-width: 12rem` and `text-align: center` (`PlayerTable.css:52-60`,
  `PortfolioPage.css:225-243`). The portfolio chip carries four decimals
  (`PortfolioPage.tsx:252`), so 12rem is the smallest round width that holds
  `+12.345,6789 Créditos`; it is a minimum, not a fixed width, so larger amounts grow instead of
  clipping.
- `.score-bar` `min-width: 10rem` → `8.5rem` (`ScoreBar.css:5`), recovering the column width the
  12rem credit chip costs.
- `.p2p-session` `max-width: 680px` → `960px`, still centered (`P2PSessionPage.css:1-6`).
- `.player-card` `margin-bottom: var(--s3)` → `var(--s4)` (`PlayerCard.css:4`); the card is rendered
  only at `PlayerDetailPage.tsx:145`.

Tokens used are existing only: `--s1`-`--s4`, `--paper`, `--paper-deep`, `--paper-edge`,
`--press`, `--ink`, `--ink-muted`, `--t1`, `--t2`, `--rule-thin`. No new token and no new hex
literal.

## 768px behavior

Mobile-first, one breakpoint. Base is the label/value card list; `@media (min-width: 768px)`
restores `display: table` and adds the floors and the pinned action column. Four new
`min-width: 768px` queries (`PlayerTable.css`, `PortfolioPage.css`, `CoefficientSection.css`,
`SyncSection.css`) take the count from 8 to 12, all at `docs/ui.md:153-167`.

Approved catalog target: the table fits without horizontal scroll from 850px of viewport. Between
768px and 850px it scrolls inside `ledger-wrap`, where no row action can be hidden because the
catalog rows only navigate on click; below 768px it is cards. The 850px figure is an estimate until
measured with the seeded player data; if it does not hold, tighten the catalog cell padding further
before touching the 12rem credit chip.

The detail grid stays one column below 768 (`PlayerDetailPage.css:78-82`) and the P2P grid stacks
(`P2PSessionPage.css:364-372`); the 960px receipt cap only binds above 960px of viewport.

## Accessibility

No new control and no new focus target. Sticky cells keep DOM order, so tab order is unchanged and
a focused `Operar`/`Cancelar`/`Guardar` button stays visible because the browser scrolls the
wrapper, not past the pinned cell. The focus halo (`index.css:227-231`) and the row keyboard
contract (`PlayerTable.tsx:58-65`, `RankingPage.tsx:117-125`) are untouched.

Accepted trade-off: changing `display` on table elements makes some browsers drop the implicit
row/cell roles, so header-to-cell association is weakened below 768px. `data-label` is the visual
and textual substitute. No explicit `role="row"` / `role="cell"` attributes are added. The catalog
and ranking rows already declare `role="button"` with `aria-label` (`PlayerTable.tsx:54-66`), so
they keep one accessible name per row; the `thead` is clipped rather than removed so the header
text stays in the tree.

## New copy

None. Every `data-label` value is copied verbatim from the header string already rendered beside
it, including `Nombre del jugador`, `Club / Liga`, `Precio Promedio`, `Coeficiente actual` and
`Nuevo coeficiente`.

## File checklist

Pass 1 — catalog and ranking (4 files):

- [ ] `frontend/src/components/PlayerTable/PlayerTable.css` — mobile cards, floors and padded-down cells in the 768 query, score centering, 8.5rem position badge, 12rem credit chip
- [ ] `frontend/src/components/PlayerTable/PlayerTable.tsx` — `data-label` on six cells (`:67-86`), `player-table__cell--score` at `:44` and `:77`
- [ ] `frontend/src/pages/RankingPage/RankingPage.tsx` — `data-label` on five cells (`:126-142`), `player-table__cell--score` at `:100` and `:140`
- [ ] `frontend/src/components/ScoreBar/ScoreBar.css` — `min-width: 8.5rem`

Pass 2 — portfolio and coefficients (4 files):

- [ ] `frontend/src/pages/PortfolioPage/PortfolioPage.css` — mobile cards, compact ledger and pinned action at 768, 12rem Rendimiento chips
- [ ] `frontend/src/pages/PortfolioPage/PortfolioPage.tsx` — `data-label` on 25 cells (`:229-263`, `:299-334`, `:365-384`)
- [ ] `frontend/src/components/admin/CoefficientSection/CoefficientSection.css` — mobile cards, floor 640, pinned action at 768
- [ ] `frontend/src/components/admin/CoefficientSection/CoefficientSection.tsx` — `data-label` on five cells (`:143-177`)

Pass 3 — sync log (2 files):

- [ ] `frontend/src/components/admin/SyncSection/SyncSection.css` — mobile cards for `.sync-section__table`
- [ ] `frontend/src/components/admin/SyncSection/SyncSection.tsx` — `data-label` on seven cells (`:364-374`)

Pass 4 — polish and documentation (3 files):

- [ ] `frontend/src/pages/P2PSessionPage/P2PSessionPage.css` — receipt cap 960px
- [ ] `frontend/src/components/PlayerCard/PlayerCard.css` — card-to-score gap `var(--s4)`
- [ ] `docs/ui.md` — section 5: mobile card form, floors moved into the 768 query, query count 8 → 12; `docs/ui.md:184` no longer states that the catalog table has no media query

## Non-goals

- The 13-column statistics history keeps its `ledger-scroll` wrapper and 820px floor
  (`PlayerStatistics.css:121-124`); it cannot fit the 62% detail column (`docs/ui.md:171-174`).
- Quote, score and statistics histories keep plain table form and scroll inside `ledger-scroll`;
  the seven tables named in the checklist (catalog, ranking, three portfolio tabs, coefficients,
  sync log) become cards below 768px.
- No column is hidden, no amount loses its `Créditos` label, no copy is reworded, and no state,
  request, route, dependency, `src/api` function, or test changes.
- No explicit ARIA table roles are added; the header-association loss below 768px is accepted and
  recorded above.
- Order cards on mobile keep all ten fields (`PortfolioPage.tsx:299-334`); no data is hidden and no
  field is merged on a phone. If a card proves too tall in use, a later CSS-only change can group
  `Total`, `Ejecutados` and `Restantes` onto one line without touching copy or markup.
- The cash cards (`PortfolioPage.tsx:118-146`), the quote price and the `player-trade` summary
  amounts keep their natural width; they are display-size text, not chips.
