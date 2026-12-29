#!/usr/bin/env bash
set -euo pipefail

usage="usage: make-v0.4.0-dump.sh <gavel-server binary built from the tag v0.4.0> [output.sql]"
server_binary="${1:?$usage}"
here="$(cd "$(dirname "$0")" && pwd)"
output="${2:-$here/v0.4.0.sql}"

for tool in podman curl jq python3; do
  command -v "$tool" > /dev/null || { echo "needs $tool" >&2; exit 1; }
done

work="$(mktemp -d)"
container="gavel-e2e-dump-$$"
server_pid=""
cleanup() {
  [ -n "$server_pid" ] && kill "$server_pid" 2> /dev/null || true
  podman rm -f -v "$container" > /dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

free_port() { python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])'; }
db_port="$(free_port)"
server_port="$(free_port)"
api="http://127.0.0.1:$server_port/api/v1"
jar="$work/cookies.txt"

podman run -d --name "$container" -e POSTGRES_USER=gavel -e POSTGRES_PASSWORD=gavel -e POSTGRES_DB=gavel \
  -p "127.0.0.1:$db_port:5432" docker.io/library/postgres:16-alpine > /dev/null
for _ in $(seq 1 60); do
  podman exec "$container" pg_isready -h 127.0.0.1 -U gavel > /dev/null 2>&1 && break
  sleep 0.5
done

GAVEL_DATABASE_URL="postgres://gavel:gavel@127.0.0.1:$db_port/gavel?sslmode=disable" \
  GAVEL_ADDR="127.0.0.1:$server_port" GAVEL_SECURE_COOKIES=false GAVEL_ADMIN_PASSWORD=changeme \
  "$server_binary" serve > "$work/server.log" 2>&1 &
server_pid=$!
for _ in $(seq 1 60); do
  curl -fs "$api/health" > /dev/null && break
  sleep 0.5
done

call() { curl -fsS -b "$jar" -H 'content-type: application/json' "$@"; }

curl -fsS -c "$jar" -o /dev/null -H 'content-type: application/json' \
  -d '{"email":"admin@gavel.local","password":"changeme"}' "$api/sessions"
call -c "$jar" -o /dev/null -X POST "$api/me/password" \
  -d '{"current_password":"changeme","new_password":"old-database-password-1!"}'
curl -fsS -c "$jar" -o /dev/null -H 'content-type: application/json' \
  -d '{"email":"admin@gavel.local","password":"old-database-password-1!"}' "$api/sessions"

token="$(call -X POST "$api/me/tokens" -d '{"name":"ci","scopes":["ingest"]}' | jq -r .token)"
echo "$token" > "$here/v0.4.0.token"

project() { call -X POST "$api/projects" -d "{\"key\":\"$1\",\"name\":\"$2\",\"target_pattern\":\"//...\"}" | jq -r .project_id; }
open_run() { call -X POST "$api/casefiles" -d "{\"project_id\":\"$1\",\"commit_sha\":\"$2\",\"branch\":\"main\"}" | jq -r .case_file_id; }
evidence() { call -X POST "$api/casefiles/$1/evidence" -o /dev/null -d "$2"; }
finding() {
  printf '{"tool":"%s","rule_id":"r","severity":"%s","file_path":"%s","line":%s,"message":"m %s","fingerprint":"%s"}' "$1" "$2" "$3" "$4" "$1" "$5"
}
findings() {
  evidence "$1" "{\"subtype\":\"code_quality\",\"source\":\"$2\",\"collected_at\":\"2026-01-01T00:00:00Z\",\"findings\":[$3]}"
}
coverage() {
  evidence "$1" "{\"subtype\":\"coverage\",\"source\":\"$4\",\"collected_at\":\"2026-01-01T00:00:00Z\",\"coverage\":{\"covered_lines\":$2,\"total_lines\":$3,\"by_language\":[]}}"
}
finalize() {
  local run="$1" outcome="$2" findings="$3" coverage="$4" new="$5" existing="$6" resolved="$7" tracking="$8" rulings="$9"
  call -X POST "$api/casefiles/$run/finalize" -o /dev/null -d "{\"verdict\":{\"outcome\":\"$outcome\",\"evaluated_at\":\"2026-01-01T00:00:00Z\",\"rulings\":$rulings},\"counters\":{\"findings_count\":$findings,\"coverage_percent\":$coverage,\"new_count\":$new,\"existing_count\":$existing,\"resolved_count\":$resolved,\"has_tracking\":$tracking}}"
}

shop="$(project shop Shop)"
nobody="$(project nobody Nobody)"
clean="$(project clean Clean)"

first="$(open_run "$shop" aaa111)"
findings "$first" lint-a "$(finding zed warning b.go 3 same),$(finding solo note z.go 1 alone)"
findings "$first" lint-b "$(finding alpha error a.go 9 same)"
coverage "$first" 80 100 unit
coverage "$first" 10 50 integration
finalize "$first" fail 3 60 3 0 0 false '[{"subtype":"code_quality","passed":false,"detail":"3 findings"},{"subtype":"coverage","passed":true,"detail":"60.0% covered"}]'
sleep 1.1

second="$(open_run "$shop" bbb222)"
findings "$second" lint-a "$(finding zed warning b.go 3 same),$(finding fresh error c.go 7 fresh)"
coverage "$second" 7 10 unit
finalize "$second" fail 2 70 1 1 1 true '[{"subtype":"code_quality","passed":false,"detail":"2 findings"},{"subtype":"coverage","passed":true,"detail":"70.0% covered"}]'
sleep 1.1

for commit in n1 n2; do
  run="$(open_run "$nobody" "$commit")"
  coverage "$run" 50 100 unit
  finalize "$run" pass 0 50 0 0 0 false '[{"subtype":"coverage","passed":true,"detail":"50.0% covered"}]'
  sleep 1.1
done

run="$(open_run "$clean" k1)"
findings "$run" lint-a ""
coverage "$run" 50 100 unit
finalize "$run" pass 0 50 0 0 0 false '[{"subtype":"code_quality","passed":true,"detail":"0 findings"},{"subtype":"coverage","passed":true,"detail":"50.0% covered"}]'

call -X POST "$api/projects/shop/pleadings" -o /dev/null \
  -d '{"number":7,"title":"Add checkout","petitioner":"ana","source_branch":"feature","target_branch":"main","commit_sha":"bbb222","run_branch":"main"}'

podman exec "$container" pg_dump -U gavel -d gavel --inserts --no-owner --no-privileges \
  --exclude-table-data=iam_sessions | grep -Ev '^.(un)?restrict ' > "$output"
echo "wrote $output ($(wc -c < "$output") bytes) and $here/v0.4.0.token"
