# Sweet Life Go API

The Go service owns the versioned REST API and embeds the static SvelteKit/Tailwind frontend. One process serves both the website and `/api/v1` on the same origin. Production does not run a separate Node.js server or require serverless functions.

## REST conventions

- Use plural resource names under `/api/v1/companies/{companyId}/...`; derive the active user and permissions from authentication, never from client-supplied ownership fields.
- Use `GET` to read, `POST` to create or submit a workflow resource, `PATCH` for partial updates, and `DELETE` only for permitted soft-deactivation. Correct posted financial records with reversal resources rather than editing or deleting them.
- Model workflow transitions as nested resources, such as `POST /sales/{saleId}/reversals` or `POST /stock-issues/{issueId}/confirmations`.
- Validate path, query and body inputs at the API boundary. Return field-level validation errors as `422`; malformed query parameters are `400`.
- Return `201` and a `Location` header for created resources, `204` for successful operations with no response body, and `application/problem+json` errors with a request ID.
- Require an `Idempotency-Key` for business writes. Scope every query to the authorized company.
- Paginate collections with an opaque cursor and stable ordering, using `limit` (default 50, maximum 100). The chart-of-accounts endpoint supports up to 200 rows per page and returns `totalCount` for the active filters. Responses use `{ "items": [], "page": { "limit": 50, "nextCursor": null } }`; never use unbounded collection responses or offset pagination for changing business data.
- Account exports honor the active search and filters, are limited to 10,000 rows, and support CSV and XLSX. Every export requires a business reason and is recorded in the company audit log.
- Account writes use company-scoped `POST /accounts`, `PUT /accounts/{accountID}`, and `POST /accounts/bulk-status` requests with idempotency keys and append-only audit events. Bulk status changes are atomic for up to 200 selected accounts. Accounts are deactivated, never deleted; apply migrations `0011_account_write_idempotency.sql` and `0012_account_bulk_status_idempotency.sql` before deploying these writes.
- Restrict filter and sort fields to explicit allowlists. A cursor must include the final sort value and a unique tie-breaker such as the record UUID.
- Clients may tailor screens and actions to the authenticated user's active company role; the API must independently enforce authorization for every request. UI visibility never grants permission.

The shared query parser and page response types are in `internal/httpapi/pagination.go`. Resource endpoints must extend the shared query validation with their own filters and use a stable, indexed cursor order.

## Current endpoints

- `GET /api/v1/healthz`: process liveness; does not depend on database availability.
- `GET /api/v1/readyz`: database readiness; returns 503 while PostgreSQL is unconfigured or unavailable.

Authentication and company-management routes, chart-of-accounts and journal endpoints, plus product, inventory and agent-stock workflows are described in the OpenAPI contract. Sales, collections, returns, expenses and owner-dashboard reporting are not yet implemented. Add and authorize their API contracts before exposing those workflows in either client. The Flutter app currently has not integrated the existing product, inventory or agent-stock endpoints.

The company contact directory requires `db/migrations/0017_business_contacts.sql`. Direct member creation and required first-sign-in password changes require `db/migrations/0018_member_admin_password_policy.sql`; apply reviewed migrations to the target database before deploying code that uses them. The API server never applies migrations at startup.

## Transactional email

The internal EKDSend client follows the Group's existing `/api/v1/send` integration: HTML content uses the `body` field, and successful responses include `success` and `messageId`. It sends from the Go server only, normalizes display-name senders to a bare address, uses the `EKDSEND_API_KEY` secret, and never logs provider response bodies or credentials. Set `EKDSEND_FROM` to a verified Sweet Life sender address; `EMAIL_FROM` is accepted as a compatibility fallback. `EKDSEND_API_URL` defaults to `https://es.ekddigital.com/api/v1`. Outbox messages are dispatched in a bounded pass during API write requests; there is no separate or continuous worker, so retryable failures retry on later API writes and reset emails older than 30 minutes are discarded. Company invitation management reports whether the provider accepted each email; this cannot confirm delivery to a recipient's inbox. Resending creates a fresh invitation link and revokes the prior one.

Build the frontend and Go server together from the repository root with `npm run build`. The static assets are emitted under `internal/website/public/` and embedded in `bin/sweetlife`. Start the service with `npm run dev:api` during local development or `./bin/sweetlife` after a production build.

Database migrations are embedded, versioned and applied transactionally by the separate `npm run db:migrate` command. The API server never applies migrations during startup. Review the migration and confirm the target database before running the command.

Business resources will be added in roadmap order. Do not expose placeholder routes that imply a feature is implemented.
