# UI reference

What the React frontend looks like today: tokens, styling convention, inventory, routing, the
one breakpoint, which states each surface implements, and the rules that hold with their known
exceptions. Every claim is checkable against the code; citations are `path:line`.

Run the inventory from the repository root:

```bash
find frontend/src -type f \( -name '*.tsx' -o -name '*.css' \) -not -name '*.test.tsx' | sort
```

Reality check: an earlier inventory expected 12 component folders. There are 15 (11 top-level
plus 4 under `components/admin/`), each with one `.tsx` and one `.css`. Pages are 7, as expected.

## 1. Palette and tokens

`frontend/src/index.css:1-13` defines one `:root` block with the font stack, the palette, the type
scale, spacing, grid, rule, motion, focus, and texture tokens. It is the only `:root` in
`frontend/src`. Spacing, type, and colour come from tokens; only intrinsic sizes (table minimum
widths, stamp padding) remain literal `px`/`rem`. There is no theme switch.

| Token | Value | Role in practice |
| --- | --- | --- |
| `--press` | `#e83b20` | primary accent at 8°; stamp fills and rules |
| `--press-ink` | `#b02918` | red text on paper |
| `--gold` | `#dcb207` | foil accent at 60.5°, Navbar title and brand |
| `--green` | `#1a9e57` | positive fills at 145.5° |
| `--green-ink` | `#11703c` | positive text on paper |
| `--teal` | `#17a2b8` | secondary accent at 198°, Navbar links |
| `--violet` | `#7b2fb0` | admin accent at 283°: section header rules, session edge, logout hover |
| `--paper` | `#f4ead8` | 60% surface: sheets and text on ink |
| `--paper-deep` | `#e7d7bb` | alternating rows and wells |
| `--paper-edge` | `#d8c4a0` | die-cut edges |
| `--ink` | `#0d0b09` | 30% surface: cover, type, rules |
| `--ink-2` | `#2a2521` | cover gradient top |
| `--ink-muted` | `#5c5348` | secondary text on paper |

The palette is the golden-angle set anchored on `--press`. The old `--ink-blue`, `--golden`,
`--radiant-orange`, `--green-forest` and `--orange-green` aliases were removed in P8; every
stylesheet now uses the token names directly.

The block also defines `--t1`-`--t7` and `--display` at `index.css:6`, Fibonacci spacing
`--s0`-`--s5` plus the `--hair` quarter step at `index.css:7`, grid tokens (`--page`, `--gutter`,
`--split`) at `index.css:8`, rules and print tokens (`--rule`, `--shadow-hard`, `--shadow-press`,
`--radius`, `--tilt`) at `index.css:9`, motion tokens (`--motion`, `--lift`) at `index.css:10`,
the focus halo at `index.css:11`, and textures (`--halftone`, its 6px `--halftone-tile`, `--grain`)
at `index.css:12`. The body tiles the paper halftone over the grain on the ink cover at
`index.css:27-36`.

Typeface: Space Grotesk is the base family, declared as `--font-body` at
`frontend/src/index.css:4` and applied to `:root` at `index.css:2` and `body` at `index.css:32`;
Anton is the display face, `--font-display` at `index.css:4`, and it drives the base `h1`-`h3`
rule at `index.css:49-55`. Both are the only families loaded from Google Fonts by the `<link>` in
`frontend/index.html:6`. Space Grotesk ships 300-700 and no italic. Fonts are requested from the
network at page load; there is no self-hosted fallback.

All hard-coded colours now live in the token block. The 23 CSS files under `frontend/src` contain 13
hex literals, all inside the `:root` palette at `index.css:5`; the other 22 files are hex-free.
`body` reads `--ink` at `index.css:29` and `--paper` at `index.css:33` instead of the old `#16241b`
and `#232742`. Keep it that way: new work takes an existing token.

## 2. BEM convention

Classes are plain global CSS, one file per folder, imported by that folder's component. The
intended block name is the folder name in kebab-case, with `block__element` and
`block--modifier` for the rest. Example: `PlayerListPage` imports its stylesheet at
`frontend/src/pages/PlayerListPage/PlayerListPage.tsx:11` and renders
`className="player-list-page"` at `PlayerListPage.tsx:96`.

Verified exceptions where the block name differs from the folder:

