# Wishlist API

Go HTTP API for the Wishlist app. It replaces the Deno Supabase Edge Function; see
`openspec/changes/refactor-api-to-go/` for the proposal, the contract
(`specs/wishlist-api/spec.md`) and the design rationale.

Supabase Auth and Postgres stay as they are. The service uses the official
[Supabase Go SDK](https://github.com/supabase/supabase-go) and holds only the project URL
and public anon key. It verifies the caller's token, then queries Supabase's REST API with
that token attached, so Postgres runs each query as the caller and the row-level security
policies in `supabase/migrations/` decide who may see and change what. It has no database
password, JWT secret or secret key, so it cannot bypass those policies.

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/server` | entry point, graceful shutdown |
| `internal/httpapi` | routing, validation, status codes, CORS, problem details |
| `internal/store` | data access through the SDK's PostgREST client, as the caller |
| `internal/auth` | token verification and sign-up through the SDK's Auth client |
| `internal/supa` | builds the one SDK client (its own retries are off) |
| `internal/apierr` | the few error kinds shared by the layers; hides SDK types |
| `internal/problem` | RFC 9457 `application/problem+json` writer |
| `internal/config` | environment configuration |
| `contract/` | black-box HTTP tests of the API contract |

## Run it

```sh
supabase start                       # from the repo root; applies supabase/migrations
cd api
eval "$(supabase status -o env)"
SUPABASE_URL="$API_URL" SUPABASE_ANON_KEY="$ANON_KEY" go run ./cmd/server   # listens on :8080
```

Configuration is environment only; see `.env.example`. `SUPABASE_URL` and
`SUPABASE_ANON_KEY` are required, `PORT` defaults to 8080. `GCS_BUCKET` is optional:
it names the private bucket for item photos. Without it, uploads answer 503 and
everything else works. Nothing else is read.

### Item photos

- `PUT /wishlists/{id}/items/{itemId}/image` (owner, signed in): body is the image
  bytes, `Content-Type` is the image type. Accepted: JPEG, PNG, WebP, GIF. At most
  5 MiB and 8192 px per side. SVG is refused. Responses: 200 with the item; 401 signed
  out; 403 or 404 not the owner (checked before the body is read); 409 the item has an
  external `image_url`; 413 too large; 415 unsupported type; 422 the bytes do not match
  the declared type, do not decode, or are too large in pixels; 503 uploads not
  configured or too many concurrent uploads (`Retry-After` set).
- `DELETE /wishlists/{id}/items/{itemId}/image` (owner): 204, or 404 when there is no
  upload.
- Setting an external `image_url` on an item that has an upload answers 422. Remove the
  upload first.
- Reads return `image_uploaded` and an `image_url` that is a V4 signed URL valid for 15
  minutes. The stored path is never sent. The bucket is private.
- Cleanup: replacing, removing, or deleting an item or wishlist deletes the stored object
  at once only when the item is claimed. Unclaimed items keep their object, and the
  sweeper removes it later.
- The sweeper is `cmd/image-sweeper`, a scheduled Cloud Run job. It deletes objects
  older than 24 hours that no item references. It reads the references through the
  `image_sweeper` database role, which can run only `referenced_image_paths()`. Set the
  role's password out of band, store the connection string as
  `SWEEPER_DATABASE_URL` in Secret Manager, and never put it in the migration or the
  repository. The job also needs `GCS_BUCKET`.
- Signing is keyless. The runtime service account needs object access to the bucket and
  `roles/iam.serviceAccountTokenCreator` on itself.

`GET /version` (public) reports which release is running as `{ "version", "commit" }`.
Both are stamped in when the image is built (`docker build --build-arg VERSION=…
--build-arg COMMIT=…`; the deploy workflow and `deploy-cloud-run.sh` pass the
`package.json` version and the commit). A binary built without them, such as
`go run`, reports `dev` / `unknown`. The front-end's version icon shows this next to
its own build and compares both with the latest commit on `main`.

## Test it

```sh
go vet ./... && go test ./...      # unit tests (fast, no Docker: in-process fakes of Supabase)
scripts/contract.sh                # contract suite against a locally built API (needs supabase start)
```

The contract tests skip themselves when their environment is not set, so `go test ./...`
is always safe.

## Behavior worth knowing

- Errors are RFC 9457 problem details. 429 and 503 carry `Retry-After` and a matching
  `retry_after` member; the web client honors it.
- Claiming an item (`PUT`/`DELETE .../claim`) goes through the `claim_item` database
  function so visitors can claim without general write access to `items`.
- The service starts and stays up through Supabase outages: a dependency that is down or
  silent for 10 seconds becomes a 503 with a retry interval. The SDK's automatic retries
  are off so a failure is reported once and the client decides.
- Tokens signed with an asymmetric key are verified locally (cached JWKS). Tokens signed
  with the legacy shared secret cannot be, so the SDK asks the Auth server on each request.
  Production currently uses the legacy secret; moving the Supabase project to asymmetric
  signing keys removes that round trip with no code change.
- The SDK is v0.1.0-alpha; versions are pinned in `go.mod`.

## Deploy

`deploy-cloud-run.sh` builds the image and deploys to Cloud Run. Read its header first:
it needs no secrets, only `SUPABASE_ANON_KEY` (the public key) in the environment.
