# Project Context

## Purpose

Wishlist is a web app for creating and sharing gift lists. Owners manage lists and items, signed-in users can follow shared lists, and visitors can use a share link to view a list and mark items claimed or available without creating an account.

## Tech Stack

| Layer | What this project uses |
| --- | --- |
| Frontend | React 19 and TypeScript 7, built with Vite 8 and `@vitejs/plugin-react-swc`. Tailwind CSS 4 and shadcn/ui-style components over Radix live under [`src/components/ui/`](../src/components/ui/). |
| JavaScript toolchain | Node.js and pnpm. CI uses Node 24 and pnpm 10; see [`package.json`](../package.json) for supported Node versions and [`pnpm-lock.yaml`](../pnpm-lock.yaml) for resolved dependencies. |
| API | Go 1.27.4, standard-library `net/http`, and pinned Supabase Go SDK modules. The server entry point is [`api/cmd/server`](../api/cmd/server/). |
| Identity and data | Supabase Auth, PostgREST, and PostgreSQL. The browser uses `@supabase/supabase-js`; SQL migrations, row-level security (RLS) policies, and database functions live under [`supabase/migrations/`](../supabase/migrations/). |
| Delivery | Docker packages the nginx-served frontend and Go API separately. GitHub Actions pushes images to Google Artifact Registry and deploys the `wishlist-api` and `wishlist-app` services to Google Cloud Run. Docker Compose is available locally. |

## Architecture and Conventions

- **Browser:** [`src/main.tsx`](../src/main.tsx) mounts a client-rendered single-page app. [`src/App.tsx`](../src/App.tsx) chooses the dashboard, sign-in, recovery, or shared-list view from session state and the URL. Use feature components and hooks, reuse the shared UI components, and keep browser API calls in [`src/utils/api.ts`](../src/utils/api.ts). The Go API URL is set at build time with `VITE_API_URL`; only local pages have a default, and there is no fallback to a legacy backend.
- **Auth and authorization:** The browser talks directly to Supabase Auth for sign-in, session management, and password recovery; sign-up goes through the Go API. The Go API verifies bearer tokens on protected routes and forwards the caller's token to PostgREST so PostgreSQL RLS controls row access. Keep database passwords and service-role credentials out of the browser and the Go runtime.
- **HTTP and data access:** `api/internal/httpapi` handles routing, validation, CORS, and responses. `api/internal/store` owns PostgREST access behind a store interface; `api/internal/auth` and `api/internal/supa` isolate Supabase integration. Preserve the RFC 9457 problem-details error shape. The frontend respects `Retry-After` for temporary failures and retries only the methods allowed by the existing client policy.
- **Domain data:** The main tables are `wishlists`, `items`, and `wishlist_followers`. Owners edit list and item details; sharing allows anonymous reads and the narrowly scoped `claim_item` database function changes only claim state. Keep general item edits owner-only. A wishlist and user have at most one follow relationship.
- **Product images:** The browser looks up Open Graph previews through external CORS proxies and uses RapidAPI for Amazon product images. It saves image URLs through the Go API; preview fetching is not part of the backend.
- **Code style:** Match adjacent TypeScript code and colocate frontend tests with the code they cover. Format Go with `gofmt`, keep HTTP and data access separate, and test against interfaces or in-process fakes where practical. Use pnpm and keep the existing lockfile.

## Testing and Local Development

| Check | Scope |
| --- | --- |
| `pnpm test` | Vitest with Testing Library and jsdom for frontend unit and component tests. |
| `pnpm typecheck` and `pnpm build` | TypeScript diagnostics and the Vite production build. The checked-in legacy Deno files can produce unrelated typecheck errors until cleanup. |
| `pnpm test:e2e` | Playwright browser tests under [`tests/`](../tests/) with Chromium and Firefox. |
| `go vet ./...` and `go test ./...` from `api/` | Go checks and unit tests; Supabase dependencies are faked in unit tests. |
| [`api/scripts/contract.sh`](../api/scripts/contract.sh) | Runs the black-box HTTP contract against a local Go API and Supabase. The suite creates users and rows: use local or approved isolated Supabase, never production. |

See [`api/README.md`](../api/README.md) and the [setup skill](../.agents/skills/setup/SKILL.md) for local startup. CI runs on pull requests and pushes to `develop` and checks frontend tests/build and Go vet/tests/build. Playwright and the live contract suite are separate from that default CI run.

## Release and OpenSpec Workflow

- The production workflow runs on `main` and deploys the API before building the frontend with its URL. The current workflow does **not** apply Supabase migrations; [the migration gate](changes/gate-cloud-run-deploys-on-supabase-migrations/proposal.md) is proposed, not implemented. Review and apply database migrations separately before deploying code that depends on them.
- The serving backend is Go. Deno/Hono Edge Function code and the legacy KV store remain in the repository pending [retirement](changes/complete-go-api-migration/proposal.md); they are not a fallback or a target for new features.
- The project has one developer and owner. Only the owner authorizes production deployments, migrations, or destructive cleanup. For OpenSpec proposals, follow the review and generated `review.html` requirements in [`AGENTS.md`](../AGENTS.md).
