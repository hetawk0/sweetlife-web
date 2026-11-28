# Sweet Life web frontend

The SvelteKit/Tailwind application is built as a static SPA. `adapter-static` writes its pages and assets into `apps/api/internal/website/public/`, where the Go service embeds them for the single-domain production deployment.

Run the development server from the repository root with `npm run dev:web`; API requests to `/api` are proxied to the Go service on port 3001. Use the root `npm run build` command to produce the complete Go deployment artifact. Do not deploy this frontend separately.
