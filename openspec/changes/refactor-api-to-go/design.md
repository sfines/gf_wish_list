# Design

## Context

Current state: one Deno function proxies each route to Supabase's REST API (PostgREST) using the caller's JWT, so Postgres row-level security (RLS) does the authorization. The front-end also talks to Supabase Auth directly. See `proposal.md` for motivation. Constraints: Supabase Edge Functions cannot run Go, the front-end must keep working during rollout, the project already targets Cloud Run, and `AGENTS.md`/`.agent/rules` require TDD and pnpm for Node tooling.

## Goals / Non-Goals

**Goals:**
- Same routes, bodies and response shapes as today, so only the front-end base URL changes.
- Keep RLS as the source of authorization truth.
- One small, boring Go codebase with real tests.

**Non-Goals:**
- Replacing Supabase Auth or Postgres.
- Server-side OG image fetching, rotating the RapidAPI key, and tightening the public-read RLS policy (separate changes).
- Changing the data model.

## Decisions

- **Host: one Cloud Run service, not Cloud Run functions.** Go is a supported function runtime, but a function is a single entry point and this API has 14 routes. A service built from `api/Dockerfile` matches the existing Cloud Run deployment and scales to zero. Alternative: one function with an internal router, which adds no value.
- **HTTP: standard library `net/http` with Go 1.22+ `ServeMux` patterns** (`PATCH /wishlists/{id}/items/{itemId}`). No framework. Alternatives: chi or gin, rejected as unnecessary for this route count.
- **Data access: `pgx` directly against Supabase Postgres, per-request transaction with `SET LOCAL ROLE authenticated` and `request.jwt.claims` set from the verified token.** This makes `auth.uid()` work so existing RLS keeps applying. Public share-token reads run as `anon`. Alternative: call PostgREST through an HTTP client, which is closest to today's behavior but adds a hop and an extra API surface; or re-implement authorization in Go and connect as a privileged role, rejected because it duplicates and can drift from RLS.
- **Connections: use Supabase's transaction pooler** because Cloud Run creates many short-lived instances. `SET LOCAL` is safe in transaction mode.
- **Token verification: validate the Supabase JWT locally** (the project's anon key is HS256, so verify with the JWT secret using `golang-jwt`). Alternative: call `GET /auth/v1/user` per request like today, rejected for latency and rate limits; moving to JWKS later is straightforward.
- **Sign up: proxy to Supabase Auth's REST endpoint** (`POST /auth/v1/signup`) with `data.full_name`, preserving current behavior without reimplementing auth.
- **Error mapping:** 401 for missing/invalid tokens, 404 for no rows, 409/400 for constraint violations, 429 for rate limits (including Supabase Auth limits on sign-up), 503 when the database or Supabase is unreachable, 500 for the rest. Postgres RLS denials map to 403 where distinguishable.
- **Error format: RFC 9457 problem details.** Media type `application/problem+json` with `type`, `title`, `status`, `detail`, `instance`. `type` is `about:blank` (title = HTTP status phrase) except two defined types, `https://wishlist.goodandfine.com/problems/rate-limited` and `.../unavailable`. `instance` is `urn:uuid:<request id>`, also written to the server log with the underlying error, so a user-visible id correlates to a log line. `detail` is a safe human sentence; raw database or Supabase messages are logged, never returned. Alternative: keep `{ "error" }`, rejected because the request is explicit and raw messages leak internals.
- **Retry interval.** RFC 9457 defines no retry member, and the interval is HTTP's job (`Retry-After`, delay-seconds, RFC 9110). The Go service sets that header and also mirrors it as an integer extension member `retry_after` (RFC 9457 allows extension members; clients ignore unknown ones). The body copy exists because browsers can only read `Retry-After` cross-origin if `Access-Control-Expose-Headers` lists it; we add that too, and the client prefers the body value and falls back to the header (delay-seconds or HTTP-date). Alternative: header only, rejected because a missing CORS expose line would silently disable honoring it. Source of the interval: Supabase Auth's value when it supplies one, otherwise a configured default (30 s for 503, 60 s for 429).
- **Client request helper.** `src/utils/api.ts` gets one `request()` helper used by all 14 functions (replacing the repeated fetch / `response.json()` / `throw new Error(data.error)` blocks). It parses problem details into an `ApiError` (extends `Error`, so existing `catch` blocks keep working) with `status`, `title`, `detail`, `type`, `instance`, `retryAfterSeconds`. It also keeps a single module-level "not before" timestamp: after a 429/503 with an interval, nothing is sent until it passes. Idempotent requests (GET, DELETE) wait and retry automatically (max 2 retries, only if the interval is 30 s or less); POST and PATCH are never auto-retried because a retry could duplicate or overwrite, and fail fast during the cooldown with an `ApiError` carrying the remaining seconds. Legacy `{ "error" }` and non-JSON bodies are still understood, so rolling back to the Deno function works.
- **UI messaging.** A small `notifyApiError(error, fallback)` helper turns an `ApiError` into a toast: the problem `detail`, plus "Try again in N seconds" when `retryAfterSeconds` is set. All `toast.error("Failed to ...")` call sites switch to it, keeping the old string as the fallback for non-API errors. Alternative: per-component handling, rejected as duplicative.
- **Scope.** The two services covered are the new Go API and, for fallback only, the legacy Deno function (unchanged; the client just tolerates its format). Supabase Auth calls made directly from the browser by supabase-js (login, reset, logout) are not our API and keep their own error shape.
- **Configuration:** `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_ANON_KEY`, `SUPABASE_JWT_SECRET`, `PORT`, from Secret Manager in production and a git-ignored `.env.local` for development. The Go service CORS config reuses today's `*` origin policy.
- **Claim path:** a new migration adds `claim_item(item_id uuid, is_claimed boolean)`, a `SECURITY DEFINER` function that updates only `items.claimed`, executable by `anon` and `authenticated`. The Go service calls it for `PATCH .../claim`. General item updates stay owner-only. Alternative: loosen the `items` UPDATE policy, rejected because it would let anyone edit any item. (The live table has no `purchased` / `purchased_by`, so those are not recreated.)
- **Hosting config:** the Go service deploys to project `gen-lang-client-0031720583` in `us-west2` (Los Angeles), the nearest Cloud Run region to the Supabase project (West US, North California), using the `GCP_PROJECT_ID` / `GCP_REGION` variables of `deploy-cloud-run.sh`. The existing nginx service stays in `us-central1`. Alternative: `us-west1` (Oregon); measure round-trip time in task 4.2 and switch if better.
- **Front-end:** `API_BASE_URL` in `src/utils/api.ts` reads `import.meta.env.VITE_API_URL`, falling back to the Supabase function URL until cutover, which gives an instant rollback.
- **Layout:** `api/cmd/server/main.go`, `api/internal/{http,db,auth}`, `api/Dockerfile`; tests alongside code plus a `api/contract/` suite.
- **Testing:** an HTTP contract suite (written first, TDD) runs against `BASE_URL`, first the Deno function via `supabase functions serve`, then the Go service, against a local Supabase (`supabase start`). Unit tests cover routing and error mapping.

## Risks / Trade-offs

- [Production schema differs slightly from `supabase/migrations/`] → Verified 2026-11-29: tables, columns, constraints and policies match the migrations except `uuid` defaults (`gen_random_uuid()` live vs `uuid_generate_v4()` in migrations) and the missing `claim_item` function; add a reconciling migration before porting.
- [RLS depends on `auth.uid()`, which needs correct role and claims in each transaction] → Contract tests include non-owner scenarios; a helper owns transaction setup so handlers cannot skip it.
- [New operational surface: Cloud Run service, secrets, DB pooler] → Reuse existing Cloud Run tooling; document in the setup skill.
- [Slight latency from a different region than the Supabase project] → Deploy to `us-west2`, the nearest Cloud Run region to Supabase (West US, North California); measure against `us-west1` in task 4.2.
- [Claim is currently broken in production (missing columns and owner-only RLS)] → Fixed by the `claim_item` function above; the cutover therefore also fixes a live bug, so the contract suite must not assert the old behavior for claim.

- [Retry logic could hammer or double-submit] → Only idempotent requests auto-retry, capped at 2 retries and 30 s, with a global cooldown; covered by fake-timer unit tests.
- [`Retry-After` unreadable cross-origin] → CORS exposes it and the same value is in the body.
- [Problem `type` URIs are not dereferenceable at first] → Acceptable per RFC 9457 (identifier first); a documentation page per type is an optional follow-up.

## Migration Plan

1. Reconcile schema and write the contract suite against the Deno function.
2. Implement the Go service until the suite passes; deploy to Cloud Run.
3. Ship the front-end with `VITE_API_URL` pointing at Cloud Run; keep the Deno function deployed.
4. Watch for errors; roll back by unsetting `VITE_API_URL`.
5. After a stable period, delete the Deno function, the legacy Hono/KV code and the `kv_store` table.
