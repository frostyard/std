# Contributing to std

std is a small set of shared Go packages (progress reporting and problem
records) with no third-party dependencies.

## Build and test

You need Git, Make, a C compiler (for the race detector) and
[mise](https://mise.jdx.dev/),
[activated in your shell](https://mise.jdx.dev/getting-started.html). From your
clone:

```sh
mise install   # Go, Node.js and the linter, at this project's versions
make ci        # the full local gate
```

While you work, `make test` runs the Go tests and `make fmt` formats Go.

For docs changes, run `make docs-check` to run just the docs gate and its
fixture tests. This also works when your checkout path contains spaces.

## Propose a change

Open a pull request and tell us:

- what changed and why;
- how you tested it;
- anything you are unsure about.

Start the title with the kind of change and the part it touches, for example
`fix(reporter): ...` or `docs(readme): ...`. Maintainers take care of review
levels, labels and internal records.

[How we work at Frostyard](https://github.com/frostyard/core/blob/main/CONTRIBUTING.md)
explains who decides, what review a change needs, and what to expect.

## Security problems

Do not open a public issue. Report them privately, as described in
[SECURITY.md](SECURITY.md).
