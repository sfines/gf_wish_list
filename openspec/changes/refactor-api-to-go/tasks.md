# Tasks

## 1. Establish the contract

- [x] 1.1 Dump the live Supabase schema and RLS policies; confirm items use `claimed` (not `purchased`) and record differences from `supabase/migrations/`. Done 2026-11-29 via `supabase db dump --linked`: items has only `claimed`; the `items` UPDATE policy is owner-only; the deployed `server` function matches the repo; findings are recorded in design.md and proposal.md.
- [x] 1.2 Add a reconciling migration: the `claim_item` function (changes only `claimed`, executable by `anon`) and the `uuid` default alignment; verify `supabase db reset` reproduces the live schema and a non-owner can change only `claimed`. Done 2026-11-30 against an isolated local Supabase: a clean database built from `supabase/migrations/` matches a fresh production dump in 102 identical statements, differing only by the new `claim_item` function and 8 duplicate indexes that exist only in production on the legacy `kv_store` table; as `anon`, `claim_item` claims and releases an item on a shared wishlist, returns nothing for an unshared wishlist or unknown id, and direct `UPDATE` of `items` changes 0 rows.
- [x] 1.3 Write the HTTP contract suite (`api/contract/`) for every scenario in `specs/wishlist-api/spec.md`, runnable against `BASE_URL` (the Go service); verify it compiles, skips cleanly when unconfigured, and fails against an unimplemented server. It targets the corrected contract, not the Deno function's behavior. Done: `api/contract/` compiles, `go vet` is clean, it skips with a message when unconfigured, and it fails with clear status messages against a server that does not implement the contract. That it passes against a correct server is proven by task 3.4.
- [ ] 1.4 Document in the setup skill how to run the contract suite locally and verify the commands run as written.

## 2. Go service skeleton

- [ ] 2.1 Create `api/` Go module, `cmd/server/main.go` with `/healthz`, config loading from env and graceful shutdown; verify `go build ./...` and `go test ./...` pass.
- [ ] 2.2 Add JWT verification middleware and CORS/error helpers with unit tests for missing, expired, forged and valid tokens. The error helper emits RFC 9457 `application/problem+json` (`type`, `title`, `status`, `detail`, `instance`), never returns raw internal messages, sets `Retry-After` plus `retry_after` on 429/503, and CORS exposes `Retry-After`; verify with tests that assert each of those.
- [ ] 2.3 Add the per-request transaction helper (role + `request.jwt.claims`) and verify with a test that `auth.uid()` returns the caller's id and that a non-owner update affects zero rows.

## 3. Routes

- [ ] 3.1 Implement wishlist routes (list, create 201, read, read by token, update with field whitelist, delete 204), request validation (400/415/422) and 405 with `Allow`, and verify the corresponding contract scenarios pass.
- [ ] 3.2 Implement item routes (add 201, update, delete 204, claim via PUT/DELETE through `claim_item`) scoped to the wishlist in the path, and verify the contract scenarios pass.
- [ ] 3.3 Implement follow (PUT/DELETE/GET) and the sign-up proxy (201/409/422/429) and verify the contract scenarios pass.
- [ ] 3.4 Run the whole contract suite against the Go service and verify zero failures.

## 4. Deployment and front-end

- [ ] 4.1 Add `api/Dockerfile` (multi-stage, distroless or alpine, listens on `$PORT`) and verify `docker build` plus a local run answers `/healthz`.
- [ ] 4.2 Add a Cloud Run deploy script (reusing `GCP_PROJECT_ID` / `GCP_REGION`, project `gen-lang-client-0031720583`, region `us-west2`, with a round-trip check against `us-west1`) using Secret Manager for `DATABASE_URL` and `SUPABASE_JWT_SECRET`; verify a deployed revision passes the contract suite.
- [ ] 4.3 Make `API_BASE_URL` in `src/utils/api.ts` come from `VITE_API_URL` (default `http://127.0.0.1:8080` on localhost only, no fallback to the legacy Edge Function URL); pass it as a Docker build arg; update `.env.example`, `docker-compose.yml` and `api.test.ts`, and verify `pnpm test` passes.
- [ ] 4.4 Update `.agents/prepare` and `.agents/skills/setup/SKILL.md` for the Go toolchain and new commands; verify a fresh checkout runs `.agents/prepare` cleanly.
- [ ] 4.5 Add a shared `request()` helper and `ApiError` to `src/utils/api.ts` and move all API functions onto it and adopt the corrected contract (PUT/DELETE claim, PUT/DELETE follow, 204 handling, `image_url` fields, delete the unused `updateItemImage`); write the tests first with fake timers and verify: problem details parsed, non-JSON bodies and 204 tolerated, header and body retry values (seconds and HTTP-date) parsed, GET/PUT/DELETE auto-retried after the interval, interval above 30 s not waited for, POST/PATCH never auto-retried, no request sent before the cooldown ends.
- [ ] 4.6 Add `notifyApiError` and switch every `toast.error("Failed to ...")` and API `catch` in `WishlistView.tsx`, `WishlistDashboard.tsx`, `App.tsx` and `AuthForm.tsx` to it; verify with component tests that a 503 with `Retry-After: 10` shows the problem detail and "Try again in 10 seconds".
- [ ] 4.7 Add contract tests that every non-2xx Go response is `application/problem+json` with matching `status` and `instance`, that 429/503 carry `Retry-After` and `retry_after`, and that a browser-style CORS request can read `Retry-After`; verify they pass against the Go service.

## 5. Cutover and cleanup

- [ ] 5.1 Point production front-end at the Go service and verify sign-up, login, create/edit/delete wishlist, add/claim/delete item, image select and follow/unfollow end to end (manual or Playwright).
- [ ] 5.2 After a stable period, delete the deployed `server` and `make-server-a8f4bfaf` Edge Functions (`supabase functions delete`), `supabase/functions/server/`, `supabase/functions/_shared/`, `src/supabase/functions/server/` and the `kv_store_a8f4bfaf` table; verify `pnpm typecheck` no longer reports `Deno` errors and `pnpm test` passes.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Open separate changes for the public-read RLS policy and moving OG image fetching server-side (including rotating the exposed RapidAPI key).
