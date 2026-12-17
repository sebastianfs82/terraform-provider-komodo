#!/usr/bin/env bash
# Copyright IBM Corp. 2026
# SPDX-License-Identifier: MPL-2.0

# Waits until the Komodo started by compose.yaml reports its first Server as
# connected, then writes the test environment to $GITHUB_ENV.
set -euo pipefail

endpoint="${KOMODO_ENDPOINT:-http://localhost:9120}"
username="${KOMODO_USERNAME:-admin}"
password="${KOMODO_PASSWORD:-komodo-ci-admin}"

login() {
  curl --fail --silent -X POST "$endpoint/auth/login/LoginLocalUser" \
    -H 'content-type: application/json' \
    -d "$(jq -n --arg u "$username" --arg p "$password" '{username: $u, password: $p}')" |
    jq -r '.data.jwt // .jwt'
}

jwt=""
for _ in $(seq 1 30); do
  if jwt="$(login)" && [ -n "$jwt" ] && [ "$jwt" != "null" ]; then
    break
  fi
  sleep 2
done
if [ -z "$jwt" ] || [ "$jwt" = "null" ]; then
  echo "::error::Could not log in to Komodo at $endpoint"
  exit 1
fi

for _ in $(seq 1 60); do
  servers="$(curl --fail --silent -X POST "$endpoint/read" \
    -H 'content-type: application/json' -H "authorization: $jwt" \
    -d '{"type":"ListServers","params":{"limit":0}}')"
  server_id="$(jq -r '[.[] | select(.info.state == "Ok")][0].id // empty' <<<"$servers")"
  if [ -n "$server_id" ]; then
    echo "Komodo server $server_id is connected"
    {
      echo "KOMODO_ENDPOINT=$endpoint"
      echo "KOMODO_USERNAME=$username"
      echo "KOMODO_PASSWORD=$password"
      echo "KOMODO_TEST_SERVER_ID=$server_id"
      echo "KOMODO_TEST_SWARM_SERVER_ID=$server_id"
    } >>"${GITHUB_ENV:-/dev/stdout}"
    exit 0
  fi
  sleep 2
done

echo "::error::No Komodo server reached state Ok"
jq -c '[.[] | {name, state: .info.state}]' <<<"$servers" || true
exit 1
