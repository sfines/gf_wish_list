# Proposal

## Why

The backend is a single 400-line Deno/TypeScript Supabase Edge Function (`supabase/functions/server/index.ts`) plus an unused legacy Hono/KV copy under `src/supabase/functions/server/` that breaks `pnpm typecheck`. The maintainer wants the backend out of TypeScript and in Go, a language they know well, so it can be maintained and extended with confidence. Supabase Edge Functions only run Deno, so the API has to move to its own host; the project already deploys to Google Cloud Run.

## What Changes

- Add a Go HTTP service under `api/` that implements the existing 14-route API with the same paths, request bodies and response shapes, so `src/utils/api.ts` keeps working unchanged apart from its base URL.
- Deploy the service to Google Cloud Run as a container (Go is a Cloud Run functions runtime too, but a single multi-route service is simpler than one function with an internal router).
- Keep Supabase Auth and Postgres (including the existing row-level security policies). Login, session and password reset remain browser-to-Supabase calls via supabase-js.
- Make the front-end API base URL configurable (`VITE_API_URL`) instead of hardcoded to the Supabase Edge Function URL.
- Add HTTP contract tests that run against both the old and the new implementation before cutover.
- Return accurate status codes (401 unauthenticated, 404 not found) while keeping the `{ "error": string }` body. The current function returns 400 for everything, which makes the `status === 401` check in `getWishlists` unreachable.
- **BREAKING (internal):** remove the Deno Edge Function and the legacy `src/supabase/functions/server/` code after cutover.

## Capabilities

### New Capabilities

- `wishlist-api`: The HTTP contract between the front-end and the backend: authentication of requests, wishlist, item, claim, image and follow operations, and the error and CORS conventions. No spec exists for this today; this change records the current behavior as the contract the Go service must meet.

### Modified Capabilities

None. Existing change proposals (`select-item-image`, `add-item-image-validation`) are not archived and have no main specs, so there is nothing to modify.

## Impact

- New: `api/` (Go module, Dockerfile), Cloud Run deployment script, contract tests, local compose service.
- Changed: `src/utils/api.ts` (base URL), `.env.example`, `docker-compose.yml`, `deploy-cloud-run.sh` or a sibling script, `.agents/skills/setup/SKILL.md` (Go toolchain, new commands).
- Removed (after cutover): the deployed `server` and legacy `make-server-a8f4bfaf` Edge Functions (the latter is still ACTIVE in production), `supabase/functions/server/`, `supabase/functions/_shared/`, `src/supabase/functions/server/`, and the unused `kv_store_a8f4bfaf` table.
- Unchanged: Supabase Auth flows, database schema and RLS (apart from the follow-ups below), client-side OG image fetching.
- New secrets in Secret Manager: Supabase JWT secret, database connection string. Nothing secret is committed.

## Decisions (resolved with the maintainer)

1. **Claim behavior.** Verified against production on 2026-11-29: the deployed `server` function is identical to the repo and writes `purchased` / `purchased_by`, which do not exist on the live `items` table (it has only `claimed`), and the live `items` UPDATE policy is owner-only. **Claiming is therefore broken in production today for two independent reasons.** The spec uses `claimed`, and any visitor holding a share link may toggle it, through a narrow `claim_item` database function that changes only `claimed`; general item updates are never opened up (tasks 1.2, 3.2).
2. **Status codes.** The Go service returns accurate codes (401, 403, 404, 409) with the same `{ "error": string }` body.
3. **Hosting.** Verified: the active gcloud project `gen-lang-client-0031720583` already runs `wishlist-app` in `us-central1`, and the Supabase project "Wishlist Application" (`mlfypfplrgnxgioxndsv`) is in West US (North California). The Go service deploys to that GCP project in `us-west2` (Los Angeles), nearest to Supabase, via `GCP_PROJECT_ID` / `GCP_REGION`; the nginx front-end stays in `us-central1` (task 4.2).
4. **Delivery.** This proposal ships on its own branch and PR. Migrating the repo to the OpenSpec 2.x file layout is a separate change.

## Out of scope, flagged separately

- The `share_token IS NOT NULL` RLS policy lets anyone with the public anon key list every wishlist, and a RapidAPI key is hardcoded in `src/utils/fetchOgImage.ts`. Both deserve their own changes; this proposal does not alter them.
