#!/usr/bin/env bash
# Runs every SQL check under supabase/tests against the local Supabase database.
#
#   supabase start        # once, from the repo root
#   supabase/tests/run.sh
#
# Each check file runs in its own rolled-back transaction, so no data is left
# behind and no seed data is needed. The script fails if any check fails.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."

command -v supabase >/dev/null || { echo "supabase CLI not found" >&2; exit 1; }

# The local stack runs one database container, named supabase_db_<project> after
# the checkout directory. Find it rather than guess, so the script works from any
# clone; refuse if more than one is running.
dbs=$(docker ps --format '{{.Names}}' | grep '^supabase_db_' || true)
count=$(printf '%s\n' "$dbs" | grep -c . || true)
if [ "$count" -eq 0 ]; then
  echo "Local Supabase database is not running. Run 'supabase start'." >&2
  exit 1
fi
if [ "$count" -gt 1 ]; then
  echo "More than one supabase_db_ container is running; stop the others first:" >&2
  printf '%s\n' "$dbs" >&2
  exit 1
fi
db_container="$dbs"

for f in supabase/tests/*.sql; do
  echo "== $f"
  docker exec -i "$db_container" psql -U postgres -d postgres -v ON_ERROR_STOP=1 -q < "$f" >/dev/null
  echo "   passed"
done
echo "all database checks passed"
