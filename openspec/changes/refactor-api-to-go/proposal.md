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
- Removed (after cutover): `supabase/functions/server/`, `supabase/functions/_shared/`, `src/supabase/functions/server/`, and the unused `kv_store_a8f4bfaf` table.
- Unchanged: Supabase Auth flows, database schema and RLS (apart from the follow-ups below), client-side OG image fetching.
- New secrets in Secret Manager: Supabase JWT secret, database connection string. Nothing secret is committed.

## Decisions (resolved with the maintainer)

1. **Claim behavior.** The current function writes `purchased` / `purchased_by`, which do not exist in the migrations; the UI reads `items.claimed`. The spec uses `claimed`, and any visitor holding a share link may toggle it. If production blocks this, it is fixed with a narrow database policy or function that can change only `claimed`, never by opening general item updates. The live schema is dumped first (task 1.1) and a reconciling migration brings `supabase/migrations/` in line with it.
2. **Status codes.** The Go service returns accurate codes (401, 403, 404, 409) with the same `{ "error": string }` body.
3. **Hosting.** Cloud Run in the project and region configured through the existing `GCP_PROJECT_ID` / `GCP_REGION` variables of `deploy-cloud-run.sh` (default `us-central1`), moved to the Supabase project's region if that differs (task 4.2).
4. **Delivery.** This proposal ships on its own branch and PR. Migrating the repo to the OpenSpec 2.x file layout is a separate change.

## Out of scope, flagged separately

- The `share_token IS NOT NULL` RLS policy lets anyone with the public anon key list every wishlist, and a RapidAPI key is hardcoded in `src/utils/fetchOgImage.ts`. Both deserve their own changes; this proposal does not alter them.
