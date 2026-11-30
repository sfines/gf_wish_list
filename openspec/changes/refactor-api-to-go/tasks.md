# Tasks

## 1. Establish the contract

- [x] 1.1 Dump the live Supabase schema and RLS policies; confirm items use `claimed` (not `purchased`) and record differences from `supabase/migrations/`. Done 2026-11-29 via `supabase db dump --linked`: items has only `claimed`; the `items` UPDATE policy is owner-only; the deployed `server` function matches the repo; findings are recorded in design.md and proposal.md.
- [ ] 1.2 Add a reconciling migration: the `claim_item` function (changes only `claimed`, executable by `anon`) and the `uuid` default alignment; verify `supabase db reset` reproduces the live schema and a non-owner can change only `claimed`.
- [ ] 1.3 Write the HTTP contract suite for every scenario in `specs/wishlist-api/spec.md`, runnable against `BASE_URL`; verify it passes against the existing Deno function (`supabase functions serve`) with documented, intentional exceptions for the new status codes.
- [ ] 1.4 Document in the setup skill how to run the contract suite locally and verify the commands run as written.

## 2. Go service skeleton

- [ ] 2.1 Create `api/` Go module, `cmd/server/main.go` with `/healthz`, config loading from env and graceful shutdown; verify `go build ./...` and `go test ./...` pass.
- [ ] 2.2 Add JWT verification middleware and CORS/error helpers with unit tests for missing, expired, forged and valid tokens.
- [ ] 2.3 Add the per-request transaction helper (role + `request.jwt.claims`) and verify with a test that `auth.uid()` returns the caller's id and that a non-owner update affects zero rows.

## 3. Routes

- [ ] 3.1 Implement wishlist routes (list, create, read, read by token, update, delete) and verify the corresponding contract scenarios pass.
- [ ] 3.2 Implement item routes (add, update, delete, claim, image) and verify the contract scenarios pass.
- [ ] 3.3 Implement follow routes and sign-up proxy and verify the contract scenarios pass.
- [ ] 3.4 Run the whole contract suite against the Go service and verify zero failures and identical JSON shapes to the Deno function.

## 4. Deployment and front-end

- [ ] 4.1 Add `api/Dockerfile` (multi-stage, distroless or alpine, listens on `$PORT`) and verify `docker build` plus a local run answers `/healthz`.
- [ ] 4.2 Add a Cloud Run deploy script (reusing `GCP_PROJECT_ID` / `GCP_REGION`, project `gen-lang-client-0031720583`, region `us-west2`, with a round-trip check against `us-west1`) using Secret Manager for `DATABASE_URL` and `SUPABASE_JWT_SECRET`; verify a deployed revision passes the contract suite.
- [ ] 4.3 Make `API_BASE_URL` in `src/utils/api.ts` configurable via `VITE_API_URL` with a fallback to the current URL; update `.env.example`, `docker-compose.yml` and the existing `api.test.ts`, and verify `pnpm test` passes.
- [ ] 4.4 Update `.agents/prepare` and `.agents/skills/setup/SKILL.md` for the Go toolchain and new commands; verify a fresh checkout runs `.agents/prepare` cleanly.

## 5. Cutover and cleanup

- [ ] 5.1 Point production front-end at the Go service and verify sign-up, login, create/edit/delete wishlist, add/claim/delete item, image select and follow/unfollow end to end (manual or Playwright).
- [ ] 5.2 After a stable period, delete the deployed `server` and `make-server-a8f4bfaf` Edge Functions (`supabase functions delete`), `supabase/functions/server/`, `supabase/functions/_shared/`, `src/supabase/functions/server/` and the `kv_store_a8f4bfaf` table; verify `pnpm typecheck` no longer reports `Deno` errors and `pnpm test` passes.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Open separate changes for the public-read RLS policy and moving OG image fetching server-side (including rotating the exposed RapidAPI key).
