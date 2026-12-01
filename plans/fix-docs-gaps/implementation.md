# Documentation gaps — implementation

Documentation-only change; no production code or tests were modified.

## Modified files

- `docs/errors.md` — corrected the `errors.New` inventory from 77 to 76 and the per-package counts (`controller` 4, `persistence/dao` 4); re-anchored the sentinel, translation, and `p2pStatusFor` line references; replaced the stale "Known gaps" entries with the current P2P mappings.
- `docs/domain.md` — re-anchored the scoring and P2P references that moved with the coefficient-refresh and P2P work.
- `docs/designs/2026-11-30-coefficient-refresh-batch-reads.md` — status `implemented`, file checklist ticked, line references re-anchored after implementation.
- `docs/designs/2026-11-25-p2p-price-units.md` — status `implemented`, file checklist ticked, stale controller/openapi line references updated.
- `plans/coefficient-refresh-batch-reads/implementation.md` — verification now records the human-run Docker-backed tests as passed; the design-doc note reflects the later status/checklist update.
- `plans/coefficient-price-refresh/implementation.md` — verification now records the human-run Docker-backed tests as passed.
- `plans/p2p-p1/implementation.md`, `plans/p2p-p2/implementation.md` — the stale "docs/errors.md known gaps" follow-ups are marked resolved.
- `plans/fix-docs-gaps/implementation.md` — this file.

## Verification

- No code, schema, contract, or test files changed.
- References were checked against the current tree with `grep -n` / `nl -ba` before editing.
