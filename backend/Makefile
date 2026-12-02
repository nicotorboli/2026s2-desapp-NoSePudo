-include app.env
export

SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c

MODULE := $(shell go list -m)
E2E := $(MODULE)/test/e2e
# -tags=integration para no perder los paquetes cuyos tests llevan build tag.
TESTED := $(shell go list -test -tags=integration -f '{{if not .ForTest}}{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}{{end}}' ./...)
PACKAGES := $(filter-out $(E2E),$(TESTED))

RACE ?= 1
COUNT ?= 1
SLOWEST ?= 5
COVER_MIN ?= 0
COVERDIR := coverage
REPORT := scripts/test-report.sh
COVER_REPORT := scripts/coverage-report.sh

ifeq ($(RACE),1)
RACE_FLAG := -race
else
RACE_FLAG :=
endif

COUNT_FLAG := $(if $(COUNT),-count=$(COUNT),)
COVER_FLAGS := -covermode=atomic -coverpkg=./...

.PHONY: help run require-jq require-docker test test-integration test-e2e test-all test-packages coverage coverage-unit coverage-integration coverage-e2e coverage-ci clean-coverage

help:
	@printf '%s\n' \
	  'NoSePudo backend' \
	  '' \
	  '  make run                start the server' \
	  '  make test               unit tests only, no Docker (no integration build tag)' \
	  '  make test-integration   tests with the integration build tag (Docker required)' \
	  '  make test-e2e           end-to-end tests only (Docker required)' \
	  '  make test-all           unit, integration and e2e tests in one run (Docker required)' \
	  '  make test-packages      show how packages are classified' \
	  '  make coverage-unit      unit coverage, merged table and HTML' \
	  '  make coverage-integration  integration coverage (Docker required)' \
	  '  make coverage-e2e       e2e coverage (Docker required)' \
	  '  make coverage           unit, integration and e2e coverage, merged table and HTML' \
	  '  make coverage-ci        exact CI command, writes coverage.out' \
	  '  make clean-coverage     remove generated coverage artifacts' \
	  '' \
	  'Variables: RACE=1 COUNT=1 SLOWEST=5 COVER_MIN=0' \
	  'Requires: go and jq; Docker for integration targets'

run:
	go run cmd/server/main.go

require-jq:
	@command -v jq >/dev/null 2>&1 || { \
	  echo '[ERROR] jq is required to format test output.' >&2; \
	  echo '        Install it with your package manager (for example: apt install jq).' >&2; \
	  exit 2; \
	}

require-docker:
	@docker info >/dev/null 2>&1 || { \
	  echo '[ERROR] Docker daemon is not reachable.' >&2; \
	  echo '        This target runs tests that start Postgres with testcontainers.' >&2; \
	  exit 2; \
	}

test: require-jq
	@test -n "$(PACKAGES)" || { echo '[ERROR] no test packages detected' >&2; exit 2; }
	@go test -json $(RACE_FLAG) $(COUNT_FLAG) $(PACKAGES) | LABEL=unit MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)

test-integration: require-jq require-docker
	@test -n "$(PACKAGES)" || { echo '[ERROR] no test packages detected' >&2; exit 2; }
	@go test -json -tags=integration $(RACE_FLAG) $(COUNT_FLAG) $(PACKAGES) | LABEL=integration MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)

test-e2e: require-jq require-docker
	@go test -json $(RACE_FLAG) $(COUNT_FLAG) ./test/e2e | LABEL=e2e MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)

test-all: require-jq require-docker
	@test -n "$(TESTED)" || { echo '[ERROR] no test packages detected' >&2; exit 2; }
	@go test -json -tags=integration $(RACE_FLAG) $(COUNT_FLAG) $(TESTED) | LABEL=all MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)

test-packages:
	@printf 'INTEGRATION (Docker required, build tag "integration")\n'
	@find internal -name '*_test.go' -exec grep -l '^//go:build integration' {} + 2>/dev/null | xargs -r -n1 dirname | sort -u | sed 's/^/  /' || true
	@printf 'UNIT (no Docker)\n'
	@find internal -name '*_test.go' -exec grep -L '^//go:build integration' {} + 2>/dev/null | xargs -r -n1 dirname | sort -u | sed 's/^/  /' || true
	@printf 'E2E (Docker required, separate package)\n  test/e2e\n'

coverage-unit: require-jq
	@test -n "$(PACKAGES)" || { echo '[ERROR] no test packages detected' >&2; exit 2; }
	@mkdir -p $(COVERDIR)
	@go test -json $(RACE_FLAG) $(COUNT_FLAG) $(COVER_FLAGS) -coverprofile=$(COVERDIR)/unit.out $(PACKAGES) | LABEL=unit MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)
	@MODULE="$(MODULE)" $(COVER_REPORT) --out $(COVERDIR)/merged.out --html $(COVERDIR)/index.html --min $(COVER_MIN) $(COVERDIR)/unit.out

coverage-integration: require-jq require-docker
	@test -n "$(PACKAGES)" || { echo '[ERROR] no test packages detected' >&2; exit 2; }
	@mkdir -p $(COVERDIR)
	@go test -json -tags=integration $(RACE_FLAG) $(COUNT_FLAG) $(COVER_FLAGS) -coverprofile=$(COVERDIR)/integration.out $(PACKAGES) | LABEL=integration MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)
	@MODULE="$(MODULE)" $(COVER_REPORT) --out $(COVERDIR)/merged.out --html $(COVERDIR)/index.html --min $(COVER_MIN) $(COVERDIR)/integration.out

coverage-e2e: require-jq require-docker
	@mkdir -p $(COVERDIR)
	@go test -json $(RACE_FLAG) $(COUNT_FLAG) $(COVER_FLAGS) -coverprofile=$(COVERDIR)/e2e.out ./test/e2e | LABEL=e2e MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)
	@MODULE="$(MODULE)" $(COVER_REPORT) --out $(COVERDIR)/merged.out --html $(COVERDIR)/index.html --min $(COVER_MIN) $(COVERDIR)/e2e.out

coverage: require-jq require-docker
	@test -n "$(PACKAGES)" || { echo '[ERROR] no test packages detected' >&2; exit 2; }
	@mkdir -p $(COVERDIR)
	@go test -json $(RACE_FLAG) $(COUNT_FLAG) $(COVER_FLAGS) -coverprofile=$(COVERDIR)/unit.out $(PACKAGES) | LABEL=unit MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)
	@go test -json -tags=integration $(RACE_FLAG) $(COUNT_FLAG) $(COVER_FLAGS) -coverprofile=$(COVERDIR)/integration.out $(PACKAGES) | LABEL=integration MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)
	@go test -json $(RACE_FLAG) $(COUNT_FLAG) $(COVER_FLAGS) -coverprofile=$(COVERDIR)/e2e.out ./test/e2e | LABEL=e2e MODULE="$(MODULE)" RACE="$(RACE)" SLOWEST="$(SLOWEST)" $(REPORT)
	@MODULE="$(MODULE)" $(COVER_REPORT) --out $(COVERDIR)/merged.out --html $(COVERDIR)/index.html --min $(COVER_MIN) $(COVERDIR)/unit.out $(COVERDIR)/integration.out $(COVERDIR)/e2e.out

coverage-ci: require-docker
	go test -v -race -tags=integration -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
	@MODULE="$(MODULE)" $(COVER_REPORT) --min $(COVER_MIN) coverage.out

clean-coverage:
	@rm -rf $(COVERDIR) coverage.out
