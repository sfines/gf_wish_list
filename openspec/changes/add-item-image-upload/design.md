# Design

## Context

Items carry `image_url` (one chosen image) and `image_urls` (candidates found from the product page by the browser's Open Graph fetch). The Go API ([`api/internal/httpapi`](../../../api/internal/httpapi/)) is JSON-only: bodies are capped at 1 MiB, `ReadTimeout` is 15 s, `WriteTimeout` 30 s, each request has a 10 s context, and `Cache-Control: no-store` is set on every response. The API holds only the Supabase URL and anon key ([`config.go`](../../../api/internal/config/config.go)); a test asserts it never reads secret-bearing variables. It reaches Postgres through PostgREST with the caller's token, so row-level security decides access, and a store layer returns pre-shaped JSON. Production runs in `us-central1` on Cloud Run with 256 MiB memory and concurrency 80. Visitors reach a shared list with the share token and no account, so any image URL must work for them.

## Goals / Non-Goals

**Goals:** let an owner attach a photo to an imageless item; keep the file out of the database; keep the bucket private; show the image to everyone who can see the item; keep the service keyless.

**Non-goals:** resizing, cropping, moderation, several uploads per item, a CDN, or changing how Open Graph images are found.

## Decisions needed

These are recommendations. Edit the review form and copy the prompt if you want something different.

1. **Upload path.** Recommended: browser sends the file to the API, which validates and writes to the bucket. Alternative: the API issues a signed PUT URL and the browser uploads straight to the bucket.
2. **Limits.** Recommended: 5 MiB, 8192 px per side, JPEG/PNG/WebP/GIF. Phone photos are often 3–8 MiB, so a smaller cap makes owners hit the limit; client-side downscaling is out of scope.
3. **Signed URL lifetime.** Answered: 15 minutes. Shorter means more re-signing; longer widens how long a leaked link works.
4. **Bucket.** Answered 2026-12-21: production `gf_wish_image_prd`, tests `gf_wish_image_test_bkt`, both in project `gf-wishlist-6a406a`, both in the US multi-region rather than `us-central1` as recommended. Public access prevention is enforced and uniform bucket-level access is on for both.
5. **Cleanup.** Answered: deletion happens at once only when the item is claimed; unclaimed items are left to a scheduled sweeper that deletes unreferenced objects after a grace period.
6. **Provisioning and rollout.** Creating the bucket, IAM bindings, the migration and the deploy each need your separate approval when we get there; this plan authorizes none of them.

## Decisions

1. **Upload through the API.** The API reads the whole body (at most 5 MiB plus one byte, via `http.MaxBytesReader`), sniffs the content type from the bytes with `http.DetectContentType`, requires it to match the declared type, and runs `image.DecodeConfig` for the format and dimensions before writing anything. A direct signed PUT cannot do any of that: storage would accept whatever bytes the browser sent, SVG or HTML included, and the size cap would rest on a header. Cost: the bytes pass through Cloud Run. At 5 MiB that is small, and Cloud Run's request size limit is far above it. Only the three decoders for the allowed formats are linked in.
2. **Store a path, return a signed URL in the existing field.** `items.image_path` holds `items/{item id}/{random uuid}.{ext}`. A signed URL is never stored because it expires. On every read, the store layer replaces the item's `image_url` with a freshly signed GET URL and adds `image_uploaded: true`; the stored `image_path` is stripped from responses. The frontend already renders `image_url` everywhere (list, share view, carousel), so display needs no new branch. The cost is that `image_url` in a response is not always what is in the database, which is why the edit form must stop echoing it back (decision 5).
3. **Keyless signing.** The Cloud Storage Go client signs V4 URLs through the IAM Credentials `signBlob` call using the Cloud Run service account's own identity, so no key file exists. The service account needs `roles/storage.objectUser` on the one bucket (read, write, delete objects) and `roles/iam.serviceAccountTokenCreator` on itself. Implementation task 1.1 confirms the exact client call and roles against current docs before code is written; if a role is missing at runtime the signing failure path in the spec (item returned without an image, error logged) applies.
4. **Cache signed URLs in memory.** Signing is a network call per URL, and a list can have dozens of items. The signer reuses a URL for a path until half its lifetime has passed, so each URL is valid for at least 7.5 minutes when served and signing calls stay bounded per instance. The cache is per instance and unbounded only by item count; entries are dropped on replace and removal.
5. **One image source, enforced twice.** The API refuses an upload (409) when `image_url` is set and refuses setting `image_url` (422) when `image_path` is set. The database backs both with `CHECK (image_path IS NULL OR image_url IS NULL)`. A second constraint, `CHECK (image_path IS NULL OR image_path LIKE 'items/' || id::text || '/%')`, stops an owner who calls PostgREST directly with their own token from pointing their item at another item's object and receiving a signed URL for it. The edit form currently sends `image_url: editingItem.image_url` on every save; for an uploaded image that value is a signed URL, so the form omits `image_url` unless the owner changed it.
6. **Authorize before touching storage.** The handler first confirms, under the caller's token, that the caller owns the wishlist and the item exists in it and has no `image_url`. Only then is the body read. After validation the order is: write the new object (never overwriting an existing name; `DoesNotExist` precondition), update `image_path` under RLS, then delete the old object only if the item is claimed; for an unclaimed item the old object is left for the sweeper. If the database update fails, the new object is deleted. A crash between steps can leave one orphan object, which is accepted (see risks).
7. **Delete paths clean up too, for claimed items only.** Deleting a claimed item reads its `image_path` first and deletes the object after the row is gone. Deleting a wishlist does the same for each of its claimed items. Unclaimed items keep their objects; the sweeper removes them later. If the row delete fails nothing is removed; if object deletion fails it is logged.
8. **Storage behind an interface.** `storage.Images` has `Put`, `Delete` and `SignedURL`. The Cloud Storage version is the production implementation; an in-memory fake serves unit tests and the contract suite, so CI never needs a bucket or credentials. With no `GCS_BUCKET`, a nil implementation makes upload and delete answer 503 and makes reads skip signing.
9. **Upload route gets its own limits.** The default 15 s `ReadTimeout` and 10 s request context suit JSON, not 5 MiB over a mobile uplink. The upload route extends its own read deadline with `http.ResponseController` and uses a 30 s context; other routes keep their values. A semaphore allows 8 concurrent uploads per instance (about 40 MiB of buffered bodies), and a ninth gets 503 with `Retry-After`, so 256 MiB of memory is enough and no memory bump is needed.
10. **Object metadata.** Objects are written with the sniffed `Content-Type`, `Cache-Control: private, max-age=3600`, and a SHA-256 in metadata. SVG is not allowed, so a stored object cannot carry script. Loading the image in an `<img>` tag needs no CORS configuration.
11. **Frontend flow.** The dialog shows a file input only when the item has no `image_url` and no chosen candidate. In add mode the item must exist before an image can be attached, so the flow is create, then upload; if the upload fails the item stays and the owner sees why and can retry from edit. The browser checks type and size first for a fast message but the server is the authority. Previews use `URL.createObjectURL`, revoked on close.
12. **Scheduled sweeper with a dedicated database role.** A scheduled Cloud Run job deletes stored objects that no `items.image_path` references and that are older than a 24-hour grace period, logging each deletion. The job cannot read `items` through the API's anon-key path, so it connects to Postgres as a dedicated `image_sweeper` role. That role can run one function, `referenced_image_paths()`, which is `SECURITY DEFINER`, returns only the `image_path` values, and has no other grants on `items`, `wishlists` or storage. The job's connection string lives in Secret Manager, readable only by the job's own service account. This adds one new secret, scoped to the sweeper; the API keeps its keyless, anon-key configuration. Rejected alternative: the Supabase service role key, which bypasses row-level security for every table.

### Alternatives considered

- **Signed PUT straight to the bucket:** least load on the API, but no content validation and a header-only size limit; rejected. It is the fallback if API memory or latency becomes a problem.
- **Public bucket or public object URLs:** no signing and cacheable, but links never expire and anyone with a URL keeps access after a list is unshared. Rejected for the "secure URL" requirement.
- **Image bytes in Postgres (`bytea`/base64):** simplest, but bloats rows returned on every list read and backups. Rejected per the request.
- **Supabase Storage:** keeps everything in one vendor with RLS-aware signed URLs. Not chosen because the request names GCS and the API already runs on GCP with keyless identity.
- **Stable proxy URL (`/items/{id}/image` redirecting to a fresh signed URL):** avoids signing on list reads, but an `<img>` tag cannot send an Authorization header and visitors have no account, so it would need its own token scheme. Rejected.
- **A reusable signed URL stored with a far-future expiry:** stored secrets that cannot be revoked. Rejected.

## Diagrams

### Architecture: current and proposed

```mermaid
flowchart LR
  subgraph Current["Current"]
    B1["Browser"] --> A1["Go API on Cloud Run"] --> P1["Supabase PostgREST + Postgres"]
    B1 -.->|"Open Graph images, external URLs"| X1["Product pages"]
  end
  subgraph Proposed["Proposed"]
    B2["Browser"] --> A2["Go API on Cloud Run"] --> P2["Supabase PostgREST + Postgres"]
    A2 -->|"NEW: write, delete"| G["NEW: private GCS bucket"]
    A2 -->|"NEW: signBlob"| I["NEW: IAM Credentials"]
    B2 -->|"NEW: signed GET, 15 min"| G
  end
```

### Sequence: owner uploads an image

```mermaid
sequenceDiagram
  actor Owner
  participant API as Go API
  participant DB as Supabase (RLS)
  participant GCS as GCS bucket
  Owner->>API: PUT /wishlists/id/items/itemId/image (bytes)
  API->>DB: owns wishlist? item has no image_url?
  DB-->>API: yes
  API->>API: size cap, sniff type, DecodeConfig, dimensions
  API->>GCS: write items/itemId/uuid.ext (DoesNotExist)
  API->>DB: set image_path
  alt database update fails
    API->>GCS: delete new object
    API-->>Owner: 5xx problem
  else success
    API->>GCS: delete previous object (best effort)
    API-->>Owner: 200 item with signed image_url
  end
```

### Sequence: visitor reads a shared list

```mermaid
sequenceDiagram
  actor Visitor
  participant API as Go API
  participant DB as Supabase (anon + RLS)
  participant IAM as IAM Credentials
  participant GCS as GCS bucket
  Visitor->>API: GET /wishlists/shared/token
  API->>DB: select wishlist with items
  DB-->>API: items with image_path
  API->>IAM: signBlob (only on cache miss)
  IAM-->>API: signature
  API-->>Visitor: items with signed image_url, no image_path
  Visitor->>GCS: GET signed URL
  GCS-->>Visitor: image bytes
```

### Data model: `items`

Derived from `supabase/migrations/20251207000000_init_schema.sql`; only the marked parts are new.

```mermaid
erDiagram
  wishlists ||--o{ items : "has"
  wishlists {
    uuid id PK
    uuid user_id FK
    text name
    text share_token
  }
  items {
    uuid id PK
    uuid wishlist_id FK
    text title
    text url
    text image_url "external, null when uploaded"
    text_array image_urls
    boolean claimed
    text image_path "NEW: GCS object path"
  }
```

New constraints on `items`: `image_path` and `image_url` cannot both be set; `image_path` must start with `items/` followed by the item's own id and a slash. No policy changes.

### Types in the new code

```mermaid
classDiagram
  class Images {
    <<interface>>
    +Put(ctx, path, contentType, data) error
    +Delete(ctx, path) error
    +SignedURL(ctx, path) string, error
  }
  class GCSImages {
    -bucket string
    +Put()
    +Delete()
    +SignedURL()
  }
  class MemoryImages {
    +Put()
    +Delete()
    +SignedURL()
  }
  class URLCache {
    -ttl Duration
    +Get(path) string
    +Forget(path)
  }
  class Server {
    +Images Images
    -putItemImage()
    -deleteItemImage()
  }
  Images <|.. GCSImages
  Images <|.. MemoryImages
  Server --> Images
  GCSImages --> URLCache
```

### State: an item's image source

```mermaid
stateDiagram-v2
  [*] --> NoImage
  NoImage --> External: set image_url
  NoImage --> Uploaded: upload
  External --> NoImage: clear image_url
  Uploaded --> Uploaded: replace
  Uploaded --> NoImage: remove
  External --> External: change image_url
  External --> Uploaded: not allowed, 409
  Uploaded --> External: not allowed, 422
```

## Risks / Trade-offs

- **Signing cost and quotas.** Many items mean many `signBlob` calls. → The in-memory cache above bounds this; task 3.4 measures a list of 50 uploaded items and records the numbers. If it is still too slow, switch to signing with a dedicated key held in Secret Manager only with explicit approval, since that would break the keyless rule.
- **Leaked links.** A signed URL works for anyone holding it until it expires. → Fifteen minutes limits a leaked link to a short window; the URL is never persisted.
- **Orphan objects.** A crash or failed delete can leave an unreferenced object. → Cleanup is best-effort with logs; a bucket lifecycle rule cannot tell referenced from orphaned objects, so a sweeper is deferred until orphans are observed in the logs.
- **Memory under load.** Buffered uploads on a 256 MiB instance. → Semaphore of 8 and a 5 MiB cap bound it; load-test in task 3.3.
- **Decoder surface.** Image decoders parse untrusted input. → Only `DecodeConfig` (header parse) is used for validation, with a dimension cap; the bytes are stored as received and never re-encoded or decoded in full on the server.
- **A signed URL leaking into `image_url`.** A client that echoes it back. → Edit form fix, API 422, and the database constraint.
- **Response shape differs from stored data.** Debugging confusion. → Documented here and in the API README; the stored path is never exposed.
- **New IAM surface.** Object access and token-creator on the API's identity. → Grants are scoped to one bucket and to the service account itself, and are listed in task 5.

## Migration Plan

1. Review and approve this plan. Nothing below is authorized by it.
2. After approval, add the migration (column, two constraints), the API and the frontend behind the existing contract, with tests using the in-memory fake.
3. Ask separately to: create the bucket with public access prevention, add IAM bindings, apply the migration, set `GCS_BUCKET`, and deploy API then frontend. The migration is additive and safe before any code uses it; API without the setting simply answers 503 for uploads.
4. **Rollback:** remove or unset `GCS_BUCKET` (uploads stop; items with uploaded images lose their picture and show the placeholder, nothing else changes) or redeploy the previous API image. The migration and bucket can stay. To fully remove the feature later, a new migration drops the column after objects are deleted.
