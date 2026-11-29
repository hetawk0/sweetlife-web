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

Authentication and company-management routes, chart-of-accounts and journal endpoints, plus product, inventory and agent-stock workflows are described in the OpenAPI contract. The planned funds/expense paths are documented below but are not implemented; sales, collections, returns and owner-dashboard reporting also remain unavailable. Do not expose these workflows in either client until their handlers, authorization and tests are implemented. The Flutter app currently has not integrated the existing product, inventory or agent-stock endpoints.

## Planned funds and expenses contract

The finance paths in `openapi.yaml` tagged `x-implementation-status: planned` are a RESTful handoff contract, not live routes. They have no handlers or migrations yet; do not expose them from the web or mobile clients until implementation and tests are merged.

The first slice is company-scoped: create and review fund requests, record a separate advance disbursement, submit direct or advance-funded expenses with receipts, approve/reject expenses, and reconcile advances. Approval is not disbursement. While offline, the mobile outbox keeps drafts and receipt files locally; when online it uploads receipts first, then replays the original REST submission with its stable idempotency key. Approval, disbursement and final reconciliation require a live API response; this slice does not use a generic batch-sync endpoint.

The contract expects server-enforced permissions (`fund_requests.create/read/approve/reconcile`, `expenses.read/record/approve`, and `payments.record`), requester-only visibility unless the user has reviewer access, audited transitions, idempotency keys on writes, cursor-paginated lists, and field-level `422` errors. Rejection requires a reason and submitters cannot approve their own records. A disbursement debits staff advances and credits the payment account; an approved advance expense debits the expense category and credits advances; a direct expense debits the category and credits the payment account; a return debits the payment account and credits advances. Each journal and business transition is atomic; request creation and approval alone do not post money. Advance expenses and returns use the request currency, direct expenses use the payment-account currency, and non-base-currency entries require an exchange rate and source.

The phone stores offline data in its local SQLite database only. The Go API remains the only client of server PostgreSQL; mobile never receives a database URL, database credentials or object-storage credentials. Receipt transfers use short-lived signed URLs issued by the API and are verified before attachment to an expense.

Keep the implementation modular along the existing `httpapi`, `authz` and `accounting` boundaries: HTTP handlers adapt requests and responses, authorization remains server-enforced, and journal entries use the accounting domain. Add focused finance packages for independent workflow logic rather than concentrating routes, SQL and posting rules in one handler.

The company contact directory requires `db/migrations/0017_business_contacts.sql`. Direct member creation and required first-sign-in password changes require `db/migrations/0018_member_admin_password_policy.sql`; apply reviewed migrations to the target database before deploying code that uses them. The API server never applies migrations at startup.

## Transactional email

The internal EKDSend client follows the Group's existing `/api/v1/send` integration: HTML content uses the `body` field, and successful responses include `success` and `messageId`. It sends from the Go server only, normalizes display-name senders to a bare address, uses the `EKDSEND_API_KEY` secret, and never logs provider response bodies or credentials. Set `EKDSEND_FROM` to a verified Sweet Life sender address; `EMAIL_FROM` is accepted as a compatibility fallback. `EKDSEND_API_URL` defaults to `https://es.ekddigital.com/api/v1`. Outbox messages are dispatched in a bounded pass during API write requests; there is no separate or continuous worker, so retryable failures retry on later API writes and reset emails older than 30 minutes are discarded. Company invitation management reports whether the provider accepted each email; this cannot confirm delivery to a recipient's inbox. Resending creates a fresh invitation link and revokes the prior one.

Build the frontend and Go server together from the repository root with `npm run build`. The static assets are emitted under `internal/website/public/` and embedded in `bin/sweetlife`. Start the service with `npm run dev:api` during local development or `./bin/sweetlife` after a production build.

Database migrations are embedded, versioned and applied transactionally by the separate `npm run db:migrate` command. The API server never applies migrations during startup. Review the migration and confirm the target database before running the command.

Business resources will be added in roadmap order. Do not expose placeholder routes that imply a feature is implemented.
