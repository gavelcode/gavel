---
title: Language support
type: reference
description: The languages Gavel analyzes and how their analyzers, run hermetically by gavel-tools, flow to SARIF and coverage.
resource: https://github.com/gavelcode/gavel-tools/blob/main/lint/catalog.yaml
tags: [languages, analyzers, sarif]
---

# Language support

Gavel analyzes code quality by running each language's static analyzers as
**hermetic Bazel aspects** that emit [SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-v2.1.0.html).
The aspects, wrappers and pinned tool versions all live in the external
[gavel-tools](https://github.com/gavelcode/gavel-tools) module — its
[catalog](https://github.com/gavelcode/gavel-tools/blob/main/lint/catalog.yaml)
is the source of truth for which tools exist per language. Gavel's interface to
all of it is **SARIF files on disk**; it never imports gavel-tools' Go.

## Supported languages

| Language | Lint tools | Architecture | Coverage |
|----------|-----------|--------------|----------|
| Go | golangci-lint, dddcheck | archtest | LCOV |
| Java | PMD, CPD, SpotBugs, Error Prone | archtest | LCOV |
| Python | Ruff, Bandit, pycompile | archtest | LCOV |
| TypeScript | ESLint | archtest | LCOV |
| Rust | Clippy | archtest | LCOV |

A project selects which of these it runs per language in its `gavel.yaml`
`tooling` map (see [configuration](../configuration.md)); the pinned tool
versions live in the gavel-tools catalog.

## How analysis runs

Each language's aspects ship in their own gavel-tools Bazel module
(`gavel_tools_go`, `gavel_tools_java`, ...; tools without a `module` entry live
in core `gavel_tools`). `gavel init` writes one `bazel_dep` per module your
selected languages need into `.gavel/gavel.MODULE.bazel`, and `gavel judge`
resolves the same modules. The catalog is the source of truth for which tool
lives in which module.

`gavel judge` builds gavel-tools' submission aspects over the project's targets
and collects the `*.sarif` files they emit under `bazel-bin/`:

```
bazel build \
  --aspects=@<module>//lint/aspects:defs.bzl%<lang>_<tool>_submission_aspect \
  --output_groups=gavel_submissions \
  --keep_going -- <targets>
```

Every analyzer runs **sandboxed and hermetic** — no host toolchain, every input
declared. How each is made hermetic (the golangci package-graph driver, the
ESLint pnpm-store repair) and the maintenance contract for keeping it working
live in gavel-tools:
[The hermetic analyzer driver](https://github.com/gavelcode/gavel-tools/blob/main/docs/tier-model.md).

`dddcheck` (Go only) checks DDD structure rules and is configured by the
optional `ddd:` section of `.gavel/architecture.yml`; its schema is documented in
[gavel-tools' catalog](https://github.com/gavelcode/gavel-tools/blob/main/docs/catalog.md).

## Architecture validation

Every language also has an `archtest` aspect that checks the import/dependency
rules in `.gavel/architecture.yml` (see [configuration](../configuration.md)).
The rules are language-agnostic; each language's archtest wrapper parses its
imports.

## Coverage

Coverage is Bazel's native `bazel coverage --combined_report=lcov`, parsed into
per-project percentages. The lines come from the `coverage.dat` of each test
that ran. The files come from the list Bazel writes next to the report it names
in its output (`_baseline_report.dat`): every instrumented file of the targets it
built, including the ones no test depends on, which count as 0 %. Gavel asks
Bazel to print that line even when a `.bazelrc` hides the `INFO` ones. When
tests ran and the line is still missing, the coverage was not measured: there
is no percentage, and the `coverage` rule fails with `coverage was not
measured`.

In Rust the unit tests are inside the file they test, and LLVM reports their
lines as covered. Gavel leaves that test code out of each file: what is under
`#[cfg(test)]` (or `cfg(all(test, …))`), the functions under `#[test]`,
`#[tokio::test]` or `#[sqlx::test]`, and the files that a `#[cfg(test)] mod
x;` declares. A file left with no lines does not count, nor does any `.rs`
file under `tests/`. A file that does not read as Rust is counted whole.

TypeScript is measured the same way: it needs a `vitest_test` target, which Bazel
runs and measures. Gavel never runs `npx vitest` itself. For the target and the
Vitest configuration that writes its report where Bazel asks, see
`examples/rust-fullstack-repo/frontend`. With `coverage.include` in that
configuration, Vitest reports the files no test loads with their exact lines;
without it Gavel estimates their lines.

## Language notes

- **TypeScript, type-aware ESLint.** `projectService` builds its program from the
  app tsconfig, so any file that tsconfig excludes (typically `*.test.*`) fails
  as "not found by the project service". Match those files to a block that does
  not set `projectService`.
- **Rust with `rules_rs`.** When your root `MODULE.bazel` declares `rules_rs`,
  gavel uses the `gavel_tools_rust_rs` module instead of the default one. Nothing
  to configure.

## Adding a language

A new language is almost entirely gavel-tools work — add its catalog entry,
aspect, wrapper and tool repo there (gavel-tools'
[CONTRIBUTING](https://github.com/gavelcode/gavel-tools/blob/main/CONTRIBUTING.md)
walks through it). Gavel consumes it automatically once published: a project
just lists the new tools in its `tooling` map.
