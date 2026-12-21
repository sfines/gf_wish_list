# Tasks

## 1. Reconcile migration history

- [ ] 1.1 Verify read-only production history and compare `20251214000000` and `20251214190854` with their original Git sources. Review and restore the canonical files only if a disposable fresh replay and an upgrade fixture pass. If not, stop for a separate reconciliation decision; do not repair or rerun entries on production.
- [ ] 1.2 Document how operators diagnose drift. Verify the reconciled checkout previews the intended database without including already-applied history, seeds, custom roles, or Vault updates; test the error shown for a missing remote version.

## 2. Build and test the shared migration gate

- [ ] 2.1 Pin the supported Supabase CLI and implement explicit target and release verification plus a read-only machine-checked preview. Add tests for missing credentials, invalid target, drift, a no-op, and an invalid preview. Assert none attempt a write or allow deployment on failure.
- [ ] 2.2 Bind the sole owner's explicit GitHub dispatch to the exact Supabase project, immutable release commit, and ordered pending set. Recheck immediately before applying. Test unauthorized triggers, changes to the target, commit, files or order, approved success, partial failure, and failed ledger verification. Assert only the matching approved set is applied and only success opens the release gate.
- [ ] 2.3 Plan the scoped, deployment-only Supabase credential without network-ban administration. Ask the owner before creating credentials or broadening any access. With separate approval for sandbox writes, rehearse preview, apply, ledger verification, and a repeat no-op in the approved isolated sandbox. Verify the permission boundary and absence of secrets in output and downstream jobs. If the sandbox or suitably scoped access is unavailable, stop and ask; do not provision or enable production apply.

## 3. Wire and roll out the deployment paths

- [ ] 3.1 Add the gate before the production API deploy job and keep the frontend dependent on successful API deploy. Verify that only an explicit dispatch by the sole owner on protected `main` can authorize apply for the exact project, commit, and ordered set. Test that a push with pending migrations previews and stops, a verified no-op can proceed, and generic reruns do not grant approval. If sole-owner enforcement cannot be secured, keep apply and both deploy jobs blocked for releases with pending migrations.
- [ ] 3.2 Make the manual API script's production path delegate to that same GitHub dispatch without holding a production migration credential or deploying directly. Retain an explicit isolated-target path. Guard the root frontend-only script against direct production promotion. Use mocked CLIs to verify target and region checks, release ordering, and no bypass of migration approval.
- [ ] 3.3 Document approval, compatible migrations, destructive maintenance exclusions, and recovery after partial apply. With separate owner approval for activation, verify a production read-only preview and the resulting release gate without authorizing additional database writes. Keep the Go cutover/retirement checklist independent.
