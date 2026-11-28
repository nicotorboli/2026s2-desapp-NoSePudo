# Implementation log — P1 fixes from review

Branch: `redesign-front`. Scope agreed with the user: P1 only, plus summary-card
placeholders and the `docs/ui.md` drift. P2-1..11 stay in the backlog.

## Tests added before implementation

- `frontend/src/pages/PortfolioPage/PortfolioPage.test.tsx` — `deferred<T>()` helper and one
  test: during the first load the page renders `role="status"` with `Cargando tu patrimonio...`,
  does not render `Aún no poseés tokens de jugadores`, and the summary cards show `—` instead of
  `0.00`.
- `frontend/src/components/AuthModal/AuthModal.test.tsx` — five tests: Escape calls `onClose`,
  body scroll locks and restores, the overlay is `tabIndex={-1}`, Tab/Shift+Tab wrap inside the
  dialog, and focus returns to the previously focused element on close.

These tests were not modified after implementation. One of them failed on the first
implementation pass (focus restore): React's `autoFocus` ran before the effect captured
`document.activeElement`. The implementation was changed, not the test.

## Changes

- `frontend/src/pages/PortfolioPage/PortfolioPage.tsx`
  - Added `isInitialLoading = isLoading && portfolio === null` (first load only, so pagination
    and post-cancel refreshes keep the table visible).
  - Summary cards render `—` in values, performance badge and position count while loading.
  - Added a `role="status"` loading block with a spinner above the tab bodies; all three tabs are
    gated with `!isInitialLoading`.
- `frontend/src/pages/PortfolioPage/PortfolioPage.css` — `.portfolio-page__loading`,
  `.portfolio-page__spinner`, `@keyframes portfolio-page-spin`, mirroring the existing
  `PlayerListPage` pattern and using existing tokens.
- `frontend/src/components/AuthModal/AuthModal.tsx`
  - `dialogRef`, `onCloseRef`, and an effect on `isOpen` that: saves the previously focused
    element, locks `body` overflow, focuses the first input after capture, traps Tab/Shift+Tab
    over the dialog's focusables, closes on Escape, and restores overflow and focus on cleanup.
  - Overlay button is `tabIndex={-1}`; the `autoFocus` attribute was replaced by the explicit
    focus above so focus restoration targets the real trigger.
- `frontend/src/components/admin/CoefficientSection/CoefficientSection.css` — added the
  `:disabled` state (paper-deep background, muted border/text, `cursor: not-allowed`).
- `docs/ui.md`
  - Loading/state table: `PortfolioPage` now cites the first-load gate; `P2PCreatePage` cites its
    existing `role="status"` block instead of "button label only".
  - Loading facts and known gaps: removed the false "no loading UI" claims; documented that
    portfolio gates the first load only and keeps tables visible on pagination/refresh.
  - Refreshed stale line refs: `P2PCreatePage` root/link/error/empty/success/unauthorized,
    `PortfolioPage` classes/error/empty/`toLocaleString`, `AuthModal` submit/error/close,
    `PlayerTrade.css` media query, `PortfolioPage.css` scroll wrapper.

## Verification

- `npm run typecheck` — clean.
- `npm run lint` — clean.
- `npm run test` — 64 passed (16 files): 58 pre-existing + 6 new.
- `npm run build` — clean.
- `npm run knip` — fails on three pre-existing unused exported types in
  `src/api/orders.ts` (`ExecutionDTO`, `OrderResponseDTO`, `CancelOrderResponseDTO`), which are
  referenced nowhere outside that file at `HEAD` either. Not touched: outside this plan's scope.

## Not done (backlog)

P2-1..5 shared page-sheet/ledger/stamp-button primitives in `index.css`, P2-6 hover/active tab
specificity, P2-7 pager placement, P2-8..11 responsive/contrast/motion/focus-halo (need a rendered
browser QA pass first). If P2-1..5 land later, the new `.portfolio-page__loading`/spinner and
`portfolio-page-spin` keyframes should fold into the shared `.sheet-empty`/single `spin`.
