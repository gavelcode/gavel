---
title: CI integration
type: how-to
description: Running gavel judge in CI pipelines using the single static binary.
tags: [ci, automation]
---

# CI Integration

Gavel is designed to run in CI pipelines. The CLI is a single static Go
binary with no external dependencies beyond Bazel.

## Installing in CI

Most CI runners don't ship `gavel`. Add an install step before running it:

```yaml
- name: Install Gavel
  run: curl -fsSL https://raw.githubusercontent.com/gavelcode/gavel/main/install.sh | sh
```

On macOS runners, `brew install gavelcode/tap/gavel` also works.

## Exit codes

Use the exit code directly in CI to gate merges. The codes are defined in
[`clispec/v1/clispec.yaml`](../clispec/v1/clispec.yaml).

## Basic usage

```bash
gavel judge --json
```

`--json` produces structured output suitable for parsing. Without it,
Gavel renders a human-readable terminal report with colors and grouping.

## Baseline strategies

### Local baseline (no server)

Commit `.gavel/baseline/` to git. CI checks out the repo, runs
`gavel judge`, and the baseline is already available from the checkout.

```yaml
# GitHub Actions example
- name: Run Gavel
  run: gavel judge --json
```

Limitation: CI does not commit back, so the baseline only updates when a
developer pushes from a local run. This works for small teams where
developers run `gavel judge` locally before pushing.

### Server baseline (centralized)

Use `--server` and `--token` to delegate the judgement to a Gavel server: the
CLI analyses, the server judges with the gate and the baseline it stores, and
the command ends with the server's verdict. A project the server cannot judge is
a `fail` with the note `not_judged` and the reason, the others keep their
verdict, and the command fails; `--require-submit` is accepted but changes
nothing.

```yaml
- name: Run Gavel
  run: |
    gavel judge --json \
      --server ${{ secrets.GAVEL_SERVER_URL }} \
      --token ${{ secrets.GAVEL_TOKEN }}
```

If `server.url` is in `.gavel/gavel.yaml`, `--server` is not needed: set only
`GAVEL_TOKEN` in the job, so the token is not written in a committed file. The
`server.token` of the file is sent only to the server of the file. A token given
in `GAVEL_TOKEN` goes to the server `gavel.yaml` names: use it in repositories
you trust, or pass `--server`.

In a checkout without a branch (a pull request in GitHub Actions, GitLab CI) git
says `HEAD`: the run counts for neither the state nor the baseline of a branch,
so pass `--branch` as the [examples](ci/) do. With `--pr-number` it also needs
`--pr-branch` to be filed: without it the pull request is not filed and the note
`pull_request_not_filed` says why.

A run is published only for the commit it judged. While the workspace has
changes that are not committed, `gavel judge` shows the result and the note
`uncommitted_changes` names the files, but it judges here, with the baseline
and the gate it read from the server, sends nothing to the server and files no
pull request. There is no flag to go around it: commit the files and judge
again.

This is the recommended approach for teams and CI, as the baseline is
always up to date regardless of local developer runs. A token
never does more than its owner's current role allows. A maintainer's token with
`ingest` is enough for projects that already exist on the server and have a
gate; the run that creates the project or sets its first gate needs an
administrator's token with `ingest` and `project_sync`.

A run also declares the gavelspace of `gavel.yaml` with the projects it judged,
which needs `project_sync`; without it the run goes on and says so only with
`--verbose`.

A token with `ingest` reads only the project and its baseline, which is what
a run needs. `gavel trends` and the dashboard's API calls need the `read`
scope, which `admin` includes; `project_sync` includes nothing.

## PR gating

Pass the pull request to `gavel judge --server` to keep it on the server and
show it in the dashboard:

```bash
gavel judge --json --server "$GAVEL_SERVER_URL" --token "$GAVEL_TOKEN" \
  --pr-number "$PR_NUMBER" \
  --pr-branch "$BRANCH" \
  --pr-target "$TARGET_BRANCH" \
  --pr-author "$AUTHOR" \
  --pr-title "$TITLE"
```