| Folder | Actual block(s) | Citation |
| --- | --- | --- |
| `PlayerStatistics/` | `player-stats` | `frontend/src/components/PlayerStatistics/PlayerStatistics.tsx:27` |
| `PlayerTable/` | `player-table-container`, `player-table` | `frontend/src/components/PlayerTable/PlayerTable.tsx:28`, `:29` |
| `P2PCreatePage/` | `p2p-create` | `frontend/src/pages/P2PCreatePage/P2PCreatePage.tsx:141` |
| `P2PSessionPage/` | `p2p-session` | `frontend/src/pages/P2PSessionPage/P2PSessionPage.tsx:288` |
| `AdminFeedback/` | `admin-status`, `admin-dialog` | `frontend/src/components/admin/AdminFeedback/AdminFeedback.tsx:13`, `:46` |
| `PortfolioPage/` | `portfolio-page`, `portfolio-card`, `portfolio-table` | `frontend/src/pages/PortfolioPage/PortfolioPage.tsx:101`, `:116`, `:210` |

The app shell block `.app-container` lives in `frontend/src/index.css:44`, outside any folder.
`index.css:51-212` also owns the shared presentational primitives: `.page-sheet` for the paper
sheet shell, `.ledger*` for tables, `.stamp-button` for stamped controls, `.spinner` with the one
`@keyframes spin`, and `.sheet-empty*` for data-empty blocks. These are global utilities, not
components, and pages compose them with their BEM block names.
`AdminFeedback` is the only folder that exports two components (`StatusMessage`,
`ConfirmDialog`), and its CSS defines two blocks. Because CSS is global, a block name is a
namespace: new blocks must not collide with the 27 existing block prefixes.

## 3. Inventory

Component files: 15 `.tsx`, 15 folders — 11 top-level and 4 under `components/admin/`. Every
folder has exactly one component `.tsx` and one `.css` (test files excluded).

| Top-level component | Responsibility |
| --- | --- |
| `AuthModal/` | Login/register dialog; validates fields and maps 401/409 to Spanish messages. |
| `Navbar/` | Top bar: view buttons, authenticated links, admin link, session email and logout. |
| `Pagination/` | Previous/next controls with page and total; renders nothing when there is at most one page and no rows. |
| `PlayerCard/` | Read-only player identity card: club, position, shirt number, league, nationality, dates. |
| `PlayerFilter/` | Search, league, club and position inputs; resets to page 1 on change. |
| `PlayerQuote/` | Current quote, quote history table, and lookup by date. |
| `PlayerScore/` | Score bar, percentile, league coefficient, strategy name, score history. |
| `PlayerStatistics/` | Latest statistics grid and history table, with a current/history tab. |
| `PlayerTable/` | Catalog table with name and score sorting, position badges and credit price. |
| `PlayerTrade/` | Buy/sell order form, market/limit choice, validation, feedback, order book. |
| `ScoreBar/` | Score percentage bar; renders `N/R` when the score is null. |

| Admin component | Responsibility |
| --- | --- |
| `AdminFeedback/` | Shared `StatusMessage` (success/error/info) and `ConfirmDialog` primitives. |
| `CoefficientSection/` | League coefficient table with per-row load, edit and save. |
| `StrategySection/` | Scoring strategy list, weight tables, and activation with confirmation. |
| `SyncSection/` | Sync schedules (enable, interval), manual runs, polling, and recent run history. |

Pages: 7 `.tsx`, 7 folders, each with one `.css`.

| Page | Responsibility |
| --- | --- |
| `AdminPage/` | Superuser gate and layout; composes the three admin sections. |
| `P2PCreatePage/` | Sell-side P2P offer form over portfolio positions; produces a shareable `?token=` link. |
| `P2PSessionPage/` | Buyer/seller view of one P2P session: countdown, accept, cancel, terminal states. |
| `PlayerDetailPage/` | Player detail layout; composes card, score, quote, statistics and trade widget. |
| `PlayerListPage/` | Catalog with filters, sortable table, pagination, loading/empty/error states. |
| `PortfolioPage/` | Cash summary, positions, open orders with cancel, and paginated transactions. |
| `RankingPage/` | Score ranking with chunked loading (100 rows per request, 25 per page). |

Outside those folders: `App.tsx` (view switch), `main.tsx` (root render),
`context/AuthContext.tsx` (JWT user state), `index.css` (tokens and shell), `api/` (seven
modules), and `utils/` (`format.ts`, `leagues.ts`, `translations.ts`). There is no shared UI
primitive folder beyond `AdminFeedback`; markup patterns are duplicated per page.

## 4. Routing

