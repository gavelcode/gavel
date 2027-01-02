---
title: MCP server integration
type: how-to
description: Exposing Gavel config, projects, and findings to LLM agents over the Model Context Protocol.
tags: [mcp, agents]
---

# MCP Server Integration

Gavel exposes a [Model Context Protocol](https://modelcontextprotocol.io)
server that gives LLM agents read access to your quality gate configuration,
findings, coverage, and architecture rules. The server runs on stdio and
delegates every operation to the `gavel` CLI binary.

## Prerequisites

- The `gavel` CLI installed and on your `PATH` (see [Install](../README.md#install)).
- A workspace where you have run `gavel init`.

## Claude Code

Add the server to `.mcp.json` at the project root (commit it to share it with
the team):

```json
{
  "mcpServers": {
    "gavel": {
      "command": "gavel",
      "args": ["mcp"]
    }
  }
}
```

Or register it from the shell — `--scope project` writes that same file,
`--scope user` makes the server available in every project:

```bash
claude mcp add --scope project gavel -- gavel mcp
```

Claude Code asks you to approve a project-scoped server the first time it sees
it. `claude mcp list`, or `/mcp` inside a session, shows whether it connected.

## Other MCP clients

Any MCP-compatible client (Cursor, Windsurf, Zed, etc.) uses the same
command. Adapt the JSON to the client's settings format — the command and
args are identical.

## What an agent does with it

The server hands the agent its instructions when it connects (they are in
`apps/cli/mcp/serve.go`); they are a request, not a guarantee, and the CI
gate is what stops a change.

| When | Tool |
|------|------|
| After changing a file | `gavel_lint_file`: what is new in that file and in the architecture of its package |
| Before saying the work is finished | `gavel_judge`: the verdict, with what is new |
| More new findings than `gavel_judge` lists | `gavel_findings` |
| The coverage of what was changed | `gavel_coverage` |

With or without a server the verdict is the one CI gives: without one, the
gate of `gavel.yaml` and `.gavel/baseline/`; with one, its quality gate and its
baseline, and nothing is sent. Every answer says which it was judged against.
What is already accepted by the baseline is counted and not listed unless
`include_accepted` is asked for. `gavel_coverage` with `diff` compares each
file with the coverage by file of that same baseline: with a server it is the
baseline of the server's default branch, not `.gavel/baseline/`, and when that
baseline has no coverage by file the answer says no file could be compared. See [Baseline with server mode](baseline.md#baseline-with-server-mode).

Every answer that speaks about a project starts with the notes of that
project: what the reader must know before trusting it (an analysis that was
incomplete, no baseline to compare with, coverage that was not measured). They
are the `notes` of `gavel judge --json` word for word, the same list the CLI
and the GitHub check print; the codes are in `clispec/v1/clispec.yaml`. A
project that could not be judged (a pattern that matches no target, a Bazel
build that failed for it) is a `fail` with the note `not_judged` and its
reason; the other projects are judged as always. What stops the whole run is
a problem of the workspace and not of one project: a Bazel that is not
installed, the time that ran out, an interruption. It is an error of the
tool, not a `not_judged`. An empty `project`, `file` or
other input is refused, not read as "everything".

## Exposed tools

All the tools but `gavel_trends` and `gavel_init` run Bazel, and Bazel runs code
of the workspace to answer, so they are not marked as read-only even though
Gavel itself changes no file. A client may ask before each call; connect the
server only in a workspace whose code you trust.

| Tool | Description |
|------|-------------|
| `gavel_judge` | Run static analyzers and evaluate the quality gate |
| `gavel_findings` | List the findings that are new for the gate across a project, with by-rule summary and rule/severity filters; the accepted ones are counted, and listed with `include_accepted` |
| `gavel_lint_file` | Findings of a specific file and architecture violations of its package; circles between layers are only looked for by `gavel_judge` and `gavel_arch` |
| `gavel_coverage` | Extract coverage percentages, with per-file or per-package (`pkg/...`) uncovered-line breakdown, plus `diff` mode (change since last green baseline, for the `files` or `packages` asked); a project that was not measured answers with its notes |
| `gavel_validate` | Check that `gavel.yaml`, the Bazel files and `architecture.yml` can be used, with what to do for each problem |
| `gavel_trends` | Show analysis history (coverage and findings over time); when the server refuses, the answer says why (a token without the `read` scope is one reason) |
| `gavel_arch` | Report the new architecture (layer) violations for a project; `include_accepted: true` lists the accepted ones too |
| `gavel_init` | Install Gavel for the `gavel.yaml` given in `from`, which must have exactly the content of the declaration that the workspace already has (the tool never changes one and writes none: a person changes it, by editing the file or with `gavel init --from`); a workspace without a declaration gets this one first, in `.gavel/gavel.yaml` or `gavel.yaml`, and `.gavel/architecture.yml` may be created; every file written must be inside the workspace |

## Exposed resources

| URI | Description |
|-----|-------------|
| `gavel://config` | Workspace configuration (`gavel.yaml`) |
| `gavel://projects` | List of projects with patterns and gates |
| `gavel://projects/{name}/quality-gate` | Quality gate rules for a project |
| `gavel://projects/{name}/baseline` | Baseline state (findings/violations) |
| `gavel://architecture` | Architecture policy: layers (libraries marked), deny rules and whether circles between layers are checked |

## Dogfooding (gavel's own repo)

In the Gavel monorepo itself, the CLI is a local target, not an external
dependency:

```json
{
  "mcpServers": {
    "gavel": {
      "command": "bazel",
      "args": ["run", "//apps/cli/cmd/gavel", "--", "mcp"]
    }
  }
}
```

## Troubleshooting

**`gavel` not found** — Ensure the CLI is installed and on your `PATH`
(`gavel --version` should print a version).

**`GAVEL_WORKSPACE` not set** — The MCP server uses this variable to locate
the workspace root. If not set, it defaults to the workspace `bazel run` was
started from (`BUILD_WORKSPACE_DIRECTORY`), or else the directory the client
launches it from.
