# Contributing to Gavel

## Prerequisites

- Go (version in `go.mod`)
- Bazel (bzlmod — `MODULE.bazel`, not WORKSPACE)
- Podman (for integration tests using testcontainers)

## Build and test

```bash
bazel build //...                  # Build everything
bazel test //...                   # Run all tests
bazel run //:gazelle               # Regenerate BUILD.bazel files
```

For OpenAPI changes:

```bash
make openapi-gen                   # Bundle + regenerate Go + TS clients
make openapi-check                 # Fail if generated artifacts are stale
```

## Project structure

Dependency direction is inward only: userinterface → application → domain.
Infrastructure implements domain and application interfaces. `gavel judge`
enforces the import rules declared in `.gavel/architecture.yml`. The contexts,
their words and which ones may use which are in
[`.gavel/context-map.yml`](.gavel/context-map.yml), drawn in
[`docs/context-map.md`](docs/context-map.md).

## Code conventions

- **TDD**: write the failing test first, then implement
- **Zero mocks** in domain tests — use hand-rolled in-memory fakes
- **Black-box tests**: `package xxx_test` by default
- **No CGO** — keeps the binary portable
- **No new dependencies** without discussion
- `bazel run //:gazelle` after adding/removing files

## Testing

- **Unit tests**: next to the code, `*_test.go`. Table-driven preferred
- **Integration tests**: `test/integration/` when spanning packages or
  requiring external systems (Postgres via testcontainers)

## Submitting changes

1. Run `bazel run //:gazelle` if you added/removed files
2. Keep changes focused — one responsibility per PR

## Releases

Maintainers cut a CLI release with:

```sh
make release VERSION=X.Y.Z
```

It validates and tags; the release workflow builds and publishes the binaries
and the Homebrew cask.