There is no router. `react-router` is not a dependency; `frontend/package.json` lists only
`axios`, `react`, and `react-dom` as dependencies. `frontend/src/App.tsx:13` declares a `View`
union of seven strings, and `App.tsx:16` holds the current view in `useState`. Navigation is a
callback:
`Navbar` receives `onNavigate` at `App.tsx:55-59`, and `App.tsx:61-94` conditionally renders one
page per view. Selecting a player sets local state (`App.tsx:36-39`); browser back/forward is
not supported, and a reload returns to the catalog except for the P2P session opened through
`?token=`.

The one URL input is the P2P token. On mount, `App.tsx:22-29` reads `?token=` from
`window.location.search` and switches to `p2p-session`. `P2PCreatePage` builds that link as
`${origin}/?token=${token}` at `frontend/src/pages/P2PCreatePage/P2PCreatePage.tsx:120-121`.
The parameter is read only on initial load; nothing removes it from the address bar after the
session ends.

## 5. Responsive

There are twelve `min-width: 768px` queries under `frontend/src` plus one
`prefers-reduced-motion` query:

```bash
grep -rn "@media" frontend/src
# frontend/src/index.css:245                                    (min-width: 768px, .page-sheet, .ledger-wrap)
# frontend/src/index.css:256                                    (prefers-reduced-motion: reduce)
# frontend/src/pages/PortfolioPage/PortfolioPage.css:420         (min-width: 768px, ledger tables, pinned action)
# frontend/src/pages/AdminPage/AdminPage.css:165                 (min-width: 768px, sticky nav)
# frontend/src/pages/PlayerDetailPage/PlayerDetailPage.css:92
# frontend/src/pages/PlayerListPage/PlayerListPage.css:66
# frontend/src/pages/P2PSessionPage/P2PSessionPage.css:364
# frontend/src/components/PlayerFilter/PlayerFilter.css:66
# frontend/src/components/Pagination/Pagination.css:25
# frontend/src/components/PlayerTrade/PlayerTrade.css:514
# frontend/src/components/PlayerTable/PlayerTable.css:159        (min-width: 768px, catalog and ranking)
# frontend/src/components/admin/SyncSection/SyncSection.css:365
# frontend/src/components/admin/CoefficientSection/CoefficientSection.css:165
```

768px remains the only layout breakpoint and mobile is the default layout. `.page-sheet` owns the
sheet padding step: `var(--s3) var(--s2)` below 768px and `var(--s4) var(--s3)` above it, so catalog,
detail, ranking, portfolio, admin, and P2P sheets step together. `PlayerDetailPage.css:92` switches
the detail grid from one column to `minmax(0, 1.618fr) minmax(0, 1fr)`; the trade column no longer
has a 360px floor, and the quote ledger scrolls inside `ledger-scroll` instead of being crushed.
`PlayerListPage.css:66` turns its header into the `--split` grid: the title sits in the wide column
and the subtitle is the narrow press block, rotated. `PlayerFilter.css:66` replaces the `auto-fit`
columns with four equal flexible tracks plus the auto-width reset stamp. `Pagination.css:25` puts
the footer on one `auto 1fr auto` row. `PlayerTrade.css:514` splits the order book into
`repeat(2, minmax(0, 1fr))`. `P2PSessionPage.css:364` restores the three-column participants row
and the two-column receipt grid; below 768px the participants stack and the arrow sits between
them. `AdminPage.css:165` makes the section nav sticky only on desktop and sets the anchor
`scroll-margin-top`; on mobile the nav is static, so anchors cannot hide under a wrapped nav.

Below 768px the catalog and ranking tables (`PlayerTable.css`), the three portfolio tabs
(`PortfolioPage.css`), the coefficients table (`CoefficientSection.css`) and the sync log
(`SyncSection.css`) render as label/value cards: the `thead` is clipped rather than removed, the
`table`/`tbody`/`tr`/`td` elements become block-level, each row is a `--rule-thin` paper card, and
each cell is a flex line whose `td::before { content: attr(data-label) }` shows the header text on
the left and the value on the right, separated by `--paper-edge` rules. The `ledger-wrap`
(`index.css:66`) and `.portfolio-page__table-wrapper` (`PortfolioPage.css:420`) frames take their
border and hard shadow only at 768px and up, so the cards are not double-framed on a phone.

At 768px and up `display: table` is restored with floors: catalog `640px`
(`PlayerTable.css:162`), portfolio `760px` (`PortfolioPage.css:428`), coefficients `640px`
(`CoefficientSection.css:168`); the sync log keeps `920px` (`SyncSection.css:368`). Portfolio
positions/orders and the coefficients table pin their action column (`position: sticky`, `right: 0`,
`inset 2px 0 0 var(--ink)` edge); the transactions table does not. The `portfolio-table--actions`
modifier scopes that pinned column to positions and orders. Portfolio headers wrap
(`white-space: normal`) and its cell padding is `var(--s2) var(--s2)` (`PortfolioPage.css:456`,
`:463`); catalog cells use `var(--s2) var(--s1)` (`PlayerTable.css:191`). The 12rem credit and
Rendimiento chip widths apply only at 768px and up; below 768px the card lines wrap instead of
overflowing.

