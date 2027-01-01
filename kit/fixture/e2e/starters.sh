#!/usr/bin/env bash
# E9: .basetobase/ci/sign-in.sh against the real server and the fake WorkOS. From the repository root, with
# local.yml there, AUTH_WEB_SECRET set and the server the "e2e" script built. It prints "E9 ok" and never a
# header's value.
set -euo pipefail

app=http://localhost:8080
fake=http://localhost:9100
built=kit/fixture/.e2e
pids=()

stop() {
  ((${#pids[@]} == 0)) && return
  kill "${pids[@]}" 2>/dev/null || true
  wait "${pids[@]}" 2>/dev/null || true
}
trap stop EXIT

fail() {
  printf 'E9 failed: %s\n' "$1" >&2
  exit 1
}

# up <name> <pid> <address> waits at most 60 s for the program this script started to answer.
up() {
  for ((second = 0; second < 60; second++)); do
    kill -0 "$2" 2>/dev/null || fail "$1 stopped before it answered"
    curl -s -o /dev/null --max-time 5 "$3" && return
    sleep 1
  done
  fail "$1 did not answer within 60 s"
}

# built, not `go run`, whose program would outlive it
go build -o "$built/fakeworkos" ./pkg/auth/authtest/fakeworkos

"$built/fakeworkos" -addr :9100 -client-id client_test &
fake_pid=$!
pids+=("$fake_pid")
"$built/server" &
server_pid=$!
pids+=("$server_pid")
up 'the fake WorkOS' "$fake_pid" "$fake/user_management/authorize"
up 'the server' "$server_pid" "$app/health"

headers=$(.basetobase/ci/sign-in.sh) || fail 'sign-in.sh exited non-zero against the server and the fake'
mapfile -t lines <<<"$headers"
((${#lines[@]} == 2)) || fail "sign-in.sh printed ${#lines[@]} lines, not 2"

body=$(mktemp)
status=$(curl -sS -o "$body" -w '%{http_code}' --max-time 30 -H "${lines[0]}" -H "${lines[1]}" "$app/auth/session")
[[ $status == 200 ]] || fail "GET /auth/session answered $status with sign-in.sh's headers"
grep -q 'user_01TEST@example\.test' "$body" || fail "GET /auth/session's answer does not hold the fake's email"
rm -f "$body"

kill "$fake_pid"
wait "$fake_pid" 2>/dev/null || true
if .basetobase/ci/sign-in.sh >/dev/null; then
  fail 'sign-in.sh exited 0 with no fake WorkOS behind the server'
fi

echo 'E9 ok'
