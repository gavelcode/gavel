---
title: Baseline
type: explanation
description: How Gavel separates new findings from existing debt — what the baseline is, when it is created, and the pass and ratchet update rules.
tags: [baseline, findings, ratchet]
---

# Baseline

The baseline is Gavel's mechanism for distinguishing new findings from
existing ones. It enables "hold the line" — new code must be clean, but
existing debt is tracked separately and reduced over time.

## What it is

A baseline is a snapshot stored in `.gavel/baseline/<project>/`:

| File | Content |
|------|---------|
| `findings` | One fingerprint per line — identifies each known finding |
| `architecture` | One violation ID per line (`rule:sourcePkg->targetPkg`) |
| `coverage` | A single number — overall coverage percentage at snapshot time |
| `coverage.json` | Per-file coverage (covered/uncovered lines) — feeds the per-file coverage diff, and carries `counts_untested_files: true` and `excludes_test_code: true` |

The `findings`, `architecture`, and `coverage` files are plain text and can be
inspected directly; `coverage.json` is JSON.

The mark `counts_untested_files` says that the percentage counts the files
that no test runs. A baseline without it — one written before that, or one that
has only the `coverage` file — is read as coverage not measured: no coverage
delta is reported against it, and the next run that passes replaces it. The
`coverage` file is still written, for people to read. The mark
`excludes_test_code` says that the Rust test code inside the files was left
out; a baseline with Rust files and without it is read the same way.

An empty `findings` or `architecture` file is a clean baseline: the project was
analysed and had none. A file that does not exist means the baseline never
measured it, which is not the same thing: nothing is compared against it and
nothing counts as fixed.

A file that exists but cannot be read stops the run before it analyses
anything: `coverage.json` that is not valid JSON or has a coverage the gate
refuses, or `findings` or `architecture` left with merge conflict markers.
The message names the file; fix it or restore it from git. With a server the
local files are not read at all, so a broken one does not matter: the baseline
of the server is the one that counts.

An entry written before the violations carried their packages is
`rule:sourceLayer:targetLayer`. It stays valid: a violation between those two
layers is existing, whatever its packages, until the first complete run of the
branch replaces the entry with the exact names of the violations it saw.

## When it is created

The baseline is created automatically on the **first `gavel judge` run**,
regardless of the verdict. Even if the quality gate fails (e.g., coverage
below threshold), the baseline is seeded with the current state so that
delta tracking works from the second run onward. A run whose analysis did not
complete (see below) seeds nothing.

That holds when nothing is known yet. When the default branch already has a
baseline and another branch has its first run, the baseline of that branch
starts from the one of the default branch, by the same rule as every later run
(next section): a passing run replaces it with what it saw, a failing run only
takes out what it resolved. What a failing first run refused does not become
existing when that branch is later made the default one.

## When it is updated

The update behavior depends on the verdict:

| Verdict | Behavior | Effect |
|---------|----------|--------|
| **pass**, every rule evaluated | Update | Coverage is recorded. The new findings are accepted if a `findings` rule judged them, and the new violations if an `architecture_violations` rule did; what no rule limited stays new. Resolved items are removed |
| **pass**, a rule not evaluated | Ratchet | Only resolved items are removed. A rule is not evaluated when its evidence was not collected: `gavel lint` runs no tests, so it says `tests: NOT EVALUATED`, and so do its coverage rules |
| **fail** | Ratchet | Only resolved items are removed. New items are NOT added. Coverage is preserved from the previous baseline |

The ratchet ensures the baseline can only **shrink** on failure, and on a
passing run that left a rule unevaluated: a passing `gavel lint` never adds
anything to it. A project with no quality gate, or whose gate has no `findings`
rule, accepts no new finding either (and without an `architecture_violations`
rule, no new violation): it reports them as new on every run until a rule
limits them. The first run still saves what it saw. It never grows. If you introduce 10 new findings and the verdict fails,
those 10 findings stay outside the baseline and will be reported as
"new" on every subsequent run until you fix them or the verdict passes.

