# Sweet Life Group of Company

![Home page screenshot](docs/screenshot.jpg)


Sweet Life's primary product focus is bookkeeping and operations for Sweet Life Mineral Water. Group and Cargo details are informational; cargo operations are scoped for a later phase. The web repository uses SvelteKit and Tailwind CSS for the interface and Go for the REST API. The frontend is built as static files, embedded in the Go service, and served with the API from one process and one domain.

The Flutter application in `mobile/` is a separate Git repository and is excluded from this repository.

## Architecture

- **Web:** SvelteKit, TypeScript, Tailwind CSS and shared brand tokens, built as static files.
- **API:** Go `net/http`, versioned REST endpoints, PostgreSQL access through pgx.
- **Production:** one Go executable serves the website and `/api/v1`; production does not run a separate Node.js server or deploy frontend and API independently.
- **Database:** PostgreSQL. Migrations are versioned in `db/migrations/` and are not applied automatically.

## Local development

Requirements: Go 1.27.3 or compatible, Node.js and npm.

1. Copy `.env.example` to `.env`. Use a development PostgreSQL URL only after that database is provisioned.
2. Install frontend dependencies with `npm install`.
3. Start the Go API from the repository root with `npm run dev:api`.
4. Start SvelteKit in a second terminal with `npm run dev:web`. The development server proxies `/api` requests to Go.
5. After the development database is provisioned, review the SQL and apply migrations explicitly with `npm run db:migrate`. The API server and build never apply migrations automatically.
6. Run checks with `npm run check`, Go tests with `npm test`, and build the frontend and Go executables with `npm run build`.

For local Google OAuth testing, set `APP_BASE_URL=http://localhost:5173` and register `http://localhost:5173/api/v1/auth/google_oauth2/callback` in Google Cloud Console. SvelteKit serves that origin and proxies `/api` to the Go API on port 3001. Production uses `https://sweetlife.ekddigital.com/api/v1/auth/google_oauth2/callback`.

The dashboard shows no fabricated financial figures. `GET /api/v1/healthz` reports process liveness; `GET /api/v1/readyz` checks database readiness and returns a problem response while PostgreSQL is unconfigured or unavailable.

Run the production web/API build with `./bin/sweetlife` from the repository root. `bin/sweetlife-migrate` is a separate, one-shot migration tool and should only be run against the reviewed target database before deployment. Hosting and database access remain subject to confirmation; do not connect to or migrate a non-development database without approval.

## Git, secrets and deployment

- `.env` files, dependencies, generated frontend assets and build output are ignored. `.env.example` contains placeholders only.
- `mobile/` is its own Git repository and must be pushed from inside that directory, never from this web repository.
- The selected initial deployment target is Vercel's Go framework runtime. It is currently Beta. The `vercel.json` build command installs the root npm workspaces (`npm ci --include=dev`) before building the SvelteKit static site into the Go embed directory; Vercel compiles the root `cmd/api/main.go` entrypoint, which delegates to the shared API server startup package. Set the Vercel project root directory to the repository root; keep the existing Git connection unchanged.
- Deploy previews first with the Vercel CLI from the repository root. Before production, verify the `PORT`-bound Go server, database connectivity, DNS/TLS, OAuth callback, and notification delivery. The API dispatches one queued email after write requests; no separate or continuous worker is deployed. Verify retry behavior and the effect of idle API traffic before relying on it in production.
- The requested application origin is `https://sweetlife.ekddigital.com`. Apply reviewed database migrations separately before deploying code that depends on them.
- Use `main` for the web repository's production branch. Keep migrations reviewed and separately applied before deploying code that depends on them.
