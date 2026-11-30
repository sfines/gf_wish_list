# Wishlist API

Go HTTP API for the Wishlist app. It replaces the Deno Supabase Edge Function; see
`openspec/changes/refactor-api-to-go/` for the proposal, the contract
(`specs/wishlist-api/spec.md`) and the design rationale.

Supabase Auth and Postgres stay as they are. This service verifies the caller's
Supabase JWT, then runs each request in a Postgres transaction as that caller
(`SET LOCAL ROLE` plus `request.jwt.claims`), so the row-level security policies
in `supabase/migrations/` decide who may see and change what.

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/server` | entry point, graceful shutdown |
| `internal/httpapi` | routing, validation, status codes, CORS, problem details |
| `internal/store` | Postgres access; every query runs as the caller's role |
| `internal/auth` | JWT verification (HS256 secret and ES256 via JWKS) |
| `internal/problem` | RFC 9457 `application/problem+json` writer |
| `internal/config` | environment configuration |
| `contract/` | black-box HTTP tests of the API contract |

## Run it

```sh
supabase start                       # from the repo root; applies supabase/migrations
cd api
eval "$(supabase status -o env)"
DATABASE_URL="$DB_URL" SUPABASE_URL="$API_URL" SUPABASE_ANON_KEY="$ANON_KEY" \
  SUPABASE_JWT_SECRET="$JWT_SECRET" go run ./cmd/server     # listens on :8080
```

Configuration is environment only; see `.env.example`. `DATABASE_URL`, `SUPABASE_URL`
and `SUPABASE_ANON_KEY` are required, `SUPABASE_JWT_SECRET` is needed for projects that
sign tokens with a shared secret (HS256).

## Test it

```sh
go vet ./... && go test ./...                         # unit tests (fast, no services)
DATABASE_URL="$DB_URL" go test ./internal/store       # store tests against a real database
scripts/contract.sh                                   # contract suite against a locally built API
```

The store and contract tests skip themselves when their environment is not set, so
`go test ./...` is always safe.

## Behavior worth knowing

- Errors are RFC 9457 problem details. 429 and 503 carry `Retry-After` and a matching
  `retry_after` member; the web client honors it.
- Claiming an item (`PUT`/`DELETE .../claim`) goes through the `claim_item` database
  function so visitors can claim without general write access to `items`.
- The service connects lazily and answers 503 with a retry interval while the database is
  unreachable, so it starts and stays up through database outages.
- Use Supabase's transaction pooler (port 6543) in production; prepared statements are
  disabled for that reason.

## Deploy

`deploy-cloud-run.sh` builds the image and deploys to Cloud Run. Read its header first:
it needs two Secret Manager secrets and never takes secret values as arguments.
