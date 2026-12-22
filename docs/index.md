---
title: Gavel documentation
type: index
description: Index of the Gavel knowledge base, grouped by kind.
tags: [index]
---

# Gavel documentation

The knowledge base for what Gavel *is* and how it works. Each concept is a
single markdown file with an OKF `type` / `title` / `description` header;
this index maps them. Start here and follow the links.

## Start here

* [Quickstart](quickstart.md) — From zero to a first quality report in five minutes: install, init, judge.

## Reference — look things up

* [Configuration reference](configuration.md) — The `gavel.yaml` and `architecture.yml` schema: projects, quality-gate rules, DDD layer definitions.
* [Language support](languages/index.md) — Languages, tools per language, how lint aspects flow to SARIF, coverage. Per-language: [Go](languages/go.md) · [Java](languages/java.md) · [Python](languages/python.md) · [TypeScript](languages/typescript.md) · [Rust](languages/rust.md).

## Guides — get a task done

* [CI integration](ci.md) — Running `gavel judge` and `gavel report` in CI pipelines.
* [Upgrading gavel_tools](upgrading.md) — Moving a workspace between `gavel_tools` versions in 0.x, and why the pin tracks your gavel release.
* [Server deployment](deployment.md) — Building, configuring, and running `gavel-server`.
* [IDE integration](ide/vscode.md) — View findings inline: [VS Code](ide/vscode.md) · [IntelliJ IDEA](ide/intellij.md) · [MCP for agents](ide/mcp.md).

## Explanation — understand the why

* [Baseline](baseline.md) — How Gavel separates new findings from existing debt; the pass/ratchet update rules.

## Related

* Lint aspects and the `web_project` build macro live in the external
  **`gavel_tools`** Bazel module
  ([github.com/gavelcode/gavel-tools](https://github.com/gavelcode/gavel-tools)),
  which carries its own OKF docs bundle.
