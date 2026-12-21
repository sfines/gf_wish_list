## 1. Confirm approach

- [ ] 1.1 Check current Cloud Storage Go client docs for keyless V4 signing on Cloud Run (signing call, required IAM roles, any `GoogleAccessID` handling) and record the exact calls in `design.md`
- [ ] 1.2 Record the owner's answers to the decisions in `design.md` (limits, URL lifetime, bucket name and region, cleanup approach)

## 2. Database

- [ ] 2.1 Add a forward-only migration: `items.image_path text`, `CHECK (image_path IS NULL OR image_url IS NULL)`, and `CHECK (image_path IS NULL OR image_path LIKE 'items/' || id::text || '/%')`; no policy changes
- [ ] 2.2 Test the constraints against a local Supabase database: both-set rejected, another item's path rejected, null allowed
- [ ] 2.3 Dry-run the migration (`supabase db push --dry-run`) and confirm it is the only pending migration

## 3. API

- [ ] 3.1 Add `storage.Images` (`Put`, `Delete`, `SignedURL`), the Cloud Storage implementation, an in-memory fake, and `GCS_BUCKET` config; extend the config test so the service still reads no key file or secret
- [ ] 3.2 Add the signed-URL cache with the half-lifetime reuse rule and unit tests with a fake clock
- [ ] 3.3 Add `PUT` and `DELETE /wishlists/{id}/items/{itemId}/image`: authorize first, size cap, content sniff, declared-type match, `DecodeConfig` and dimension cap, upload semaphore, per-route read deadline and context, object write then database update then old-object delete, rollback on failure
- [ ] 3.4 Resolve `image_path` to a signed `image_url` and add `image_uploaded` in every item serialization path (list, get, shared, add, update, claim); strip `image_path`; null the URL and log if signing fails; measure a list of 50 uploaded items
- [ ] 3.5 Enforce the single-image-source rule in the item update handler (422 when `image_path` is set) and in upload (409 when `image_url` is set)
- [ ] 3.6 Delete stored objects on item delete and wishlist delete, best-effort and logged
- [ ] 3.7 Add unit tests for each spec scenario with the fake (401, 403/404, 409, 413, 415, 422, 503, replace, remove, cleanup, signing failure) and extend the contract suite to cover upload, display and removal
- [ ] 3.8 Document the endpoints, limits and `GCS_BUCKET` in `api/README.md`

## 4. Frontend

- [ ] 4.1 Add `uploadItemImage` and `deleteItemImage` to `src/utils/api.ts` with typed errors for the new statuses
- [ ] 4.2 Add the file chooser, browser-side type and size check, preview and remove/replace controls to `WishlistItemDialog`, shown only when the item has no external image
- [ ] 4.3 Run create then upload in `WishlistView.handleAddItem`, keep the item on upload failure and show the cause
- [ ] 4.4 Stop the edit form sending an unchanged `image_url` for an item with an uploaded image
- [ ] 4.5 Add component tests for the dialog and the add/edit flows; extend the Playwright tests with a fixture image
- [ ] 4.6 Run `pnpm test`, `pnpm build` and `pnpm typecheck` and confirm no new diagnostics against the baseline

## 5. Rollout (each step needs the owner's separate approval)

- [ ] 5.1 Create the bucket (`us-central1`, public access prevention enforced, uniform bucket-level access) and grant the Cloud Run service account the two scoped roles
- [ ] 5.2 Apply the migration to production
- [ ] 5.3 Set `GCS_BUCKET` and deploy the API, then the frontend, using the existing deploy workflow
- [ ] 5.4 Verify in production with a disposable list: upload, view as visitor through the share link, replace, remove, confirm the plain bucket URL is denied and `image_path` is absent from responses
- [ ] 5.5 Record the rollback target and the observed signing latency
