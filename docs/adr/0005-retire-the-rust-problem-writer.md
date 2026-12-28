# 0005 — Retire the Rust problem writer

- **Status:** Accepted
- **Date:** 2026-12-28

## Context

std added `frostyard-problems` under `rust/` to let Tauri apps write the
same journal records as Go apps. The maintained FrostMail and Frostnotes
clients no longer use it. No maintained consumer checked on its default
branch depends on the crate. The archived FrostRead app still pins the
crate to the existing `v0.5.0` tag and locks the commit behind that tag.
Older installed apps can still write `runtime: rust` records.

## Decision

Remove the Rust crate from `main`, along with its CI job, Make target,
toolchain pin and Dependabot entry. Do not move or delete past tags. Keep
the Go reader's validation of `runtime: rust` records, including the
location rules and test vectors. The journal contract and Go API do not
change.

## Consequences

Building and checking std no longer requires Rust. A Cargo dependency on
an existing tag can still resolve to the old crate; a dependency on
`main` or a future tag cannot. If a maintained Rust app needs this writer
again, start from the implementation at a past tag and test it against the
then-current journal contract.

## Alternatives considered

- **Keep the crate and its checks:** preserves a writer no maintained app
  was found to use, at the cost of maintaining a second implementation and
  toolchain.
- **Remove Rust record validation too:** would make older journal records
  unreadable to current readers.

## References

- Shapes: [overview](../design/overview.md), [quality loop](../design/quality-loop.md),
  [problems package spec](../specs/problems-package.md)
- Supersedes: [ADR-0003](0003-rust-crate-frostyard-problems-in-rust-folder.md)
- Keeps: [ADR-0002](0002-problems-package-writes-to-the-journal-only.md)
  and the [core problem record spec](https://github.com/frostyard/core/blob/main/docs/specs/problem-report.md)
- Evidence: [FrostRead's pinned Cargo manifest](https://github.com/frostyard/frostread/blob/92cb26d/web/src-tauri/Cargo.toml),
  [the Rust crate at std v0.5.0](https://github.com/frostyard/std/tree/v0.5.0/rust)
