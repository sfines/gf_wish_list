# Tasks

## 1. Reconcile migration history

- [ ] 1.1 Verify read-only production history and compare `20251214000000` and `20251214190854` with their original Git sources. Review and restore the canonical files only if a disposable fresh replay and an upgrade fixture pass. If not, stop for a separate reconciliation decision; do not repair or rerun entries on production.
- [ ] 1.2 Document how operators diagnose drift. Verify the reconciled checkout previews the intended database without including already-applied history, seeds, custom roles, or Vault updates; test the error shown for a missing remote version.

## 2. Build and test the shared migration gate

- [ ] 2.1 Pin the supported Supabase CLI and implement explicit target and release verification plus a read-only machine-checked preview. Add tests for missing credentials, invalid target, drift, a no-op, and an invalid preview. Assert none attempt a write or allow deployment on failure.
- [ ] 2.2 Bind the owner approval to the exact release commit, project, and ordered pending set. Recheck immediately before applying. Test unauthorized triggers, changed files or pending versions, approved success, partial failure, and failed ledger verification. Assert only the matching approved set is applied and only success opens the release gate.
- [ ] 2.3 Rehearse full apply and repeat no-op against the suitable existing isolated sandbox; if none is suitable, stop and ask before provisioning. Verify the credential can perform only the needed operations without network-ban administration, and that output and downstream jobs contain no secret values.

## 3. Wire and roll out the deployment paths

- [ ] 3.1 Add the gate before the production API deploy job and keep the frontend dependent on successful API deploy. Test automatic `main` preview/no-op behavior and explicit owner-only dispatch with an immutable commit and ordered file list; prove failure blocks both deploy jobs.
- [ ] 3.2 Route the manual API script's production path to the same workflow; retain an explicit isolated-target path. Guard the root frontend-only script against direct production promotion. Use mocked CLIs to verify target and region checks, release ordering, and no bypass of migration approval.
- [ ] 3.3 Document approval, compatible migrations, destructive maintenance exclusions, and recovery after partial apply. With separate owner approval for activation, verify a production read-only preview and the resulting release gate without authorizing additional database writes. Keep the Go cutover/retirement checklist independent.
