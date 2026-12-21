# Design

## Context

The December 12 [production workflow run](https://github.com/sfines/gf_wish_list/actions/runs/48935530415) completed both deploy jobs at commit `5b75e72fb3f5ee6b2b6fb2bc9db2c8d730b045b1`. On December 20, the public frontend returned 200, its JavaScript contained the Go Cloud Run API origin, and the public `/version` endpoint returned version `0.2.0` and the same commit. These are read-only observations, not proof of the serving image digest, schema, authenticated flows, latency, or the status of the two hosted legacy functions. The old checklist's “Nothing is deployed” note predates that evidence.

[The deploy workflow](../../../.github/workflows/deploy-cloud-run.yml) deploys the API first from Artifact Registry and builds the frontend with its service URL. [The manual API script](../../../api/deploy-cloud-run.sh) targets a separate image path and defaults to `us-west2`, whereas the workflow uses `GCP_REGION` for both services. Neither path verifies the full remote contract. Its [fixtures](../../../api/contract/contract_test.go) create Auth users and application rows and expect automatic email confirmation; its [local wrapper](../../../api/scripts/contract.sh) always starts a local API. [`supabase/config.toml`](../../../supabase/config.toml) still contains legacy function settings. The migrations define the legacy table and the `claim_item` function in separate files; only the former is removed.

## Goals / Non-Goals

**Goals:** close 4.2, 5.1 and 5.2 with reproducible evidence; preserve a working release while validating it; make hosted changes deliberate and recoverable.

**Non-goals:** replace Supabase Auth/Postgres, change product semantics or auth settings in production to make tests pass, redeploy solely to replay an old checklist item, or fix unrelated test/type errors.

## Decisions needed

- **Test environment — recorded:** Reuse a suitable, already approved isolated Supabase sandbox in the same region as production Supabase. If none is available, stop and ask the project owner before provisioning one. Use disposable data and leave production Auth settings unchanged. Use controlled disposable accounts and real test inboxes for production browser checks; if unavailable, stop rather than testing with customer data.
- **Observation window — recorded:** Require seven consecutive stable days from recorded production acceptance, with complete logs, no unexpected application traffic to the legacy endpoints, and no unresolved migration-related regressions. Any rollback, material regression, or telemetry gap resets the window. Workflow success alone does not start it. The existing recovery and retirement approval gates still apply.
- **API region choice — deferred:** Do not move either the Go API or the frontend. Compare `us-west2` with `us-west1` only if legacy Auth verification still makes the round trip. Record the results; any later decision to move the API requires separate approval.

These decisions update the plan only. They do not authorize provisioning, migration execution, deployment, traffic changes, region moves, function deletion, or the table drop. Ask the project owner separately at the applicable approval gates.

## Decisions

**Confirmed by the project owner:** This is a full cutover with no legacy API consumers. The project owner is also the sole developer and is the only person who needs to authorize production changes. No team approval or separate operator is required. This establishes who can approve; it is not approval to deploy or delete anything. Check references and legacy traffic before removal as a precaution, not as a client migration or sign-off process.

1. **Verify first, then change traffic only if needed.** Record service revisions, actual regions, deployed digests, API URL, and frontend build; record `/healthz`, `/version`, and the presence of `claim_item`. If the existing production pair passes, keep it in place. If not, verify a candidate by digest, then deploy or promote the API before the corresponding frontend, with explicit approval. Use the existing GitHub deploy workflow for production and the manual script only as a checked fallback or candidate entry point, making the project, region, service, and image explicit. Do not rely on the script's fixed defaults or introduce a second competing production pipeline. Keep a matching frontend/API pair as the rollback unit because `VITE_API_URL` is built into the frontend. A region move, if approved, needs a separate API-region setting so it cannot move the web service; treat a changed URL as a new frontend release.
2. **Run the full deployed contract on isolated fixtures.** Bring up a separate, access-controlled Cloud Run candidate using the serving or intended image digest against isolated Supabase with the same app migrations. Assert the candidate URL, project reference, image digest and configured environment before running the suite; a skipped run is not a pass. Run the existing suite directly with `BASE_URL`, `SUPABASE_URL`, and `SUPABASE_ANON_KEY`, and retain a redacted report. Do not use the local wrapper for the hosted target or run the full suite against production: doing so writes fixtures and would invite changing production Auth confirmation rules. Browser-test the candidate with its matching build-time `VITE_API_URL`, `VITE_SUPABASE_URL`, and `VITE_SUPABASE_ANON_KEY`, then do controlled browser acceptance at the real production URL with disposable fixtures. Use deterministic images for image-selection acceptance rather than relying on a live vendor response.
3. **Compare measured Auth cost, not assumed geographic proximity.** Check whether the production verification path still contacts Supabase Auth for legacy-signed user sessions. If it does, time that Auth call itself using an authorized disposable session and equivalent probes, image/config and Supabase target from both `us-west2` and `us-west1`. Use warm samples, keep cold-start measurements separate, and record sample count, p50/p95 and errors over repeated runs. Do not log tokens or expose a diagnostics endpoint. If the current path no longer uses that round trip, record the verified state as not applicable rather than re-enabling legacy signing. Do not move a functioning regional deployment based solely on one run or on end-to-end latency that mixes Auth and database costs.
4. **Remove endpoints before dropping their backing table.** Verify consumers using code/config references and hosted request telemetry; inventory the exact deployed function versions, recovery sources, schema, and KV row count. Back up KV schema, data, grants, indexes and policies to approved protected storage and rehearse restoring that backup and the exact function artifacts in isolation. If either artifact cannot be recovered, block deletion. Delete or confirm absence of only `server` and `make-server-a8f4bfaf`; verify the public Go path still works. Then apply a separately reviewed forward migration dropping only `public.kv_store_a8f4bfaf` without `CASCADE`, after confirming the target and reviewing the pending migration set. Removing functions first keeps their data recoverable if endpoint removal fails; rewriting old migrations or dropping the table first gives up that protection. Remove the two legacy source trees, their unused shared helper and function config after checking for remaining consumers; keep historical migrations and the Go `claim_item` RPC intact.

## Risks / Trade-offs

- **Passing deployment is not acceptance.** Keep evidence for exact serving revisions and the deployed contract, trace the production browser's wishlist requests, and exercise both owner and visitor/follower paths. CI's normal Go job skips the live contract by design.
- **Tests can pollute production or trigger email limits.** Run bulk tests only against isolated data. Production sign-up tests use controlled inboxes and only named test fixtures; remove those accounts and rows through the approved operator path. Never record passwords, JWTs, share tokens, raw fixture bodies or backup contents in the handoff.
- **Rollback revisions may be incompatible.** Capture and rehearse a known-good Go/API frontend pair first; a frontend compiled for one API URL is not safe to pair with another arbitrarily. Do not roll back just one image if that creates a mismatched pair.
- **An old client or a hidden data dependency could break.** Review legacy access logs and known consumers before deleting, and stop on telemetry gaps or unknown dependencies. Protect the backup and test a scoped restore; never restore an entire production database to recover one table.
- **Typecheck has an existing baseline.** Save the pre-cleanup report, then require zero Deno or deleted-path errors and no new diagnostics. Document unrelated failures instead of widening the cleanup; the frontend test suite and build must pass.

## Migration Plan

1. Capture the read-only production inventory and recovery references. Check whether the reconciled schema including `claim_item` is already present. If missing, apply only the reviewed existing prerequisite migration with operator approval and validate it before acceptance; do not touch the legacy table in this phase.
2. Pass the deployed contract on the isolated candidate and record the regional Auth comparison. Confirm or promote the verified Go release and frontend as a pair, then run the production browser checklist with disposable fixtures. Start observation only after acceptance succeeds.
3. At window end, collect the evidence, recheck the target projects, inventory the legacy assets, and secure a tested backup and approved restore notes. With separate production retirement approval, retire the Functions, smoke the Go path, review and apply the scoped table migration, and repeat health, version, share and application acceptance. Verify the removal of repo code/config and type-check/test/build outcomes.
4. Attach evidence to original tasks 4.2, 5.1 and 5.2, checking each off only as proven. Refresh the original change review if its artifacts are edited; leave archival to the separate post-deploy review workflow.

**Rollback before retirement:** Halt any pending deletion; restore the last verified, compatible frontend and API revisions and check the public Go path. If the only approved recovery pair still needs the Deno functions, recover it while those functions and data still exist; restart the observation clock after the issue is resolved.

**Rollback after retirement:** Prefer the last compatible Go pair. If legacy service must actually be restored, obtain operator approval, restore only the KV table, data, grants, policies and indexes from the tested backup via a forward recovery operation, redeploy the preserved compatible function artifacts, and verify them before restoring any old frontend that requires them. Do not undo `claim_item` or overwrite unrelated production data.

## Diagrams

### Architecture: currently observed and proposed

The public probe verified the Go path. Hosted legacy status is still to be inventoried. The ER diagram below is based on the repository migrations, not a current production schema dump.

```mermaid
flowchart TB
  subgraph Current["Current checkout and observed production"]
    Web["Production React and nginx"] --> API["Go API on Cloud Run"]
    Web --> Auth["Supabase Auth"]
    API --> Auth
    API --> REST["PostgREST"] --> DB["PostgreSQL"]
    Deno["Legacy Deno server"] -.-> REST
    Hono["Legacy Hono function"] -.-> KV["Legacy KV table"]
  end
  subgraph Proposed["After verified acceptance and retirement"]
    Web2["Production React and nginx"] --> API2["Verified Go API"]
    Web2 --> Auth2["Supabase Auth"]
    API2 --> Auth2
    API2 --> REST2["PostgREST"] --> DB2["PostgreSQL wishlist data"]
    Candidate["New verification: candidate service"] --> Test["Isolated Supabase"]
    Retired["Removed: two Edge Functions and legacy KV table"]
  end
  classDef changed fill:#dbeafe,stroke:#1d4ed8,color:#172554
  classDef removed fill:#fee2e2,stroke:#b91c1c,color:#450a0a
  class API2,Candidate,Test changed
  class Retired removed
```

### Sequence: deployed contract verification

```mermaid
sequenceDiagram
  actor O as Operator
  participant C as "Contract runner"
  participant A as "Candidate Go API"
  participant S as "Isolated Supabase Auth"
  participant P as "Isolated PostgREST"
  participant D as "Isolated Postgres"
  O->>A: Verify image digest and environment
  C->>S: Create disposable test users
  C->>A: Run the full HTTP contract
  A->>S: Validate sessions as configured
  A->>P: Read and write test rows
  P->>D: Execute queries under migrated row policies
  D-->>P: Return fixture rows
  P-->>A: Return results
  A-->>C: Return contract responses
  C-->>O: Record redacted pass or fail
```

### Sequence: production browser acceptance

```mermaid
sequenceDiagram
  actor O as "Owner / follower"
  actor V as Visitor
  participant W as "Production frontend"
  participant A as "Go API"
  participant S as "Supabase Auth"
  participant P as "PostgREST"
  participant D as "Postgres"
  O->>W: Use a controlled test inbox
  W->>A: Submit sign-up
  A->>S: Create test account
  W->>S: Confirm as configured and sign in
  W->>A: Exercise owned wishlist and item flows
  A->>P: Use the caller session
  P->>D: Apply ownership policies
  V->>W: Open share link in anonymous browser context
  W->>A: Read share and claim or release item
  A->>P: Use anonymous access and claim RPC
  P->>D: Update only claimed status
  O->>W: Exercise follow and unfollow as second user
  W->>A: Send follow and unfollow requests
  A->>P: Use follower session
  P->>D: Apply follower policies
```

### Sequence: legacy retirement

```mermaid
sequenceDiagram
  actor O as "Approved operator"
  participant F as "Hosted Edge Functions"
  participant D as "Production Postgres"
  participant B as "Protected recovery storage"
  participant A as "Go API and frontend"
  O->>F: Verify inventory and preserve recoverable artifacts
  O->>D: Back up the legacy table only
  O->>B: Record and rehearse scoped restore
  O->>F: Remove only the two approved functions
  O->>A: Run public and controlled smoke checks
  O->>D: Apply reviewed legacy table drop
  O->>A: Recheck Auth, share links and wishlist flows
```

### ER: unchanged live data and removed legacy store

`wishlists.user_id`, `items.wishlist_id`, and both follower foreign keys are unchanged. The legacy store has no foreign keys in the checked-in migration; its policy setting and index are removed with it. A hosted dependency check still gates the drop.

```mermaid
erDiagram
  AUTH_USERS ||--o{ WISHLISTS : owns
  AUTH_USERS ||--o{ WISHLIST_FOLLOWERS : follows
  WISHLISTS ||--o{ WISHLIST_FOLLOWERS : has
  WISHLISTS ||--o{ ITEMS : contains
  AUTH_USERS {
    uuid id PK
  }
  WISHLISTS {
    uuid id PK
    uuid user_id FK
    text share_token UK
  }
  ITEMS {
    uuid id PK
    uuid wishlist_id FK
    boolean claimed
  }
  WISHLIST_FOLLOWERS {
    uuid id PK
    uuid user_id FK
    uuid wishlist_id FK
  }
  KV_STORE_A8F4BFAF {
    text key PK "table removed"
    jsonb value "table removed"
  }
```

### State: acceptance, rollback and retirement

```mermaid
stateDiagram-v2
  [*] --> Inventory
  Inventory --> CandidateVerified: Hosted contract passes
  CandidateVerified --> ProductionAccepted: Browser smoke passes
  CandidateVerified --> RolledBack: Promotion or smoke fails
  ProductionAccepted --> Observing: Start observation
  Observing --> RolledBack: Migration regression
  RolledBack --> CandidateVerified: Verify compatible pair
  Observing --> LegacyReady: Window and recovery checks pass
  LegacyReady --> FunctionsRetired: Operator approves and functions removed
  FunctionsRetired --> Retired: Scoped migration and smoke pass
  Retired --> [*]
```

**Class diagram omitted:** The proposal removes legacy code and adjusts rollout and verification; it introduces no application modules or types.
