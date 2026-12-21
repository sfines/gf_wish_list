# Design

## Context

[GitHub Actions](../../../.github/workflows/deploy-cloud-run.yml) currently runs CI, builds and deploys `wishlist-api`, then builds `wishlist-app` with the API URL and deploys it. The [manual API script](../../../api/deploy-cloud-run.sh) runs Cloud Build and Cloud Run directly and currently defaults to `us-west2`; the production API was observed in `us-central1` in project `gf-wishlist-6a406a`. Neither path checks migration history. The frontend-only root deployment script is not a database deployment path; it must not be used to promote a frontend ahead of the approved production release.

Production Supabase (`mlfypfplrgnxgioxndsv`) returned `PGRST202` for the absent `claim_item` function. On December 20 the explicitly approved `20261130000000_claim_item_and_uuid_defaults.sql` was the sole migration applied. Read-only verification confirmed the version in the migration ledger, the expected signature, and `anon` execution permission. Before apply, a normal dry-run failed because local files for already-applied versions `20251214000000` and `20251214190854` were missing; restoring copies from Git in a temporary directory made the preview work without changing production history. This is database verification, not a production browser acceptance result.

## Goals / Non-Goals

**Goals:** Default to verified schema before production traffic changes; allow approved pending migrations to apply automatically during the release; preserve a repeatable, single production path for both script and CI invocations.

**Non-goals:** Approve or apply additional migrations in this proposal; re-run historical data migrations in production; move services or change app authorization; automate the separate KV retirement; implement database downgrades. The related Go migration change still owns end-to-end acceptance and retirement.

## Decisions needed

Both review decisions are recorded. Credential scope and sole-owner dispatch enforcement still need to be demonstrated before enabling production apply.

### Recorded review decisions

- **Deployment credential:** Plan a scoped, deployment-only Supabase credential without network-ban administration. Rehearse it in the approved isolated Supabase sandbox. Ask the owner before creating credentials or broadening any access.
- **Production approval entry point:** Use an explicit GitHub dispatch by the sole project owner for the exact Supabase project, release commit, and ordered migration set. The manual production script delegates to the same entry point. Block apply and any release with pending migrations if the entry point cannot be secured for the sole owner.

**Planning only:** These decisions do not authorize creating credentials, broadening access, applying migrations (including in the sandbox), deploying, or retiring legacy resources.

## Decisions

1. **One production release path.** Use the same gate for CI and the manual script, before deploying the API and therefore before the frontend. Manual production invocation delegates to the GitHub workflow on protected `main`, using the same serialized release path; non-production script use can invoke the same gate against explicitly selected non-production targets. Verify which project and service the release targets and ensure the configured Supabase API origin matches the explicit database project. Never infer production from the active CLI profile or the script's region default. The frontend-only root script must refuse direct production deployment and direct the operator to the shared workflow. Continuing independent production paths would allow schema checks or release ordering to be bypassed.
2. **Preview, approve and match.** Pin the supported Supabase CLI version and validate its machine-readable target, pending files, and empty role/seed lists, with Vault sync disabled. Run normal CI and prepare the release image before any hosted write. A `main` push with no pending migrations proceeds without writes; one with pending migrations records the exact Supabase project, immutable release commit, ordered migration filenames, and preview result, then stops. The sole owner's explicit GitHub dispatch on protected `main` approves that exact project, commit, and ordered set. Verify the dispatch and owner identity, then recheck the same values immediately before application. Require a clean immutable checkout so file contents cannot change under an accepted commit. If the owner-only entry point cannot be secured, block apply and any release with pending migrations. Neither a push nor a generic rerun is approval, and a second-person review is not a fallback for this single-owner project.
3. **Keep migration credentials deployment-only.** Scope the Supabase credential to the target project and the operations needed to preview, apply approved migrations, and verify the ledger. Confine it to the protected migration step and exclude network-ban administration. The manual production script delegates without holding that credential. Rehearse the required operations and verify the permission boundary in the approved isolated Supabase sandbox before production activation. Do not substitute broad administrative or runtime credentials. If suitable access is unavailable, stop and ask the owner before creating credentials or broadening access.
4. **Execute only release-compatible SQL and verify it.** The owner approves only changes compatible with the still-serving app and all supported rollback revisions. The standard workflow must not approve the separately gated KV drop or other incompatible/destructive SQL; use an explicit maintenance procedure for those, not SQL text heuristics or a force flag. Do not enable seeds, custom roles, Vault sync, network-ban changes, arbitrary SQL or automatic history repair in the gate. Apply the approved set and verify the ledger and a second empty preview before deploying either service. Treat an unexpected remaining or partially applied set as a new incident requiring a fresh preview and approval, not an automatic retry.
5. **Repair source history, not production history.** Compare the two missing historical versions against their originals from Git (`aaa7714` and `2e13d24`) and recorded production history with read-only access. Review replay behavior on a fresh database and an upgrade fixture before deciding how to represent them canonically. The temporary files used for the incident made preview possible, but don't prove they can be replayed safely from scratch. If exact restoration is not replayable, stop and request a separately reviewed reconciliation; no placeholder SQL, rewriting applied versions, or automatic reversion of ledger rows.

