# Quality loop

Living document. Rationale:
[ADR-0001](../adr/0001-acmm-conformance-via-canonical-aliases.md).
Contracts: [specs/pr-review-rubric.md](../specs/pr-review-rubric.md),
[specs/pr-acceptance-metric.md](../specs/pr-acceptance-metric.md).
`docs/quality.md` is a conformance alias for this file (ADR-0001); this page
is also the quality dashboard.

[![CI](https://github.com/frostyard/std/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/frostyard/std/actions/workflows/ci.yml?query=branch%3Amain)

## Overview

How change quality is proposed, gated, observed, and learned from in this
repo. Changes produced with AI assistance follow the same loop as every
other contribution: they are never merged solely on the basis of generated
output. One loop, five stations:

```
PR template ──► review rubric ──► CI gates ──► corrections ──► promotion
(checklist)     (spec)            (ci.yml,     (.memory/)      (AGENTS.md,
     ▲                             docs-gate)                    docs, skills)
     └────────────── acceptance metric (spec) observes the stream ─────────┘
```

## Design

- **Declare** — [.github/pull_request_template.md](../../.github/pull_request_template.md)
  makes every PR walk the build-gate and docs-housekeeping checklists and
  affirm the aliases are untouched; PR titles are Conventional Commits
  because the squash commit is what `svu` versions.
- **Review** — the [PR review rubric](../specs/pr-review-rubric.md) is the
  contract a review applies; the
  [review runbook](../../.github/prompts/review.prompt.md) is its
  task-shaped form for agents. Maintainers remain accountable for the merge
  decision.
- **Gate** — [.github/workflows/ci.yml](../../.github/workflows/ci.yml)
  runs on every PR, every push to `main`, and every merge-queue branch
  (`merge_group`), SHA-pinned with least-privilege permissions:
  - *Lint* — golangci-lint v2 configured by
    [`.golangci.yml`](../../.golangci.yml) (`standard` linters, `gofmt`
    formatter); the same file `make lint` uses. The release is pinned in
    [`mise.toml`](../../mise.toml) with its checksums in
    [`mise.lock`](../../mise.lock) (core ADR-0043): the CI job installs
    exactly that version through `jdx/mise-action`; locally `mise install`
    provisions it, the [`Makefile`](../../Makefile) reads the same pin,
    and `make lint` fails with `mise install` when the binary is absent and
    warns when the version differs. A linter release therefore cannot
    change or disappear from the gate without a failure. It runs twice: once
    over the packages `./...` matches, once over the
    [`_examples/`](#example-programs-are-analyzed-explicitly) program
    directories.
  - *Security Scan* — `govulncheck ./...` with
    `golang.org/x/vuln/cmd/govulncheck@v1.11.0` pinned (the same job clix and
    updex run): with no dependencies the signal is a reachable Go
    standard-library advisory, which every consumer of `reporter` inherits. It
    runs twice: once over the packages `./...` matches, once over the
    [`_examples/`](#example-programs-are-analyzed-explicitly) program
    directories.
  - *Unit Tests* — `go test -v -coverprofile=coverage.out -covermode=atomic
    -coverpkg=github.com/frostyard/std/reporter ./...`: `reporter/` unit tests
    plus the [e2e suite](../../tests/e2e/README.md). `coverage.out` records
    reporter code executed inside those `go test` processes; its **95.0% total
    statement-coverage floor** is enforced with
    [`scripts/check-coverage.sh`](../../scripts/check-coverage.sh) (`make
    coverage-check`, ported from frostyard/clix and updex), after self-testing
    that script against fixture profiles (`make test-coverage-check`) so a
    broken checker cannot silently pass a regression. `make ci` runs the same
    pair, in the same order, on the fresh profile `make test` wrote, before the
    race detector. The profile is uploaded
    as the `coverage-profile` artifact. Separately, the e2e harness builds
    every `_examples/*` program with Go coverage instrumentation, runs every
    output mode with a project-local `GOCOVERDIR`, and rejects missing or zero
    reporter covdata; those subprocess counters are an asserted e2e signal,
    not input to the 95% profile. Observed in-process coverage is 97.8%. The
    floor may tighten, never loosen; there is no coverage service, and `make
    test-cover` still produces a local `coverage.html`.
  - *Race Detection* — `go test -race -short ./...`.
  - *Examples Cross-Arch Build* — every
    [`_examples/`](#example-programs-are-analyzed-explicitly) program
    directory built with `GOOS=linux GOARCH=amd64` and `GOOS=linux
    GOARCH=arm64`, using the same `scripts/example-dirs.sh` enumeration as the
    Lint and Security Scan jobs and the `make vet` that `make ci` runs. This
    is the hosted half of what `make ci` mirrors locally (frostyard/core
    ADR-0038): a program that only fails to cross-compile for one target would
    otherwise pass every other job unnoticed.
  - *Verify* — `make ci` in 1 step, the canonical gate of core ADR-0038 and
    ADR-0044: this is form 1 of core ADR-0073, the CI entry of the ADR-0071
    row B12, so the hosted gate and the local one are the same command and a
    target added to `ci` reaches CI with no edit of
    [ci.yml](../../.github/workflows/ci.yml). `make ci` runs `make verify`
    first — the credential-free, non-mutating gate a read-only reviewer runs:
    `go mod tidy -diff` leaves no diff and no `go.sum` exists (the stdlib-only
    constraint is visible here), `gofmt -l` is empty, golangci-lint runs at
    the exact `mise.toml` pin, `go vet ./...` and a second `go vet` over the
    [`_examples/`](#example-programs-are-analyzed-explicitly) program
    directories report nothing, and `go test ./...` is green. The first steps
    are the corrections ones, which are cheap and run early so they fail fast:
    `make corrections-check` (the format of every record through
    [`scripts/check-corrections.mjs`](../../scripts/check-corrections.mjs)) and
    `make corrections-base`, which compares the records in
    [.memory/corrections/](../../.memory/README.md) with `BASE`. Then come the
    unit and e2e tests with the coverage profile, the race detector, the
    cross-arch `_examples/` build, and `make rust-check`. The job sets
    `BASE: ${{ github.event.pull_request.base.sha }}` and checks out the full
    history (`fetch-depth: 0`) for it, so a pull request can add a record and
    fill an empty `promoted_to` once, and can never remove, rename or rewrite
    one (core ADR-0081). On a push or merge-group event `BASE` is empty and the
    comparison is skipped. The job installs Node from `mise.lock` for the
    corrections and docs steps.
  - *Docs integrity* (`docs-gate`): `node scripts/check-docs.mjs` checks
    docs-index coverage, relative-link integrity, symlink resolution, and the
    metric's pinned headings against
    [.coverage-thresholds.json](../../.coverage-thresholds.json) — all 1.0,
    `never_relax: true` (the loop may tighten, never loosen).
  - *Release config* (`release-config`): the job reports on every trigger, but
    `goreleaser check` validates
    [`.goreleaser.yaml`](../../.goreleaser.yaml) only when
    `GORELEASER_KEY` is available. That guarded action runs the GoReleaser Pro
    distribution at the same action SHA `release.yml` uses because the config
    sets `pro: true` and OSS GoReleaser refuses to validate Pro fields. Without
    the key, the complementary guard emits `GORELEASER_KEY unavailable for this
    run; skipping goreleaser check.` and the job succeeds without validation.
  - *Rust crate* (`rust`): `make rust-check` on the Rust toolchain that
    [`mise.toml`](../../mise.toml) pins (installed by `jdx/mise-action`):
    `cargo fmt --check`, `cargo clippy -D warnings`, `cargo test` (with the
    shared vectors), check builds for `x86_64-pc-windows-gnu` and
    `x86_64-apple-darwin`, and a `cargo tree` that holds only the crate
    ([ADR-0003](../adr/0003-rust-crate-frostyard-problems-in-rust-folder.md)).
    `make ci` runs the same target as its last step.
  - `make ci` also runs `make docs-check` before the tests — the exact 2
    commands of the Docs integrity job, in the same order
    (`node scripts/test-check-docs.mjs`, then `node scripts/check-docs.mjs`) —
    and the coverage pair of the Unit Tests job, so the docs gate and the
    coverage floor fail locally instead of only on GitHub.
  - `make check` (fmt → lint → vet → test for serial Make) remains the
    optional developer formatting loop and reproduces the Go half locally,
    including both passes over the example programs. Like `make ci`, it
    grades coverage only after `make test` succeeds, even under `make -j`.
    `make test` discards any old `coverage.out` and uses an absolute path so
    Go writes the fresh profile in the checkout regardless of `-outputdir`.

### Example programs are analyzed explicitly

Go package patterns ignore directories whose name begins with `_`, so
neither `./...` nor `./_examples/...` matches the
[`_examples/`](../../tests/e2e/README.md) programs — before this coverage
existed, `go vet ./...` and `golangci-lint run` reported them clean because
they never looked at them. The analyzers therefore receive the example
package directories by name. [`scripts/example-dirs.sh`](../../scripts/example-dirs.sh)
enumerates them at run time (every `_examples/*/` directory holding at least
one `.go` file) and exits non-zero when the list is empty, so a silent
regression to analyzing nothing fails the gate. The CI Lint, Security Scan
and Examples Cross-Arch Build jobs and the `lint` and `vet` Makefile targets
(and so `make verify`, `make ci` and the Verify job that runs `ci`) all call
that one script, which is what keeps the
[`.golangci.yml`](../../.golangci.yml) promise
that local and CI findings agree, and means a new `_examples/<program>/` is
analyzed without editing [ci.yml](../../.github/workflows/ci.yml) or the
[`Makefile`](../../Makefile).
- **Learn** — a test that catches a mistake is its record; only a lesson
  worth keeping that no test can catch lands in
  [.memory/corrections/](../../.memory/README.md) (1 file for each record,
  five-field schema, never removed or renamed; core ADR-0081, ADR-0098) and is promoted
  into `AGENTS.md`, docs, or skills; promotion is the only sanctioned
  duplication. The inbox is checked, not trusted: `make corrections-check`
  validates every record with
  [`scripts/check-corrections.mjs`](../../scripts/check-corrections.mjs) (core's
  script, copied byte for byte — change it in core, then copy it), and `make
  corrections-base BASE=<ref>` adds the append-only comparison with a base
  commit. Both are the first 2 steps of `make ci`, right after `make verify`,
  so the format and the append-only rule hold on every pull request; a `BASE`
  that does not resolve to a commit fails rather than passing as an old base,
  and a base that predates the gate is named in a notice.
  [`tests/baseline/corrections_gate_test.go`](../../tests/baseline/corrections_gate_test.go)
  fails when that wiring is removed. Session continuity lives in
  [.claude/session-summary.md](../../.claude/session-summary.md).
- **Enforce mechanically** — [.claude/settings.json](../../.claude/settings.json)
  denies the forbidden acts at the tool layer: merging PRs (`gh pr merge`),
  approving own work (`gh pr review --approve`), publishing releases
  (`gh release`), pushing to `main`, and force-pushing;
  [policies/agent-governance.json](../../policies/agent-governance.json)
  states the same limits as machine-readable policy under frostyard/core's
  repository-surfaces contract v1 (deny by default; workflows and the release
  surface review-required at high risk) — it is also the surface Fluent reads
  to enroll std.
- **Observe** — the [PR acceptance metric](../specs/pr-acceptance-metric.md)
  summarizes the stream; it informs, never gates.

## Release path

The loop ends at a tag: the operator's `make bump` runs `make check`, asks
`svu next` (the `mise.toml` pin, checked by `make svu-version-check`) for the
version, tags, and pushes; the tag triggers
[.github/workflows/release.yml](../../.github/workflows/release.yml), a
GoReleaser Pro run of [`.goreleaser.yaml`](../../.goreleaser.yaml) that skips
builds and publishes a changelog-only GitHub release. Both files are a
review-required boundary; agents never tag or release.

A tag is immutable, so trusted runs with `GORELEASER_KEY` use the *Release
config* gate to move a `.goreleaser.yaml` error from after the tag to before
the merge. Secretless runs do not validate `.goreleaser.yaml`; they still
report the stable job context through the explicit skip step, so maintainers
must rely on a trusted validation run before tagging.

## Operational notes

Re-run every gate locally before pushing:

```
make ci                           # the canonical gate, what the Verify job runs: verify, corrections, docs, coverage floor, race, cross-arch, Rust
make check                        # optional developer formatting loop (rewrites files with gofmt -w)
make docs-check                   # the docs gate alone: the fixture self-test, then the gate
make test-coverage-check          # the coverage floor's self-test alone
make coverage-check               # the 95.0% floor alone, on an existing coverage.out
make corrections-check            # the corrections gate alone: the form of every record
make corrections-base BASE=origin/main   # ... plus the append-only comparison with a base commit
```

Failure modes: a broken alias or missing index line fails docs-gate (fix the
canonical target or the index, never the alias); a lint finding after a
golangci-lint upgrade means the gate was already red — fix the finding, never
loosen `.golangci.yml`; an e2e failure means an example program stopped
building or emitting a valid JSON Lines stream ending in `complete` — fix the
example or the reporter, and update
[specs/reporter-package.md](../specs/reporter-package.md) if the contract
moved; a `Verify` failure on `go.mod` almost always means a dependency crept
in — remove it, std is stdlib-only (`make tidy-diff`, in `make verify` and so
in `make ci`, fails on a new `go.sum`); a corrections failure means the record
file itself is wrong (its name, its 5 fields, its canonical bytes) or, with
`BASE`, that a pull request removed, renamed or rewrote a record — fix the
record or add a new one, never edit an old one into passing.

## References

- Rationale: [ADR-0001](../adr/0001-acmm-conformance-via-canonical-aliases.md)
- Contracts: [specs/pr-review-rubric.md](../specs/pr-review-rubric.md),
  [specs/pr-acceptance-metric.md](../specs/pr-acceptance-metric.md)
- Where it fits: [design/overview.md](overview.md)
- Built in: the conformance PR recorded by ADR-0001 (this repo keeps no
  roadmap; shipped plans live in [plans/](../plans/))
