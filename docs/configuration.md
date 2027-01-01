---
title: Configuration reference
type: reference
description: The gavel.yaml and architecture.yml schema — projects, quality-gate rules, and DDD layer definitions.
tags: [configuration, gavel.yaml, architecture, quality-gate]
---

# Configuration Reference

Gavel uses two configuration files, both in the `.gavel/` directory of a Bazel
workspace:

| File | Purpose | Required |
|------|---------|----------|
| `.gavel/gavel.yaml` | Project definitions, quality gate rules, server | Yes |
| `.gavel/architecture.yml` | Layer definitions and dependency rules | No |

Both are created by `gavel init`. The quality gate and architecture config can
be added or modified manually after initialization.

---

## gavel.yaml

Defines the workspace name, projects, quality gate rules, and server connection.

### Full schema

```yaml
name: <string>                              # workspace name (required)
default_branch: <string>                    # branch that baselines and changed lines compare against (optional, default "main")
bazel_config: [<string>]                    # bazel --config(s) to activate for analysis (optional)

projects:                                    # list of projects (required, at least one)
  - name: <string>                           # project name (required): a relative path such as "team/app", the folder of its baseline
    pattern: <string>                        # Bazel target pattern (required, e.g. "//..." or "//payments/...")
    exclude:                                 # paths to drop from the whole gate (optional)
      - <pattern>                            # Bazel pattern within `pattern`, e.g. "//payments/gen/..."
    tooling:                                 # language → tools to run (optional)
      <language>: [<tool>, ...]              # e.g. go: [golangci-lint, archtest]
      common: [<tool>, ...]                  # language-independent tools, e.g. [nocomments] (optional)

    coverage_options:                        # how the tests and the coverage run are filtered (optional)
      test_size_filters: <string>            # comma-separated sizes, each with an optional leading "-" (default "small,medium")
      test_tag_filters: <string>             # bazel --test_tag_filters value, e.g. "-integration,-manual" (default: none)
      instrumentation_filter: <string>       # bazel --instrumentation_filter regex (default: bazel's own)

    bridges:                                 # project-provided linter aspects (optional)
      - name: <string>                       # unique per project; must not clash with the project's catalog tools
        aspect: <label>                      # e.g. //tools/lint:shellcheck.bzl%shellcheck_gavel
        sarif_suffix: <string>               # e.g. .shellcheck.sarif (must end in .sarif)
        build_flags: [<string>]              # extra bazel flags for this bridge (optional)

    quality_gate:                            # quality gate rules (optional)
      findings:                              # code quality findings rule (optional)
        max_error: <int>                     # maximum NEW errors allowed (optional)
        max_warning: <int>                   # maximum NEW warnings allowed (optional)
        max_note: <int>                      # maximum NEW notes allowed (optional)
        min_resolved: <int>                  # minimum findings resolved per run (optional)

      coverage:                              # coverage rule (optional)
        min: <float>                         # minimum coverage percentage, 0-100 (required)
        min_delta: <float>                   # minimum coverage improvement per run (optional)

      new_code_coverage:                     # coverage of changed lines rule (optional)
        min: <float>                         # minimum coverage percentage of changed lines, 0-100 (required)

      architecture_violations:               # architecture violations rule (optional)
        max: <int>                           # maximum NEW violations allowed (required)
        min_resolved: <int>                  # minimum violations resolved per run (optional)

      license:                               # dependency license rule (optional)
        forbidden: [<string>]                # licenses no dependency may carry (required)

server:                                      # server connection (optional)
  url: <string>                              # server URL (overridden by --server flag)
  token: <string>                            # API token (overridden by --token flag)
```

### Fields

**`name`** (string, required)
Workspace name. Used for display and identification: trimmed text of at most 100
characters, without control characters, and neither `.` nor `..`. On a server it
is the name of the gavelspace, the group the dashboard shows the projects of
this file under; `gavel judge --server` creates it if it does not exist and adds
the projects of the run to it, and never takes one out.

A project belongs to one gavelspace at most, and project keys are unique in an
organization. A run whose project belongs to another gavelspace than the `name`
of its `gavel.yaml` is refused with a 409 that names that gavelspace, before
anything is compared or stored. When a repository is renamed, either put the
old `name` back, or take the project out of the old gavelspace
(`DELETE /gavelspaces/{name}/projects/{project_id}`) and run again. A project
of no gavelspace is accepted, as is a CLI that predates this check.

