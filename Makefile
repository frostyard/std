.PHONY: all clean fmt lint lint-version-check vet verify tidy-diff gofmt-check test test-cover coverage-check test-coverage-check docs-check tidy check ci corrections-check corrections-base rust-check svu-version-check bump help

# Go commands
GO := go
GOFMT := gofmt
# The Rust crate in rust/ (ADR-0003); rust 1.99.1 and its targets come from
# mise.toml through `mise install`.
CARGO := cargo
# Pinned golangci-lint release, read from mise.toml — the single source of
# every tool pin (core ADR-0043): `mise install` provisions it locally, in CI
# (jdx/mise-action), and on Snowcat workers, verified against mise.lock.
# Bump it there in a dedicated commit; never edit this line.
GOLANGCI_LINT_VERSION := $(strip $(shell sed -n 's/^golangci-lint = "\(.*\)"/\1/p' mise.toml))
# Pinned svu release for `make bump`, read from mise.toml like the
# golangci-lint pin. svu reads .svu.yml only from v3 on; an older svu on PATH
# (for example a `go install`ed v1.x) ignores it, so bump refuses any other
# release instead of computing a version from different rules.
SVU_VERSION := $(strip $(shell sed -n 's/^svu = "\(.*\)"/\1/p' mise.toml))
# The Go release this module is built with, from go.mod's `go` line — the
# only Go pin (baseline B11, core ADR-0043; actions/setup-go and mise read the
# same line, and go.mod has no toolchain line). golangci-lint must be built
# with a Go of at least this language version (MAJOR.MINOR), or its embedded
# gofmt and typechecker disagree with the toolchain (observed 2026-08-24:
# 2.13.1/go1.27 vs go1.26 gofmt); a patch release changes neither, so the
# patch is not compared. An empty GO_LANGUAGE (no readable `go` line) fails
# lint-version-check.
GO_VERSION := $(strip $(shell sed -n 's/^go \([0-9][0-9.]*\)[[:space:]]*$$/\1/p' go.mod))
GO_LANGUAGE := $(strip $(shell printf '%s\n' "$(GO_VERSION)" | grep -Ex '[0-9]+\.[0-9]+(\.[0-9]+)?' | cut -d. -f1,2))
GOFILES := $(shell find . -type f -name '*.go' -not -path "./vendor/*")
# The _examples/ programs, enumerated at run time by scripts/example-dirs.sh.
# Go package patterns ignore directories starting with "_", so `./...` never
# reaches them and the analyzers must be given the directories explicitly.
# The CI Lint and Verify jobs run the same script, so adding
# _examples/<program>/ is covered here and in CI without editing either file.
EXAMPLE_DIRS_CMD := ./scripts/example-dirs.sh

all: fmt lint test

## fmt: Format Go source files
fmt:
	$(GOFMT) -w $(GOFILES)

## lint: Run linter over the module and the _examples/ programs (requires golangci-lint; warns if the installed version differs from GOLANGCI_LINT_VERSION)
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		installed="$$(golangci-lint version --short 2>/dev/null)"; \
		if [ -n "$$installed" ] && [ "$$installed" != "$(GOLANGCI_LINT_VERSION)" ]; then \
			echo "warning: golangci-lint $$installed installed, CI pins $(GOLANGCI_LINT_VERSION); results may differ"; \
		fi; \
		golangci-lint run || exit 1; \
		dirs="$$($(EXAMPLE_DIRS_CMD))" || exit 1; \
		golangci-lint run $$dirs || exit 1; \
	else \
		echo "golangci-lint $(GOLANGCI_LINT_VERSION) not installed; provision every pinned tool with:"; \
		echo "mise install"; \
		exit 1; \
	fi

## vet: Run go vet over the module and the _examples/ programs
vet:
	$(GO) vet ./...
	@dirs="$$($(EXAMPLE_DIRS_CMD))" || exit 1; \
		echo "$(GO) vet $$dirs" | tr '\n' ' '; echo; \
		$(GO) vet $$dirs || exit 1

## test: Run tests, assert instrumented example-subprocess reporter coverage, and write the in-process reporter and problems profile to coverage.out
# An absolute profile path is unaffected by GOFLAGS=-outputdir.
test:
	rm -f coverage.out
	$(GO) test -v -coverprofile="$$PWD/coverage.out" -covermode=atomic -coverpkg=github.com/frostyard/std/reporter,github.com/frostyard/std/problems ./...
	@test -s coverage.out || { echo "test: go test did not write a nonempty coverage.out" >&2; exit 1; }

