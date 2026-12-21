# Spec Delta

## Purpose

Ensure Cloud Run releases use a verified Supabase schema by previewing and applying approved migrations before either service moves to a new release.

## ADDED Requirements

### Requirement: Verify the target and pending migrations
Both production deployment paths SHALL resolve the same explicit Supabase project used by the release and produce a migration preview for the exact release source. An invalid target, unavailable preview, or unresolved migration history mismatch SHALL block deployment.

#### Scenario: Production history contains a version missing locally
- **WHEN** the approved production database records a migration version not represented in the release source
- **THEN** the gate reports the mismatch and stops without changing migration history or deploying either service

#### Scenario: Database already current
- **WHEN** the verified preview reports no pending migrations
- **THEN** the release may proceed through its existing deployment checks without writing to the database

### Requirement: Apply only the approved pending set before deployment
Production apply SHALL require an explicit GitHub dispatch by the sole owner on protected `main` for the exact Supabase project, immutable release commit, and ordered migration set. The gate SHALL block apply and deployment with pending migrations if the entry point cannot be secured for the sole owner. It SHALL recheck the preview immediately before apply and permit deployment only after verifying the intended schema.

#### Scenario: Owner uses the manual script for production
- **WHEN** the owner requests a production release through the manual API deploy script
- **THEN** the script delegates to the same GitHub dispatch entry point without holding a production migration credential, applying migrations, or deploying directly

#### Scenario: Approved migrations apply successfully
- **WHEN** the sole owner explicitly dispatches a release-compatible pending set and the rechecked project, commit, and ordered set match that approval
- **THEN** the gate applies the migrations in order, verifies that the approved versions are recorded and no migrations remain pending, then permits deployment

#### Scenario: Sole-owner approval is not verified
- **WHEN** migrations are pending and the dispatch cannot be secured for the sole owner or the run cannot verify the owner's explicit dispatch, including on a push or generic rerun
- **THEN** the gate performs no apply and neither Cloud Run service deploys

#### Scenario: Plan changes or application fails
- **WHEN** the target, commit, pending set or migration content has changed, or application or verification fails
- **THEN** neither Cloud Run service deploys, the gate reports the last confirmed stage, and any further database write requires a fresh verified plan and approval

#### Scenario: Migration requires a separate maintenance window
- **WHEN** the pending set contains a migration the owner has not approved as compatible with the currently serving revision, including destructive legacy cleanup
- **THEN** the standard release gate does not apply that set or deploy against it, and reports that a separately approved maintenance procedure is required

### Requirement: Scope and rehearse the deployment credential
The Supabase credential SHALL be scoped to the target project's required migration operations and SHALL NOT permit network-ban administration. Its scope SHALL be verified in the approved isolated Supabase sandbox before enabling production apply. Credentials SHALL NOT be created or access broadened without separate owner approval.

#### Scenario: Credential scope cannot be verified
- **WHEN** the approved sandbox rehearsal cannot verify both the required migration operations and the absence of network-ban administration
- **THEN** production apply remains disabled and any creation of credentials or broadening of access requires separate owner approval

### Requirement: Keep migration access out of runtime and unrelated changes
The deployment-only credential SHALL be confined to the protected migration step. Standard release migrations SHALL NOT update Vault data, apply seeds or extra roles, repair remote history automatically, or change Cloud Run regions. Credential values SHALL NOT be published in build output, release artifacts, or runtime settings.

#### Scenario: Authorized production migration
- **WHEN** the gate applies the approved set
- **THEN** the credential is available only to the protected migration step, not the manual production script or either runtime, and the Go runtime retains its existing public Supabase configuration