**`bazel_config`** (list of strings, optional)
Names of `--config` blocks (from your `.bazelrc`) to activate on the `bazel`
invocation gavel runs — each entry `N` adds `--config=N`. Point gavel's analysis
at your remote cache or RBE with `bazel_config: [remote]`, without gavel
accepting arbitrary bazel flags: only named configs pass, and gavel's own flags
always take precedence. Absent means no `--config` is added.

**`server`** (map, optional)
`url` must be an `http://` or `https://` address with a host, with no blanks
around it, no query, no fragment and no user or password (the token goes in
`token`); a `token` without a `url` is an error. A `server` that does not meet
this stops `gavel config` and every run. The error quotes the address only when
it cannot carry credentials; the token is never printed.

`--server` (or `GAVEL_SERVER_URL`) wins over `url`, and `--token` (or
`GAVEL_TOKEN`) wins over `token`. The `token` written here is sent only to the
server written here: with another `--server` it is not used. Write `url` in the
file and give the token in `GAVEL_TOKEN`, so no secret is committed.
A token given with `--token` or `GAVEL_TOKEN` is sent to the server that
`gavel.yaml` names, so use it only in repositories you trust, as with any Bazel
build. Pass `--server` too to decide yourself where it goes.
`gavel judge`, `gavel lint` and `gavel trends` resolve it the same way.

**`projects`** (list, required)
One or more projects to analyze. Each project maps to a set of Bazel targets
and a set of languages.

**`projects[].pattern`** (string, required)
Bazel target pattern defining the scope of analysis. Use `//...` for the entire
workspace or `//payments/...` for a subtree. Must be a valid Bazel target
pattern.

**`projects[].exclude`** (list of strings, optional)
Bazel target patterns to drop from the project's scope. Each must be a valid
pattern that resolves **within** `pattern` (an out-of-scope exclude is a config
error). Excluded targets count for nothing across the **whole gate** — not
findings, not coverage, not architecture — so it is the right home for generated
or vendored code (e.g. `//payments/gen/...`). This is a coarse, file/dir-level
scope decision, never a per-line coverage exclusion.

An exclude means what Bazel means by it: `//p/...` leaves out package `p` and
everything below it, `//p:all` the targets of package `p` only, and `//p` or
`//p:name` one target (`//p` is `//p:p`). An exclude that is not inside
`pattern` is refused: `//app-other/...` for `//app`, or `//app:library` for
`//app:lib`. Of these forms, `//p/...` and `//p:all` take the files of the
directory out of the new-code check; an exclude of one target takes no file
out, because a file path does not say which target owns it.

The reports of an excluded package are left out even when a package of the
project depends on it. A report is told by the package that holds it, so the
exclude of one target (`//p:name`) leaves the reports of its package in.

**`projects[].tooling`** (map, optional)
Maps each language to the list of tools to run for it — e.g.
`go: [golangci-lint, archtest]`. The available languages and their tools are the
gavel-tools catalog, the single source of truth (summarized in
[Language support](languages/index.md)); a project runs exactly what it lists. Selection is
**explicit**: a language with no tools is a config error, not a silent "run
everything" default, and listing a tool the catalog does not publish for that
language is likewise an error: `tooling: language "go": unknown tool
"golangci-lnt" (known: golangci-lint, archtest, dddcheck)`. Languages are
written in lowercase. Besides languages, the reserved key `common`
selects language-independent tools from the catalog's `common` list (e.g.
`common: [nocomments]`); each runs once per project, not once per language.
A project without `tooling` is judged by its tests and coverage only: no analyzer
runs, so its gate cannot pass a `findings` or `architecture_violations` rule
(`no code_quality evidence was submitted`), and the run warns that no analyzer
looked for findings. `gavel lint` runs no tests, so it skips such a project and says so; it does
not fail the run.

A tool listed in `tooling` that finds nothing to analyse in the project fails
the `tool_execution` ruling and names the tool: take it out of `tooling`, or
correct the `pattern` so that it reaches code that the tool reads. A run over
one file (`--target-file`) does not ask this of the tools of other languages.

**`projects[].coverage_options`** (object, optional)
Filters of the `bazel coverage` run that `gavel judge` makes (`gavel lint` runs no
tests, so they do not apply to it). Each one is passed to Bazel as the flag of the
same name; an absent or empty one leaves Bazel's behaviour, except the sizes,
which default to `small,medium`.