## test-cover: Run tests with coverage (writes coverage.out plus an HTML report)
test-cover:
	$(GO) test -coverprofile=coverage.out -covermode=atomic -coverpkg=github.com/frostyard/std/reporter,github.com/frostyard/std/problems ./...
	$(GO) tool cover -html=coverage.out -o coverage.html

## coverage-check: Enforce the 95.0% total statement-coverage floor on coverage.out (scripts/check-coverage.sh)
coverage-check:
	./scripts/check-coverage.sh coverage.out 95.0

## test-coverage-check: Self-test scripts/check-coverage.sh against fixture profiles
test-coverage-check:
	./scripts/test-coverage-check.sh

## docs-check: Run the docs-integrity gate and its fixture self-test, in the order the Docs integrity job runs them (node scripts/test-check-docs.mjs, then node scripts/check-docs.mjs; needs node from mise install)
docs-check:
	@command -v node >/dev/null 2>&1 || { \
		echo "node not installed; provision every pinned tool with:"; \
		echo "mise install"; \
		exit 1; \
	}
	node scripts/test-check-docs.mjs
	node scripts/check-docs.mjs

## tidy: Tidy go modules
tidy:
	$(GO) mod tidy

## clean: Remove generated artifacts
clean:
	rm -f coverage.out coverage.html
	$(GO) clean

## lint-version-check: Fail unless the installed golangci-lint is the mise.toml pin and was built with a Go no older than go.mod's toolchain
lint-version-check:
	@test -n "$(GOLANGCI_LINT_VERSION)" || { echo "mise.toml pins no golangci-lint"; exit 1; }
	@test -n "$(GO_LANGUAGE)" || { echo "go.mod has no readable go line (go 1.MINOR.PATCH, the only Go pin; core ADR-0043)"; exit 1; }
	@installed="$$(golangci-lint version --short 2>/dev/null)" || { echo "golangci-lint $(GOLANGCI_LINT_VERSION) is required (not installed; run: mise install)"; exit 1; }; \
	if [ "$$installed" != "$(GOLANGCI_LINT_VERSION)" ]; then echo "expected golangci-lint $(GOLANGCI_LINT_VERSION), found $$installed (run: mise install)"; exit 1; fi; \
	built="$$(golangci-lint version 2>/dev/null | sed -n 's/.*built with go\([0-9.]*\).*/\1/p')"; \
	builtlang="$$(printf '%s\n' "$$built" | cut -d. -f1,2)"; \
	if [ -n "$$built" ] && [ "$$(printf '%s\n%s\n' "$(GO_LANGUAGE)" "$$builtlang" | sort -V | head -1)" != "$(GO_LANGUAGE)" ]; then \
		echo "golangci-lint $(GOLANGCI_LINT_VERSION) was built with go$$built, older than go.mod's go$(GO_LANGUAGE): bump golangci-lint first (core ADR-0043)"; exit 1; fi

## tidy-diff: Fail unless go.mod is tidy and no go.sum exists (credential-free; std is stdlib only)
tidy-diff:
	$(GO) mod tidy -diff
	@if [ -e go.sum ]; then echo "go.sum exists: std is stdlib only (no dependencies)"; exit 1; fi

## gofmt-check: Fail if any Go source file needs gofmt -w
gofmt-check:
	@unformatted="$$($(GOFMT) -l $(GOFILES))"; \
	if [ -n "$$unformatted" ]; then echo "$$unformatted"; echo "gofmt: files need formatting (run make fmt)"; exit 1; fi

## verify: Credential-free, non-mutating gate (what a read-only reviewer runs): tidy diff, gofmt -l, lint at the exact pin, vet, tests
verify:
	@echo "==> verify: go.mod is tidy"
	@$(MAKE) --no-print-directory tidy-diff
	@echo "==> verify: gofmt"
	@$(MAKE) --no-print-directory gofmt-check
	@echo "==> verify: golangci-lint $(GOLANGCI_LINT_VERSION) (built with go >= $(GO_LANGUAGE))"
	@$(MAKE) --no-print-directory lint-version-check
	@$(MAKE) --no-print-directory lint vet
	@echo "==> verify: tests"
	$(GO) test ./...

