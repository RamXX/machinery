.DEFAULT_GOAL := help
SHELL := /bin/sh
JOBS ?= 4
PROFILES ?= core
export MACHINERY_PROFILES := $(PROFILES)
# The release version, stamped by make build. Only a release commit changes it.
VERSION ?= 2.5.1
BUILD_DATE ?= $(shell date -u +%Y-%m-%d)
VERSION_PKG := github.com/RamXX/machinery/v2/internal/version
TOOLS := $(CURDIR)/.bin
# Capture a single immutable tool set even if a concurrent update switches current.
export MACHINERY_TOOLS := $(or $(realpath $(TOOLS)/current),$(TOOLS))
export PATH := $(MACHINERY_TOOLS):$(PATH)

.PHONY: help tools tools-check tools-update tools-frozen tools-offline tools-replay tools-ci tools-release build check e2e e2e-one formal crm self compare verify ci assurance assurance-check clean

help: ## List the targets
	@grep -E '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-10s %s\n", $$1, $$2}'

tools: tools-update ## Install core tools, add PROFILES=formal,xstate or native as needed

tools-check: ## Report every stable release, enforce requested profiles
	node ci/tools.cjs check

tools-ci: ## Compile the exact CI helpers locally without running scans
	node ci/tools.cjs ci-install

tools-release: ## Require live freshness for selected profiles before release
	node ci/tools.cjs release

tools-update: ## Stage and select verified compatible releases in .bin/current
	node ci/tools.cjs update

tools-frozen: ## Install this revision's exact lock, without release discovery
	node ci/tools.cjs frozen

tools-offline: ## Install the lock using only verified local artifacts
	node ci/tools.cjs offline

tools-replay: ## Verify native prerequisites and select the exact offline set
	node ci/tools.cjs replay

build: ## Build .bin/machinery
	go build -ldflags "-X $(VERSION_PKG).Version=$(VERSION) -X $(VERSION_PKG).BuildDate=$(BUILD_DATE)" -o $(TOOLS)/machinery ./cmd/machinery

check: build ## Formatting, go vet, build, and machinery checking itself (layers, end-to-end tests only)
	@out="$$(gofmt -l $$(git ls-files '*.go' | grep -v testdata/))"; if [ -n "$$out" ]; then echo "gofmt: $$out"; exit 1; fi
	go vet ./...
	$(TOOLS)/machinery check

e2e: build ## The whole end-to-end suite against the real binary
	GOMAXPROCS=$(JOBS) go test ./e2e/... -count=1 -p $(JOBS) -parallel $(JOBS) -timeout 30m

e2e-one: build ## One script: make e2e-one S=<script name without .txtar>
	GOMAXPROCS=$(JOBS) go test ./e2e/... -count=1 -run 'TestScripts/$(S)$$' -timeout 10m

formal: build ## The formal_ scripts: TLC and Alloy run for real (needs make tools PROFILES=formal and Java)
	GOMAXPROCS=$(JOBS) go test ./e2e/... -count=1 -run 'TestScripts/^formal_' -p $(JOBS) -parallel $(JOBS) -timeout 20m

crm: build ## The reference project on a real Postgres: check, then its landing with the probe (needs Docker)
	sh ci/crm.sh

ROUNDS ?= 3
compare: build ## Compare local execution costs on the same six obligations
	@PATH="$(TOOLS):$$PATH" sh e2e/compare.sh "$(ROUNDS)"

self: check ## Reproduce the models, verify CLI evidence and exercise the review boundary
	$(TOOLS)/machinery formal check --verify
	$(TOOLS)/machinery run -- $(MAKE) e2e-one S='(self_check|checkers_compare|checkers_impact|status_shop|affected_uncertain|affected_formal|plan_group|plan_incremental|probe_control|outcome_late|outcome_local|outcome_review|outcome_revised_test|landing_revised_test|overlap_worktrees|docs_ticket_refusal)'
	$(TOOLS)/machinery verify
	node ci/review-boundary.cjs

verify: check ## Run the full suite once with receipts, then verify the reference project
	$(TOOLS)/machinery formal check --verify
	$(TOOLS)/machinery run -- $(MAKE) e2e
	$(TOOLS)/machinery verify
	node ci/review-boundary.cjs
	$(MAKE) crm

ci: ## Run local checks, scanners and a disposable Dagger Linux build
	sh ci/check.sh

assurance: ## Run CI and full verification, then refresh the evidence snapshot
	node ci/assurance.cjs run

assurance-check: ## Check the recorded revision and both badges without running Docker
	node ci/assurance.cjs check

# Only what a build or a run makes again. The backlog, the notes and the local
# checker registry (.machinery/checkers.local.yaml) stay.
clean: ## Remove build output, installed tools, run receipts and the example's database
	rm -rf .bin .machinery/receipts examples/crm/.bin examples/crm/.machinery
	@$(MAKE) --no-print-directory -C examples/crm down
