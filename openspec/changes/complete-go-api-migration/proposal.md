# Proposal: Complete the Go API migration

## Why

The `refactor-api-to-go` checklist still has three open items: deployed API verification (4.2), production frontend acceptance (5.1), and Deno/KV retirement (5.2). The [December 12 production workflow](https://github.com/sfines/gf_wish_list/actions/runs/48935530415) reports successful API and frontend deployments, and the live frontend bundle points at a Go API whose public `/version` reports the same commit. What remains is full acceptance evidence and safe retirement, not a first deployment.

## What Changes

- **4.2 — Verify the deployed API.** Inventory the serving revisions and the `claim_item` migration, reuse the existing deploy workflow and script, and run the complete HTTP contract against the same Go image digest on Cloud Run using a suitable, already approved Supabase sandbox in the same region as production Supabase. Stop and ask before provisioning a sandbox if none is suitable. Compare Auth verification from `us-west2` and `us-west1` only if the legacy round trip still applies; do not move either service.
- **5.1 — Verify or finish frontend cutover.** Confirm the production frontend targets the verified Go service through its build-time `VITE_API_URL`; promote a matching build only if needed. Verify sign-up, sign-in, wishlist and item management, anonymous share preview and claim/release, image selection, and follow/unfollow. Record a tested rollback target.
- **5.2 — Retire the legacy stack.** After seven consecutive stable days from recorded production acceptance and explicit approval from the sole developer and project owner, remove the hosted `server` and `make-server-a8f4bfaf` Edge Functions, their repository code and config, and the legacy-only `public.kv_store_a8f4bfaf` table via a new migration. Back up and rehearse recovery before removal; verify no Deno-related frontend type errors remain and the test suite passes.
- **BREAKING (retired endpoints only):** The project owner confirms there are no legacy API consumers, so this is a full cutover to Go. No client migration, compatibility period for legacy consumers, or team sign-off is needed. The retired endpoints stop serving requests; existing share URLs on the production frontend and the Go API request/response contract do not change.

## Capabilities

### New Capabilities

- `wishlist-api-operations`: release verification and rollback for the active Go API, and safe retirement of superseded wishlist backend infrastructure.

### Modified Capabilities

- None. The wishlist API and client-error requirements in `refactor-api-to-go` are not duplicated or revised here.

## Impact

- **Code and configuration:** `.github/workflows/deploy-cloud-run.yml`, `api/deploy-cloud-run.sh` if the fallback needs aligning, `api/contract/`, `tests/`, `supabase/config.toml`, `supabase/functions/server/`, `supabase/functions/_shared/`, `src/supabase/functions/server/`, and one new forward-only SQL migration. No new runtime dependency is planned.
- **Infrastructure:** Cloud Run `wishlist-api` and `wishlist-app`, Artifact Registry images, isolated Supabase test project, and production Supabase Function and migration inventory. The production workflow uses one `GCP_REGION` for both services; the API benchmark must not move the frontend.
- **Credentials and data:** The Go runtime still needs only the Supabase URL and public anon key. Hosted retirement uses existing operator access; keep test sessions and recovery data out of source, logs, and review artifacts. Preserve live wishlist, item, follower, and Auth data.
- **Out of scope:** a signing-key migration, redesign of Auth or the wishlist API, public-read policy changes, moving image fetching server-side, and unrelated TypeScript failures. The original checklist is reconciled only after evidence exists; proposing this change does not complete or archive it.
