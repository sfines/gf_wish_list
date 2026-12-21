# Tasks

## 1. Verify the deployed API (original 4.2)

- [ ] 1.1 Confirm the production and isolated test project IDs, current service revisions, image digests, actual regions, build-time API origin and public health/version. Verify production migration history and `claim_item`; if absent, stop at a reviewed prerequisite migration with separate operator approval. Save a redacted baseline and compatible rollback pair.
- [ ] 1.2 Use the existing production deployment workflow and reconcile the manual API script only where needed to target an explicit project, service, region and immutable image safely. Verify any script changes with shell syntax checks and a candidate-only rehearsal; demonstrate that the production application cannot be switched by the candidate step.
- [ ] 1.3 Reuse a suitable, already approved isolated Supabase sandbox in the same region as production Supabase. If none is available, stop and ask the owner before provisioning one. With separate approval to deploy the candidate, verify the serving or intended API image digest and sandbox project match the plan, then run `api/contract/` against the hosted candidate with disposable fixtures. Record a non-skipped pass and clean up the disposable fixtures; do not change production Auth settings.
- [ ] 1.4 Compare the legacy Auth verification round trip in `us-west2` and `us-west1` with comparable probes and a controlled session, or record evidence that the live signing mode no longer uses that round trip. Record sample counts, warm p50/p95 and errors, and remove temporary probes. Leave the region decision open and do not move the API or frontend.

## 2. Accept the production frontend (original 5.1)

- [ ] 2.1 Rehearse the browser checklist against the isolated release and document the expected production API origin and rollback pair. Confirm the existing production bundle points to the verified API or, with approval if necessary, promote the API first and build/deploy the frontend with its `VITE_API_URL`. Verify `/version` and the deployed browser network path before running user flows.
- [ ] 2.2 Run controlled production browser acceptance: sign up and sign in, create/edit/delete a wishlist, add/delete an item, select an image, open an existing test share link as a visitor, claim/release, and follow/unfollow as another user. Record the build, outcomes and absence of calls to the old API; clean up dedicated fixtures. Roll back the matched pair if a new promotion fails.
- [ ] 2.3 Record seven consecutive stable days beginning with recorded production acceptance. The owner confirms there are no legacy consumers to migrate or notify. Check legacy endpoint telemetry for unexpected application traffic, and reset the window on a telemetry gap, rollback or material regression. Document the no-blockers decision without interpreting scanner traffic as application use.

## 3. Retire legacy functions and storage (original 5.2)

- [ ] 3.1 Inventory the exact hosted `server` and `make-server-a8f4bfaf` revisions or prove absence; verify no remaining dependency on their code or the legacy KV table. Capture and rehearse recovery of the exact function artifacts and a protected table-only backup in isolation. Retain the restore result and record explicit retirement approval from the sole project owner once the observation gate passes; no additional sign-off is required.
- [ ] 3.2 Prepare a forward, non-cascading migration limited to `public.kv_store_a8f4bfaf`. Rehearse it on an isolated database both from the previous migration state and as part of a fresh reset; verify the KV table drops while `claim_item`, Auth and wishlist data remain usable, and the scoped restore works.
- [ ] 3.3 Remove the unused legacy source paths and function config after the reference check. Compare `pnpm typecheck` with the recorded baseline: no Deno/deleted-path diagnostics and no new errors. Run `pnpm test` and `pnpm build`; document any unrelated pre-existing diagnostics separately.
- [ ] 3.4 With approval and a matching production target, remove or confirm absence of only the two hosted functions, recheck the Go-backed frontend, then verify the pending migration set and apply the approved KV drop. Confirm both Functions are absent, the scoped migration is recorded, and production health/version, an existing test share link, and Auth/wishlist smoke still pass.
- [ ] 3.5 Link redacted evidence to original tasks 4.2, 5.1 and 5.2, check off only verified outcomes, regenerate the original change's review page, and verify both change checklists agree.

## Workflow follow-up

- After production acceptance, cleanup, and review, archive the original change and this follow-up through the project's separate archive workflow. Verify the resulting contract and operational capability specs are both preserved.
