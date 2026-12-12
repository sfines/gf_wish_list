# Proposal

## Why

The backend is a single 400-line Deno/TypeScript Supabase Edge Function (`supabase/functions/server/index.ts`) plus an unused legacy Hono/KV copy under `src/supabase/functions/server/` that breaks `pnpm typecheck`. The maintainer wants the backend out of TypeScript and in Go, a language they know well, so it can be maintained and extended with confidence. Supabase Edge Functions only run Deno, so the API has to move to its own host; the project already deploys to Google Cloud Run.

## What Changes

- Add a Go HTTP service under `api/`, built on the official Supabase Go SDK (`github.com/supabase/supabase-go`), that implements the wishlist API with **correct HTTP semantics rather than parity with the Deno function**, and update the front-end in step. The Deno function misuses HTTP in many places (see "Corrections to the Deno behavior" below); the maintainer chose correctness over backward compatibility.
- Deploy the service to Google Cloud Run as a container (Go is a Cloud Run functions runtime too, but a single multi-route service is simpler than one function with an internal router).
- Keep Supabase Auth and Postgres (including the existing row-level security policies). Login, session and password reset remain browser-to-Supabase calls via supabase-js.
- Add `PUT /wishlists/{id}/share`, which gives a wishlist created before share tokens existed (it has none, so its share link read `?share=null`) a token when its owner shares it, and keeps the token of one that already has it. The Share dialog calls it instead of building a link from a missing token.
- Make the front-end API base URL come from `VITE_API_URL` (no fallback to the Supabase Edge Function URL).
- Add an HTTP contract suite for the corrected API, run against the Go service locally and in Cloud Run.
- Return every error as an RFC 9457 problem details object (`application/problem+json`) with accurate status codes (401, 403, 404, 409, 429, 503). The current function returns `{ "error": string }` with 400 for everything, which makes the `status === 401` check in `getWishlists` unreachable and leaks raw database messages.
- Temporary failures (429, 503) carry a retry interval: the standard `Retry-After` header plus a `retry_after` extension member in the problem body (RFC 9457 defines no retry member of its own). CORS exposes `Retry-After` so browsers can read it.
- Change the UI so it understands problem details and **honors the retry interval**: a shared client request helper parses errors, automatically retries safe requests after the indicated delay, never sends anything earlier, and every failure toast shows the server's message and, when given, "try again in N seconds". Today each component shows a fixed string and discards the server's message.
- **BREAKING (API contract):** routes, status codes, request fields and the error format change as listed below. The old UI keeps working against the old Deno function until the new front-end ships, because the Go service is a separate deployment; there is no mixed old-UI / new-API or new-UI / old-API state.
- **BREAKING (internal):** remove the Deno Edge Function and the legacy `src/supabase/functions/server/` code after cutover.

### Corrections to the Deno behavior

| Area | Deno function today | Go API |
| --- | --- | --- |
| Create (`POST /wishlists`, `POST .../items`) | 200, no `Location` | 201 with `Location` |
| Delete (wishlist, item) | 200 `{ "success": true }` | 204, no body |
| Claim | `PATCH .../claim` with `{claimed}`, writes nonexistent `purchased` columns (broken) | `PUT .../claim` claims, `DELETE .../claim` releases, via `claim_item`; idempotent |
| Follow | `POST .../follow`; a duplicate is an error | `PUT .../follow` (idempotent 204); `DELETE` 204 |
| Select image | `PATCH .../image` (redundant sub-path; unused by the UI) | removed; `PATCH` the item's `image_url` |
| Item field names | request `ogImageUrl`, response `image_url` | `image_url` / `image_urls` both ways |
| `PATCH /wishlists/{id}` | the whole body goes to the database, so `id`, `share_token` can be overwritten | only `name` and `description`; anything else is 422 |
| Item routes | the `wishlistId` in the URL is ignored | the item must belong to that wishlist, else 404 |
| Wrong verb on a known path | 400 | 405 with `Allow` |
| Bad input | database error text, 400 | 400 malformed JSON, 415 wrong media type, 422 invalid field |
| Not found | 400 | 404 (including malformed ids) |
| Errors | `{ "error": <raw database message> }`, always 400 | RFC 9457, accurate status, no internals |
| CORS | no `Access-Control-Allow-Methods` | all methods listed, `Retry-After` exposed |
| Caching | none set | `Cache-Control: no-store` |