- `test_size_filters`: the test sizes to run, from `small`, `medium`, `large` and
  `enormous`, separated by commas, each with an optional leading `-` to exclude it
  (`small,medium,large`). No spaces.
- `test_tag_filters`: the test tags to run or, with a leading `-`, to skip
  (`-integration,-manual`). No spaces or line breaks.
- `instrumentation_filter`: a Bazel regular expression over target labels that
  selects what is instrumented for coverage (`^//payments[/:]`). Not a target
  pattern. No spaces or line breaks. Without it Gavel passes one made from what
  the project analyses: its `pattern` minus its `exclude` (`//payments/...`
  becomes `^//payments[/:]`, an excluded `//payments/gen/...` becomes
  `-^//payments/gen[/:]`, an excluded `//payments/gen:all` becomes
  `-^//payments/gen:` and an excluded `//payments/gen` becomes
  `-^//payments/gen:gen$`), so the files of the project that have no test are
  listed by Bazel and count as not covered. The one you declare wins over this
  one and over a `--instrumentation_filter` in a `.bazelrc`; use `exclude` to
  leave something out of the project and the coverage with it.

A test left out by these filters does not run, so it counts for nothing: not for
the result of the tests and not for coverage. Files that only that test covers
are reported as uncovered or not at all, according to what the instrumentation
filter leaves in.

**`projects[].bridges`** (list, optional)
Linters gavel does not ship, declared by the project. See [Bridges](#bridges).

**`projects[].quality_gate`** (object, optional)
Quality gate rules. When omitted, no quality gate is applied and the verdict is
always pass, and no new finding is accepted into the baseline (see
[Baseline](baseline.md)). `quality_gate:` with no rule under it (nothing, or `{}`) is an
error: remove it, or list the rules.

### Bridges

A **bridge** is a linter aspect the project provides itself. Gavel builds it and
judges its findings like a catalog tool's, but **marks it as provided by the
project, not guaranteed by gavel**: catalog tools come with hermetic execution
and SARIF with a `ruleId`; for a bridge those guarantees are the project's.

The aspect writes SARIF into the `gavel_submissions` output group. The SARIF
contract, the helper for authoring such an aspect and a worked example live in
gavel-tools: `docs/bridge.md` and `@gavel_tools//lint:bridge.bzl` (the contract
is not restated here so it cannot drift).

Gavel's side of the arrangement:

- **It runs the build itself** over the project's targets (also under
  `--target-file` scoping) with `--output_groups=gavel_submissions` plus the
  bridge's `build_flags`, and reads only the SARIF files **that build reported**
  whose name ends in `sarif_suffix`. It never scans `bazel-bin`, so files left by
  earlier builds cannot become findings.
- **Every way a bridge can break is a failed tool execution** (the verdict fails,
  the reason is shown): the bazel build fails; the build produces no SARIF file
  with the suffix; a file is not valid JSON or breaks the contract (missing or
  blank `ruleId`, missing location, ...); or a run reports an unsuccessful
  invocation. Bridges are independent: one failing does not hide the others.
  In a run over part of the project (`--target-file`), a bridge that reports
  nothing for those packages blames nobody; in a whole run it stays a failure.
- **A contract violation fails the whole bridge**, not just the offending file:
  none of that bridge's findings are used, and the message lists the first three
  offending files. Partial findings from a tool that breaks its contract would
  read as a smaller, trustworthy result.
- **Provenance** is carried everywhere: the CLI tags findings with
  `bridge — not guaranteed by gavel`, `--json` has `provenance` on each finding
  and tool failure, emitted SARIF has `runs[].properties.gavel.provenance`, and
  the MCP tools use the same label. The quality gate applies to bridge findings
  exactly as to catalog ones.
- **Tool name and fingerprints.** A bridge's findings are attributed to the
  bridge `name` (not the SARIF driver name) and their fingerprints are
  namespaced `bridge/<name>/...`, so baselines never collide with a catalog tool.
  A bridge `name` that equals a catalog tool listed in the same project's
  `tooling` is a config error, as are duplicate names, a missing field, an
  `aspect` without `%`, a `sarif_suffix` that does not end in `.sarif`, and one
  bridge `name` given to different aspects or `build_flags` in two projects
  (the same definition in several projects is one bridge).
