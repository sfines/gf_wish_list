#!/usr/bin/env bash
# Runs the HTTP contract suite against a locally built API and a local Supabase.
#
#   supabase start          # once, from the repo root
#   api/scripts/contract.sh
#
# It reads connection details from `supabase status`, builds and starts the
# service on CONTRACT_PORT (default 18080), waits for /healthz, runs
# `go test ./contract/` and stops the service again. Set SUPABASE_WORKDIR to use
# a Supabase project directory other than the current one.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
port="${CONTRACT_PORT:-18080}"
workdir=()
[ -n "${SUPABASE_WORKDIR:-}" ] && workdir=(--workdir "$SUPABASE_WORKDIR")

command -v go >/dev/null || { echo "go not found; install Go (https://go.dev/dl)" >&2; exit 1; }
command -v supabase >/dev/null || { echo "supabase CLI not found" >&2; exit 1; }

# shellcheck disable=SC1090
eval "$(supabase status "${workdir[@]}" -o env 2>/dev/null | grep -E '^(API_URL|DB_URL|ANON_KEY|JWT_SECRET)=')" || true
for v in API_URL DB_URL ANON_KEY JWT_SECRET; do
  [ -n "${!v:-}" ] || { echo "Could not read $v from 'supabase status'. Is the local stack running (supabase start)?" >&2; exit 1; }
done

bin="$(mktemp -d)/server"
go build -o "$bin" ./cmd/server

PORT="$port" DATABASE_URL="$DB_URL" SUPABASE_URL="$API_URL" \
  SUPABASE_ANON_KEY="$ANON_KEY" SUPABASE_JWT_SECRET="$JWT_SECRET" "$bin" >"$(dirname "$bin")/server.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT

for _ in $(seq 1 50); do
  curl -fs "http://127.0.0.1:$port/healthz" >/dev/null 2>&1 && break
  kill -0 "$pid" 2>/dev/null || { echo "server exited; log:" >&2; cat "$(dirname "$bin")/server.log" >&2; exit 1; }
  sleep 0.2
done

BASE_URL="http://127.0.0.1:$port" SUPABASE_URL="$API_URL" SUPABASE_ANON_KEY="$ANON_KEY" \
  go test ./contract/ -count=1 "$@"
