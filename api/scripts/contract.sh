#!/usr/bin/env bash
# Runs the HTTP contract suite against a locally built API and a local Supabase.
#
#   supabase start          # once, from the repo root
#   api/scripts/contract.sh
#
# It reads the API URL and public key from `supabase status`, builds and starts
# the service on CONTRACT_PORT (default 18080), waits for /healthz, runs
# `go test ./contract/` and stops the service again. The service needs only the
# Supabase URL and the public key; set SUPABASE_WORKDIR to use a Supabase
# project directory other than the current one.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
port="${CONTRACT_PORT:-18080}"
workdir=()
[ -n "${SUPABASE_WORKDIR:-}" ] && workdir=(--workdir "$SUPABASE_WORKDIR")

command -v go >/dev/null || { echo "go not found; install Go (https://go.dev/dl)" >&2; exit 1; }
command -v supabase >/dev/null || { echo "supabase CLI not found" >&2; exit 1; }

# shellcheck disable=SC1090
eval "$(supabase status ${workdir[@]+"${workdir[@]}"} -o env 2>/dev/null | grep -E '^(API_URL|ANON_KEY)=')" || true
for v in API_URL ANON_KEY; do
  [ -n "${!v:-}" ] || { echo "Could not read $v from 'supabase status'. Is the local stack running (supabase start)?" >&2; exit 1; }
done

bin_dir="$(mktemp -d)"
trap 'kill "${pid:-0}" 2>/dev/null || true; rm -rf "$bin_dir"' EXIT
go build -o "$bin_dir/server" ./cmd/server

PORT="$port" SUPABASE_URL="$API_URL" SUPABASE_ANON_KEY="$ANON_KEY" "$bin_dir/server" >"$bin_dir/server.log" 2>&1 &
pid=$!

for _ in $(seq 1 50); do
  curl -fs "http://127.0.0.1:$port/healthz" >/dev/null 2>&1 && break
  kill -0 "$pid" 2>/dev/null || { echo "server exited; log:" >&2; cat "$bin_dir/server.log" >&2; exit 1; }
  sleep 0.2
done

BASE_URL="http://127.0.0.1:$port" SUPABASE_URL="$API_URL" SUPABASE_ANON_KEY="$ANON_KEY" \
  go test ./contract/ -count=1 "$@"
