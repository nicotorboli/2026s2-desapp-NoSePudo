# Review — P0 + P1 testing

Date: 2026-12-02
Reviewer: review subagent, with parent verification
Plan: `plans/p0-p1-testing/plan.md`
Implementation: `plans/p0-p1-testing/implementation.md`

## Verdict

**Approve with follow-ups.** The test suite is broad and matches the plan's layer rules. One blocker and one high-severity test-structure issue were fixed in the new test files; the remaining items are documented production defects or low-value assertion refinements.

No production file was modified.

## Findings

### Fixed

| Severity | Finding | Resolution |
| --- | --- | --- |
| Blocker | `service/p2p_test.go` asserted `trade.ExecutedAt == injected clock`, but `TradeSql.Insert` lets the DB default win. The test would fail in a Docker-capable run. | Assertion changed to require a non-zero `ExecutedAt`, matching the repository test and current behavior. The production defect remains recorded. |
| High | `service/p2p_expiration_test.go` started its own Postgres container inside a test instead of reusing the service harness. | Real-session expiry test moved to `service/p2p_expiration_postgres_test.go` in `package service_test`, reusing `marketFixture` and the shared container. The internal file keeps the fake-repository loop tests and the nil-DB log test. |

### Open — documented, not fixed

| Severity | Finding | Reason |
| --- | --- | --- |
| High | `P2PSessionPage` 409/410 accept messages are cleared by the immediate reload. Tests assert the reload and terminal view, not the swallowed message. | Production bug, out of scope for a tests-only task. Recorded in `implementation.md`. |
| Medium | `TradeSql.Insert` does not persist the injected `ExecutedAt`. | Production bug; service and repository tests now accept the current DB-timestamp behavior. |
| Medium | Non-seller P2P cancel returns an ad-hoc `errors.New`; the repository test only asserts a non-nil error. | Production bug; sentinel cannot be asserted yet. |
| Medium | Some DAO nil-transaction tests assert only `err != nil`. | The sentinels are unexported; assertions are intentionally loose. |
| Low | Some plan cases are only nominally covered: expired-terminal cancel, visible 409/410 message, unreachable `PlayerTrade` insufficient-token branch, one-argument `setAuthToken(null)`. | Either production behavior makes them unreachable or the current behavior is documented instead of encoded as desired. |
| Low | Lock-order repository test relies on auto-increment ordering and fatal guards. | Deterministic in the current fixture but not the strongest possible setup. |
| Low | `market_orders_test.go` duplicates some assertion helpers from `p2p_helpers_test.go`. | Intentional for parallel-agent file ownership; prefixes prevent collisions. |

## Verification performed

- `./scripts/pre-commit.sh` → `0 issues`
- `go vet ./...` → pass
- `golangci-lint run ./...` (v2.14.0) → `0 issues`
- Go unit packages (`model`, `controller`, `dto`, `httphandler`, `middleware`, `server`, `configuration`, `adapters/...`) → pass
- `go test -c` for `dao`, `repository`, `service`, `test/e2e` → all compile
- Frontend `npx vitest run` → 23 files, 172 tests passed
- Frontend coverage → statements 77.37%, branches 72.33%, functions 68.57%, lines 77.71%
- `npx tsc --noEmit`, `npx eslint .`, `npx knip` → pass
- `git diff --stat` → empty; only the 19 new test files and `plans/p0-p1-testing/` are untracked

## Docker limitation

DAO, repository, service and e2e suites were compiled but not executed because Docker is unavailable in this environment. They must be run with `make test-integration`, `make test-e2e` and `make test-all` on a Docker-capable machine before merge.

## Recommended follow-ups

1. Fix the `TradeSql.Insert` timestamp defect and update both service/repository assertions to the injected clock.
2. Fix the P2P 409/410 message clearing and add a visible-message assertion.
3. Introduce a sentinel for non-seller P2P cancellation and tighten the repository assertion.
4. Run the Docker-backed suites and resolve any runtime-only failures.
5. Consider a shared P2P expiry fixture once the service package gains a common test main.
