# Proposal: Apply Supabase migrations before Cloud Run deployment

## Why

Production item claims returned 500 because the Go API shipped before its `claim_item` migration was applied. The owner-authorized repair applied only `20261130000000_claim_item_and_uuid_defaults.sql`; future releases need a deployment gate that prevents code from going live before its approved database migrations.

## What Changes

- Use one production migration gate in GitHub Actions. The manual API deploy script delegates production releases to that workflow. Verify the explicit Supabase project and preview the release's pending migrations before either Cloud Run service is deployed.
- Apply pending migrations only through an explicit dispatch by the sole project owner for the exact Supabase project, immutable release commit, and ordered migration set. If the entry point cannot be secured for the sole owner, block apply and any release with pending migrations. A push to `main` may proceed without database writes if the schema is already current; otherwise it previews and stops.
- Stop before deploying if credentials, target, history, preview, approval, application, or post-apply verification fails. Keep the scoped, deployment-only Supabase credential in the protected migration step, never in the manual production script, Cloud Run, or the frontend.
- Reconcile the two previously applied migrations missing from the checkout, using their original history and testing clean replay. Do not automatically repair remote history, bypass the gate, or use app deployment to approve the legacy KV table drop.
- **BREAKING (deployment procedure only):** A release with pending migrations now requires approval of the exact pending set, and a release cannot proceed on an unverified database. The public API and frontend contract do not change.

## Capabilities

### New Capabilities

- `supabase-release-migrations`: verifies schema readiness and applies only approved Supabase migrations before a Cloud Run release.

### Modified Capabilities

- None. The Go migration follow-up still owns product acceptance, the seven-day observation period, and separately approved legacy retirement.

## Impact

- **Files:** `.github/workflows/deploy-cloud-run.yml`, `api/deploy-cloud-run.sh`, a production-target guard in the frontend-only `deploy-cloud-run.sh`, a shared migration gate and tests, release documentation, and the two historical files under `supabase/migrations/` once reconciled.
- **Infrastructure:** GitHub Actions, the owner-operated manual deploy path, Supabase migration history, and the existing `wishlist-api` and `wishlist-app` Cloud Run services. No production region changes.
- **Credentials:** Plan a Supabase deployment credential scoped to the release project's migration operations, with no network-ban administration. Rehearse the scope in the approved isolated Supabase sandbox. Ask the owner before creating credentials or broadening any access. No changes to the API's public anon key or runtime privileges.

**Planning only:** Recording these decisions does not authorize creating credentials, broadening access, applying migrations, deploying, or retiring legacy resources.