## corrections-check: Check the format of every record in .memory/corrections/ (scripts/check-corrections.mjs, core ADR-0081; needs node from mise install)
corrections-check:
	@command -v node >/dev/null 2>&1 || { \
		echo "node not installed; provision every pinned tool with:"; \
		echo "mise install"; \
		exit 1; \
	}
	node scripts/check-corrections.mjs

# The corrections check compares the record files in .memory/corrections/ with
# BASE: no record is removed, renamed or changed, except that an empty
# promoted_to may be filled in once. The old single file must not come back.
# The contract starts with the gate: a BASE that does not hold
# scripts/check-corrections.mjs had no such rule, so the comparison is skipped
# with a notice. Every BASE after the adoption holds the script.
#
# A BASE that does not resolve to a commit is an error, never an old base: a
# typo or an unfetched ref must not turn the comparison into a silent pass.
corrections-base:
	@if [ -z "$(BASE)" ]; then exit 0; fi; \
	if ! git rev-parse --verify --quiet "$(BASE)^{commit}" >/dev/null; then \
		echo "FAIL: BASE $(BASE) does not resolve to a commit (fetch it first)"; \
		exit 1; \
	fi; \
	if git cat-file -e "$(BASE):scripts/check-corrections.mjs" 2>/dev/null; then \
		node scripts/check-corrections.mjs --base "$(BASE)"; \
	else \
		echo "==> corrections: BASE $(BASE) predates the corrections gate; append-only comparison skipped"; \
	fi

## check: Run fmt, lint, vet, test, and the coverage floor
# Grade only after the producer and floor self-test have both succeeded,
# even when the prerequisites run in parallel.
check: fmt lint vet test test-coverage-check
	@$(MAKE) --no-print-directory coverage-check

# `ci` is this repository's canonical local gate (core ADR-0038, ADR-0044), not
# a reproduction of the GitHub Actions workflow. It runs `make verify` first
# (tidy diff and no go.sum, gofmt, lint at the pin, vet, tests), then its own
# steps sequentially, and stops at the first failure. The CI `Verify` job runs
# `make ci` (core ADR-0073 form 1), so the gate a developer runs and the one
# GitHub runs are the same command. The workflow's other jobs declare no
# `needs:` and run in parallel, so there is no CI ordering for this target to
# mirror. Two workflow jobs have no counterpart here — Security Scan
# (govulncheck) and Release config (goreleaser). The docs steps are the ones the
# Docs integrity job runs and the coverage floor is the one the Unit Tests job
# enforces; both now run here too, so a local `make ci` catches those failures
# before the push. The cross-
# architecture `_examples/` build below is not exclusive to this target: the
# workflow's Examples Cross-Arch Build job (`examples-build`) builds the same
# programs, enumerated by the same scripts/example-dirs.sh, for the same
# linux/amd64 and linux/arm64 pair, so the two cannot drift. The last step,
# `make rust-check`, checks the Rust crate in rust/ (ADR-0003) with the same
# commands as the workflow's Rust crate job (`rust`), so it needs cargo from
# `mise install`. The first steps after `make verify` are the corrections ones:
# `make corrections-check` checks the format of every record in
# .memory/corrections/ and `make corrections-base`, when BASE is set, compares
# them with BASE (the append-only rule of core ADR-0081). They are cheap and run
# early so they fail fast; the Verify job passes BASE, the pull request's base
# commit, so a record is never removed, renamed or changed in a pull request. On
# a push to `main` or a merge-queue branch BASE is empty and the comparison is
# skipped; both steps need node from `mise install`.
#
# The docs step runs the exact commands of the workflow's Docs integrity job,
# `node scripts/test-check-docs.mjs` (the gate's fixture self-test) then
# `node scripts/check-docs.mjs` (the gate), before the tests. The coverage step
# runs the two targets of the workflow's Unit Tests job on the fresh
# coverage.out that `make test` wrote above, `make test-coverage-check` (the
# floor script's own fixture self-test) then `make coverage-check` (the 95.0%
# floor), before the race detector. Both are fail-fast: a broken doc, an
# unindexed doc, a broken floor script or a regression below the floor stops
# the gate before any later step.
#
# Keep this comment, the `## ci` help line, AGENTS.md's Commands block, and
# docs/org-adrs.md's ADR-0038 and ADR-0044 entries saying the same thing.
## ci: Canonical local gate, sequential and fail-fast — `make verify` first (tidy diff and no go.sum, gofmt, lint at the pin, vet, tests), then the corrections check (make corrections-check, then make corrections-base against BASE when it is set), the docs check (make docs-check: node scripts/test-check-docs.mjs, then node scripts/check-docs.mjs), unit+e2e tests with the coverage profile, the coverage floor (make test-coverage-check, then make coverage-check on the fresh coverage.out), race, cross-arch build of _examples/, and the Rust crate (make rust-check). Not a mirror of the GitHub workflow (Security Scan and Release config are not run here; the docs check is also the Docs integrity job, the coverage floor the Unit Tests job, the cross-arch example build the Examples Cross-Arch Build job, and the Rust crate check the Rust crate job); the CI Verify job runs this target with BASE set to the pull request's base commit (core ADR-0038, ADR-0044, ADR-0073 form 1)
ci: verify
	@echo "==> ci: corrections"
	@$(MAKE) --no-print-directory corrections-check
	@$(MAKE) --no-print-directory corrections-base
	@echo "==> ci: docs integrity"
	@$(MAKE) --no-print-directory docs-check
	@echo "==> ci: unit tests"
	@$(MAKE) --no-print-directory test
	@echo "==> ci: coverage floor"
	@$(MAKE) --no-print-directory test-coverage-check
	@$(MAKE) --no-print-directory coverage-check
	@echo "==> ci: race detector"
	$(GO) test -race -short ./...
	@echo "==> ci: cross-arch build of _examples/"
	@dirs="$$($(EXAMPLE_DIRS_CMD))" || exit 1; \
	for dir in $$dirs; do \
		for goos_goarch in linux/amd64 linux/arm64; do \
			goos="$${goos_goarch%/*}"; goarch="$${goos_goarch#*/}"; \
			echo "GOOS=$$goos GOARCH=$$goarch $(GO) build $$dir"; \
			GOOS=$$goos GOARCH=$$goarch $(GO) build -o /dev/null "$$dir" || exit 1; \
		done; \
	done
	@echo "==> ci: rust crate"
	@$(MAKE) --no-print-directory rust-check
	@echo "==> ci passed"

