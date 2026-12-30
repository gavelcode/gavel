#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../../../.."

bazel build //apps/server/cmd/gavel-server //apps/cli/cmd/gavel

binary() {
  echo "$(pwd)/$(bazel cquery "$1" --output=files 2>/dev/null | tail -1)"
}

export GAVEL_SERVER_BINARY="$(binary //apps/server/cmd/gavel-server)"
export GAVEL_BINARY="$(binary //apps/cli/cmd/gavel)"
export BUILD_WORKSPACE_DIRECTORY="$(pwd)"
export TESTCONTAINERS_RYUK_DISABLED=true

output="$(mktemp)"
keep_results() {
  if [ -n "${E2E_RESULTS:-}" ]; then
    mkdir -p "$(dirname "$E2E_RESULTS")"
    cp "$output" "$E2E_RESULTS"
  fi
  rm -f "$output"
}
trap keep_results EXIT

go test -tags e2e -count=1 -v -timeout 1500s "$@" ./apps/server/test/e2e/ | tee "$output"

if grep -q -- '--- SKIP' "$output"; then
  echo "FAIL: tests were skipped" >&2
  exit 1
fi