Everything else adapts without breakpoints: `repeat(auto-fit, minmax(...))` grids in
`PlayerCard.css:72`, `PlayerStatistics.css:70`, `PortfolioPage.css:29`,
`StrategySection.css:128`, `SyncSection.css:41`; horizontal table scrolling through
`ledger-wrap`/`ledger-scroll` in `index.css`, `PortfolioPage.css:150`; and `min-width: 320px` on
`body` (`frontend/src/index.css:29`). Every previously fixed two-column grid stacks in its base
rule and splits at 768px, and the remaining wide tables scroll inside their wrappers.

## 6. State patterns

Six states are used across the app. The table lists only what the code actually renders; "—"
means the surface has no such state.

| Surface | Loading | Empty | Error | Unauthorized | Expired | Success |
| --- | --- | --- | --- | --- | --- | --- |
| `PlayerListPage` | `PlayerListPage.tsx:111` | `:131` | `:118` (retry) | — | — | table `:147` |
| `PlayerDetailPage` | `PlayerDetailPage.tsx:121` | delegated to children | `:128` | via `PlayerTrade.tsx:75` | via `PlayerTrade.tsx:252` | grid `:142` |
| `RankingPage` | `RankingPage.tsx:71` | `:84` | `:78` (no retry) | — | — | table `:90` |
| `PortfolioPage` | first load `PortfolioPage.tsx:188` | `:197`, `:275`, `:345` | `:109` | `:74` | — | `:61` |
| `P2PCreatePage` | `P2PCreatePage.tsx:207` | `:211` | `:150` | `:61` | — | `:156` |
| `P2PSessionPage` | `P2PSessionPage.tsx:101` | — | `:114`, `:305` | `:81` | `:130`, `:226` | `:183` |
| `AdminPage` | delegated to sections | delegated | delegated | `:16`, `:34` | — | delegated |
| `PlayerTrade` | book `PlayerTrade.tsx:492` | book `:500`, `:527` | `:326` | `:75` | `:252` | `:230`, `:243` |
| `PlayerQuote` | `PlayerQuote.tsx:89` | `:80`, `:91` | `:135` | — | — | `:141` |
| `PlayerStatistics` | — | `PlayerStatistics.tsx:25` | — | — | — | grid `:39` |
| `PlayerScore` | — | `PlayerScore.tsx:16` | — | — | — | `:20` |
| `ScoreBar` | — | `ScoreBar.tsx:9` (`N/R`) | — | — | — | — |
| `SyncSection` | `SyncSection.tsx:212`, `:343` | `:214`, `:345` | `:210`, `:341` | — | — | `:209` |
| `StrategySection` | `StrategySection.tsx:110` | `:112` | `:108` | — | — | `:107` |
| `CoefficientSection` | per row `CoefficientSection.tsx:148` | — | `:127` | — | — | `:126` |
| `AuthModal` | submit disabled `AuthModal.tsx:291` | — | `:220` | — | — | closes `:152` |

Facts behind the table:

- Loading. Most pages use a `role="status"` block with a spinner
  (`PlayerListPage.tsx:112`) or a plain text line (`P2PSessionPage.tsx:106`).
  `PortfolioPage` gates its tabs on the first load only (`PortfolioPage.tsx:188`), keeps the
  tables visible when paginating or refreshing after a cancel, and renders `—` in the summary
  cards until the first response arrives (`:119`). `P2PCreatePage` shows a text block while it
  loads positions (`P2PCreatePage.tsx:207`), and its submit label becomes
  `Generando Enlace...` (`:294`).
- Empty. Catalog, ranking, all three portfolio tabs, and the P2P form each render the shared
  `sheet-empty` block from `index.css`; `PlayerDetailPage` has none, and an empty score,
  statistics list, or quote is handled by the child component.
- Error. Load errors and action errors are separate. `PlayerListPage` offers a retry button
  (`:121-127`); `RankingPage` and `PlayerDetailPage` do not. Mutation feedback is a single
  `feedback` object in `PortfolioPage.tsx:24` and `PlayerTrade.tsx:36`, and a `message` object in
  the admin sections (`SyncSection.tsx:64`).
