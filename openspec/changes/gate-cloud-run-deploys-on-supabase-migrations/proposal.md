# Proposal: Apply Supabase migrations before Cloud Run deployment

## Why

Production item claims returned 500 because the Go API shipped before its `claim_item` migration was applied. The owner-authorized repair applied only `20261130000000_claim_item_and_uuid_defaults.sql`; future releases need a deployment gate that prevents code from going live before its approved database migrations.

## What Changes

- Make the manual API deploy script and the production GitHub Actions workflow use the same migration gate. Verify the explicit Supabase project and preview the release's pending migrations before either Cloud Run service is deployed.
- Apply pending migrations in order only after the project owner approves the exact target, release commit, and file list. An already-current database proceeds with no database writes; a migration-bearing push to `main` previews and waits for approval instead of applying unreviewed SQL.
- Stop before deploying if credentials, target, history, preview, approval, application, or post-apply verification fails. Keep production database credentials in the deployment step, never in Cloud Run or the frontend.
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
- **Credentials:** A scoped Supabase deployment credential in the protected CI environment and equivalent owner access for manual runs. No changes to the API's public anon key or runtime privileges.