- `gavel init` writes a `build:gavel-bridge-<name>` config (aspect, output group,
  flags) for each declared bridge into `.gavel/gavel.bazelrc`, so the same aspect
  can be run by hand. It adds no `bazel_dep`. `gavel init --from <file>` reads the bridges of the
  file it installs; a file that cannot be used changes nothing.

Limits: bridge provenance is not part of the server wire API yet, so a server
shows bridge findings as ordinary findings; the local verdict and all local
outputs (including GitHub check annotations) are marked.

```yaml
projects:
  - name: payments
    pattern: //payments/...
    tooling:
      go: [golangci-lint]
    bridges:
      - name: shellcheck
        aspect: //tools/lint:shellcheck.bzl%shellcheck_gavel
        sarif_suffix: .shellcheck.sarif
```

### Quality gate rules

All rules are evaluated as **blocking** — the verdict fails if any rule is
violated. The overall verdict passes only when every rule passes.

Thresholds for findings and architecture violations evaluate only **new**
items compared to the baseline. Existing items (already in the baseline)
are excluded before evaluation. This means `max_error: 0` blocks on zero
new errors, not zero total errors.

Use `--absolute` to evaluate against all findings regardless of baseline
(useful for release gates or audits).

A rule needs evidence of its own kind: a rule for which the run submitted
none fails with `no <rule> evidence was submitted`, in `gavel judge` as on a
server (for instance `architecture_violations` without `archtest` in
`tooling`, or an `archtest` of one language that left no report). `gavel lint`
runs without tests, so only the rules that need them (`coverage`,
`new_code_coverage`) are shown as `NOT EVALUATED` (`"evaluated": false` in the
JSON, where `passed` stays `true` for older readers) and take no part in the
verdict; the others fail like in `judge`. A run over part of the project
(`--target-file`) does not evaluate a rule without evidence either. A tool that
fails still fails the run.

A rule written with nothing under it (`coverage:`) is the same as written with
`{}`: it is not dropped. `findings` then is zero tolerance, and every other
rule is refused for the field it requires, naming the project and the rule
(`projects[0] "backend": coverage: ... threshold "min" is required`).

**`findings`** — limits on new code quality findings by severity. When no
thresholds are specified (`findings:` or `findings: {}`), defaults to zero
tolerance (no new findings allowed). When some severities are written, the
ones not written allow none (`max_warning: 5` alone allows no errors and no
notes). Optional `min_resolved` requires a minimum number of findings
of that kind to be resolved per run: findings of another kind that disappeared
do not count. Only a run that looked at the whole project and
completed its analysis counts resolved findings: a run with a tool failure
counts 0, and `gavel lint --target-file` does not evaluate `min_resolved`.
Without a baseline that knew the kind (the first run, or a baseline of
another kind), the resolved count cannot be compared: the ruling is
`incomplete` with `resolved count not compared: the baseline has no
<kind>`, as with `min_delta`.

