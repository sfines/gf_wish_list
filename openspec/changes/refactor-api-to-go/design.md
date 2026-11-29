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
- **Error mapping:** 401 for missing/invalid tokens, 404 for no rows, 409/400 for constraint violations, 500 for the rest; body always `{ "error": string }`. Postgres RLS denials map to 403 where distinguishable.
- **Configuration:** `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_ANON_KEY`, `SUPABASE_JWT_SECRET`, `PORT`, from Secret Manager in production and a git-ignored `.env.local` for development. The Go service CORS config reuses today's `*` origin policy.
- **Claim path:** the claim route sets only `claimed`. If the live RLS blocks non-owners, add a narrow `SECURITY DEFINER` function (or column-restricted policy) that updates `claimed` and nothing else; never loosen general item updates.
- **Hosting config:** `deploy-cloud-run.sh`'s `GCP_PROJECT_ID` and `GCP_REGION` (default `us-central1`) drive the Go service deploy too; set the region to the Supabase project's region when they differ.
- **Front-end:** `API_BASE_URL` in `src/utils/api.ts` reads `import.meta.env.VITE_API_URL`, falling back to the Supabase function URL until cutover, which gives an instant rollback.
- **Layout:** `api/cmd/server/main.go`, `api/internal/{http,db,auth}`, `api/Dockerfile`; tests alongside code plus a `api/contract/` suite.
- **Testing:** an HTTP contract suite (written first, TDD) runs against `BASE_URL`, first the Deno function via `supabase functions serve`, then the Go service, against a local Supabase (`supabase start`). Unit tests cover routing and error mapping.

## Risks / Trade-offs

- [Production schema differs from `supabase/migrations/`, notably `purchased` vs `claimed`] → Dump the live schema and policies first; add a reconciling migration before porting.
- [RLS depends on `auth.uid()`, which needs correct role and claims in each transaction] → Contract tests include non-owner scenarios; a helper owns transaction setup so handlers cannot skip it.
- [New operational surface: Cloud Run service, secrets, DB pooler] → Reuse existing Cloud Run tooling; document in the setup skill.
- [Slight latency from a different region than the Supabase project] → Deploy to the same region as the Supabase project.
- [Unauthenticated claim may be blocked by production RLS] → Confirm during schema reconciliation; fix with the narrow claim function above rather than loosening item updates.

## Migration Plan

1. Reconcile schema and write the contract suite against the Deno function.
2. Implement the Go service until the suite passes; deploy to Cloud Run.
3. Ship the front-end with `VITE_API_URL` pointing at Cloud Run; keep the Deno function deployed.
4. Watch for errors; roll back by unsetting `VITE_API_URL`.
5. After a stable period, delete the Deno function, the legacy Hono/KV code and the `kv_store` table.
