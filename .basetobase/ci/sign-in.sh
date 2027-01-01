#!/usr/bin/env bash
# Signs in the fake WorkOS's user, never a real one, and prints the two headers
# a signed-in call needs. It needs this server on :8080, started from
# .basetobase/ci/local.yml, and the fake on :9100:
#   go run ./pkg/auth/authtest/fakeworkos -addr :9100 -client-id client_test
set -euo pipefail

app=http://localhost:8080
fake=http://localhost:9100

fail() {
  printf 'sign-in.sh: %s answered:\n%s\n' "$step" "$answer" >&2
  exit 1
}

# ask <step> <curl arguments> leaves the answer, headers first, in $answer.
ask() {
  step=$1
  shift
  answer=$(curl -sS -i --max-time 30 "$@" 2>&1 | tr -d '\r') || fail
}

location() {
  sed -n -e '/^$/q' -e 's/^Location: //p' <<<"$answer"
}

# cookie <name> is the value the answer sets, empty when it sets none.
cookie() {
  sed -n -e '/^$/q' -e "s/^Set-Cookie: $1=\([^;]*\).*/\1/p" <<<"$answer"
}

ask 'the start' \
  -H 'Sec-Fetch-Site: same-origin' -H 'Sec-Fetch-Mode: navigate' \
  -H 'Sec-Fetch-Dest: document' -H 'Sec-Fetch-User: ?1' \
  "$app/auth/web/start?return=/"
# Carried by hand: the cookie is Secure and the address is not https.
flow=$(cookie __Host-signin)
authorize=$(location)
[[ -n $flow && $authorize == "$fake/user_management/authorize?"* ]] || fail

ask 'the fake WorkOS' "$authorize"
callback=$(location)
[[ $callback == "$app/auth/web/callback?"* ]] || fail

ask 'the callback' -H "Cookie: __Host-signin=$flow" "$callback"
session=$(cookie __Host-session)
[[ -n $session && $(location) == / ]] || fail

printf 'Cookie: __Host-session=%s\nSec-Fetch-Site: same-origin\n' "$session"
