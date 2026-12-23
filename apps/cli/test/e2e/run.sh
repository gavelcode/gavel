#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../../../.."

dirty="$(git status --porcelain -- .gavel BUILD.bazel examples/go-repo)"
if [ -n "$dirty" ]; then
  echo "refusing to run: the suite runs git checkout and git clean on .gavel, BUILD.bazel and examples/go-repo, which have uncommitted changes:" >&2
  echo "$dirty" >&2
  exit 1
fi

bazel build //apps/cli/cmd/gavel

export GAVEL_BINARY="$(pwd)/$(bazel cquery //apps/cli/cmd/gavel --output=files 2>/dev/null | tail -1)"
export BUILD_WORKSPACE_DIRECTORY="$(pwd)"

output="$(mktemp)"
trap 'rm -f "$output"' EXIT

go test -tags e2e -count=1 -v -timeout 900s "$@" ./apps/cli/test/e2e/ | tee "$output"

if grep -q -- '--- SKIP' "$output"; then
  echo "FAIL: tests were skipped" >&2
  exit 1
fi
