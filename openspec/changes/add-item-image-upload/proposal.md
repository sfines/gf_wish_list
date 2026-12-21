# Proposal: Upload an image for an item that has none

## Why

An item gets its picture only from a product page: the app reads the page's Open Graph images and the owner picks one. Gifts without a page (a handmade item, a store with no preview image, a photo of the exact thing) end up as a "No Image" placeholder, and the owner has no way to fix it. Owners should be able to upload a photo themselves, with a firm size limit, and every viewer of the list should see it.

## What Changes

- **Upload for imageless items.** When an item has no `image_url`, the owner can upload one image file from the add/edit dialog. Accepted: JPEG, PNG, WebP and GIF, at most 5 MiB and 8192 px per side. SVG and anything the server cannot decode as a real raster image are rejected.
- **Stored in a private Cloud Storage bucket, not in the database.** The file goes to a private GCS bucket (uniform bucket-level access, public access prevention enforced). Postgres holds only the object path in a new `items.image_path` column.
- **Loaded by a short-lived secure URL.** The API turns the stored path into a V4 signed GET URL valid for 15 minutes and returns it in the item's existing `image_url` field, so every read path (owner, follower, anonymous share link) renders it with no new client logic. The bucket is never public.
- **New API operations.** `PUT /wishlists/{id}/items/{itemId}/image` uploads or replaces the image; `DELETE` on the same path removes it. Only the wishlist owner may call them. Uploads go through the API, which checks type, size and content before anything is written to the bucket.
- **One image source per item.** An item has either an external `image_url` or an uploaded image, never both: enforced by an API check and a database constraint. Selecting an external image on an item with an upload requires removing the upload first.
- **Cleanup.** Replacing or removing an image, or deleting an item or wishlist, deletes the stored object at once only when the item is claimed. For unclaimed items a scheduled sweeper later deletes any stored object that no item references, after a grace period.
- **Operations.** A new optional `GCS_BUCKET` setting enables uploads; without it the endpoints answer that uploads are unavailable. The Cloud Run service account gets object access on that one bucket and permission to sign URLs without any key file, so the "no secrets in the service" rule still holds.
- **Not BREAKING.** Existing items, endpoints and responses are unchanged apart from one added boolean, `image_uploaded`, on items.

## Capabilities

### New Capabilities

- `item-image-upload`: uploading, replacing, removing and displaying a user-supplied item image stored outside the database, including limits, authorization and URL lifetime.

### Modified Capabilities

- None. The `wishlist-items` image requirements are still in the open `add-item-image-validation` change and are not in `openspec/specs/` yet, so nothing is modified here. An item's uploaded image reuses the `image_url` display behavior defined there.

## Impact

- **API (Go):** a new storage package with a Cloud Storage implementation and an in-memory fake, two handlers and routes, `GCS_BUCKET` config, signed-URL resolution wherever items are serialized, a per-route read deadline for uploads, and contract tests. New dependency: `cloud.google.com/go/storage`.
- **Database:** one forward-only migration adding `items.image_path` plus constraints; no policy changes.
- **Frontend:** upload control and preview in `WishlistItemDialog`, `uploadItemImage`/`deleteItemImage` in `src/utils/api.ts`, an edit-form change so a signed URL is never written back into `image_url`, and tests.
- **Infrastructure and secrets:** one GCS bucket in `gf-wishlist-6a406a`, IAM bindings for the Cloud Run service account, one new Cloud Run environment variable. No service account key, no new secret. Provisioning and deploying need separate approval from the project owner; this proposal authorizes planning only.
- **Out of scope:** client-side resizing or cropping, image moderation, multiple uploaded images per item, a CDN, uploading for several items at once, and replacing the Open Graph image flow.