When `--absolute` is used, the baseline is not updated at all. A scoped run
(`gavel lint --target-file`) never updates it either, since it sees only part of
the project. A scoped run and a `--no-baseline-update` run are not submitted to
the server; an `--absolute` run is (see [Baseline with server
mode](#baseline-with-server-mode)).

`--no-baseline-update` still writes `.gavel/results/<project>/verdict.json`,
which `gavel report` publishes for the commit, unless the workspace had changes
that are not committed when it was judged (see [CI](ci.md)). `gavel judge --dry-run` writes
neither that file nor the baseline and sends nothing to a server; the MCP tools
that run `judge` use it.

A run whose analysis did not complete never changes the baseline, whatever
the verdict, and it never passes: a tool failed to run, a tool analysed only
part of the project or nothing, or some targets failed to build (a failed
`tool_execution` ruling). Findings that were not analyzed would otherwise read
as resolved, and new ones would be accepted unseen. A first run that did not
complete creates no baseline. Failed tests do not count.

A baseline files each finding under its kind (`code_quality`, `sast`, …) and
knows, kind by kind, whether it was analysed. A run speaks only about the kinds
it submitted: of the others nothing counts as fixed and nothing leaves the
baseline, pass or fail. Only a run that submitted a kind records a list for it,
an empty one included: a clean run is what turns a baseline into a clean one.
A finding the baseline has under another kind is still an existing finding, and
moves to the kind of the run that sees it. The same holds for the architecture
violations: a run that never evaluated them never empties them. The CLI submits
everything as `code_quality`, so the files of `.gavel/baseline/` hold that kind
only; the server keeps every kind.

A run that could not measure coverage (tests failed, no tests found, no
coverage data) never writes coverage into the baseline: the previous coverage
percent and per-file coverage are kept, a first baseline is seeded without
coverage, and no coverage delta is reported. A `min_delta` rule that has no
coverage in the baseline to compare with is not failed: its ruling is
`incomplete`, with the detail `coverage change not compared: the baseline has
no coverage`. In the same way a `min_resolved` rule whose kind the baseline
never knew (no baseline, or one that listed other kinds) is `incomplete`, with
`resolved count not compared: the baseline has no <kind>`; a baseline that knew
the kind and held none of it is known, and `min_resolved: 1` fails there.

On the server a baseline also remembers when the commit it stands for was first
seen on the branch (the start of the first run of that commit), and a run of a
commit seen before it changes nothing, so two runs judged out of order cannot
bring back what the later one fixed. The CLI sends the moment its
analysis started; a start later than the moment the server opened the case file
counts as that moment.

## What a run can resolve

A run resolves a finding or an architecture violation of the baseline only
when it looked where that item was seen. The baseline keeps, for each item,
who reported it (the tool or the checker) and where (the file, or the
directory of the package), and a run says what it looked at: the tools that
submitted evidence and the `pattern` and `exclude` of the project it ran for.
An item the run did not look at stays in the baseline and is an existing item
when the run comes back to it, instead of resolved first and new afterwards.
A target that Bazel leaves out of the run (`tags = ["manual"]`, a build tag
filter, a target the tool no longer visits) is inside the `pattern` and the
tool submitted, so that is not enough: the CLI asks Bazel, only when the
baseline has an item the run did not see again, which source files the targets
that reported reach (through `deps`, `embed`, `srcs`, `data` or a `filegroup`:
the aspects of the tools propagate), and an item of a file that is not among
them was not looked at. A bridge looked at a file when it wrote a report in the
package that owns it, and a violation was looked at when the checker wrote one
in its package. A file that no longer exists, or a package without a `BUILD` or
`BUILD.bazel` file, was fixed, and when Bazel cannot answer, nothing it was asked
about is resolved. The run says what it did not look at (`not_looked_at` of the
finalize request with a server) and the note `accepted_not_looked_at` counts it.
An item whose origin is not known (a baseline from before this rule) is
resolved as it always was. With `//p:all` excluded, a file below `p` counts as
looked at, because its path does not say whether it belongs to `p` or to a
package below it; to leave out a directory with everything in it, exclude
`//p/...`.

The rule is in `core/casefile/domain/valueobjects/standing` (`origin.go`,
`unlooked.go` and the `answersFor...` methods of `standing.go`); what the CLI
asks Bazel is in `core/casefile/application/judgeworkspace/leftout.go`; the formats of the files are
written by `core/casefile/infrastructure/baselinefile/files.go`.

## Baselines and branches

The quality gate always compares against the project's **default branch**
baseline, typically `main`, so a PR branch sees a finding as "new" if it is not
in `main`'s baseline. This mirrors the "new code period" pattern used by
SonarQube.

Which baseline a run updates depends on where baselines live:

- **Local files** hold one baseline per project: the default branch's. A run on
  any other branch leaves them untouched, except the very first one, which seeds
  them.
- **The server** keeps one baseline per branch, so a PR branch updates its own.

When the project changes its default branch and the new one has no baseline
yet, the reference is the baseline of the branches the project followed before,
the most recent first. So what was accepted stays accepted: the first run of
the new default branch starts from that reference by the rules above, and
changing back to a branch that has its own baseline uses its own.

## Sharing the baseline

Commit `.gavel/baseline/` to git:

```bash
git add .gavel/baseline/
git commit -m "chore: update gavel baseline"
```

This ensures the entire team and CI share the same reference point.

## Resetting the baseline

To start fresh, delete the baseline directory and re-run:

```bash
rm -rf .gavel/baseline/<project>/
gavel judge
```

The first run after reset creates a new baseline with the current state.

## Baseline with server mode

With `--server URL` the server judges the run, against its own baseline and
its own quality gate. The CLI sends what it collected; the baseline of the
server's default branch is the reference for every branch, including
`min_resolved` and `min_delta`, and only a passing run on that branch updates
it; the first complete run of any branch seeds it when it has none. A run that
could not analyse everything (a `tool_execution` failure) fails and leaves it
alone. `--absolute` judges everything and updates nothing. On the server an
absolute run is kept apart from the normal ones: it replaces only earlier
absolute runs of its commit, and it is never the state of a project, a commit
or a pull request.

A run with a server does not write `.gavel/baseline/`, never reads or compares
against it (it takes the baseline of the server as published, and what the
server does not know stays unknown), and the server being unreachable fails the
command instead of falling back to the local baseline.
`--no-baseline-update` and `--target-file` runs are judged locally and sent
nothing; with a server configured they use the quality gate of the server and
compare against its baseline too (a project the server does not have, or has
without a gate, is judged with the gate of `gavel.yaml`; a gate that cannot be
read fails the command), and a server that has none (no project, no run) means no baseline, as the
first run on the server. Any other failure to read it fails the command. The
baseline asked for is always the one of the default branch the server follows
for the project, not the `default_branch` of `gavel.yaml`.
