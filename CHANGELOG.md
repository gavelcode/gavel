## Unreleased

### Breaking

- **Rust coverage leaves out the test code that lives inside a file.** The
  unit tests of a Rust crate are in the file they test (`#[cfg(test)] mod
  tests`), and LLVM reports their lines as covered, so a project with a
  function that nothing tests could pass `coverage`, and the new tests
  diluted `new_code_coverage`. Gavel leaves out of each file what is under
  `cfg(test)` (also `cfg(all(test, …))`), the functions under `#[test]`,
  `#[tokio::test]` or `#[sqlx::test]`, and the files that a `#[cfg(test)]
  mod x;` declares. A file left with no lines does not count, and every `.rs`
  file under `tests/`, at any depth (`tests/common/mod.rs`), is a test file.
  A file that does not read as Rust (unbalanced braces) counts whole. The
  percentage of a Rust project with tests inside its files goes down. The
  coverage that an earlier version saved in `.gavel/baseline` for a project
  with Rust files is not compared, so `min_delta` reports no delta the first
  time and the next run that passes replaces it (`coverage.json` carries
  `excludes_test_code: true` now). A server clears the coverage of the
  baselines that list a `.rs` file (migration 00044), so the next run that
  passes on the default branch sets it again, with no delta the first time.
- **`gavel_tools` 0.15.0: the architecture check of Rust sees every path that
  names another layer, and Clippy keeps the level that the code asks for.** The
  check understood only the lines that start with `use`: a full path in the
  code, `super`, a `use` after an attribute, a crate renamed in Bazel or whose
  root is not in `src/`, and everything after a string with `/*` in it, passed.
  What Clippy denies, and what the code or the flags deny, arrived as a warning
  and is an error now. The build script of a crate is analysed too. A project
  may see violations and findings that it did not see; an accepted violation
  can be new once, because its target is now the path of the module. What only
  exists after a macro is expanded, or comes through a `pub use` of another
  module, is not seen.
- **`gavel projects` and `gavel config` name a rule and its limits as
  `gavel.yaml` writes them.** The `subtype` of a rule is `findings` (it was
  `code_quality`) or `architecture_violations` (it was `architecture`), and
  `thresholds` has only the limits that the file writes: a limit that is not
  written (`max_error` when only `max_warning` is) is no longer shown as `0`,
  and it is named in `unwritten_limits`, which the gate reads as no finding of
  that severity allowed. `gavel config` prints `architecture` too (layers, deny
  rules and `"library": true`), the same object as `gavel projects`. The MCP
  resources `gavel://config`, `gavel://projects` and
  `gavel://projects/{name}/quality-gate` use the same names.
- **`gavel projects` prints no count that the baseline does not know.**
  `findings_count` and `violations_count` are absent when the baseline is
  unreadable (`baseline_error`) or never recorded that kind, instead of `0`
  beside `known: false`. A baseline that recorded none says `0`.
- **A run judged with changes that are not committed is not published.** When
  the workspace differs from `HEAD` (a tracked file modified, staged, deleted
  or renamed, or a new file that a target of the projects reads or that says how
  to build or judge, such as a `BUILD` file, a `.bzl`, `MODULE.bazel`,
  `.bazelrc` or anything in `.gavel/`), `gavel judge` shows the result and
  names the files in the note `uncommitted_changes`, but with a server it judges
  here with the baseline and the gate of the server and sends nothing
  (`judged_by` is `local`, and no pull request is filed), and `gavel report`
  fails without publishing a check or a comment, also with `--commit`. What
  Gavel writes itself (`.gavel/baseline`, `.gavel/results`) is not a change, nor
  is `MODULE.bazel.lock`. Commit the files and judge again. A run with
  `--commit` and `--branch` asks git too: where there is no repository, or git is
  not installed, it is judged as before, and where git refuses to read the
  repository (a container with another owner) it stops with what git said.
- **`gavel_tools` 0.14.0: the code written directly in a `go_binary` is
  analysed.** golangci-lint, archtest and dddcheck looked only at the libraries,
  and the files that a binary lists in its own `srcs` were skipped without a
  word when the project had another target to look at. A project with such code
  may see findings that it did not see. One whose binary uses cgo no longer
  passes with golangci-lint, that cannot read it, as with a cgo library.
- **`gavel_tools` 0.13.0: `ruff` says when it could not read a file.** It reads
  only UTF-8 and lints nothing of a file in another encoding, also when Python
  accepts it because it declares its encoding; the run passed as complete. It
  is an incomplete analysis now, which does not pass, and names the file: save
  it as UTF-8 or take it out of the target.
- **`gavel_tools` 0.12.0: golangci-lint gives its whole list.** It gave at most
  50 issues for each linter and 3 for each text, and said nothing of the rest:
  a new problem past the cut passed. A project over those limits sees now, as
  new, the findings that they hid; the first run that passes accepts them, or
  correct them. `error-prone` analyses a target with annotation processors
  (Lombok, Dagger, AutoValue) or with sources in a srcjar, which it called
  incomplete, and `eslint` says nothing of a file that the project ignores.
- **A run accepts into the baseline only what a rule of the gate looked at.**
  Once there is a baseline, a project with no quality gate, or whose gate has
  no `findings` rule, accepts no new finding, and without an
  `architecture_violations` rule it accepts no new violation: they are new on
  every run until a rule limits them. What was fixed still leaves, and the
  first run still saves what it saw. A project without a gate still passes, and
  its note says that the new findings are not accepted.