Each run of the pull request, from any commit, updates the one record the
server keeps for that number. The newest run is the one of the commit the
server saw first most recently; among runs of the same commit, the one that
started last. A run that is older than the one shown changes nothing, so
running the CI of an old commit again does not take the pull request back to
it. Gavel does not ask the forge which commit is the head: when a branch goes
back to an older commit, the pull request keeps showing the newer one until a
new commit is judged. Without
`--server` the flags file nothing and `gavel` warns about it. Gavel does not
follow whether a pull request was merged or closed: the record says what was
judged, not what became of it.

## GitHub PR checks

`gavel report` delivers a judged verdict to GitHub as a check run: a
merge-blocking pass/fail with new findings annotated inline on the
pull-request diff. It reads the verdict `gavel judge` caches under
`.gavel/results/` and never re-runs analysis, so it runs as a **separate
step after `judge`**. Without `--project` it reports every project judged on
the commit of the newest run, and a verdict it cannot read fails the check. Its
flags and defaults are defined in
[`clispec/v1/clispec.yaml`](../clispec/v1/clispec.yaml).

In GitHub Actions the built-in `GITHUB_TOKEN` already carries the
`checks:write` permission, so no GitHub App or extra secret is needed:

```yaml
jobs:
  gavel:
    runs-on: ubuntu-latest
    permissions:
      checks: write            # gavel report creates the check run
    steps:
      - uses: actions/checkout@v4
      - name: Install Gavel
        run: curl -fsSL https://raw.githubusercontent.com/gavelcode/gavel/main/install.sh | sh
      - name: Judge
        run: gavel judge
      - name: Report to the PR
        if: always()           # decorate the PR even when the gate fails
        run: gavel report
```

`gavel report` reads `GITHUB_TOKEN` and `GITHUB_REPOSITORY` from the Actions
environment by default, and attaches the check to the commit `gavel judge`
recorded (pass `--commit` to override). It sends the checks to `GITHUB_API_URL`
when the environment sets it (GitHub Enterprise does), and refuses an address
that is not `https` or on this machine, because the token travels there. `if: always()` runs it even when
`judge` failed the gate — which is exactly when you want the red check.
`judge` writes the verdict cache before it exits, so the failing verdict
is available to report. Report's own exit code reflects **delivery**, not
the verdict: the pass/fail rides in the check run's conclusion, so
`gavel judge` stays the gate.

Two caveats:

- **Fork pull requests.** GitHub grants the default `GITHUB_TOKEN` only
  read access on PRs from forks, so the check run cannot be created there.
  Same-repo branch PRs work without extra setup; forks need a GitHub App
  or `pull_request_target` (which carries its own security trade-offs).
- **Changes that are not committed.** `gavel report` publishes nothing, neither
  the check nor the comment and also with `--commit`, when a verdict it would
  publish was judged with changes that are not committed: it names the files and
  fails. Commit them and run `gavel judge` again. Untracked files that no
  target reads, such as reports and credentials of the CI, do not count.
- **Head commit.** The check attaches to the commit `gavel judge` recorded.
  If that is the merge commit (GitHub's default checkout on `pull_request`
  events), GitHub won't render annotations on the PR head — check out or pass
  `--commit ${{ github.event.pull_request.head.sha }}` to anchor them.

## Release gates

Use `--absolute` to evaluate against ALL findings, not just new ones.
This ignores the baseline entirely and is useful for release gates or
nightly audits. Nothing is compared, so no finding counts as new or accepted:
the verdict says "not compared: absolute run" and the JSON
(`newness.findings_comparison`) says `absolute`.

```bash
gavel judge --json --absolute
```

## SARIF export

Export findings as SARIF 2.1.0 for GitHub Code Scanning. The file holds the
findings of the JSON output, once each, with paths relative to the workspace and
one `run` per tool (GitHub accepts up to 20 runs per file):

```bash
gavel judge --output-sarif report.sarif
```

Upload to GitHub Code Scanning:

```yaml
- name: Run Gavel
  run: gavel judge --output-sarif report.sarif
  continue-on-error: true

- name: Upload SARIF
  uses: github/codeql-action/upload-sarif@v3
  with:
    sarif_file: report.sarif
```

## Single project

Scope the analysis to one project when the monorepo is large:

```bash
gavel judge --project payments --json
```

## Timeout

Set a maximum time for the entire judge run:

```bash
gavel judge --timeout 10m
```