## Risks / Trade-offs

- **A migration is applied but the app deploy fails.** Require backward-compatible changes until the previous release is no longer needed. Keep or restore the last compatible app pair; keep successfully applied history, and use a separately approved forward repair if needed.
- **Parallel or changed releases.** Serialize production through the existing workflow and recheck against the same verified commit and target. If an external operator changes the ledger before release, stop on drift and regenerate the preview; do not treat an old approval as reusable.
- **Authorization or history problems block an otherwise healthy deploy.** Report the target and safely scoped error, never credentials, and leave the current production services running. If the credential scope or sole-owner dispatch cannot be verified, keep production apply disabled rather than broaden access or bypass approval.
- **Historical SQL can have data side effects.** Compare original artifacts, prove clean replay and upgrade on disposable fixtures, and confirm production counts the historical versions as already applied before enabling the gate.

## Migration Plan

1. Reconcile repository history on the approved isolated sandbox and verify the known production versions with read-only checks. Rehearse fresh replay, an upgrade, and no-op verification.
2. Add the shared gate and prove that current, pending, unauthorized, drifted, and failed cases behave as specified. With separate approval for sandbox writes, rehearse the scoped credential in the approved sandbox. Verify the scope and sole-owner dispatch enforcement before enabling production apply.
3. Roll out through the normal release process only with a separate owner approval. Verify it previews production safely; verify no production app revision is deployed if a migration gate fails. Link redacted evidence to the release; do not advance the original Go acceptance/retirement checklist solely because the gate is enabled.

**Rollback:** Pause new deployments and keep or restore the last compatible API/frontend pair. If the gate itself fails, revert or repair that code through the same reviewed release process; do not bypass required schema verification to push new code. Do not automatically reverse applied database migrations or mutate history. Inspect the ledger and use a separately approved forward repair for a database failure.

## Diagrams

### Architecture: current and proposed gate

```mermaid
flowchart TB
  subgraph Current["Current release paths"]
    CI["GitHub Actions and CI"] --> API["Deploy wishlist-api"] --> Web["Deploy wishlist-app"]
    Script["Manual API script"] --> Build["Cloud Build"] --> API
    DB["Supabase migration ledger"]
  end
  subgraph Proposed["Proposed production release path"]
    Push["Main push"] -->|"Preview or no-op"| Release["One production workflow"]
    Manual["Manual API script"] -->|"Delegates"| Dispatch["Sole-owner dispatch"]
    Dispatch -->|"Exact release approval"| Release
    Release --> Gate["Protected migration gate"]
    Gate -->|"Deployment-only credential"| Ledger["Supabase migration ledger"]
    Gate -->|"Verified schema"| Go["Deploy wishlist-api"] --> App["Deploy wishlist-app"]
  end
  classDef changed fill:#dbeafe,stroke:#1d4ed8,color:#172554
  class Manual,Dispatch,Gate,Release changed
```

### Sequence: preview and apply before release

```mermaid
sequenceDiagram
  actor O as Owner
  participant W as "Production workflow"
  participant G as "Migration gate"
  participant D as "Supabase Postgres"
  participant A as "Cloud Run services"
  W->>G: Pass tested release commit and target
  G->>D: Preview pending migrations
  D-->>G: Return history and pending set
  alt Pending compatible migrations
    G-->>O: Report target, commit and ordered files
    alt Secured sole-owner entry point
      O->>W: Dispatch approval for exact preview
      W->>G: Verify owner, source and repeat preview
      G->>D: Apply approved matching set only
      G->>D: Verify ledger and empty preview
    else Entry point not secured
      G-->>W: Block apply and deployment
    end
  else No pending migrations
    G->>G: Continue without database writes
  end
  G-->>W: Report verified schema or stop
  opt Verified schema
    W->>A: Deploy API, then frontend
  end
```

### State: release gate outcomes

```mermaid
stateDiagram-v2
  [*] --> Preview
  Preview --> Blocked: Preview or history invalid
  Preview --> Verified: No pending migrations
  Preview --> AwaitingOwner: Pending migrations
  AwaitingOwner --> Blocked: Owner-only dispatch not secured
  AwaitingOwner --> Recheck: Owner dispatches exact approval
  Recheck --> Blocked: Scope changed
  Recheck --> Apply: Preview matches
  Apply --> Blocked: Apply or verification fails
  Apply --> Verified: Ledger and preview verified
  Verified --> Deploy: API then frontend
  Deploy --> [*]
  Blocked --> [*]
```

**ER diagram omitted:** No application data model, query, or authorization policy changes. The gate uses the Supabase-managed migration ledger, not a schema owned by this repository.

**Class diagram omitted:** The proposal introduces deployment scripts and workflow steps, not application types or modules.
