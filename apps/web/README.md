# Sweet Life web frontend

The SvelteKit/Tailwind application is built as static files. `adapter-static` writes its pages and assets into `apps/api/internal/website/public/`, where the Go service embeds them for the single-domain deployment. Vercel builds from the repository root using the Go framework runtime and its `cmd/api/main.go` entrypoint; do not deploy this frontend as a separate production project.

Run the development server from the repository root with `npm run dev:web`; API requests to `/api` are proxied to the Go service on port 3001. Use the root `npm run build` command to produce the complete local Go deployment artifacts. Vercel's root `npm run build:vercel` command produces the embedded site and compiles the Vercel entrypoint; both the Vercel and local entrypoints use the shared server startup package.