`min_resolved` needs a server. With the committed baseline of `.gavel/baseline/`
the run that fixes a finding already takes it out of the baseline it writes, so
the CI, which judges the committed state, counts 0 resolved and fails. With a
server the baseline is the one of the default branch, which only a passing run
on that branch updates, so a pull request compares with what was there before
it (see [Baseline with server mode](baseline.md#baseline-with-server-mode)).

**`coverage`** — minimum test coverage percentage. The `min` field is
required when this rule is present: without it the file is refused, and
`min: 0` is a minimum that was written. Optional `min_delta` requires coverage
to improve by at least the given amount per run (e.g., `min_delta: 0.0`
means "do not regress"). A full `gavel judge` run that cannot measure
coverage — tests failed, no tests were found, or no coverage data was produced
— fails this rule (and `new_code_coverage`) with
`coverage was not measured: <reason>`; `gavel lint` does not evaluate it
(`NOT EVALUATED`, see above).

Every source file of the project counts, and one that no test runs counts as 0:
its executable lines are added to the total as not covered. Bazel lists the
instrumented files of the targets it builds, also those that no test depends
on, so a package without tests is in the report; what it lists follows
`instrumentation_filter`. The failing
ruling names every file with executable lines and none covered, whether the
report listed it without lines or with all of them at zero hits, in alphabetical
order: `46.9% coverage (min 90.0%); no coverage was recorded for: cmd/main.go,
b.go, c.go and 4 more` (three names at most). Tests, `testdata` and generated
files (by name, or by the `// Code generated … DO NOT EDIT.` header of a Go file)
never count, and neither do lines without code (types, interfaces, constants,
imports). In Rust the test code inside a file does not count either
([Coverage](languages/index.md#coverage)). A language counts when the report has lines of it or the project
declares it in `tooling`; declaring `typescript` covers JavaScript files too.
`new_code_coverage` applies this only to the files that the report does not
know (below): a file that is in the report is judged by its lines even if it is
a test or a generated one, on purpose, because what was measured was asked to
be measured. A TypeScript
file that no `vitest_test` loads is counted with the lines Vitest reports for
it when `coverage.include` in its configuration lists it, and with Gavel's
estimate of its lines otherwise. A report with no
measured line at all is `coverage was not measured`, as before.

**`new_code_coverage`** — minimum coverage percentage of the lines changed
since the merge base with the project's default branch (the local branch or
`origin/<branch>`, whichever is nearer to `HEAD`, so a local branch that is behind
does not make the work of others new code), in the working tree:
committed or not, and every line of a new text file that git does not ignore.
The `min` field is
required when this rule is present. A change with no executable lines passes.
A changed executable line that the coverage report does not know — a new
package with no test, for instance — counts as not covered, and the ruling
names the files: `0.0% new code coverage (min 80.0%); not measured:
internal/domain/refund/refund.go` (three names at most, then `and N more`).
A file that is in the coverage report is judged by the lines of the report,
whatever kind of file it is (in Rust without its test code, as above). The rest applies only to files missing from the report: they count
when they belong to the project (its target pattern, minus the excludes
that cover a whole package (`//p/...`, `//p:all`),
and `coverage_options.instrumentation_filter` when set) and are written in a
language the report measures; tests, generated files and lines without code
(types, interfaces, constants, comments, imports) do not. For a pattern
without `...` the owner of a file is the nearest parent directory with a
`BUILD` or `BUILD.bazel`; when it cannot be told, the file counts. The
instrumentation filter is Bazel's: regular expressions separated by commas
(`\,` is a literal comma), `-` excludes, and Bazel matches target labels, which
a file path does not give. Gavel compares the label of the owning package for
exclusions, and `//pkg`, `//pkg:<dir name>` and `//pkg:<file name>` for
inclusions; a filter that cannot be interpreted does not drop the file.
Executable lines are exact for Go; for Java, Python, TypeScript/JavaScript and
Rust they are an approximation (lines that are not blank, comments, imports,
closing braces or type declarations, in a file that defines a function). For
any other language of the report, and for a Go file that does not parse, every
non-blank changed line counts.
With a server, the default branch is the one the server follows for the
project, not the `default_branch` of this file.
When the default branch cannot be found (`origin/<branch>` is tried when there
is no local one) the changed lines are unknown and the rule fails with
`coverage was not measured: …`; in CI fetch it (`fetch-depth: 0`).

A run where some targets failed to build fails the verdict (`tool_execution`
ruling, `bazel: some targets failed to build, so they were not analyzed`) and
leaves the baseline unchanged, also for `gavel lint`.

**`architecture_violations`** — maximum allowed new architecture rule
violations. The `max` field is required when this rule is present.
Requires `architecture.yml` to be configured. Optional `min_resolved`
requires a minimum number of violations to be resolved per run. A baseline
that never recorded violations leaves it `incomplete`, like `min_resolved` of
`findings`, and like it needs a server.

**`license`** — fails when a dependency carries a license listed in
`forbidden`. Gavel does not collect licenses by itself: the rule is evaluated
against license evidence submitted to the server API. A project with a
`license` rule and no license evidence fails with
`no license evidence was submitted`, in a local `gavel judge` as on a server.

### Server and quality gate

With `server.url` (or `--server`, `GAVEL_SERVER_URL`) the run is judged by the
quality gate stored on the server, not by the rules in this file, and the
command fails if the server cannot answer. The first run against a server
whose project has no gate decided sets it from `gavel.yaml`, whatever the
branch, and from then on only an administrator changes it. A gate that an
administrator emptied on purpose counts as decided: later runs do not set
theirs again, and the project is judged with no rules, as the server judges it. The CLI says so when it sets
the gate, and creates the project (with this file's `default_branch`) if the
server has none. On the server, a rule whose evidence was not submitted fails
with `no <subject> evidence was submitted`, for example `architecture` when
`archtest` is not in `tooling`. `gavel judge` without a server uses only the
rules in this file.

### Supported languages and tools

See [Language support](languages/index.md) for the tools per language; the
gavel-tools catalog linked there is the source of truth, pinned versions
included.

### Examples

Minimal (single project, no quality gate):

```yaml
name: my-project
projects:
  - name: my-project
    pattern: "//..."
    tooling:
      go: [golangci-lint, archtest]
```

Multi-project monorepo with quality gate:

```yaml
name: my-monorepo
projects:
  - name: backend
    pattern: "//backend/..."
    tooling:
      java: [error-prone, spotbugs, archtest]
      go: [golangci-lint, archtest]
    quality_gate:
      findings:
        max_error: 0
        max_warning: 10
      coverage:
        min: 80
      architecture_violations:
        max: 0

  - name: frontend
    pattern: "//frontend/..."
    tooling:
      typescript: [eslint, archtest]
    quality_gate:
      findings:
        max_error: 0
      coverage:
        min: 60
```

Legacy codebase adoption (require progress, don't block on existing debt).
`min_resolved` needs a server (`--server`, `GAVEL_SERVER_URL` or `server.url`):
without one the CI can only see 0 resolved, see `findings` above.

```yaml
name: legacy-monorepo
projects:
  - name: backend
    pattern: "//backend/..."
    tooling:
      java: [error-prone, spotbugs, archtest]
    quality_gate:
      findings:
        max_error: 0
        min_resolved: 1
      coverage:
        min: 40
        min_delta: 0.0
      architecture_violations:
        max: 0
```

---

## architecture.yml

Defines architectural layers and dependency rules enforced by archtest aspects.
When present, `gavel judge` loads this file and runs architecture checks for
each project that has archtest aspects available. A project that selects
`archtest` or `dddcheck` in `tooling` needs the file (both read it; `dddcheck`
works with any good file, even without a `ddd:` section): without it
`gavel config` and the run say so before building anything.

Located at `.gavel/architecture.yml`.

### Full schema

```yaml
version: <int>                               # config version (optional)
module: <string>                             # module name (optional)

layers:                                      # layer definitions (required, at least one)
  <layer_name>:                              # layer name (string key)
    - <pattern>                              # package patterns (at least one per layer)

rules:                                       # deny rules (optional)
  - name: <string>                           # rule name (required)
    source: <string>                         # source layer (required, must exist in layers)
    deny:                                    # denied target layers (required, at least one)
      - <string>                             # layer name (must exist, cannot deny self)

detect_cycles: <bool>                        # detect circular dependencies (optional)

generic:                                     # generic options (optional)
  no_circular_deps: <bool>                   # alias for detect_cycles

ddd: <map>                                   # dddcheck settings, Go only (optional)
```

### Fields

**`layers`** (map, required)
Maps layer names to lists of package patterns. Patterns use `...` suffix for
recursive matching (e.g., `internal/domain/...` matches all packages under
`internal/domain/`). A package belongs to one layer, the one with the most
specific pattern. Two layers that claim it equally make the run fail, because
the rules of one of them would not be checked.

Every layer must match a folder of the repository, or the run, `gavel validate`
and `gavel config` say which one does not (a typo or a renamed folder would
otherwise leave its rules looking at no file). The exception is a library: a
layer that no rule uses as `source`, that some rule denies, and whose patterns
point outside the repository from their first folder
(`database/sql/...`, `org/springframework/...`); `gavel config` marks it with
`"library": true`.

**`rules`** (list, optional)
Deny rules that specify which layers a source layer may not import from. Each
rule validates that:
- `source` exists in `layers`
- Every entry in `deny` exists in `layers`
- `deny` does not include the `source` layer itself

**`detect_cycles`** (bool, optional)
When true, checks for circular dependencies between layers: each group of
layers that depend on one another is one violation `detect_cycles`, named by
its layers, whose message gives one import per step of the circle. The check
is made per project, so a circle whose layers are in different projects is not
seen: put those layers in one project. It needs `gavel_tools` 0.9.0 or newer
(the report must say which layers import which); with older reports the circles
are not measured: the run fails its `tool_execution` ruling, with the reason,
like any analysis that did not complete. A run that could not look
(a `--target-file` run, a failed build or a missing report) neither approves nor
resolves a circle. `generic.no_circular_deps` is an alias for this field.

The file is read strictly: a key that nothing reads, such as a misspelled
`layerz`, is an error that `gavel validate`, `gavel config` and every run report
before analysing. Only `ddd` is left to its own checker.

**`ddd`** (map, optional)
Settings for `dddcheck`, the Go DDD-structure linter. Gavel's own layer checks
do not read this section; its schema is documented in
[gavel-tools](https://github.com/gavelcode/gavel-tools/blob/main/docs/catalog.md).

### How architecture checking works

Gavel generates architecture tests (archtest aspects) that Bazel executes
as part of `gavel judge`. Each test analyzes import paths in your source
code and verifies that packages in one layer do not import packages from
forbidden layers. The analysis is static — it checks import declarations,
not runtime behavior.

When a package in `domain` imports a package in `infrastructure`, Gavel
reports a violation identified as `rule:sourcePkg->targetPkg` (e.g.,
`domain-imports-nothing:domain/order->infrastructure/persistence`), so two
imports between the same layers are two violations when their packages differ.
These violations are evaluated by the quality gate as delta — only **new**
violations compared to the baseline affect the verdict.

`gavel init` proposes layers only for the languages whose conventional
folders exist in the repository, and only the layers that exist; a language
needs at least two of them. Where a language has none, `archtest` and
`dddcheck` (the tools that read the file) are left out of its tooling and
`init` says so: describe your layers in `.gavel/architecture.yml` and add them
to the tooling. An
`architecture.yml` that already exists is kept (or refused, when it cannot be
used).

| Language | Conventional folders looked for |
|----------|--------------------------------|
| Go | `internal/domain/...`, `internal/application/...`, `internal/infrastructure/...`, `internal/userinterface/...` |
| Java | `src/main/java/**/domain/...` and the same for the other layers |
| Python, TypeScript, Rust | `src/domain/...` and the same for the other layers |

### Writing custom rules

Each deny rule says "packages in the source layer may not import packages
from the denied layers." Compose multiple rules to express your dependency
direction:

```yaml
rules:
  # domain depends on nothing — pure business logic
  - name: domain-imports-nothing
    source: domain
    deny: [application, infrastructure, userinterface]

  # application depends on domain only — use cases
  - name: application-imports-domain-only
    source: application
    deny: [infrastructure, userinterface]
```

`detect_cycles: true` additionally checks for circular dependencies
between layers, independent of the deny rules.

### Example

DDD layer isolation (Vernon strict):

```yaml
layers:
  domain: ["internal/domain/..."]
  application: ["internal/application/..."]
  infrastructure: ["internal/infrastructure/..."]
  userinterface: ["internal/userinterface/..."]

rules:
  - name: domain-imports-nothing
    source: domain
    deny: [application, infrastructure, userinterface]

  - name: application-imports-domain-only
    source: application
    deny: [infrastructure, userinterface]

  - name: infrastructure-no-application
    source: infrastructure
    deny: [application, userinterface]

  - name: userinterface-application-only
    source: userinterface
    deny: [domain, infrastructure]

detect_cycles: true
```

---

## File locations

The `.gavel/` directory at the workspace root contains both user-authored
configuration and generated artifacts:

| File | Type | Version control |
|------|------|-----------------|
| `.gavel/gavel.yaml` | User config | Yes |
| `.gavel/architecture.yml` | User config | Yes |
| `.gavel/baseline/<project>/` | Generated by `gavel judge` | Yes (committed) |
| `.gavel/gavel.bazelrc` | Generated by `gavel init` | Yes (committed) |
| `.gavel/gavel.MODULE.bazel` | Generated by `gavel init` | Yes (committed) |
| `.gavel/results/` | Generated by `gavel judge` | No (gitignore) |

`gavel init` writes in `.gavel/gavel.MODULE.bazel` only the `bazel_dep` that no
other module file declares, because Bazel refuses a repo name declared twice
(the same module at two versions under two `repo_name` is fine);
`gavel validate` names the files when one is. A file with a second YAML
document, `gavel.yaml` or `architecture.yml`, is refused.

`gavel judge` looks for configuration in this order:

1. Explicit `--config` flag (if provided; an empty one is refused)
2. `.gavel/gavel.yaml` (canonical location)
3. `gavel.yaml` (workspace root, fallback)

Architecture config is always at `.gavel/architecture.yml` and loaded
automatically when present.
