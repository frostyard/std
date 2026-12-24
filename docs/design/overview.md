# frostyard/std — Overview

## Purpose

`github.com/frostyard/std` is a Go standard library module for the Frostyard project. It provides shared, reusable packages with **zero external dependencies** (stdlib only). The module contains two packages:

- `reporter` — a progress-reporting interface and three implementations for human-readable, machine-readable, and silent output.
- `problems` — writes problem records (panics and coded errors) of a frostyard app to the local systemd journal, and reads them back for chairlift. It never sends anything over a network ([ADR-0002](../adr/0002-problems-package-writes-to-the-journal-only.md), [specs/problems-package.md](../specs/problems-package.md)).

Beside the Go module, the folder `rust/` holds the Rust crate `frostyard-problems`: the same problem-record writer and `validate` for frostyard Rust apps, stdlib only, run against the same shared vectors ([ADR-0003](../adr/0003-rust-crate-frostyard-problems-in-rust-folder.md), [specs/problems-package.md § Rust crate](../specs/problems-package.md#rust-crate)).

## Architecture

```
├── reporter/              # Core package — progress reporting interface + implementations
│   ├── reporter.go        # Reporter interface definition
│   ├── event.go           # EventType constants and ProgressEvent struct
│   ├── text.go            # TextReporter — human-readable output
│   ├── json.go            # JSONReporter — JSON Lines output (thread-safe)
│   ├── noop.go            # NoopReporter — silent discard (zero-value)
│   ├── *_test.go          # One test file per implementation
├── problems/              # Problem records in the local journal (core spec problem-report.md, S8)
│   ├── problems.go        # Constants, Component, v1 patterns/allowlist/enums, MapFrame, Detail, Validate
│   ├── journal.go         # Native-protocol encoding, DecodeEntry
│   ├── recorder.go        # Recorder, New, Error, RecoverPanic, rate cap
│   ├── transport_linux.go # 1 non-blocking AF_UNIX datagram for each record (syscall)
│   ├── crash_linux.go     # CrashOutput: locked crash files, leftovers at the next start
│   ├── crashparse.go      # Crash file header and traceback parsing
│   ├── reader.go          # ParseJSON, Record, Trusted, Result
│   ├── read_linux.go      # Read: runs journalctl
│   ├── other.go           # Non-Linux stubs (no journal)
│   ├── *_test.go          # Unit and subprocess tests
│   └── testdata/vectors/  # Shared Go/Rust test vectors (plain line format, README.md)
├── rust/                  # Rust crate frostyard-problems (ADR-0003); its own cargo workspace root
│   ├── Cargo.toml, Cargo.lock  # no dependency of any kind; publish = false
│   ├── README.md          # Usage: cargo git dependency on a std tag
│   └── src/
│       ├── lib.rs         # Constants, Component, re-exports
│       ├── patterns.rs    # Hand-written v1 matchers (semver, code, frame, location), allowlist, enums
│       ├── validate.rs    # Detail, Invalid, validate (the rules of Go Validate)
│       ├── journal.rs     # Native-protocol encoding, decode_entry, the MESSAGE cut
│       ├── location.rs    # crate root and map_location: the "crate that installs the hook" rule
│       ├── recorder.rs    # Recorder, error, install_panic_hook (record, then the previous hook)
│       ├── rate.rs        # The process-wide rate cap (10 in any 60 s)
│       ├── transport.rs   # 1 non-blocking UnixDatagram send (Linux); no-op elsewhere
│       └── tests/         # Unit tests, the vector runner, the subprocess panic-hook test
├── _examples/             # Runnable example programs
│   ├── deploy/            # Multi-step deployment pipeline
│   ├── fileprocess/       # Batch file processing with progress
│   ├── healthcheck/       # Service health checks with errors/warnings
│   └── migration/         # Data migration with batches
├── tests/e2e/             # E2E suite: builds and runs every _examples/* program in every mode
├── docs/                  # All docs, core's four-category shape (formerly yeti/)
│   ├── README.md          # Category table + index of every doc
│   ├── org-adrs.md        # Core ADRs binding this repo
│   ├── adr/               # Repo-local decisions — 0001 (conformance aliases), 0002 (problems: journal only), 0003 (Rust crate in rust/), 0004 (contributor guide)
│   ├── design/            # Living architecture docs — this file, quality-loop.md
│   ├── specs/             # Exact contracts — reporter-package.md, problems-package.md, PR rubric, PR metric
│   ├── plans/             # Design documents and implementation plans
│   └── metrics.md, review-rubric.md, quality.md   # conformance aliases (ADR-0001)
├── .github/
│   ├── workflows/ci.yml   # Lint, Security Scan, Unit Tests, Race Detection, Examples Cross-Arch Build, Verify (`make ci`), Rust crate, Docs integrity, Release config
│   ├── workflows/release.yml  # On tag push: changelog-only GoReleaser release
│   ├── workflows/risk-paths.yml  # Calls core's reusable PR triage workflow: a level label (`level:L1` to `level:L4`) and `risk:high` at L1 and L2 (ADR-0068, ADR-0077, ADR-0078)
│   ├── risk-paths.json    # The high-risk paths, the level of each and why it is one (core risk-paths spec)
│   ├── pull_request_template.md, ISSUE_TEMPLATE/, prompts/
│   ├── copilot-instructions.md -> ../AGENTS.md
│   └── dependabot.yml     # Dependabot config (Go modules, GitHub Actions, the Rust crate, monthly)
├── policies/agent-governance.json  # Fluent enrollment surface (core repository-surfaces v1)
├── scripts/check-docs.mjs # Docs-integrity gate (index, links, aliases; .coverage-thresholds.json)
├── scripts/check-corrections.mjs  # Corrections gate (byte-identical copy of core's script; make corrections-check, make corrections-base)
├── .agents/skills/        # Skills synced from frostyard/core (.claude/skills -> here)
├── .memory/               # Corrections inbox (corrections/: 1 file for each record)
├── .claude/               # settings.json (tool-layer limits), session-summary.md
├── .goreleaser.yaml       # builds skipped; changelog grouped by commit type
├── .svu.yml               # svu (semantic version utility) config for `make bump`
├── .golangci.yml          # What `make lint` and CI run (v2, standard + gofmt)
├── .editorconfig
├── go.mod                 # Module: github.com/frostyard/std, Go 1.27
├── Makefile               # Build/test/lint targets; verify, check and ci are the gate triad
├── README.md              # Front page, kind `library` (core ADR-0072)
├── SECURITY.md            # Supported versions, private reporting, scope (row B14)
├── CONTRIBUTING.md        # Guide for contributors, a regular file (ADR-0004)
└── AGENTS.md              # Canonical agent instructions
                           # (CLAUDE.md, GEMINI.md, .cursorrules and
                           #  .github/copilot-instructions.md symlink to it)
```

For the reporter package's exact interface and output contract, see
[../specs/reporter-package.md](../specs/reporter-package.md). For the
problems package's API, journal fields, transport, crash files, reader rules
and test vectors, see [../specs/problems-package.md](../specs/problems-package.md).

## Key Patterns

### Interface-driven design

All consumers depend on the `Reporter` interface, never on concrete types. This allows callers to swap between text, JSON, and noop output without changing application logic.

### Runtime format discrimination via `IsJSON()`

`IsJSON()` is a method on the `Reporter` interface that returns `true` only for `JSONReporter`. Callers use it to decide whether to emit additional human-readable output (tips, decorative separators) alongside the reporter — content that would corrupt a JSON Lines stream.

```go
if !r.IsJSON() {
	fmt.Println("\nTip: run with --format=json for machine-readable output")
}
```

### Thread safety varies by implementation

| Implementation | Thread-safe | Mechanism |
|----------------|-------------|-----------|
| TextReporter   | No          | —         |
| JSONReporter   | Yes         | `sync.Mutex` on every `emit()` call |
| NoopReporter   | Yes         | No shared state |

Callers using concurrent goroutines must use `JSONReporter` or `NoopReporter`.

### Constructor conventions

- `NewTextReporter(w io.Writer) *TextReporter` — a nil writer is normalized to `io.Discard`, keeping reporting silent and non-panicking
- `NewJSONReporter(w io.Writer) *JSONReporter` — a nil writer is normalized to `io.Discard`, keeping reporting silent and non-panicking
- Both constructors share one normalization, `discardIfNil` in `reporter/reporter.go`, so "nil writer" means the same thing for either implementation. It covers both nil forms: a literal `nil` `io.Writer`, and an `io.Writer` holding a nil concrete value — a typed nil such as `(*bytes.Buffer)(nil)`, or a nil map/slice/func/chan writer. A typed nil is *not* `== nil`, so a plain comparison lets it through and the first report panics inside the concrete `Write` method; `discardIfNil` uses `reflect` (stdlib) to inspect only the kinds `reflect.Value.IsNil` accepts and returns any other kind — a struct value implementing `io.Writer`, for example — unchanged. See [reporter-package.md](../specs/reporter-package.md#implementations)
- `NoopReporter` — zero-value struct, no constructor needed (`NoopReporter{}`)

### Zero external dependencies

The module imports nothing outside the Go standard library. This is a hard constraint — all packages must remain stdlib-only.

### Nil/zero-value handling in JSON output

Three important design decisions for correct JSON serialization:
- `ProgressEvent.Percent` is `*int` (not `int`) so that 0% is distinguishable from "not reported" — `nil` omits the field, `&0` emits `"percent": 0`
- `JSONReporter.Error()` with `nil` error emits `{"error": null}` (not `{"error": "<nil>"}`) — the details map is always present for consistent downstream parsing
- `JSONReporter` never drops an event because its `Details` cannot be encoded: when `Complete` (the only method that forwards arbitrary caller data) receives a value `encoding/json` rejects (func, channel, NaN/Inf, failing `Marshaler`), the event is re-emitted with `Details` set to `{"encoding_error": "<reason>"}` so consumers still see the terminal `complete` line. Writer (I/O) errors stay silent to callers but make that reporter fail-stop: every later event is dropped so no valid-looking record can follow a partial JSON fragment — see [reporter-package.md](../specs/reporter-package.md#jsonreporter-reporterjsongo)
- `TextReporter` is fail-stop the same way: a writer (I/O) error, including a short write, stays silent to callers but latches so every later reporting call is a no-op — no output can follow a partial or failed stream — see [reporter-package.md](../specs/reporter-package.md#textreporter-reportertextgo)

### Problem records: local journal only

The `problems` package implements the writer and reader side of
[core `docs/specs/problem-report.md`](https://github.com/frostyard/core/blob/main/docs/specs/problem-report.md)
(decision: [ADR-0002](../adr/0002-problems-package-writes-to-the-journal-only.md)).
An app makes 1 `Recorder` with `problems.New(appID, version, component)`,
defers `r.RecoverPanic()` at the top of `main` and of each goroutine, calls
`r.CrashOutput()` early in `main`, and calls `r.Error(code, err)` for coded
errors.

- **Writer.** A record is 1 datagram in the journal native protocol (binary
  form) to `/run/systemd/journal/socket`, sent on a new non-blocking socket
  made with package `syscall`. Every send failure drops the record silently;
  at most 10 records for each process in any 60 seconds. A bad identity makes
  the recorder inert instead of failing.
- **Two crash paths.** `RecoverPanic` records a panic of its own goroutine
  at once and panics again. `CrashOutput` (`runtime/debug.SetCrashOutput`)
  catches everything else — panics of other goroutines and fatal errors —
  in a locked `*.crash` file that the next start turns into 1 record. A
  marker line keeps the 2 paths from recording 1 panic twice: a leftover is
  skipped only when it holds the marker, the last line of its first panic
  message ends with ` [recovered, repanicked]`, and the message holds no
  nested `panic: ` line, so a later fatal error, plain panic or nested panic
  chain still gives a record (a duplicate is better than a lost record). The own file is created as
  `*.crash-new` and gets its scanned `*.crash` name only after it is locked.
- **Reader.** `Read` runs `journalctl -o json --all` and `ParseJSON`
  validates each entry with `Validate`, the one validation path: journal
  records are untrusted, so a record that fails is dropped and counted, and
  only journald's own `_` fields are trusted.
- **Shared vectors.** `problems/testdata/vectors/v1.txt` is a plain line
  format so that the Rust crate (`rust/`) runs the same cases without
  serde.
- **Rust crate.** `frostyard-problems` in `rust/` writes the same records
  with `FROSTYARD_RUNTIME=rust` and a `FROSTYARD_LOCATION` instead of
  frames. `Recorder::install_panic_hook` records each panic first and then
  calls the previous hook. It is `#[track_caller]` and takes the app's
  `env!("CARGO_MANIFEST_DIR")`: the caller file and that folder give the
  crate root (`""`, `src-tauri/`, or `src/apps/mail/` for a nested member),
  and `map_location` keeps a location only for a relative file under
  `<crate_root>src/`, so other crates, dependencies and the standard
  library never get one; an unknown or ambiguous root gives no location.
  `error` formats its error inside `catch_unwind`, only when it can write,
  and leaks the payload of a caught panic. Its matchers are hand-written ports of the Go regular
  expressions, and it validates Go records too (frames included), so both
  validators accept and reject the same vectors
  ([ADR-0003](../adr/0003-rust-crate-frostyard-problems-in-rust-folder.md)).
- **Platforms.** The transport, `CrashOutput` and `Read` are Linux only
  (`_linux.go` files); other OSes get stubs that compile and do nothing, and
  `Read` wraps `errors.ErrUnsupported`.

### Modern Go (1.27)

The codebase uses modern Go features:
- `omitzero` struct tags (omit zero-value fields in JSON); `*int` with `omitempty` where zero is a valid value
- `range over int` in examples (e.g., `for batch := range batches` in migration example)
- Standard variadic patterns for formatted messages

### Testing patterns

- One test file per implementation (`text_test.go`, `json_test.go`, `noop_test.go`); `problems/` has one test file per source file
- The Rust crate's tests (`rust/src/tests/`) bind a `UnixDatagram` in a new folder under the temporary folder, serialize the tests that send records with a static lock and reset the shared rate cap, run every shared vector, and re-run the test binary (`--exact`, an environment switch) to test the panic hook in a real panic
- `problems` tests bind a `unixgram` socket in `t.TempDir()` and pass it with `WithSocket`; they replace the rate-cap clock instead of sleeping, and re-run the test binary (a `TestMain` switch on `PROBLEMS_TEST_HELPER`) for real panics and crashes
- Standard `testing` package only — no test frameworks
- Output captured via `bytes.Buffer`
- JSON tests unmarshal and validate individual fields (type, message, timestamp presence)
- Tests verify exact output formatting for text reporter
- End-to-end: `tests/e2e/examples_test.go` builds each `_examples/*` program with Go coverage instrumentation and runs it as a subprocess in `json`, `text`, `noop`, and an invalid format under a project-local `GOCOVERDIR`, decoding the JSON Lines stream with `reporter.ProgressEvent` (unknown fields rejected; last event `complete`). A final `go tool covdata percent` assertion fails unless the subprocesses covered reporter statements; an empty-directory regression test pins that failure path. This subprocess signal is separate from the in-process `coverage.out` profile and its 95% floor, which covers the `reporter` and `problems` packages together (`-coverpkg`). `go test ./...` skips underscore directories, so this is the only thing that compiles the examples ([tests/e2e/README.md](../../tests/e2e/README.md)).

## Configuration

The `reporter` package has no configuration files, environment variables, or runtime configuration. Behavior is determined entirely by which `Reporter` implementation is instantiated and what `io.Writer` is passed to its constructor.

The `problems` package reads `STATE_DIRECTORY`, `XDG_STATE_HOME` and `HOME` only to find its crash folder (`CrashOutput`), and runs `journalctl` from `PATH` unless `ReadOptions.Journalctl` names it.

Examples use a `-format` command-line flag to select between `text`, `json`, and `noop` output modes.

## Build & Test

```bash
make ci              # Canonical gate (what CI's Verify job runs): verify, corrections, docs, coverage floor, race, cross-arch, Rust
make check           # Optional developer formatting loop: fmt + lint + vet + test + coverage self-test + 95% floor
make test            # Run all tests (unit + tests/e2e)
make lint            # Run golangci-lint (.golangci.yml)
make test-cover      # Tests with coverage + HTML report
make bump            # Tag next semver with svu and push (triggers release.yml)
make rust-check      # Rust crate: fmt, clippy, tests, Windows/macOS check builds, no dependency
make corrections-check  # Corrections gate: the form of every record in .memory/corrections/
make docs-check      # Docs-integrity gate and its fixture self-test (node scripts/test-check-docs.mjs, then node scripts/check-docs.mjs)
```

CI (`.github/workflows/ci.yml`) runs Lint, Security Scan, Unit Tests, Race
Detection, Examples Cross-Arch Build (the same cross-compilation `make ci` runs
locally), Verify (`make ci`, the canonical gate, in 1 step — core ADR-0073
form 1, so the hosted gate and the local one are the same command and `make ci`
runs `make verify` first, then the corrections, docs and coverage checks), Rust
crate (`make rust-check`, also the last step of `make ci`), Docs integrity, and
Release config on every
PR, every push to `main`, and every merge-queue branch (`merge_group`);
the loop around it — template, rubric, gates, corrections, metric, release
path — is described in [quality-loop.md](quality-loop.md).

## Release

`make bump` tags the next semver (svu, `.svu.yml`) and pushes the tag; it
first refuses any svu other than the `mise.toml` pin (`make
svu-version-check`), because svu reads `.svu.yml` only from v3 on. It stops
without pushing if `svu next` fails or returns no version, or if Git cannot
create the tag. A push failure returns an error and leaves the local tag in
place. After a successful push, `.github/workflows/release.yml` runs
GoReleaser Pro with `.goreleaser.yaml` — builds skipped, changelog grouped by
Conventional Commit type, and a GitHub release under `frostyard/std` with
`prerelease: auto`. Consumers fetch tags through the Go module proxy; nothing
else is published.

## Agent governance

`policies/agent-governance.json` is std's agent-governance surface under
frostyard/core's repository-surfaces contract v1 — with `AGENTS.md`,
`.agents/skills/`, and `docs/README.md` it is what Fluent reads to enroll the
repository. Deny by default; read/write/run-tests allowed; issues, PRs, and
follow-ups review-required; `.github/workflows/**` and the release surface
are review-required at high risk. `.claude/settings.json` enforces the same
limits at the tool layer. Rationale:
[ADR-0001](../adr/0001-acmm-conformance-via-canonical-aliases.md), amended in
part by [ADR-0004](../adr/0004-give-contributors-their-own-guide.md) (the
contributor guide).

## Related Plans

No open plans live in [../plans/](../plans/). The shipped plans of 2026-03 are in
the git history: the clix module (a separate module,
[`github.com/frostyard/clix`](https://github.com/frostyard/clix), providing CLI
convenience functions — version strings, common flags, JSON output helpers, a
reporter factory — built on fang/cobra; separate from `std` because it has
external dependencies, and shipped, with nbc, updex and intuneme as consumers),
the reporter extraction (extracting the `reporter` package from nbc into this
standalone module), and the reporter examples (the `_examples/` programs that
demonstrate reporter usage).

## Downstream Consumers

The `problems` package is written for frostyard apps (the S8 app ID allowlist: chairlift, nsl, intuneme, pilothouse, frostmail, frostnotes, frostread); chairlift uses its reader. Frostyard apps written in Rust use the crate `frostyard-problems` through a cargo git dependency on a std tag.

The `reporter` package is used by Frostyard CLI tools including `nbc`, `updex`, and `intuneme`. These tools use the `Reporter` interface for progress output during operations like disk management, package updates, and Intune management. The [clix](https://github.com/frostyard/clix) module provides a `NewReporter()` factory that selects the implementation based on `--json`/`--silent` flags.