- Unauthorized. Two shapes: anonymous gate (`AdminPage.tsx:18`, `PortfolioPage.tsx:76`,
  `P2PCreatePage.tsx:63`, `P2PSessionPage.tsx:83`, `PlayerTrade.tsx:75`) and privilege gate
  (`AdminPage.tsx:36`, non-superuser). Catalog and ranking are public and have no gate.
- Expired. `P2PSessionPage` maps HTTP 410 on load to a message (`:39-40`), derives `isExpired`
  from status plus countdown (`:130`), renders the expired card (`:226-244`), and maps 410 on
  accept (`:146-148`). `PlayerTrade` maps 401 to "Tu sesión ha expirado" and reopens auth
  (`PlayerTrade.tsx:252-257`). `AuthContext` drops a JWT whose `exp` has passed
  (`frontend/src/context/AuthContext.tsx:71-77`). No other surface has an expired state.
- Success. P2P creation replaces the form with a success card (`P2PCreatePage.tsx:156-205`);
  P2P accept renders a trade receipt (`P2PSessionPage.tsx:183-223`); order placement and cancel
  show inline alerts (`PlayerTrade.tsx:230`, `PortfolioPage.tsx:61`); auth success closes the
  modal (`AuthModal.tsx:152`); admin actions use `StatusMessage`.

Known gaps, stated as facts: `RankingPage` cannot retry; `PlayerDetailPage` silently degrades
failed statistics, score, and history requests to empty (`PlayerDetailPage.tsx:72-100`).
Expired or unavailable is distinguished from a generic failure only in `PlayerTrade` (401) and
`P2PSessionPage` (404, 410); every other surface collapses a rejected request into one message.

## 7. Rules and verified exceptions

### HTTP calls only through `src/api/`

```bash
grep -rn "from ['\"]axios" frontend/src --include=*.ts --include=*.tsx
# frontend/src/api/client.ts:1
```

The result is a single hit, in the shared client. All six endpoint modules import that client, and
components call typed functions such as `getPlayersRanking` (`PlayerListPage.tsx:43`) or
`acceptP2PSession` (`P2PSessionPage.tsx:136`). No component builds an API URL or imports axios.
Keep it that way: one typed function per endpoint in `src/api/<module>.ts`.

### No inline styles, with one verified exception

```bash
grep -rn "style={{" frontend/src --include=*.tsx
```

| Location | What it does | Assessment |
| --- | --- | --- |
| `frontend/src/components/ScoreBar/ScoreBar.tsx:20` | sets `width: ${width}%` | dynamic value; unavoidable without a CSS variable |

New components must not add more. Everything else, including the reserved-token note in
`PlayerTrade`, is a BEM class styled from its component stylesheet.

### UI copy is Spanish

User-facing copy is written in Spanish, and the document language is Spanish
(`frontend/index.html:2`, `lang="es"`). A few domain abbreviations stay in English: `Score`,
`Rating`, `ID`, `FOK`, `GTC`, and `N/R` (`PlayerTable.tsx:46`, `PlayerStatistics.tsx:113`,
`PlayerTrade.tsx:393`, `ScoreBar.tsx:10`). `frontend/src/utils/translations.ts` maps backend
enums (positions, stats) to Spanish labels; `frontend/src/utils/format.ts:61-74` maps order
statuses. There is no i18n library and no translation catalog: copy is written inline where it
is rendered. Never translate, paraphrase, or deduplicate these strings.

### Amounts render through `src/utils/format.ts`

`formatCredits`, `formatCreditDecimal`, and `parseCredits` are the only money formatters, used in
6 page and component files. Credits are decimal strings on the wire; `parseCredits` converts to
`number` for arithmetic (`format.ts:35-40`), `formatCredits` formats with at most two decimals and
a comma separator (`format.ts:42-54`), and `formatCreditDecimal` normalizes the API decimal string
without rounding (`format.ts:56-59`). Do not call `toFixed` to display a credit amount, and do not
build `${amount} Créditos` by hand; the label is added at the call site.

Related exceptions, not amounts: coefficients and weights use `toFixed` directly
(`CoefficientSection.tsx:151`, `StrategySection.tsx:33`, `PlayerScore.tsx:29`), and five dates
bypass `formatDateTime` with inline `toLocaleString`: `PlayerScore.tsx:50`,
`PlayerStatistics.tsx:12`, `PlayerCard.tsx:29`, `P2PSessionPage.tsx:207` (no locale argument),
and `PortfolioPage.tsx:366`. Prefer `formatDateTime` in new work.
