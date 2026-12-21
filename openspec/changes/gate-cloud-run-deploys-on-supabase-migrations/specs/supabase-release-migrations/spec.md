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
A release with pending migrations SHALL NOT deploy until the project owner approves the exact production target, immutable release source and ordered migration set. The gate SHALL recheck the preview immediately before applying the approved files, verify the outcome, and release the Cloud Run jobs only if the intended schema is current.

#### Scenario: Approved migrations apply successfully
- **WHEN** the owner approves a release-compatible pending set and the rechecked preview matches that approval
- **THEN** the gate applies the migrations in order, verifies that the approved versions are recorded and no migrations remain pending, then permits deployment

#### Scenario: Plan changes or application fails
- **WHEN** the target, commit, pending set or migration content has changed, or application or verification fails
- **THEN** neither Cloud Run service deploys, the gate reports the last confirmed stage, and any further database write requires a fresh verified plan and approval

#### Scenario: Migration requires a separate maintenance window
- **WHEN** the pending set contains a migration the owner has not approved as compatible with the currently serving revision, including destructive legacy cleanup
- **THEN** the standard release gate does not apply that set or deploy against it, and reports that a separately approved maintenance procedure is required

### Requirement: Keep migration access out of runtime and unrelated changes
Migration access SHALL be restricted to the authorized deployment context. Standard release migrations SHALL NOT update Vault data, apply seeds or extra roles, repair remote history automatically, or change Cloud Run regions. Credential values SHALL NOT be published in build output, release artifacts, or runtime settings.

#### Scenario: Authorized production migration
- **WHEN** the gate applies the approved set
- **THEN** the credential is available only to the migration step, and the Go runtime retains its existing public Supabase configuration
