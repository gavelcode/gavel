#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../../../.."

dirty="$(git status --porcelain -- .gavel BUILD.bazel examples/go-repo)"
if [ -n "$dirty" ]; then
  echo "refusing to run: the suite runs git checkout and git clean on .gavel, BUILD.bazel and examples/go-repo, which have uncommitted changes:" >&2
  echo "$dirty" >&2
  exit 1
fi

bazel build //apps/cli/cmd/gavel //apps/server/cmd/gavel-server

binary() {
  echo "$(pwd)/$(bazel cquery "$1" --output=files 2>/dev/null | tail -1)"
}

export GAVEL_BINARY="$(binary //apps/cli/cmd/gavel)"
export GAVEL_SERVER_BINARY="$(binary //apps/server/cmd/gavel-server)"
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

setup='^Test(Validate|Init|Config)Promises$'

suite() {
  go test -tags e2e -count=1 -v -timeout 1500s "$@" ./apps/cli/test/e2e/...
}

part="${E2E_PART:-all}"
if [ "$#" -gt 0 ]; then
  part="asked"
fi

{
  case "$part" in
    asked) suite "$@" ;;
    setup) suite -run "$setup" ;;
    rest) suite -skip "$setup" ;;
    all)
      suite -run "$setup"
      suite -skip "$setup"
      ;;
    *)
      echo "E2E_PART is setup, rest or all, not $part" >&2
      exit 1
      ;;
  esac
} | tee "$output"

if grep -q -- '--- SKIP' "$output"; then
  echo "FAIL: tests were skipped" >&2
  exit 1
fi