## Capabilities

### New Capabilities

- `wishlist-api`: The HTTP contract between the front-end and the backend: authentication of requests, wishlist, item, claim, image and follow operations, and the error and CORS conventions. No spec exists for this today; this change records the current behavior as the contract the Go service must meet.

- `client-error-handling`: How the front-end interprets API errors and honors retry intervals. New capability; no spec exists for it today.

### Modified Capabilities

None. Existing change proposals (`select-item-image`, `add-item-image-validation`) are not archived and have no main specs, so there is nothing to modify.

## Impact

- New: `api/` (Go module, Dockerfile), Cloud Run deployment script, contract tests, local compose service.
- Changed: `src/utils/api.ts` (base URL, shared request helper, `ApiError`), the `catch` blocks in `WishlistView.tsx`, `WishlistDashboard.tsx`, `App.tsx` and `AuthForm.tsx`, `src/utils/api.test.ts`, `.env.example`, `docker-compose.yml`, `deploy-cloud-run.sh` or a sibling script, `.agents/skills/setup/SKILL.md` (Go toolchain, new commands).
- Removed (after cutover): the deployed `server` and legacy `make-server-a8f4bfaf` Edge Functions (the latter is still ACTIVE in production), `supabase/functions/server/`, `supabase/functions/_shared/`, `src/supabase/functions/server/`, and the unused `kv_store_a8f4bfaf` table.
- Unchanged: Supabase Auth flows, database schema and RLS (apart from the follow-ups below), client-side OG image fetching.
- No new secrets: the service holds only the Supabase URL and the public anon key. It never has the database password, the JWT secret or the secret key.

## Decisions (resolved with the maintainer)

1. **Claim behavior.** Verified against production on 2026-11-29: the deployed `server` function is identical to the repo and writes `purchased` / `purchased_by`, which do not exist on the live `items` table (it has only `claimed`), and the live `items` UPDATE policy is owner-only. **Claiming is therefore broken in production today for two independent reasons.** The spec uses `claimed`, and any visitor holding a share link may toggle it, through a narrow `claim_item` database function that changes only `claimed`; general item updates are never opened up (tasks 1.2, 3.2).
2. **Error format.** The Go service returns RFC 9457 problem details with accurate codes (401, 403, 404, 409, 429, 503). Retry interval: `Retry-After` header (canonical, RFC 9110) mirrored as a `retry_after` seconds member in the body so the UI does not depend on CORS exposing the header. Backward compatibility with the old error body is deliberately dropped.
   - *Defaults I chose, not asked for (change freely):* the client auto-retries only idempotent requests (GET, PUT, DELETE), at most 2 times, and only when the interval is 30 seconds or less; POST and PATCH are never auto-retried; after any 429/503 the client sends nothing to the API until the interval has elapsed.
3. **Hosting.** Verified: the active gcloud project `gen-lang-client-0031720583` already runs `wishlist-app` in `us-central1`, and the Supabase project "Wishlist Application" (`mlfypfplrgnxgioxndsv`) is in West US (North California). The Go service deploys to that GCP project in `us-west2` (Los Angeles), nearest to Supabase, via `GCP_PROJECT_ID` / `GCP_REGION`; the nginx front-end stays in `us-central1` (task 4.2).
4. **Delivery.** This proposal ships on its own branch and PR. Migrating the repo to the OpenSpec 2.x file layout is a separate change.

## Out of scope, flagged separately

- The `share_token IS NOT NULL` RLS policy lets anyone with the public anon key list every wishlist, and a RapidAPI key is hardcoded in `src/utils/fetchOgImage.ts`. Both deserve their own changes; this proposal does not alter them.