## rust-check: Check the Rust crate in rust/ (ADR-0003) — cargo fmt, clippy, tests, check builds for Windows and macOS, and no dependency (requires cargo from mise install; the CI Rust crate job runs it)
rust-check:
	@command -v $(CARGO) >/dev/null 2>&1 || { \
		echo "cargo not installed; provision every pinned tool with:"; \
		echo "mise install"; \
		exit 1; \
	}
	cd rust && $(CARGO) fmt --check
	cd rust && $(CARGO) clippy --all-targets --locked -- -D warnings
	cd rust && $(CARGO) test --locked
	cd rust && $(CARGO) check --locked --target x86_64-pc-windows-gnu
	cd rust && $(CARGO) check --locked --target x86_64-apple-darwin
	@tree="$$(cd rust && $(CARGO) tree --locked --edges normal,build,dev --prefix none)" || exit 1; \
	if [ "$$(printf '%s\n' "$$tree" | wc -l)" -ne 1 ] || [ "$${tree%% *}" != frostyard-problems ]; then \
		echo "rust/ must use only the Rust standard library; cargo tree prints:"; \
		echo "$$tree"; \
		exit 1; \
	fi; \
	echo "cargo tree: $$tree (no dependency)"

## svu-version-check: Fail unless the svu on PATH is the mise.toml pin
svu-version-check:
	@test -n "$(SVU_VERSION)" || { echo "mise.toml pins no svu"; exit 1; }
	@installed="$$(svu --version 2>/dev/null | sed -n 's/^GitVersion:[[:space:]]*v\{0,1\}\([^[:space:]]*\).*/\1/p')"; \
	if [ "$$installed" != "$(SVU_VERSION)" ]; then \
		echo "expected svu $(SVU_VERSION), found $${installed:-none or unrecognized} (run: mise install)"; exit 1; \
	fi

## bump: Tag and push next version (requires clean tree and the mise.toml svu pin)
bump: svu-version-check
	@$(MAKE) check
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "Working directory not clean. Commit or stash first."; \
		exit 1; \
	fi
	@version=$$(svu next) || exit $$?; \
		[ -n "$$version" ] || { echo "svu next returned no version" >&2; exit 1; }; \
		git tag -a "$$version" -m "Version $$version" || exit $$?; \
		echo "Tagged $$version"; \
		git push origin "$$version"

## help: Show this help message
help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@sed -n 's/^## //p' $(MAKEFILE_LIST) | column -t -s ':'