- **`gavel_tools` 0.11.0: a tool that could not look says so, and `dddcheck` has
  six more rules.** A file that does not parse, a compiler that dies or output
  that was cut make the analysis failed or incomplete, where some tools wrote a
  clean report. SpotBugs names files by their path in the workspace: its
  findings appear as new once in a stored baseline. A project that declares
  `ddd.roles`, `ddd.application` or `ddd.infrastructure` can get new findings of
  the rules D18 to D22; `ddd.userinterface` switches D21 on. A project that
  declares `ddd.domain` can get findings of D23: an object loaded from the
  database that is checked less than a new one. The rules and what each one
  cannot see are in the
  [catalog](https://github.com/gavelcode/gavel-tools/blob/main/docs/catalog.md).
- **`judged_by_gate` is required, and a run no gate judged is not "Passed".**
  Each case file, project, gavelspace project and pull request gate result says
  whether a ruling of the quality gate judged the run (read from its stored
  rulings, not from the gate the project has today). The web shows "No quality
  gate" instead of a green "Passed" everywhere, `gavel trends` and the MCP
  tool say "no gate" in the verdict of that run, and the gavelspace cards on the home
  are real links. Update the CLI and the server together.
- **`total_findings` and `severity_counts` are `null` when nobody looked.**
  A run whose tools did not run no longer answers 0 findings. Update the CLI
  and the server together.
- **The thresholds of `gavel config` and `gavel projects` have the names of
  `gavel.yaml`**: `max_error`, `max_warning`, not `maxError`, `maxWarning`.
- **An empty flag or input is an error, and a file nobody reads has no "no
  findings".** `--target-file ""`, `--project ""`, `--commit ""`, `--branch ""`
  and the same inputs of the MCP tools are refused (a variable that is not set
  expands to nothing and used to judge everything). `gavel lint --target-file`
  says "no findings" only for a file that an enabled tool reads: `.go`, `.py`,
  `.java`, `.rs`, `.ts` and `.tsx` in `srcs` for its language, any file in
  `srcs`, `data` or `compile_data` for a `common` tool, and any file when the
  project declares a bridge; otherwise it answers that nobody analyses it. A run
  cut by `--timeout` or Ctrl-C is never judged.
- **A project that cannot be judged is a failed result, not the end of the
  run.** It is `fail`, with no rulings and the note `not_judged` and its
  reason; the other projects are judged, printed and stored, and the exit code
  is a failure. In `--json` it has `not_judged` and none of `judged_by`,
  `gate_from`, the counts, `coverage_percent` and `newness`; the table, the MCP
  tools and the GitHub check say it was not judged and `gavel report` fails.
  What belongs to no project (no git, no server, a declaration
  that cannot be read) still stops the run before anything is written.
- **`failed_for_what_is_new` is the server's.** `Ruling` of the finalize answer
  carries it, and `Problem` carries `missing_permission` on a 403. Update the
  CLI and the server together.
- **The violations of `gavel judge --json` and `gavel lint --json` are all of
  them, each with its `status`.** `violations_count` is the total (new and
  accepted, one per identity) and `violations` lists new and `existing` ones,
  as `findings` does; before, only the new ones were counted and listed.
  `gavel_arch` answers the new ones and lists the accepted ones with
  `include_accepted: true`.
- **One list of notes for every interface, and `gavel trends --json` is an
  object.** Each project of `gavel judge --json` carries `notes` (`code`,
  `text`), and the CLI, the MCP tools and the GitHub check print all of them
  and decide none of their own; what a baseline does not know prints as
  unknown, not 0, and "first run — baseline saved" is said only when it was
  saved. The trends JSON is `{"runs": [...], "summary": {...}}`, not an array.
  A GitHub comment is one per check name.
- **What gavel.yaml and architecture.yml say must be true when they are read.**
  A layer that matches no folder of the repository, a tool that the catalog
  does not publish, a server address that is not `http(s)` and `archtest` or
  `dddcheck` selected without `.gavel/architecture.yml` stop the run and `gavel config`
  instead of passing or failing later.
- **One bridge name means one aspect in the whole `gavel.yaml`.** `gavel
  validate`, `gavel config`, `gavel projects` and every run now refuse a file
  that gives the same bridge `name` to different aspects or `build_flags` in
  two projects, as `gavel init` already did.
- **A token gives at most what it has; an email is what the API accepts.**
  `POST /me/tokens` with a token refuses scopes it lacks and a later end; an
  email `POST /sessions` would refuse is not an email; names are printable text
  of at most 100 characters (stored ones are cleaned).
- **The MCP tools list what is new, not everything.** `gavel_findings` and
  `gavel_lint_file` give the new findings and how many are already accepted
  (`include_accepted: true` lists those); `gavel_judge` lists what is new with
  file and line, 50 at most, and no longer prints trees of findings.
- **`gavel watch` is removed.** It analysed along a path of its own that
  drifted from the gate. An agent asks through `gavel mcp`, and
  `gavel lint --target-file` answers for one file.
- **A pull request says what was judged, not what became of it.** `status`,
  `PATCH /pleadings/{id}` and the `status` parameters are gone;
  `run_branch` is required to file one and `GateCondition.passed` is now
  `state` (passed, failed, not_evaluated, incomplete). Update the CLI and the
  server together.
- **A gavelspace keeps what was put in it, and its projects must exist.**
  Creating one that exists is `409` (before: `201`, emptied); registering
  a project of another organization or one that does not exist is `404`, and
  one that is already there `409`. The lists filtered by a gavelspace that does
  not exist (`gavelspace=` of casefiles, findings, history, pleadings) answer
  `404`, not an empty page. `target_pattern` is no longer read nor stored.
- **Who must change the password can do nothing else.** Every route but
  `GET /me`, `POST /me/password` and `DELETE /sessions/current` answers `403`,
  with a session or a token, and a token cannot be created. Scripts that log in
  with a first or temporary password must change it first.
- **A token lasts from 1 to 365 days, or none.** `expires_in_days` of 0, below
  0 or above 365 is `400`; before, 0 and negatives meant "never" and large
  values were accepted. A token name is printable text of at most 100 characters.
- **The server does not start with a setting it cannot read.**
  `GAVEL_SESSION_TTL_HOURS` and `GAVEL_SECURE_COOKIES` that are not a whole
  number of at least 1 or true/false stop it, naming the variable and the value.
- **What a run no longer looks at is not resolved.** Taking a tool out of
  `tooling`, narrowing the `pattern` or adding an `exclude` used to turn the
  debt it covered into resolved debt, and it came back as new. Now it stays in
  the baseline. Update the CLI and the server together.
- **New format of `.gavel/baseline/<project>/findings` and `architecture`.**
  A line can be `<fingerprint>\t<source>\t<file>` (`<id>\t<source>\t<directory>`
  in architecture). An older CLI reads those lines wrongly: everybody has to
  update. Fields with a tab or a line break are written quoted.
- **A passing `gavel lint` adds nothing to the baseline** when a rule was not
  evaluated (coverage, which lint does not collect). It still removes what was
  resolved.
- **A judged run keeps what may become the baseline.** A run over part of the
  project never touches a baseline, however many times it is finalized.
- **Gavel no longer runs `npx vitest`.** TypeScript is measured through
  Bazel, like every other language: a TypeScript project needs a Bazel test
  (`vitest_test`), otherwise its files count as 0 %, or as not measured when
  nothing else of the project is. Node and the installed dependencies are no
  longer needed wherever `gavel judge` runs. The reports of a test that runs
  inside its package are now named from the workspace, so the new code of
  those projects counts with its tests. A language that the project declares
  counts also in `new_code_coverage` when nothing measured it, and
  `typescript` covers JavaScript files.
- **A package that no test touches counts as 0 % coverage.** The coverage run
  asks Bazel for `--combined_report=lcov` and adds the files it lists to the
  measure, so a package without tests lowers the percentage. The coverage by
  file of the TypeScript projects shows as new once, because its paths are now
  those of the workspace.
- **A file of the project that no test runs counts as 0 % coverage.** Gavel
  now tells Bazel to instrument what the project analyses (its `pattern` minus
  its `exclude`, unless `coverage_options.instrumentation_filter` says
  otherwise) and adds the executable lines of the files that come without
  lines to the total; tests, `testdata` and generated code never count. The
  percentage can fall, in some projects a lot, and a project that passed the
  gate can fail it, naming `not run by any test: <files>`. Write the tests, or
  `exclude` what is not part of the project. Baselines from before are read as
  coverage not measured, so `min_delta` does not judge against them, and the
  server clears the coverage of its stored baselines when it migrates. Update
  the CLI and the server together: the ingest evidence accepts the optional
  `untested_files`.
- **A run with a server is judged by the server.** Update the CLI and the
  server together: an older CLI is refused with `400` on finalize. With
  `--server`, `GAVEL_SERVER_URL` or `server.url`, the command ends with the
  verdict of the quality gate stored on the server, fails if the server
  cannot judge the run, and no longer writes `.gavel/baseline/`. Before, the
  CLI judged locally and the server stored its verdict.
  `--require-submit` is still accepted and changes nothing.
- **Reading needs the `read` scope.** Before, any API token read everything.
  Now `read` reads everything the API offers; `ingest` reads only
  `GET /projects/{key}` and `GET /projects/{key}/baseline`, what a run
  needs; `admin` includes `read` and `project_sync` includes nothing.
  `GET /me` still answers any valid token and sessions are unchanged. Add
  the `read` scope to the tokens that call `gavel trends`, the MCP tool
  `gavel_trends` or any other read of the API; a `403` names the scope.
- **New code that no test measured counts as not covered.** An executable
  line of a project file that the coverage report does not know (a new
  package without tests) is a changed line that is not covered, so
  `new_code_coverage` can fail where it passed with `0 of 0 lines`. The
  ruling names the files. The ingest evidence accepts the optional
  `unmeasured_files`; update the CLI and the server together to get the same
  verdict from both.
- **A rule without evidence fails, in a local run as on the server.** A
  gate with `architecture_violations` and no `archtest` in `tooling`, or with
  a `license` rule (Gavel collects no licenses by itself), used to print
  `PASS` locally and fail on the server; `gavel judge` now fails it with
  `no <rule> evidence was submitted`. `gavel init` writes only the rules its
  tooling collects. Remove the rule, or add the tool that collects it.
- **`gavel lint` says which rules it did not evaluate.** A rule whose evidence
  lint does not collect (`coverage`, `new_code_coverage`) shows
  `NOT EVALUATED` instead of `PASS`, takes no part in the verdict, and has
  `"evaluated": false` in the JSON (`passed` stays `true` for older readers).
- **`gavel_tools` 0.8.0.** Two layers of `.gavel/architecture.yml` that claim
  a package equally make the run fail; the first name won, and the rules of the
  other layer were not checked. `dddcheck` has eight more rules, about the
  application layer, SQL and the borders between contexts. Three of them need
  no new setting, so a project that already declares its `ddd.roles` can get
  new findings. A raw identifier is also reported inside the filters and
  inputs that a command or a query is made of. The settings are in the
  [catalog](https://github.com/gavelcode/gavel-tools/blob/main/docs/catalog.md).
- **`--gavelspace` of `judge` and `lint` is removed.** It never had an effect;
  the name of the gavelspace comes from `gavel.yaml`.
- **A violation is known by its packages, not by its layers.** A new violation
  between two layers that already had one was reported as existing; now it is
  new. `gavel_tools` 0.8.0 names the packages and the layers of each violation;
  with an older one the layers are all Gavel knows. Update the CLI and the
  server together: the ingest evidence accepts the optional `source_layer` and
  `target_layer`. A baseline written before keeps working: its entry
  `rule:sourceLayer:targetLayer` stands until the first complete run of the
  branch replaces it.
- **An `exclude` that is not inside the project's `pattern` is refused, and
  an exclude means what Bazel means.** `//app-other/...` for `//app` or
  `//app:library` for `//app:lib` is now a configuration error, while
  `//app:legacy` inside `//app/...` is accepted. `//p` excludes the one target
  `//p:p`, not the package: use `//p/...` or `//p:all` for that. The root
  package (`//:all`, `//:name`) is a valid pattern. In the new-code coverage,
  the files of a package left out with `//p:all` no longer count. A pattern
  names any package Bazel accepts (`//packages/@acme/ui`, `//app/[id]`).
- **With a server, new code is compared with the default branch of the
  server.** The changed lines and the pull request used the `default_branch`
  of `gavel.yaml`; they now use the one the server follows for the project
  (the declared one when the server does not know the project yet). A server
  whose default branch cannot be read fails the run.
- **Coverage that cannot list the instrumented files is not measured.** Gavel
  asks Bazel for its `INFO` lines even when a `.bazelrc` hides them. If tests
  ran and Bazel still does not say where its LCOV report is, there is no
  coverage and the `coverage` rule fails with `coverage was not measured`;
  before, only the files a test touched counted, with a warning in the log.
- **An `archtest` that left no report is said, and `gavel lint` fails the
  rules it can evaluate.** Each language's `archtest` is its own evidence
  (`archtest (go)`, `archtest (typescript)`): a report counts only for the
  aspect that made it, and one that reported nothing is named as an analysis
  that did not run. `gavel lint` excuses only `coverage` and
  `new_code_coverage`; a rule without evidence fails like in `judge`
  (`--target-file` still excuses any). The MCP tool `gavel_arch` says, per
  project, when architecture was not evaluated.
- **Source code belongs to a run, and search no longer answers `url`.**
  `POST|GET /casefiles/{id}/source` replace `/projects/{key}/source`;
  `GET /search` answers `type`, `project_key` and `case_file_id` instead of
  `url`. Update the CLI and the server together.
- **A gate or a language list without its list is `400`, and so is a rule
  without its parameters.** `rules` and `languages` are required (`[]` still
  empties); `min_percentage: {}` or another strategy's field is refused, not a
  minimum of 0. In `gavel.yaml`, `coverage: {}`, `new_code_coverage: {}`,
  `architecture_violations: {}` and an empty `quality_gate:` are errors.
- **An `architecture.yml` with a key nobody reads is an error.** Fix or remove
  the key (`ddd` stays with its own checker). A project of another gavelspace
  than the `name` of `gavel.yaml` is refused: rename it, or take the project
  out of the old gavelspace.
- **A run is `pass` or `fail`, nothing else.** The outcome `warning` is gone
  from the contract, and a CLI refuses an outcome it does not know instead of
  taking it as a pass. Update the CLI and the server together.
- **A finding is identified by its tool, rule, file and place.** A bridge
  whose tool writes its own fingerprints no longer merges two files that
  share a line: its accepted findings show as new once. Catalog tools do not
  change.

### CLI

- **Fixed: a checkout with no branch warns also without a server, and its
  branch is not `HEAD`.** `gavel judge` and `gavel lint` on a detached checkout
  say it in the new note `no_branch` (text, `--json` and `verdict.json`) and on
  the error output, as they did only with a server; the run has no branch, and
  `branch` is absent where it said `HEAD`. `--branch` gives it one.
- **Fixed: a token that is not accepted says how to give another one.** The
  error of `gavel trends`, `gavel judge --server`, `gavel lint` and `gavel report`
  names `GAVEL_TOKEN` and `--token`.
- **Fixed: `gavel_judge` lists the 50 most serious new items.** The 50 are
  chosen among findings and architecture violations together, errors first,
  then warnings and notes, and not the first 50 by file. The count of the heading
  is the whole one and the list sends to `gavel_findings` and `gavel_arch` for
  the rest.
- **Fixed: `gavel init` refuses before it writes anything.** An imported
  `.bazelrc` that cannot be read, or a file that has to change and cannot be
  written (`MODULE.bazel`, `.bazelrc`, the root `BUILD.bazel`), stops it with the
  file named, and the workspace stays as it was, in a first run and in a second
  one.
- **Fixed: `gavel validate` does not say valid when Bazel refuses the
  workspace.** It asks Bazel (analysis only, nothing is built, no file is
  written) and tells in one line, with its file, what it refuses: a
  `MODULE.bazel` that does not parse, an import of a file that does not exist,
  a `bazel_config` that no `.bazelrc` defines, a `gavel_tools` version or a
  `.bazelversion` that does not exist. If Bazel cannot be run or does not end it
  says that it could not check. It also reads `.gavel/architecture.yml` when
  `gavel.yaml` cannot be used, and it advises `gavel init` only for what
  `gavel init` repairs. `gavel_validate` does the same and may take longer on a
  cold Bazel cache. Until now it only read files; Bazel runs code of the
  workspace to answer, as in `gavel judge`.
- **Fixed: `gavelspace: ""` is refused by every MCP tool that has it**, like
  the other inputs given empty, instead of using the default workspace
  (`gavel_init` wrote in it).
- **Fixed: `gavel trends` and `gavel_trends` do not show a run that no quality
  gate judged as a pass.** Its row says `no gate` in the verdict (a run that
  failed without a gate still says `fail`), and the pass rate counts only the
  runs that a gate judged: `Pass rate: 2/2 (1 run was not judged by a quality
  gate)`, or `Pass rate: no run was judged by a quality gate`. The note names
  those runs by their commit instead of speaking of the project of today, so it
  stays true after the project gets a gate. In `--json`, `summary.passed`
  counts only runs that a gate judged and `summary.without_gate` is the number
  of the others.
- **Fixed: a finding that a tool reports twice with two severities counts once,
  with the worst.** The same tool, rule, file, line, column and message is one
  finding, not `<fingerprint>:1` beside it: it was counted and listed twice.
  Two equal lines of a file, or two issues of one line in different columns or
  with different messages, are still two.
- **Fixed: the files of a baseline change together or not at all.** When one of
  them could not be replaced, the ones before it were already new while the
  command said that the baseline was not recorded; they are put back.
- **Fixed: a project that the server refuses no longer stops the others.**
  When the server answers about one project with a refusal (any 4xx but 401: a
  project of another gavelspace, a token that may not read it) while `gavel
  judge` or `gavel lint` reads its baseline or its quality gate, that project is
  a `fail` with `not_judged` and the reason of the server, nothing is stored or
  sent for it, and it is not analysed; the other projects are judged and keep
  their verdict. The exit code is 1. A server that does not answer, a 5xx, a
  token that is not known or an address that is not a Gavel server still stop
  the command, once.
- **Fixed: after a `gavel judge` that did not finish, `gavel report` publishes
  nothing.** Before it reads anything, a `gavel judge` that would store a
  verdict leaves a mark in `.gavel/results/` for each project it judges (or one
  that says it did not know which), and takes it away only when it has stored its
  verdicts. While a mark is there, `gavel report` exits 1 and says that a judge
  did not finish and to run it again; with `--project`, only the mark of that
  project counts, or that of a run of every project that could not read
  `gavel.yaml`. The earlier verdict of a project the run judges is deleted at
  the start; no other is. A run killed halfway works the same. `gavel lint`,
  `--dry-run` and `--target-file` leave no mark.
- **Fixed: a `gavel lint` that passes never adds a finding to the baseline.**
  It runs no test, and it now says so with a `tests` ruling that is `NOT
  EVALUATED` (in the text, the JSON, the MCP tools and the draft
  that a server judges), so it accepts nothing new even when the gate has no
  `coverage` rule. It still takes out what was fixed. The verdict does not
  change.
- **Fixed: an analysis that did not complete never gives a pass.** A tool that
  could not read a file, a bridge that left no report, a check of circles that
  could not be made and a tool that found nothing to analyse in the project now
  fail the verdict, in `gavel judge`, in `gavel lint`, for a project without a
  gate and on the server, and the `tool_execution` ruling names each tool. For
  a tool that found nothing, the reason says to take it out of `tooling` or
  correct the `pattern`. Such a run changes nothing in the baseline, and a
  first one creates none. A run over one file (`--target-file`) is not failed
  for the tools of other languages. A run stored before keeps its `incomplete`
  state.

- **Fixed: a project name stays inside `.gavel/`, and a Gavel token is only in
  `server.token`.** The name of a project is the folder of its baseline and of
  its stored verdict, so `gavel` refuses a name with an empty, `.` or `..` part
  between slashes (`team/app` is good; `/abs`, `team//app`, `a/../b`, `team/`
  and `..` are not), and stops before it reads or writes a folder of a project
  that a link leads out of `.gavel/baseline` or `.gavel/results`. A token
  written anywhere else in `gavel.yaml`, in `architecture.yml`, or in the
  address of the server stops the reading and is never printed; the error says
  where it goes and that it must be revoked. An answer of the server never
  shows the token that was sent to it. An alias that nothing defines is named,
  with the advice to write the value between quotes.

- **Fixed: `gavel validate` and `gavel init` read a workspace as it is.** A
  project named `team/app` keeps its baseline in `.gavel/baseline/team/app`,
  and `validate` no longer advises to delete `team`. A `.bazelrc` that is
  imported and cannot be read (not one that does not exist) stops `init`
  instead of writing the registry lines again, and `validate` says it cannot
  read it instead of saying the registry is not set.
- **Fixed: what was fixed is not said to be zero when it is not known, a tool
  that analysed only part is a warning in the SARIF export, and a file that
  cannot be read no longer raises the coverage.** When the analysis is
  incomplete or the run is over part of the project, `judge` does not know what
  was fixed: the text says why, `fixed_count` is absent in the JSON next to
  `fixed_unknown_because`, and the GitHub table shows a dash. `--output-sarif`
  exports a tool that analysed only part as `executionSuccessful: true` with a
  warning notification. A source file that exists but cannot be read fails the
  coverage instead of leaving its lines out, and lines count from 1.

- **Fixed: one answer about the pull request, and a server that fails on one
  project no longer hides the others.** The warning of a checkout without a
  branch and the note `pull_request_not_filed` agree, also for a run that is not
  sent (`--no-baseline-update`, `--dry-run`); a project the server could not
  judge is `not_judged` with the reason, the others are printed and stored, and
  the exit is 1. `--config ""`, `--server ""`, `--token ""`, `--timeout=0`, and
  `--project`/`--commit` of `gavel report` and `--branch` of `gavel trends`
  given empty are refused. A project without tools whose tests ran is judged by
  its tests; in `gavel lint` it is skipped saying so. An absolute run has
  `failed_for_what_is_new` false, an incomplete analysis says what is new and
  that what was fixed is not known instead of "no change", `gavel lint` lists
  the projects it skips (`skipped` in `--json`, before the answer in the MCP
  tools), and the note of unknown changed lines names the
  branch.
- **Fixed: `--timeout` and Ctrl-C stop the whole of Bazel**, its server and
  its children, and the queries that choose the targets share the time of the
  run instead of a limit of two minutes of their own.
- **Fixed: `--output-sarif` and `--output-lcov` say what the run says.** The
  SARIF has one run for each tool that looked, also when it found nothing, so
  the alerts of the last finding that was fixed are closed, and a tool that
  failed is written as failed. The LCOV holds the coverage that the JSON
  reports.
- A pull request number that does not fit is refused. The coverage run that
  does not build says why in a note, a bridge that does not build says it in
  one line, and the reason the changed lines are unknown is told.
- Imports (also of several lines) and type aliases no longer count as code in
  the estimate of executable lines; a skip that never closes counts as code.
- The trends and the MCP tools show "—" or "Findings: not measured" for a run
  where nobody looked, not 0.
- The coverage of a run is compared only with a baseline of the same scope.
  That held only for a baseline read from the server: the coverage that a run
  left in the baseline lost its scope on the way, so a pattern that narrowed and
  widened again was compared with other lines. The scope is kept now, the JSON
  says `coverage_delta` once (null, with `coverage_not_compared`, when the scopes
  differ), and a cycle between layers is not reported resolved by a run that
  looked at less.
- `delta.baseline_has_coverage_by_file` is what the baseline has, not an
  assumption: the published baseline says whether it keeps the coverage by file
  (`coverage_has_files`). The baseline of a server keeps only the percentage
  today, so a run judged with a server says false.
- A number that does not fit in the field is answered with its range, not only
  "must be a whole number".
- `gavel judge`, `gavel lint`, `gavel report` and `gavel init` refuse an empty
  `--output-sarif`, `--output-lcov`, `--pr-title`, `--pr-author`, `--pr-branch`,
  `--pr-target`, `--check-name` and `--config`.
- `gavel report` sends the checks to `GITHUB_API_URL` when it is set (GitHub
  Actions sets it, GitHub Enterprise included); only `https`, or `http` on this
  machine, since the token travels there.
- A build that fails says which target and why: the note `build_failed` names
  the targets and the first lines of the compiler error (a BUILD file that
  cannot be read, with its file and line), the ruling of `tests` names the
  tests that failed, and no note says that nobody looks at the code.
- "Not run by any test" is now "no coverage was recorded for", which is true of
  a file whose test ran and failed, and the ruling of `new_code_coverage` names
  the files whose new lines no test covered.
- Git and Bazel failures say what is missing (no repository, no commits, no
  `bazel` in the PATH, a pattern that matches nothing, `--timeout` reached, the
  run interrupted) instead of printing the `bazel build --aspects=…` line.
- With several projects, the advice of `gavel_judge` names the project of each
  failed rule.
- **A judgment says why it stops, and what it was judged with.** A run that
  stops forgets the earlier `verdict.json` of its projects, so `gavel report`
  never publishes another commit's. A project with no quality gate is
  `gate_from: none` with the note `no_quality_gate`; a rule that failed by
  `min_resolved` or for lack of evidence is not `failed_for_what_is_new`;
  `violations_comparison` is `not_collected` when no architecture was
  collected; `coverage_incomplete` is true when failed tests left no coverage;
  `analysis_incomplete` says it once. `--pr-number` needs `--pr-title`, and the
  other `--pr-*` flags need the number; a pull request the server did not
  take is the note `pull_request_not_filed`. `gavel trends` says why the
  server refused and writes the same arrows as `judge` (`↑`, `↓`, `=`) with
  `improving`, `worsening` or `steady`; `gavel report` prints whether the check
  passed.
- **Fixed: the CLI reads Bazel and git the same on every machine.** Bazel is
  asked for plain text (`--color=no`, `--noshow_timestamps`) wherever its text
  is read, an aspect with parameters keeps its files, the changed lines do not
  depend on `diff.interHunkContext` or `diff.renames`, a local default branch
  that is behind no longer makes the work of others new code, a branch named
  like a tag is named by its name, and `--timeout` running out while git is
  asked says so instead of advising `--commit`.
- **Fixed: an address that is not a gavel server says so whatever it answers,
  and a 401 says what to do** (give a token with `GAVEL_TOKEN` or `--token`,
  or the one given is not accepted) instead of advising to go on without the
  server.

- **Fixed: the CLI says what it does not understand, and init and validate
  agree about the Bazel files.** A word that no command takes (`gavel lint
  a.go`, `gavel judge billing`) is refused, with the flag to use; `gavel init`
  without a terminal says how to answer without one; a workspace without
  `gavel.yaml`, a misspelled key, an empty file and a `--project` that is not
  declared say what is wrong and what to do. `validate` asks only for the
  modules of the tools a project selects, advises `init` only for what `init`
  repairs, reports gavel modules declared by hand at another version, and
  `gavel init` on a declared workspace names the command that repairs it. A
  tool listed twice in a language is refused (Bazel stops with "aspect added
  more than once"), and Starlark single quotes and `.bazelrc` lines continued
  with `\` or set with `always` are read as Bazel reads them.
- **Fixed: the MCP tools work on the `gavelspace` they are given.** A server
  started with `bazel run` passed `BUILD_WORKSPACE_DIRECTORY` to the child, so
  `gavel_validate` answered, and `gavel_init` wrote, in another repository.
- **Fixed: `gavel lint --target-file` of a file that no analyzer looks at says
  so** (`nobody_analyses` in the JSON, which `gavel_lint_file` prints) instead
  of failing with "at least one evidence is required"; a project without
  analyzers or tests says to enable tools for it in `gavel.yaml`.
- **Fixed: a bridge with nothing to analyse in a `--target-file` run no longer
  fails the verdict**; in a whole run it still does, with the reason it gave.
  A file of the root package has the target `//:all`, so `gavel lint
  --target-file` works on it. The commit and the branch of a run come from the
  judged workspace, not from where `gavel` was started. "No test ran" names the
  size and tag filters in force. A `verdict.json` that is not a verdict is
  unreadable, not a pass.
- **A module is declared once.** `gavel init` writes in
  `.gavel/gavel.MODULE.bazel` only the `bazel_dep` that no other module file
  declares, and no longer adds `gavel_tools` when an included file has it;
  `gavel validate` reports a module declared twice, naming the files, where
  Bazel would refuse the workspace. `gavel init` lists the modules it wrote,
  not the tool binaries it adds nowhere.
- **`gavel validate --config=<file>` advises creating that file,** and
  `gavel init` and `gavel validate` agree on where the declaration goes. An
  unreadable folder no longer turns a layer into a library; a second YAML
  document in `gavel.yaml` or `architecture.yml` is refused instead of ignored.
- **`gavel projects` answers when a baseline cannot be read.** The project says
  `baseline_error`, the others are answered, the document is printed and the
  exit code is still a failure. `gavel config` and `gavel projects` say in
  `architecture_stops` which runs an unusable `architecture.yml` stops. The
  help of `gavel` names the languages of the catalog.

- **The output says why nothing is new, and who looked.** An absolute run
  writes "not compared: absolute run" instead of "0 new" (`newness` has
  `findings_comparison` and `violations_comparison`); a baseline that knows no
  findings no longer gives findings a status; `nobody_looked`,
  `coverage_incomplete` and, for `gavel lint --target-file` on a file no target
  builds, `no_target_builds` are fields of the JSON; the change in findings is
  "against the baseline"; a loss of coverage that reads as a loss shows ▼ in
  `gavel trends`, which also says whether each run was approved.
- **`gavel judge --dry-run`** judges and writes neither the baseline nor
  `.gavel/results/<project>/verdict.json` and sends nothing to a server.
  `--no-baseline-update` keeps writing the verdict that `gavel report`
  publishes.
- **The JSON of `judge` and `lint` says what is new** (`newness`: findings and
  architecture violations, new and accepted, a violation counted once however
  many files it names; `id` in each violation; `reported_tools`). The last
  line of the verdict says both the total and how many are new. With `--json`,
  stdout is only the document: the issues of a workspace without init go to
  stderr.
- **Fixed: an excluded package counts for nothing when another one depends on
  it.** The findings and violations of a package in `exclude` were still in
  the gate when an included package depended on it, and `//app:all` or
  `//:all` took more than their own package. A report belongs to the package
  that holds it; a bridge that reported only outside the project fails
  instead of passing. A bridge that breaks the shared build is no longer
  charged to the catalog tools, and each report goes to the aspect that wrote
  it.
- **Fixed: the line of a finding is read whatever its length** and only from
  the workspace; an escaped `%C3%A9` in a SARIF `uri` is decoded; a source file
  that cannot be read stops the parse instead of changing the identity. The
  accepted findings of a file whose path has spaces or accents, and those of a
  line longer than 64 KB, show as new once.
- **Fixed: a project with only `large` tests says which sizes found no test**
  and how to change them (`coverage_options.test_size_filters`).
- **Fixed: coverage that had no line to count is not 0 %.** The CLI, the JSON
  (`coverage_percent` and `new_code_coverage_percent` are omitted), the MCP
  and the GitHub report say it was not measured. Percentages are written
  rounded down to a tenth everywhere.
- **Fixed: `gavel lint --target-file` says when no analyzer of the project
  looks at the file** instead of leaving a file that nobody checked looking
  clean.
- **Fixed: the GitHub report of a first run counts every finding as new** and
  says that there was nothing to compare with.
- **`gavel trends --limit` must be at least 1.** `--limit=0` and negative values
  asked for nothing and were accepted; they are now refused, also through the
  `gavel_trends` MCP tool.
- **Fixed: `gavel validate` checks what `gavel init` installs.** It now reports a
  workspace without the `gavel_tools` dependency, without the Gavel registry in
  `.bazelrc`, or whose tooling needs a module nobody declares.
- **Fixed: a quality gate shared with a YAML alias keeps its empty rules.**
  `findings:` written alone in a gate reused with `*alias` or `<<:` was zero
  tolerance in the first project and was lost in the others.
- **`gavel projects` and `gavel config` read `--server`, `--token`,
  `GAVEL_SERVER_URL` and `GAVEL_TOKEN` like `gavel judge`**, so the server they
  name is the one that would judge; the token is never printed. `baseline.known`
  tells a clean baseline from a missing one.
- **A relative `--config` is taken from the directory where the command runs**,
  also by `gavel init`; `gavel init --from ""` is refused.
- **Fixed: the help no longer prints a token.** With `GAVEL_TOKEN` or
  `GITHUB_TOKEN` set, `--help` showed the value as the default of `--token`
  and `--github-token`. The flags still take the value of the environment.
- **Fixed: a bridge that builds is not lost because another one broke the
  build, and a coverage run that fails says why.** A warning on the shared
  build builds each bridge on its own, as `docs/configuration.md` says; the
  coverage note of a run that could not be read adds the first line of the
  reason. A refusal (403) from the server is the same answer in every call,
  with the text the server gave.
- **`.gavel/results/<project>/verdict.json` keeps what `gavel report` reads.**
  The trees and the coverage per file are no longer written; `--json` is
  unchanged and files written by earlier versions are still read.
- **Fixed: one answer to which server and which token.** The address is the
  one of `--server` or `GAVEL_SERVER_URL`, else `server.url`; the token is the
  one of `--token` or `GAVEL_TOKEN`, else `server.token`, and the token of the
  file is sent only to the server of the file. A token from the environment or
  the flag now reaches the server of `gavel.yaml`, `gavel trends` and
  `gavel_trends` read `server.url`, and `--server` is checked as `server.url`
  is.
- **Fixed: `--server` must start with `http://` or `https://`.** An address
  such as `localhost:8080` stops the run before anything is analysed.
- **Fixed: `gavel validate` reads `gavel.yaml`, and what it calls valid can be
  run.** It reports a missing or unusable `gavel.yaml`, the Bazel files and
  `architecture.yml` together, says what to do for each, and takes `--config`.
- **Fixed: `gavel init` leaves a workspace that can be run, or changes
  nothing.** The architecture file proposed has only the layers whose folders
  exist, and `archtest` and `dddcheck` are left out of the tooling of a language
  with none (the output says so); `init --from` with a file that cannot be read,
  or that selects either with nothing to propose, leaves the previous files as they were.
  `.gavel/gavel.yaml` is replaced whole, keeping its permissions.
  It writes only `.gavel/gavel.yaml` or the `--config` it is given, never a
  `gavel.yaml` at the root (which only counts as already declared), stops with
  an `architecture.yml` that no run could use, and declares the workspace last,
  so an install that fails leaves it undeclared. A layer that is a link inside
  the repository is found.
- **Fixed: `detect_cycles` without an architecture tool no longer approves
  `architecture_violations`.** With no architecture report the circles are not
  looked for, so the rule fails with `no architecture evidence was submitted`
  as it does with `detect_cycles: false`. A report whose tool failures cannot
  be read stops the run instead of being taken as clean.
- **A draft is judged with the quality gate of the server.** `lint`,
  `--target-file` and `--no-baseline-update` runs with a server say what CI
  will say; when the server has none for the project they use `gavel.yaml`, and
  when it cannot be read the command fails. The JSON says `gate_from` and
  `server_url`. `--target-file` takes a path inside the workspace in any form.
- **`gavel judge --server --pr-number N` sends the branch of its run** and
  accepts that the server amends a pull request it already has. When the
  server refuses, the warning says why; the verdict and the exit code do not
  change. `--pr-number` without a server warns that it files nothing.
- **`gavel judge --server` declares the gavelspace of `gavel.yaml`** with the
  projects it judged, after judging. A token without `project_sync` is fine
  (said only with `--verbose`); any other failure is a warning, never the
  verdict. An unreadable `.gavel/architecture.yml` is now told (a warning, the
  `architecture_error` of `gavel projects`, the MCP resource, `gavel validate`)
  instead of read as no policy.
- **Fixed: a finding has one severity in every list.** When two tools
  reported the same finding with different severities, the verdict counted the
  worst while the text, JSON, MCP and `gavel report` lists showed the first;
  they now show the worst.
- **Fixed: `gavel report` reads the verdict of every project**, also of one
  whose name has a slash; before, a failing one could leave the check green.
- **Fixed: new code counts before it is committed.** Changed lines are those
  of the working tree against the merge base, with the untracked files that
  git does not ignore.
- **Fixed: a tool that analysed nothing in a project resolves nothing.** The
  analysis is incomplete: the verdict does not fail for it, says which tool it
  was, and the known findings stay in the baseline.
- **Fixed: the first run of a branch keeps a refused finding as new.** A
  finding that the verdict refused does not enter the baseline when the
  branch becomes the default one.
- **Fixed: a run with a server compares with the default branch of the
  server**, whatever `gavel.yaml` says.
- **Fixed: the server learns when the analysis started.** The run sends
  `started_at`, so a slow run of an older commit no longer moves the baseline
  back over a newer one.
- **Fixed: a run with a server compares coverage too.** The baseline of the
  server publishes `coverage_percent`, so `min_delta` fails in a local run as
  it does on the server. An unknown change of coverage is no longer shown as
  `0.0%`: the text says `coverage: 40.5%` and the JSON omits `coverage_delta`.
- **Fixed: a run with a server never writes `.gavel/baseline/`**, not even
  `gavel lint` of a whole project.
- **Fixed: `gavel report` reports every project of the commit.** A verdict
  that cannot be read fails the check and the summary names it; `--project`
  limits the check to that project.
- **Fixed: a run with a server no longer reads `.gavel/baseline/`.** It took
  the baseline of the server but kept the local violations or findings when
  the server did not know them, so a local run could accept what the server
  rejects, and a broken local file could still stop it. The baseline of the
  server is used as published, what it does not know stays unknown, and a
  baseline that cannot be staged fails the command.
- **Fixed: a baseline that cannot be read stops the run.** `coverage.json`
  that is not valid JSON or holds a coverage the gate refuses, and `findings`
  or `architecture` left with merge conflict markers, used to be read as
  "nothing measured" or as extra entries, and the run then overwrote them.
  Now the run fails before it analyses, naming the file: fix it or restore
  it from git. With a server a broken local file does not stop the run.
- **Fixed: a violation counts once whatever the files that break it.** Two
  files of a package that imported the same package gave two violations to
  `max_violations` and to the counts of `gavel judge`, and one to the
  baseline. Now all of them count one; the report still lists both files.
- **Fixed: a package archtest could not analyse fails `tool_execution`**, for
  instance one that two layers of `.gavel/architecture.yml` claim equally. It
  used to pass with `architecture: PASS`. The ruling of a failed tool names
  the first three failures and counts the rest.
- **Fixed: `gavel lint --target-file` fails when no project analyses the file**
  instead of exiting 0 with nothing analysed. Files of the root package are
  matched by `//...`.
- **Fixed: a clean project keeps a clean baseline in `.gavel/baseline/`.** An
  empty `findings` or `architecture` file now means "none", and a run that
  submitted no findings no longer empties the baseline or reports its
  findings as fixed.
- **Fixed: a project whose name is not its key** ("My Service") can be used
  with a server: every call uses the key. `gavel trends --project` still takes
  the key.
- **Fixed: the findings and violations delta is the net change** of the run,
  not the count of new ones.
- **Fixed: a run that did not look at the whole project, or did not complete
  its analysis, no longer reports findings as fixed.** `gavel lint
  --target-file` and a run with a tool failure (code that does not build)
  reported every finding they did not see as fixed, in `fixed_count`,
  `findings_delta`, the server's `resolved_findings` and `min_resolved`.
  Both now count 0 resolved; `min_resolved` is not evaluated over part of
  the project, and a run whose analysis did not complete counts 0. A first
  run no longer shows a `violations_delta` while `findings_delta` is 0.
- **Fixed: an accepted finding or violation that the run did not look at stays
  in the baseline and is never called fixed.** A target that Bazel leaves out
  of the run (`tags = ["manual"]`, `--build_tag_filters`, or one that the tool
  no longer visits) made its findings "fixed" on that run and "new" on the next
  one. The CLI now asks Bazel, only when the baseline has an item that the run
  would resolve and did not see again, which source files the targets that
  reported reach (their `deps`, `embed` and `filegroup`s too, because the tools
  propagate), and says the others were not looked at (the note
  `accepted_not_looked_at`, with how many and one example). A bridge finding or a
  violation is looked at when a report was written in the package that owns it;
  a file that does not exist any more, or a package without a `BUILD` file, is
  fixed. If the query fails, nothing it asked about is resolved. With a server the CLI sends
  `not_looked_at` in the finalize request, and the server stores it with the
  run. Update the CLI and the server together.
- **Fixed: `gavel_lint_file`, `gavel_findings` and `gavel_arch`** say first
  that the analysis is incomplete, and why, instead of "No findings".
- **Fixed: a run with a server no longer shows a coverage change against
  `.gavel/baseline/`.** The coverage of the local files was kept when the
  server's baseline had none; now the run compares only with the server.
- **Fixed: a run sent to a server says why the server refused an evidence**
  (its reason) instead of only the status code.
- **Fixed: the pull request comment of `gavel` is updated, not duplicated,**
  when the pull request has more than 30 comments.
- **Fixed: a pull request filed by `gavel judge` merges into the default
  branch, not into its own branch.** New `--pr-target` names another one;
  an empty `--pr-branch` is the branch of the run.
- **Fixed: `gavel lint`, `--target-file` and `--no-baseline-update` with a
  server compare only against the server's baseline.** They fell back to
  `.gavel/baseline/`. A server without baseline for the project means no
  baseline; a server that cannot be read fails the command. A `404` is no
  longer logged as a warning.
- **Fixed: `gavel trends --project` takes the name that `gavel.yaml` gives
  the project**, not only its key: `"My Project"` is looked up as
  `my-project`. A text that no project of `gavel.yaml` has as name is still
  taken as the key, also outside a workspace.
- **`gavel trends` follows the default branch of the project.** It showed the
  runs of every branch and `--branch` filtered after `--limit`, so
  `--limit=20 --branch=main` could show fewer than 20. Now the server
  filters: without flags the default branch of the project on the server,
  `--branch X` that branch, and the new `--all-branches` every branch, with
  a Branch column. The heading always names the branch. For the previous
  output, pass `--all-branches`.
- **`gavel judge` uploads the source of the run it finalized, in batches,** and
  says which file it left out and why.
- **A gate removed on purpose stays removed.** The CLI reads
  `quality_gate_decided`, not whether there are rules: a run no longer sets its
  gate again (an `ingest` token stops failing) and a draft is judged with the
  empty gate, as the server judges it.
- **`detect_cycles` is checked.** Each group of layers that depend on one
  another is one violation, and a run that could not look neither approves nor
  resolves it (needs `gavel_tools` 0.9.0, now the pinned version).
- **The CLI sends the `name` of `gavel.yaml`** when it opens a run, and stops
  with the server's text when the project belongs to another gavelspace.
- **`gavel init --from` refuses a file Gavel cannot read** and writes nothing.
- **A run sends one evidence for each tool, not one for each target,** and
  uploads the source of its findings before finalizing. It fails when the
  baseline of the server cannot be read, and when the baseline files cannot all
  be written (they are replaced together or not at all).
- **`gavel validate` and `gavel judge` require the `gavel_lint_config`
  target** that `gavel init` adds to the root `BUILD.bazel` (or `BUILD`); a
  commented-out one does not count. Before, `validate` said valid and no
  target could be analysed. `gavel init` lists every file it changed under
  its real name, and `validate` advises `--from=X --config=X` for a
  declaration that is not `.gavel/gavel.yaml`.
- **`gavel projects` and `gavel config` say more.** `baseline` carries
  `findings_known` and `violations_known` (a baseline that never evaluated
  the architecture is not "0 accepted"), each rule carries its `strategy`,
  and `unjudgeable_projects` lists the projects that a missing or broken
  `architecture.yml` stops. A module file that cannot be read is an error,
  not a dependency that is not declared.
- **`gavel init` says why it proposed no layers** when only one of the
  folders it knows is there, and a project name with no letter from a to z
  nor digit is refused with that rule.
- **Fixed: `validate` and `init` judge the Bazel files as Bazel does.** A
  repeated repo name is what Bazel refuses, not a repeated module: the same
  module at two versions under two `repo_name` is valid, and two modules under
  one `repo_name` are not. An `import` of `.gavel/gavel.bazelrc`, or a
  `try-import` with other spaces, is the line `init` wants, and `init` no
  longer adds a second one. The gavel modules declared by hand are compared
  with the version of the `gavel_tools` the workspace declares, in both. A list
  where a mapping goes in `gavel.yaml` or `architecture.yml` is said without Go
  types.
- **Fixed: an empty `--config` is refused, not taken as "not given".** `gavel
  init --from=x --config="$OUT"` with `OUT` unset replaced `.gavel/gavel.yaml`;
  `init`, `validate`, `config` and `projects` now stop, and `gavel_init` passes
  an empty `config` on so that it is refused too.
- **Fixed: `validate` no longer calls valid what a run refuses.** A baseline
  that cannot be read (merge conflict markers, say) is an issue with the file,
  the line and what to do; two layers with one pattern in `architecture.yml`
  are refused; and `judge` and `lint` stop, as `validate` does, when a tool
  selected has no Bazel module. A baseline folder of a project that is not
  declared (a renamed one) is told as a note, without making the workspace
  invalid. The examples `python-repo` and `rust-fullstack-repo` had such folders.
- **Fixed: a limit that is not a whole number is refused.** `max_error: 1.5` or
  `min_resolved: 2.7` were cut in silence. A tool listed twice is said under
  `tooling`, and a `--project` that is not declared loses the names of the query
  in `judge` and `lint`.

### Server

- **Fixed: every address under `/api` that does not exist answers 404 with the
  JSON problem.** `/api/v1/nothing`, `/api/v1`, `/api/v1/projects/x/nothing`
  and the like answered `404 page not found` in plain text; they answer the
  same problem as `/api/nothing`, for every method and with or without a
  session. A method that an address does not have answers 405 in JSON and keeps
  its `Allow`.
- **Fixed: two people who change the same part of a project at once no longer
  overwrite each other.** Two different quality gates, language lists or default
  branches sent at the same moment both answered 204 and one was lost; now the
  one that did not enter answers 409 (`the project was changed by another
  request; try again`). Changes of different parts are all kept, and a change
  that leaves what the other one already left is not a conflict.
- **A page of another origin cannot give orders with the session of a person.**
  Any request that is not a read and that a browser says comes from another
  origin, also another port of the same host, is refused with a 403 before the
  session is looked at. The `gavel` command, scripts with a token and the web
  of the server work as before. A proxy must pass `Host` unchanged
  ([deployment](docs/deployment.md#reverse-proxy)).
- **An API token never makes an administrator.** Adding a person with the role
  `admin`, giving the role `admin` to somebody, activating a deactivated
  administrator and giving a password to an administrator are refused with
  `403` for any token, whatever its scopes; an
  administrator who has signed in does them, and so does `gavel-server`. A token
  still adds, changes and gives passwords to the other roles. The new permission
  `make_administrators` appears in `GET /me`.

- **Fixed: what is stored is held to what can be created, and a refusal has
  one text.** A tenant, user, API token, session, password or project that was
  stored without what a new one needs (an id, an organization, a hash, an
  empty language, a session that ends before it starts, ten failed passwords
  and no time of the last) is data that cannot be read, not a valid object;
  `AdoptLanguages`, a gate or a default branch given no moment are refused. A
  person who is not of the organization is `member not found` (or `user not
  found` when changing a person) and a taken email is `email already in use`
  over HTTP, as in `gavel-server`.
- **Fixed: a run says whether its analysis was incomplete, and the history
  and the latest analysis follow the branch that stands in after a change of
  default.** The detail of a run has `incomplete`. For one rule, the findings,
  the history of findings and the latest analysis show the former default
  branch until the new one has a run; a day or a project never analysed is
  `null` in the history, and `0` only for a gavelspace without projects. The
  trend of coverage of the runs of a project no longer subtracts percentages
  measured over different scopes.

- **A request that cannot be read is told in the words of the contract.**
  A body or a parameter of the wrong kind says the field and what was
  expected (`key must be text`, `limit must be a whole number`, `email is not
  a valid email`), not a Go type. The contract declares the 413 of a body over
  1 MiB (10 MiB for casefiles, evidence, sources and pleadings of a project)
  and the 409 of a project that belongs to another gavelspace; that text no
  longer tells to rename the project in `gavel.yaml`.

- **A name is one readable line.** The name of a project has at most 200
  characters, and neither it nor the name of a person may hold the
  characters that change the direction of the text. Names already stored
  still load. `gavel-server serve` and `migrate` print the error of a wrong
  setting, not their usage.

- **The dashboard no longer answers a write or a missing file with the page.**
  Only `GET` and `HEAD` of a page fall back to `index.html`; another method is
  405 with `Allow`, a path under `/api` that no route takes is 404 with the
  problem document, and so is a file under `/assets/` that the build does not
  have.

- **`Authorization: bearer …` is the same scheme as `Bearer …`** (RFC 9110,
  11.1). Another scheme, or none, is still no credential.

- **An empty `role` or `tenant` that was sent is refused, not replaced by the
  default.** `POST /admin/users` with `"role": ""` and `POST /sessions` with
  `"tenant": ""` are 400s that name the field; the default is for what was not
  sent.
- The failed tests and the uncovered files of a run are sent to the server and
  stored.
- The baseline of a commit is that of the complete run that started last, and
  a replaced run keeps when its commit was first seen.
- The history of findings continues across a change of the default branch, and
  the findings of runs stored before they were compared are `not_compared`.
- A 401 or a 403 on the gate is refused with the reason, like the other calls.

- **Fixed: an evidence without the field its subtype needs, or with more than
  one content, is refused (400).** `{"architecture":{"violation":[]}}` and an
  empty `license`, `tool_execution`, `coverage` or `new_code_coverage` object
  stored a run that found nothing and the gate passed. An empty list or a zero
  that is sent is still valid.
- **Fixed: the runs of one commit are told apart by their start.** Moments
  are stored with microseconds (migration 00037) so six runs that start in the
  same second no longer leave a random one; when the start is equal the run
  opened last stays. A run stored before the report that stands was marked
  shows its findings once it is judged.
- **Fixed: a session that lasts too long stops the server at start.**
  `GAVEL_SESSION_TTL_HOURS` accepts 1 to 8760 (one year); a larger value
  overflowed and every login answered 400. The error names the variable, the
  value and the bound.

- **Removed: `GAVEL_DATA_DIR`.** Nothing read the data directory, yet every
  server command created `./data/analyses` and failed in a read-only folder.
  A server that has the variable set starts as if it had not.

- **Fixed: `user change-email` with the email the person already has** wrote
  and said "email changed". It writes nothing and says the person already has it.

- **The API and `gavel-server` answer what is true.** A revoked token is no
  longer `is_expired`; the token of somebody else and an unknown `project_id`
  of the pleadings are 404; `DELETE /sessions/current` with an API token is 403,
  since a token has no session; a pull request sent again without its author
  keeps the one that was known. `gavel-server` refuses the words it does not
  understand, and says that it listens only once it does.

- **Fixed: the coverage of a run, the report that stands for a repeated
  finding and the files of an evidence are worked out and stored once.** The
  coverage of a run and the report kept for a finding two tools both report
  are stored when the run is saved (migration 00036, forward only, fills the
  existing runs with what the lists showed); an evidence and its covered
  lines are stored in one transaction, so a retry cannot answer 201 without
  them. Stored lines that cannot be read answer 500.

- **Fixed: a baseline that was not recorded answers 500**, whatever the cause,
  and the GitHub check says what was not compared nor analysed, and tells a
  failed gate from a verdict that could not be read.
- **Fixed: the coverage of a file is stored under one path and merged across
  evidences,** without losing a line when two requests arrive together.
- **`user set-password --revoke-tokens` always revokes.** It left the tokens
  of a deactivated person or of a suspended organization alive, and they
  worked again once the person was active. It now revokes every token that is
  not revoked or expired and says how many, which could not be revoked and how
  the rest stand (working, on hold, refused).
- **`user set-password` says only what it knows about the tokens.** When it
  could not count or revoke them it printed that there was no token next to
  the error; now it says they could not be counted and, with `--revoke-tokens`,
  that some may still be alive. For refused tokens it says exactly what they
  wait for: the person active, the organization active and the password
  changed.
- **Fixed: one person with an email that is no longer valid does not take
  `GET /admin/users` down,** nor `PATCH /admin/users/{id}`, `GET /me` or the
  other answers that carry a stored email: they answer the email as stored.
- **Fixed: the lists of projects and pleadings answer 500, not 400,** when a
  stored default branch, commit or run branch cannot be read.
- **Fixed: the total and the page of a list agree.** Pleadings, members and
  tokens read both at the same moment.
- **`POST /projects/{key}/quality-gate` without `rules`** says that an initial
  gate needs at least one rule, instead of advising `[]`, which is refused too.

- **Fixed: data that is stored and cannot be read is a fault of the server.**
  A person stored without a name, a pleading with an empty title, evidence
  without a source or a gate rule that is no longer valid made login, changing
  a person, the tokens of a person, filing a pleading, finalizing a run and
  reading a project answer 400 as if the caller had sent it. They answer 500
  with a reference, and the log says which stored object could not be read.
- **A password someone else gives is always temporary; creating a user says
  "email already exists" only when the email is taken.** Other conflicts keep
  their own text, and the server cleans expired sessions through a use case.

- **Fixed: executable lines of Rust, Java and TypeScript.** A Rust line that
  starts with `*` (`*total += 1;`) is code, and a Java or TypeScript method
  whose `{` is alone on the next line no longer makes the file vanish from
  the coverage.
- **Fixed: a report too long for GitHub is cut and says so.** The check and
  the comment list the architecture violations that fit and end with `… and N
  more architecture violations`; the table and the unreadable verdicts are
  always there, and the message and title of an annotation are cut to what
  GitHub accepts.
- **Fixed: where a finding or a violation comes from does not depend on the
  order its evidences arrived.** When several sources bring the same one, the
  smallest source and place is kept, and a fingerprint reported under two
  subtypes is filed under the smallest.
- **Fixed: a run that reports an error is not a complete analysis.** An
  analyzer that ends successfully but writes an `error`, or a notification
  without `level` (SARIF reads it as `warning`), marks its evidence as
  incomplete; `note` and `none` do not.
- **Fixed: a coverage that reaches the minimum passes, and one that misses it
  never reads as reached.** 29 of 50 lines is exactly 58 %, a failed minimum
  shows the measured figure rounded down (`79.9% coverage (min 80.0%)`), and
  the latest verdicts carry the figures as text next to the numbers.
- **Fixed: a run that measured no coverage is not at 0%.** `POST
  /casefiles/{id}/finalize` answers `counters.coverage_percent: null` when
  nothing was measured. A CLI that predates this reads the null as 0, as before;
  update it to tell the two apart.
- **Fixed: the source of a judged run is not changed.** `POST
  /casefiles/{id}/source` answers `409` once the verdict is written, as the
  evidence already did.
- **Fixed: `min_resolved` without a baseline is incomplete, not failed.** As
  `min_delta` already was: what cannot be compared is `incomplete`, with
  `resolved count not compared: the baseline has no <kind>`. A baseline that
  knows the kind and holds nothing of it still fails `resolved 0 (min N)`.
  `min_resolved` above 2147483647 is refused in `gavel.yaml`.
- **Fixed: `GET /findings` refuses a `severity` or `status` that does not
  exist** with `400` listing the accepted values, instead of an empty page.
- **A pull request shows its newest commit.** Judging an older commit again
  no longer takes it back to that commit: runs are ordered by when their
  commit was first seen, then by when they started, as the project page does.
  A branch moved back keeps showing the newer commit until a new one is judged.
- **An organization keeps an administrator who can enter**; one rule finishes
  what stopped half way; reactivating it does not bring back old sessions.
  New `gavel-server user change-email`; a failure to note a token's last use no
  longer refuses it; `set-password` says tokens wait while the password is temporary.
- **A pull request is filed once per number and loses nothing.** Filing the
  same number again amends it (`200`; `201` the first time), an older run
  changes nothing, and two at once cannot store two. `409` when no judged run
  of the commit exists on `run_branch`; the list shows the last amended first
  and answers `project_key` and `case_file_id`. A run recorded under `HEAD`
  (a checkout without a branch) can stand behind it. The migration keeps each run.
- **Gavelspaces no longer lose projects.** Registering projects at once, or
  creating the same gavelspace twice, is safe (versioned, `409` when it keeps
  changing). Added `DELETE /gavelspaces/{name}` (projects and runs stay) and
  `POST /gavelspaces/{name}/declaration` (`project_sync`): creates the gavelspace
  and adds the projects named, never removes. Names: at most 100 characters,
  no control characters, not `.` nor `..`; migration 00027 cleans the old ones.
- **Administrators manage people through the API** (`/admin/users`, asking for
  the permission to manage people, which `GET /me` lists). The last administrator
  stays; activating someone again gives back their tokens, not their sessions
  (migration `00026`). A maintainer's session may open a pull request.
- **Organization and authentication are two contexts.** Who belongs where
  and with which role is separate from how someone proves who they are; the
  password has its own record (migration `00025`, which a server of before
  cannot use) and the other tables keep their names. Entering is decided once:
  a suspended tenant or inactive member loses live sessions and tokens.
- **Ten wrong passwords refuse the credential for 15 minutes.** The same `401`
  as any wrong login, also for the right password; `POST /me/password` counts
  too. Tokens keep working after a password change and `user set-password`
  lists them (`--revoke-tokens`). A store failure is a `500`, not a `401`.
- **A session belongs to the password it was opened with,** and a start that
  stopped before the first administrator had a password finishes it at the next
  `serve`. Only a wrong password counts as a failure, so right ones are not
  refused while somebody guesses.
- **Fixed: changing the default branch keeps what was accepted.** The project
  remembers the branches it followed before, and while the new default branch
  has no baseline the reference is theirs. Before, everything was new once and
  the second run accepted it. `GET /projects/{key}/baseline` answers the same
  reference. Migration `00024`.
- **`scope` in `POST /casefiles`.** An optional `{pattern, excludes}` says what
  the run looked at; absent means everything, and a pattern that cannot be read
  answers `400`. `GET /projects/{key}/baseline` sends `finding_origins` and
  `violation_origins`, and each ruling has a `state`
  (`passed`, `failed`, `not_evaluated`, `incomplete`). Migration `00023`.
- **`only_state=true` on `GET /casefiles` and `GET /projects/{key}/casefiles`**
  lists only the judged runs that are not absolute; `gavel trends` and the MCP
  ask for it.
- **Fixed: text that cannot be stored answers `400`, not `500`.** A body, a
  path or a filter with a NUL character or bytes that are not UTF-8 is a
  mistake of the request; the answer says so and the server logs it as a
  refused request.
  Names and languages of projects stored before with a line break, a tab or
  another control character are cleaned when the server migrates (each run
  becomes one space, the ends are trimmed, an empty name becomes the key of
  the project), so those projects load again.
- **Fixed: an absolute run does not replace the normal one.** It replaces only
  earlier absolute runs of its commit and is never the state of a project, a
  commit or a pull request; `CaseFile` carries `absolute` and the web marks it.
- **Fixed: a run without evidence is not approved.** Finalizing a case file
  that holds none answers `409` and leaves it open. New-code coverage that
  names unmeasured files without an uncovered line for each is refused.
- **Fixed: one finding, one severity.** A fingerprint reported with two
  severities counts once, with the worst one, in the verdict and in the lists.
- **Fixed: coverage that was not measured is decided in the domain.** A run
  with no coverage line fails a coverage rule as `coverage was not measured`
  and never becomes the coverage baseline.
- **Fixed: the baseline knows the kind of each finding.** A run that submitted
  only one kind of findings (`code_quality`, `sast`, …) replaced the whole
  baseline, so the other kinds came back as new in the next run, and
  `min_resolved` of one kind was met by findings of another that had gone
  away. A run now speaks only about the kinds it submitted, and `min_resolved`
  counts the findings of its own kind. The baseline is stored by kind
  (migration `00020`); `GET /projects/{key}/baseline` adds
  `fingerprints_by_subtype`. Update the CLI and the server together.
- **Fixed: a case file is read as it was at one moment.** A read that met the
  judgment of the run, or its replacement by a later run, could answer a
  verdict without its rulings, or the opposite. The case file, its lists and
  its detail now read in one snapshot.
- **Fixed: the same evidence id with other content is a conflict.** Sending an
  id the case file already holds with another subtype, source or content
  answered 201 and kept the first, while the per-file coverage of the second
  was saved. It now answers 409 and stores nothing; the same evidence again,
  whatever its `collected_at`, is still accepted without effect.
- **Fixed: a feature branch no longer hides the first run of the default
  branch.** The baseline it started for the default branch stood for the
  moment of the feature's commit, so the first run of the default branch,
  if its commit had been seen earlier, was ignored. That baseline now stands
  for no commit, and the first run of the default branch replaces it.
- **Fixed: the findings of a run that was not compared are `not_compared`,
  not `new`.** An absolute run, or a case file without a verdict, listed its
  findings as `new` while its counters said `new_findings: 0`. The status
  `new` or `existing` is now only for a compared run, a first run without a
  baseline included, and the web shows `not compared`. The migration marks
  the findings already stored.
- **Fixed: the same finding, or the same violation, counts once.** An evidence
  that repeated a finding made a rule with a maximum count it twice, while two
  evidences with it counted it once. Findings with one fingerprint, and
  violations equal in everything, are now one.
- **Fixed: a run that analysed only part of the project no longer makes the
  baseline forget the rest.** With a degraded tool, a passing run replaced the
  baseline by what it saw and the next complete run reported the rest as new.
  Now it adds what it saw and removes nothing, and a failing one removes
  nothing.
- **Fixed: analysing an old commit again keeps its place.** The latest
  analysis of a branch was the run that started last, so running again the
  job of an old commit of `main` made it the latest: the project showed its
  old findings and its baseline moved back, accepting what later commits had
  fixed. A commit now keeps the moment it was first seen on its branch and
  that moment, not the start of the run, decides the latest analysis, the
  findings of a project, the history by day and the baseline. `GET
  /casefiles` and `GET /projects/{key}/casefiles` with `branch` list the
  history of the branch in the order of its commits; without `branch` they
  keep the order of `started_at`. The server migrates by itself (`0017`).
- **Fixed: the branch and the commit of a run are plain text.** A branch or
  a commit with a line break, a tab or another control character is refused
  with `400`; spaces, accents and slashes stay valid.
- **Fixed: a second run of a commit no longer hides the first, and the
  counters are the ones of the verdict.** Opening a run deleted the earlier
  run of the same commit, so two jobs at once (or a retry) could leave the
  commit without a verdict. A run replaces the earlier ones of the commit and
  branch only when it is judged, and `POST /casefiles` no longer answers
  `409` for a commit that already has a run. The new, existing and resolved
  counts are saved with the verdict: before, the answer said `2 new` and the
  database kept 0. Finalizing a case file again answers its stored verdict and
  records the baseline if that failed, so a client that lost the answer can
  repeat the request; a baseline that cannot be recorded answers `500`, and the
  CLI repeats the request up to twice. `GET /findings` answers `400` for a
  `project_id` or `casefile_id` that is not an id. A run that has no verdict
  24 hours after the server recorded it is deleted when its project opens
  another run, so a cancelled job no longer stays pending in the lists.
- **Fixed: the state of a project is the one of its default branch.** The
  verdict and the findings that `GET /projects`, `GET /projects/{key}` and the
  dashboard showed came from the last run of any branch, so a run of a pull
  request turned the project red. A project whose default branch was never
  analysed shows no verdict. `GET /findings` without `casefile_id` lists the
  findings of the last judged run of the default branch of each project, and
  the failing-project card and the coverage trend of the dashboard show that
  branch too. `GET /casefiles` takes an optional `branch`, and the projects of
  a gavelspace carry their `default_branch`. `gavel judge` warns when the
  checkout has no branch (`HEAD`) and `--branch` was not given: pass it in CI.
- **Fixed: the source of a repository is always served as text.**
  `GET /projects/{key}/source` answers `application/json` for `.json` files
  and `text/plain` for the rest, also for files stored before. Every answer
  of the server carries `X-Content-Type-Options: nosniff`.
- **Fixed: `POST /projects` with a blank `default_branch` is refused** with
  `400` instead of ignored. Leave the field out to get the default.
- **Fixed: `GET /me/tokens` answers pages.** It ignored `limit` and `cursor`
  and answered every token; now it answers 50 by default, at most 200, newest
  first, with a `next_cursor` to go on.
- **Fixed: every route that takes a body limits it to 1 MiB**, and answers
  `413` when it is bigger. Ingest, source upload and pull requests keep
  their 10 MiB.
- **Fixed: `limit` is capped at 200 on every list and on `GET /search`**, as
  the contract says. A bigger number answers 200 items and a `next_cursor`
  to go on, not an error.
- **Fixed: an unexpected server error no longer shows its text.** The answer
  is `500` with `internal error, reference <id>` and the server logs the
  whole error under the same reference; errors with a known kind answer
  `400`, `403`, `404` or `409` with their message, and a panic in a handler
  answers the same `500`. The web shows the reason of `4xx` answers.
- **Fixed: a case file counts each finding once**, and `GET /findings` lists
  the findings of the latest judged run of each project, not of every run.
  It takes a `fingerprint` filter.
- **Fixed: ingesting a findings evidence needs its list of findings** (an
  empty list is valid); a `code_quality` evidence with only coverage is `400`.
- **Fixed: reading the coverage of a file stays inside the tenant.**
- **Fixed: a baseline no longer goes back in time**: a run that started before
  the one the baseline stands for changes nothing. A run cannot start after
  the moment the server opened its case file.
- **Fixed: a gate rule is refused when its `min_resolved` or `min_delta` does
  not fit the subject.**
- **Changed: `GET /search` only looks inside the tenant of the caller.**
  Results come projects first (by name), then case files and
  findings (most recent first), until the limit is full.
- **Changed: the token form of the web dashboard offers the four scopes**
  (`ingest`, `read`, `project_sync`, `admin`), each with what it is for.
- **Added: `POST /projects/{key}/quality-gate`** sets the first gate (`201`,
  or `409` when the project has rules) with the `project_sync` scope or an
  administrator; `PUT` stays administrator only.
- **Added: `default_branch` on `POST /projects`** and
  `PUT /projects/{key}/default-branch` (administrator).
- **Changed: finalize takes `tests`, `coverage_gap` and `new_code_gap`**
  instead of a verdict and counters, and the `tool_execution` evidence
  subtype is accepted on ingest.
- **Changed: on the server a rule without evidence fails.** Every rule of the
  gate needs the evidence of its subject (`no <subject> evidence was
  submitted`); a local run keeps passing such a rule.
- **Fixed: the server judges against the default branch baseline.**
  `min_resolved` and `min_delta` gave different results on a second push of
  the same branch, and architecture violations already in the baseline counted.
- **Fixed: a gate condition must belong to its subject.** `min_resolved` is
  refused outside the finding subjects and `architecture`, `min_delta`
  outside `coverage` and must be a finite number; before, a coverage rule
  with `min_resolved` failed every judgement. A forbidden license list and a
  language list are trimmed and cleaned of blanks and repeats, and a gate
  without rules is no longer "adopted" with `201`.
- **Fixed: a project is read as it was at one moment.** Reading a project while
  another request saved it could mix its name with the languages or the gate
  of the other version; the server could then judge with that mix.
- **A project accepts the branch names that its judgements accept.** A default
  branch with a character nobody can see (zero-width space, byte order mark,
  bidirectional marks, line separators) is now refused with `400` naming the
  character, instead of being stored and breaking `GET /projects` for the
  whole organization. The migration removes those characters from stored
  names, and uses `main` when nothing valid is left.
- **Source code is kept by run, and search is fast and fair.** An upload of
  more than 500 files, an unacceptable path or another run's id is refused;
  migration 00029 keeps what was stored. Search answers from the state of each
  project (the latest run of each followed branch, each finding once), ignores
  case and shares the limit among kinds. An index on findings by run and
  fingerprint serves it.
- **A gate emptied by an administrator stays decided.** `GET /projects/{key}`
  answers `quality_gate_decided`, and `POST /projects/{key}/quality-gate` is
  `409` once it is true, also with no rules. Migration 00033 marks the
  projects that have rules.
- **A project belongs to one gavelspace at most.** Declaring or registering a
  project another gavelspace has is `409` naming it, also when two are asked at
  once; migration 00034 leaves a project that was in several in the oldest.
- **A run may name its gavelspace** (`gavelspace` in `POST /casefiles` and in
  `GET /projects/{key}/baseline`): `409` before anything is stored when the
  project belongs to another one.
- **A gavelspace deleted and created again does not start over.** Its version
  never repeats, so a declaration that read the old one cannot replace the new
  list. Names in a path (`100% Rust`, `a%41`) are read once.
- **Of the judged runs of one commit and branch, the one that started last
  stays,** whichever was judged last; the others are deleted, and finalizing
  one of them again says so. A branch judged before the default branch ran no
  longer decides what it accepts.
- **Uploading evidence costs the same for the last as for the first:** a run
  writes only what is new, reads in batches and sets the status of its findings
  at once; `findings.id` is a `bigint` (migration 00030). A `min_delta` rule
  with no coverage in the baseline is `incomplete`.

### Web

- **Every page tells loading, failed, none and not measured apart.** A failure
  says why and offers Try again, "not found" is only for a 404, a dash is shown
  where nothing was compared, a session that ended sends to sign-in and a log
  out leaves nothing in the tab. Every run and finding names its project, a
  finding is opened by project and fingerprint, "Filter by file path" matches
  any part of the path, and `GET /casefiles` carries `project_key` and
  `incomplete` for each run.

- **A run that is no longer there says so** instead of "0 findings".

- **The web says what it did not see instead of showing zero.** The findings of
  a gavelspace, its overview and its totals name the projects whose last run did
  not look for findings, and the ones never analysed, apart from the findings
  that were counted. Each part of the overview that cannot be loaded says so with
  Try again, and the card of a failing project is read from the branch of its
  verdict. A run without scope says that it is not known what it looked at, in
  its page, the list of runs and its project.

- **Comparing two runs says which one is missing, unmeasured, unfinished or
  partial.** A run that is no longer there, or of another organization, is named
  and nothing is counted for it; a run where nobody looked for findings is not
  compared; an incomplete run is warned and a run without verdict says that it
  is not finished. The head of the page gives the project, commit, branch and
  scope of each run, and says when the projects differ.

- **Giving a temporary password says the person's tokens wait** until they
  change it.
- **The pull request pages show what was judged.** The list drops the state
  and the conditions and shows the project, the author when known and when it
  was last amended; the page links to the run and its findings and names the
  four states of each condition, counting as met only what passed.
- **Gavelspaces can be deleted and projects taken out of them** by those who
  administer projects, after a confirmation that says what is kept. The empty
  page says what registers a gavelspace and the scope the token needs.
  Names in links are encoded.
- **The Users page manages people:** search, change a role, deactivate or
  activate, temporary password and revoking tokens, each with a confirmation. The
  menu and the page ask for the permission, not for the role called admin.
- **Who must change the password is taken to that form first,** and anybody who
  changes it is taken to the login, which says so: the server ends every
  session when the password changes.
- **"Project info" shows what the project analyses.** The target pattern and
  the excludes are those of the latest run that is the state of the default
  branch; the pattern of the project only when no run says it. The page of a
  case file shows its scope next to the commit and the branch. The case file
  views of the API carry `scope`.
- **A case file shows its rulings.** The page lists each rule of the gate with
  passed, failed or incomplete and its detail, so a failed run without a pull
  request says why. The overview card shows only the run it has when no run
  came before, and the run diff says "Only in the base run", "Only in the
  compare run" and "In both" instead of added and resolved.
- **Fixed: the failing-project card and the coverage trend show only the state
  of the project**, not absolute runs; a finding that was not compared reads
  `not compared`; a pull request without a verdict is Pending, not failed.
- **Fixed: every list can be read to the end.** Case files, pull requests,
  findings and gavelspaces stopped at the first page; they now show how
  many are loaded and offer "Load more".
- **Fixed: the comparison of two runs, the filters of a run and the verdict
  of a gavelspace look at everything, not at the first page.**
- **Fixed: the conditions of a pull request show what the gate measured.**
  Coverage with a minimum and a minimum change showed "88.0% >= 0.0%", and a
  passing rule showed " >= ". Each condition now shows its own value, operator
  and limit. A run judged before this change shows its text without numbers.
- **Fixed: the 7 days chart of a gavelspace draws the state of each day.** It
  added the findings of every run of the day on every branch; three runs with
  100 findings drew 300. It now draws the findings of the default branch at
  the end of each day, and the page no longer downloads the case files of the
  week to do it.
- **Fixed: a gavelspace passes only when all its projects do.** With some
  projects passing and others without a verdict it said "Passed"; it is now
  Pending and names the projects without a verdict.
- **The source of a finding comes from its run, and the palette ignores late
  answers.** It shows "Searching…", "No results" and "Could not search, try
  again" apart, and links a result by `project_key` and `case_file_id`.
- **The sign-in page has an Organization field.** People of an organization
  other than the first could not enter in the web. The field is optional: empty
  means the first organization of the server, spaces at the ends are cut and
  capitals do not matter. `/login?organization=<name>` fills it in, and the
  browser keeps the last organization that signed in, nothing else. A wrong
  organization is refused with the words of a wrong password. `gavel-server
  tenant provision` says what its people write there.
- **The page of a project says the limits of each rule of its gate**, such as "at
  most 0 errors, 5 warnings and 10 notes" or "at least 80.5%", with the two
  comparisons (`min_resolved`, `min_delta`); a strategy the page does not know is
  named and its limits are said not to be shown.
- **The page of a run shows the figures of each rule, also of the ones that
  passed** ("81.2%, at least 80%", "0 errors, at most 0"), and says why a rule
  was not evaluated or was left incomplete. `Ruling` carries `conditions`, in the
  stored run and in the answer of the judging; a run stored without them says its
  result and shows no figure.
- **The search box lists projects, then runs, then findings**, as the API gives
  them, and the arrow keys follow what is seen.

### CLI

- **Fixed: two projects of `gavel.yaml` whose names give the same key are
  refused**, naming both, because they shared `.gavel/baseline/<key>/`.
- **Fixed: `coverage_options` of `gavel.yaml` is applied.** `test_size_filters`,
  `test_tag_filters` and `instrumentation_filter` were parsed and dropped, and
  every run used `small,medium`. They now reach the coverage run of
  `gavel judge`, and a value that Bazel would not accept (an unknown test size,
  spaces in a filter) is a configuration error. Tests left out do not count for
  the result nor for coverage.
- **Fixed: `gavel trends --limit` above 200 shows as many runs as asked**,
  following the pages of the server, instead of the 200 the server answers
  at most.
- **Fixed: coverage of tests that did not run no longer counts.** When the
  build reported no test with coverage (every test deleted, filtered out or not
  building), `gavel judge` merged the `coverage.dat` files that earlier runs
  left in `bazel-testlogs` and could pass the coverage rule on that old number.
  Only the tests of the current run count; with none, coverage is not measured
  (`no tests found`, `tests failed` or `no coverage data`). A test whose
  coverage file is not on disk (remote cache) makes coverage not measured
  instead of partial. Code that does not build still gives a verdict, with
  the findings and the reasons, not an error.
- **Added: the first run against a server without a gate sets it from
  `gavel.yaml`** and says so; `--json` prints the notice on stderr.
- **Added: `judged_by` (`local` or `server`) per project in `--json`.**
- **Fixed: only files inside the workspace are uploaded to the server.** A
  finding path such as `../../secret`, an absolute path or a symlink leaving
  the workspace made `gavel judge --server` read that file and send its
  content; such paths are now skipped.
- **Added: `default_branch` in `gavel.yaml`.** The default branch was fixed to
  `main`, so on a repository that uses another one the committed baseline was
  never updated and new code was compared against a branch that did not exist.
- **Added: `gavel judge --output-lcov <path>`.** Writes the merged LCOV coverage
  report of every judged project to one file, so an external coverage service
  consumes exactly what gavel measured. Nothing is written when no project
  produced coverage data; `gavel lint` does not measure coverage and has no
  such flag.
- **Fixed: read-only runs are no longer submitted to the server.**
  `--no-baseline-update`, scoped `--target-file` runs and the MCP tools used to
  create a case file for the commit and replace the server-side baseline with
  partial evidence; they now run locally and send nothing.
- **Fixed: a scoped run no longer updates the baseline.** `gavel lint
  --target-file` analyses only part of a project, yet it replaced the project's
  baseline with that partial result, so the next full run reported everything
  outside the scope as new.
- **`gavel lint` never submits to the server.** It may still read the shared
  baseline with `--server`, but it lost `--require-submit` and the `--pr-*`
  flags; only a full `gavel judge` that updates the baseline submits.
- **Breaking: `gavel lint` replaces `gavel judge --quick`.** The findings-only
  run is its own verb and the `--quick` flag is gone. `--target-file`,
  which implied it, moved to `gavel lint`; `gavel judge` is always the full run.
  `--affected` and `--base-ref` are removed: a plain `gavel lint` already
  re-runs only what changed, through Bazel's cache. **Action required:** change
  `gavel judge --quick …` to `gavel lint …` in scripts and hooks, and
  drop `--affected` and `--base-ref`. The `gavel_judge` MCP tool lost its
  `quick` and `affected` inputs; `gavel_findings` lost `affected`.
- **`gavel lint` now also checks architecture.** The architecture analysis
  already runs in the same Bazel build as the lint aspects, so lint paid for it
  and discarded the result; only tests and coverage are left to `gavel judge`.
  The `gavel_arch` MCP tool uses it and no longer runs the tests.
- **Fixed: `gavel init` updates the `gavel_tools` version in `MODULE.bazel`.**
  After upgrading gavel it added a second `bazel_dep` below the old one, and
  Bazel rejected the duplicate. A `MODULE.bazel` that already has both lines
  needs the older one deleted by hand.
- **Fixed: `gavel lint` and `gavel judge` fail when some targets do not
  build.** They used to analyse what built and pass. An incomplete analysis
  never changes the baseline. **Action required:** none, but a repository with
  targets that never build now fails the gate.
- **Fixed: `new_code_coverage` fails when the changed lines cannot be
  determined** instead of passing. It also works when only `origin/<branch>`
  exists, in a workspace that is a subfolder of the repository, and whatever
  the git configuration.

### API

- **Fixed: `GET /findings` of a run that was replaced, and `GET /findings` or
  `GET /casefiles` of a project that does not exist, answer 404, not an empty
  list.** `GET /projects/{key}/baseline` says in `branch` which branch the
  baseline is from (the reference branch when the one asked has none).

- **Fixed: a cursor that is not a `next_cursor` is refused, and a refusal
  says its reason.** `cursor=zzz`, or a cursor the client re-padded, answered
  the first page and a client that paged that way never ended; every list now
  answers 400. A 4xx says the reason and not the path inside the program
  ("judge: save case file: ... upsert casefile: ..."), in the API and in the
  `gavel-server` commands, which keep the whole chain in their log. The 409
  of a run changed at the same time says that sending it again is safe. The
  400s name the fields as the contract does (`display_name`, `commit_sha`,
  `max_warning`), and the contract declares the 403 and the 400 of the reads.
- **Breaking: a token never does more than its owner's current role allows.**
  A token keeps only the scopes that can be granted to its owner today:
  `read` to anybody, `ingest` to maintainers and administrators,
  `project_sync` and `admin` to administrators. Read-only users (`viewer`)
  can no longer submit results, with a session or with a token, and no
  route that writes accepts them except their own credentials
  (`/me/password`, `/me/tokens`) and closing the session. CI tokens that
  belong to a read-only user, and `project_sync` tokens of non-administrators,
  stop working at once. **Action required:** create the CI token with a
  maintainer or an administrator.
- **Fixed: API token scopes are enforced on administration routes.** A route
  reserved to administrators needs the `admin` role and, for an API token, the
  `admin` scope; `POST /me/tokens`, `DELETE /me/tokens/{id}` and
  `POST /me/password` need a session or a token with the `admin` scope; only
  administrators may create tokens with the `admin` or `project_sync` scope.
  An API token files a pleading (`POST /projects/{key}/pleadings`) with the
  `ingest` scope, so a CI job needs only `ingest` and `project_sync`; sessions
  still need the administrator role. **Action required:** administration
  scripts that use a token need one with the `admin` scope.
- **Fixed: the stored quality gate keeps `min_resolved` and `min_delta`.**
  `PUT /projects/{key}/quality-gate` accepted them and dropped them.
  **Action required:** send the gate again if it uses either.
- **Fixed: `POST /projects`** answers 409 for a key that already exists instead of
  500, and accepts a request without `target_pattern`, which means the whole
  repository.
- **Fixed: repeating a language** in `PUT /projects/{key}/languages` no longer
  fails.
- **Fixed: paging through projects** no longer repeats or skips any.
- **Fixed: `POST /casefiles/{id}/finalize` rejects a verdict that contradicts
  its rulings** with 400 (a `pass` with a failed ruling, a `fail` with none). It
  was stored and updated the baseline as declared.
- **Fixed: concurrent changes to a case file** no longer overwrite each other.
  Two verdicts recorded at once, or evidence uploaded in parallel, answer 409 or
  are retried; the total findings no longer lose an upload. A late request can
  no longer delete the newer case file of the same commit.
- **Fixed: license evidence is stored.** `POST /casefiles/{id}/evidence` answered
  201 and dropped it.
- **Fixed: an evidence `id` belonging to another case file** answers 409 instead
  of moving its findings. Repeating the same `id` in the same case file changes
  nothing.
- **Fixed: findings already in the baseline are `existing`.** They were all
  stored as `new`. Case files stored before this change keep their status.
- **Fixed: ordering.** Paging findings returned some twice and skipped others;
  case files are listed by `started_at`, newest first, and a case file with
  several coverage evidences is listed once, with their merged coverage.
- **New: `GET /projects/{key}/casefiles` takes an optional `branch`**, with
  the meaning it has in `GET /casefiles`.
- **Fixed: `POST /casefiles` and `POST /casefiles/{id}/evidence` answer 409** for
  a conflict, where evidence after the verdict answered 500; finalize reports
  the actual cause.
- **Fixed: the gate result of a pleading is the one of its own project.**
  When several projects of a monorepo were analysed on the same commit, a
  pleading showed the verdict and conditions of whichever was analysed last.
- **New: `GET /findings/history?gavelspace=<name>&days=<n>`** answers the
  findings of a gavelspace at the end of each UTC day, oldest first, today
  included (`days` from 1 to 90, 7 by default; `400` outside). A day counts
  the last judged run of each project on the branch it follows, however old.
  Same `read` scope as `GET /findings`.

### MCP

- **`gavel_init` never changes the declaration that judges the agent.** When
  the workspace has a `gavel.yaml`, the file given in `from` must have exactly
  its content and `config` can only name that declaration; anything else is
  refused, nothing is written, and the answer says that a person changes it, by
  editing the file or with `gavel init --from`. When it is the same, Gavel is
  installed for the declaration that is there and no declaration is written. A
  workspace with no declaration still gets its first one, in `.gavel/gavel.yaml`
  or `gavel.yaml`, written as it was read and validated. Every file that `init`
  writes must be inside the workspace once the links are followed. The tool
  passes the new flag `gavel init --keep-declaration`, which you can use in a
  script that must not change a declaration.
- **`gavel init` never replaces a file that is not a declaration.** `--config`
  naming `README.md`, `MODULE.bazel`, `.gavel/architecture.yml` or a file of the
  baseline is refused; only the places of the declaration or a file that reads
  as one are replaced.

- **Fixed: `gavel_coverage` with `files` or `packages` no longer answers the
  whole project when one project was not measured**, it names what has no data;
  it takes `./path` and absolute paths, says whose gate the rulings are, and
  `rule` takes `ruff:F401` as the answers print it. `gavel_lint_file` counts the
  new findings of other files of the target it leaves out, and "no new
  findings" of an incomplete analysis says it is of the part that ran. Any input
  given empty is refused.

- **Every tool says what it was judged against, and `gavel_coverage` answers
  what it was asked.** `gavel_lint_file`, `gavel_findings`, `gavel_arch` and
  `gavel_coverage` with `diff` print the same sentence as `gavel_judge`;
  `files` and `packages` of a project that was not measured answer with its
  notes, and `diff` applies them and says whether the baseline or the run lacks
  the coverage by file.
- **`gavel_init` says what it replaces and takes a `config`.** A workspace
  declared by the root `gavel.yaml` is re-applied in place with `from` and
  `config` both set to it.

- **A finding without a line is shown as its path,** in the MCP tools and in
  the search results of the API, not as `path:0`.

- **The tools say what the command said.** A command that is killed, times
  out or does not start is an error that says so; with `--json` anything but
  one JSON document is an error with what the command wrote; `gavel_init`
  answers `isError` with the reason. The verdict of `gavel_judge` is the one of
  the projects, never the exit code, and approved projects with a bad end are
  an error. `gavel_judge` and `gavel_coverage` run `gavel judge --dry-run`, so
  they leave nothing behind.
- **Fixed: the counts of what is new agree.** A violation in two files read as
  `11 (1 new)`, `2 new` and `2` in one answer; each tool repeats the counts of
  the CLI and lists each violation once with all its messages
  (`gavel_lint_file` puts those that name the file first).
- **Fixed: `gavel_coverage` says when coverage is incomplete and why it is
  empty**, refuses a file without coverage, and `limit` of `gavel_findings`
  also cuts the accepted findings that `include_accepted` lists.
- **Fixed: `gavel_lint_file` does not say `No findings` for a file that no
  analyzer looks at**, and `gavel://architecture` says that `gavel judge` does
  not run with a broken `architecture.yml`.
- **Fixed: `gavel_lint_file` says the architecture violations of the package
  of the file**, as `gavel lint --target-file` fails for them; before it
  answered `No findings`. `gavel://architecture` also says whether circles
  between layers are checked and which layers are libraries.
- **Fixed: `gavel_findings` refuses a `severity` that does not exist** and,
  when a filter matches nothing, says how many findings there are without it
  instead of `No findings.`.
- **The server tells the agent when to call each tool** (`instructions`), and
  the `quality-gate` and `baseline` resources say that, with a server, the
  server's are the ones that judge.
- **Fixed: `gavel_judge` no longer updates the baseline.** Called by an agent it
  rewrote `.gavel/baseline/` like a normal gate run; it is now read-only, as the
  other analysis tools already were.
- **Fixed: a findings-only run no longer replaces the stored verdict.**
  `gavel lint` (and every MCP tool built on it) overwrote
  `.gavel/results/<project>/verdict.json` with a partial result, which
  `gavel report` then delivered as the verdict. Only a full run stores it.
- **`gavel_trends` takes `all_branches`** and, like `gavel trends`, shows the
  default branch of the project when no `branch` is given.
- **`gavel config` and the resources of `gavel mcp` say a broken
  `architecture.yml`** instead of showing no rule; a misspelled key is read as
  an error, and a run stops before analysing.
- **The resources of `gavel mcp` say which gate judges and what the baseline
  knows.** With a server, the rules shown are those that judge only when the
  server has no gate decided, and no baseline is said to be written by a run;
  a baseline that does not know the findings or the architecture says so; a
  rule with no limits reads "no new finding allowed"; a broken
  `architecture.yml` names the projects it stops.
- **Fixed: the MCP server runs gavel in the workspace it works on** also when
  it was started with `bazel run` and no `GAVEL_WORKSPACE`, so that the path
  `gavel_validate` advises for `gavel_init` is found.
- **Fixed: the MCP tools that run Bazel are no longer marked as read-only.**
  `gavel_judge`, `gavel_coverage`, `gavel_lint_file`, `gavel_findings`,
  `gavel_arch` and `gavel_validate` are annotated as not read-only, not
  destructive and open-world, and their descriptions say that Bazel runs code of
  the workspace to answer. A client that skips the confirmation of read-only
  tools asks now, and one that runs read-only tools in parallel runs these one
  after the other.

### Performance

- **`gavel judge` no longer makes your own `bazel build` and `bazel test`
  redo work.** Lint, bridges and architecture now run as one `bazel build`,
  which shares Bazel's cache with a normal build, and coverage runs as one
  separate `bazel coverage` with `--platform_suffix=gavel-coverage`, so
  instrumented outputs go to their own output directory instead of replacing
  the normal ones. A repeated judge of an unchanged project is served from
  cache. The first coverage run after upgrading rebuilds once into the new
  directory. A bridge's `build_flags` apply to the whole lint build.
  `gavel lint` runs that same build, so a judge after a lint reuses it.
- **Go lint is about five times faster on a cold cache.** Each target used to
  analyse its whole dependency closure from scratch; `gavel_tools` 0.5.1 keeps
  one analyzer cache for the length of the build. On this repository a full
  `gavel judge` without any cache went from 13 to 4 minutes. Findings are
  unchanged.
- **Go lint no longer builds with `export_stdlib`.** That flag generated about
  180 MB of extra stdlib export data per Go project and slowed the first lint;
  the analyzer reads the stdlib archives rules_go builds anyway. Findings are
  unchanged.

### Findings

- **Fixed: a SARIF result of kind `pass` or `notApplicable` is not a finding,
  and a configuration notification of level `error` makes the analysis
  incomplete** even when the tool says it ended well. A path of the build
  output (`execroot/`, `bazel-out/`) is the same file in SARIF and LCOV: a copy
  of a source of the workspace counts under the workspace name, and a file the
  workspace does not hold is generated and does not count.

- **Fixed: findings under `bazel-out/<config>/bin/` are reported at their
  workspace path.** ESLint findings carried the Bazel output prefix, so
  `gavel_lint_file` answered "No findings" for a web file that had them, and
  their fingerprints depended on the build platform. **Action required:** a
  baseline that already lists ESLint findings sees them as new once after
  upgrading; reset that project's baseline as described in
  [docs/baseline.md](docs/baseline.md#resetting-the-baseline) and commit it.

- **Fixed: `gavel judge` reads only the SARIF the build reported.** It walked
  `bazel-bin`, so reports left there by deleted packages or renamed targets
  were judged as current. It now takes the files Bazel reports for the run,
  as bridges already did, and no longer calls `bazel info`.

## v0.1.0 — 2026-06-28

### Distribution

- **New: prebuilt CLI binaries.** `gavel` ships as static, CGO-free binaries
  for linux/darwin on amd64/arm64, published to GitHub Releases with checksums
  by goreleaser on each `v*` tag.
- **New: install paths.** `brew install gavelcode/tap/gavel` (Homebrew tap) and
  `curl -fsSL .../install.sh | sh`, plus direct binary downloads.
- **New: `gavel --version`**, stamped into the binary at release time.
- **Changed: `gavel_tools` distribution.** The lint/archtest aspects module is
  published to a self-hosted Bazel registry (https://gavelcode.github.io/registry/)
  and consumed via `bazel_dep` instead of a git override; `gavel init` now writes
  the registry line into your `.bazelrc`.

### Operations

- **Breaking: first-run bootstrap moves into the schema.** The default
  tenant (`slug=default`) and the first admin user (`admin@gavel.local`) are
  now seeded by `seed.sql`, applied as part of `database.Migrate()`. The
  initial admin password is the literal `changeme` and the user is
  flagged `must_change_password=true`, so the first login is forced to
  set a real password before doing anything else.
- The Go function `platform.Bootstrap()`, the `BootstrapDeps` /
  `BootstrapConfig` types, and the `GAVEL_BOOTSTRAP_ADMIN` env var are
  gone. The bootstrap admin email is no longer configurable — it is the
  fixed `admin@local`, which the operator should change immediately
  after first login.
- The Argon2id hash of `changeme` uses a fixed salt so the seed is
  reproducible across rebuilds. This is acceptable because the password
  itself is public; the security control is the
  `must_change_password=true` flag and the assumption that the operator
  logs in before exposing the server.

### API

- **New: yaml-first `/api/v1/` surface.** The split YAML under `openapi/v1/`
  (per-BC files `$ref`-ing `shared/common.yaml`) is now the source of truth;
  Go server stubs and the TypeScript web client are regenerated by
  `make openapi-gen`. The Scalar reference is served at `GET /api/v1/docs`,
  the bundled spec at `GET /api/v1/openapi.yaml`.
- **Breaking: `/api/` (v0) is deprecated.** Every v0 response now carries
  `Deprecation: true`, `Sunset: Wed, 31 Dec 2026 23:59:59 GMT`, and a
  `Link` header pointing to the v1 successor and its docs. v0 will be
  removed on the sunset date.
- **Breaking: pagination model.** v1 list endpoints return
  `{ items: [...], next_cursor: string | null }` and accept
  `?limit=&cursor=`. v0 used `{ items, total }` with `?limit=&offset=`.
- **Breaking: JSON casing.** All v1 payloads use `snake_case`. v0 mixed
  camelCase (`pleading`) and snake_case (`project`, `casefile`).
- **Breaking: auth endpoints.**
    - `POST /api/auth/login`           → `POST /api/v1/sessions`
    - `POST /api/auth/logout`          → `DELETE /api/v1/sessions/current`
    - `GET /api/auth/me`               → `GET /api/v1/me`
    - `POST /api/auth/change-password` → `POST /api/v1/me/password`
- **Breaking: token id type.** v1 surfaces API token ids as UUIDs (strings)
  rather than v0's numeric ids.
- **Breaking: token endpoints.**
    - `GET/POST/DELETE /api/tokens`    → `GET/POST/DELETE /api/v1/me/tokens`
- **Breaking: admin endpoints.**
    - `POST /api/users`                → `POST /api/v1/admin/users`
- **Breaking: project sub-resources.** `/api/casefiles?project_id=…` and
  `/api/pleadings?project_id=…` now have first-class sub-resource forms:
    - `GET /api/v1/projects/{key}/casefiles`
    - `GET /api/v1/projects/{key}/pleadings`
    - `POST /api/v1/projects/{key}/pleadings`
    - `GET /api/v1/projects/{key}/baseline`
  The flat endpoints `GET /api/v1/casefiles` and `GET /api/v1/pleadings`
  remain, scoped via `project_id`, `gavelspace`, and `status` query params.
- **New: gavelspace management endpoints.** Creating a gavelspace and
  registering or removing projects used to happen as a side-effect of
  ingestion; v1 exposes them explicitly:
    - `POST /api/v1/gavelspaces` (admin)
    - `POST /api/v1/gavelspaces/{name}/projects` (admin)
    - `DELETE /api/v1/gavelspaces/{name}/projects/{project_id}` (admin)
- **New: project admin endpoints.** `POST /api/v1/projects`,
  `PUT /api/v1/projects/{key}/quality-gate`, `PUT /api/v1/projects/{key}/languages`.
- **Deferred: `POST /api/analyses`.** The monolithic multipart ingest stays
  on v0 until the v1 two-step submit redesign lands. The CLI keeps
  targeting `/api/analyses` for now; `FetchBaseline` already moved to v1.

### Clients

- **Web (`apps/web`)** consumes v1 end-to-end. Generated TypeScript types
  live at `src/shared/api/v1.gen.ts`. Refresh with `pnpm openapi-gen`.
- **CLI (`apps/cli`)** uses v1 for `FetchBaseline`. `SubmitAnalysis` still
  uses v0 pending the ingest redesign.
