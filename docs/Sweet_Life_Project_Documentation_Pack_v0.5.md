# Sweet Life Group of Companies: Business Management and Bookkeeping Platform: Project Documentation Pack

*Group: **Sweet Life Group of Companies**, with Sweet Life Mineral Water and Sweet Life Cargo. Working product name: **Sweet Life Books** (placeholder, to be confirmed). Version 0.5 draft for client confirmation. Browser-based web dashboard (SvelteKit + Tailwind, built as static assets) + iPhone and Android apps (Flutter) + one Go REST API serving both the dashboard and API from one deployment and domain, over managed PostgreSQL, with PowerSync Cloud for mobile sync. USD and LRD confirmed.*

> **Status note.** This pack merges two sources: the client's *Sweet Life Business Management System* requirements draft, and the structure of the BibleStage documentation pack. Items marked **(Assumption)** or **(Confirm)** are proposals that have not yet been agreed with the client.
>
> **Scope change to confirm.** The client draft says a full accounting system, payroll, tax management and advanced financial reporting are *not* assumed. Our primary goal is now a QuickBooks-style bookkeeping product **plus** the water company operations. This changes budget and timeline, so it must be agreed in writing before build starts (see section 1.9).

> **Implementation decision (2026-11-29).** Follow the BibleStage single-deployment pattern: build SvelteKit as static assets, embed them in the Go API binary, and serve web routes and `/api/v1` from one Go process and one domain. Keep Tailwind CSS and keep business logic in Go rather than duplicating it in SvelteKit endpoints. The selected initial host is Vercel's Go framework runtime (Beta); configure the project root at the repository root and use the repository `vercel.json` build command to install the npm workspaces (`npm ci --include=dev`) before compiling the root `cmd/api/main.go` runtime entrypoint. The Vercel and local entrypoints share the same Go server startup package. Keep the existing Vercel Git connection unchanged and deploy manually from the local checkout. The API dispatches one queued transactional email after write requests; no separate or continuous worker is deployed. Verify database connectivity, domain/TLS, OAuth, email retry behavior and idle-traffic effects in preview before production.
>
> **Hosting and technology.** Vercel Go runtime is selected for initial deployment testing. Its runtime is Beta; production use remains gated on a successful preview, verified database access, confirmed costs and reliable notification delivery.
>
> **Mobile implementation status (2026-11-30).** The Flutter app now has secure sign-in/MFA, a brand-aligned responsive shell, company switching, role-aware navigation and an owner-facing dashboard layout. Navigation and company selection adapt to iOS and Android conventions. It is not yet a field-ready operations app: business workflows, mobile reports, local business-record storage and PowerSync are not connected. Dashboard values remain unavailable until authorized reporting endpoints return real, company-scoped data; never substitute sample values. The Go API has product, inventory and agent-stock capabilities, but the Flutter client does not yet consume them. Platform `SuperAdmin` access remains separate from company roles and does not by itself grant access to company books (7.7, 9.1).
>
> **Web implementation status (2026-11-30).** The signed-in Reports page now exposes the company-scoped, cursor-paginated trial balance to roles with report access. Other report types, live dashboard analytics, sales, money, expenses and daily reports still require their data APIs and web workflows; they must not display sample business figures (2.6, 7.5, 8).
>
> **MFA product decision (2026-11-30).** MFA is optional, off by default, and controlled by each user in their own account. A system-wide Super Admin policy must not force enrollment or verification. The API and web account settings support self-service enrollment, confirmation, recovery codes, and disablement; the Flutter app still needs its own account-security controls (2.3, 6.1, 9.1).
>
> **Finance/mobile handoff (2026-11-30).** First workflow: staff funds requests, manager/owner decisions, separate disbursement as an advance, expense capture with receipts, and advance reconciliation. The request itself is not a ledger expense. The current API has no funds-request, payment, expense or daily-report endpoints; the OpenAPI additions are a handoff contract, not implemented routes. Mobile work follows API implementation. PostgreSQL remains server-side behind the Go API; phones use an on-device SQLite store for authorized offline data and queued writes, never a database URL or direct PostgreSQL connection (2.4, 2.7, 4.1, 4.9, 6.3, 9.6).

## 0. How to use this pack

This pack is the source of truth for designing and building the platform. Each document has one job, so a developer or coding agent can be given only the documents relevant to a task. Requirements carry stable IDs (for example `FR-INV-03`) so tasks, tests and commits can reference them.

**Priority labels:** `MVP` = required for first release. `P1` = next release. `P2` = later.

| # | Document | Purpose |
| --- | --- | --- |
| 01 | Project Overview and Decisions | Vision, market research, users, scope, decisions, open questions |
| 02 | Software Requirements (SRS) | Functional and non-functional requirements with IDs |
| 03 | Accounting Model and Posting Rules | How water operations become bookkeeping entries |
| 04 | System Architecture | Mobile, web, backend, offline behaviour |
| 05 | Database Design | PostgreSQL cloud schema and mobile local schema |
| 06 | API Reference (draft) | REST endpoints and sync |
| 07 | UI/UX Design System | Navigation, screens, logo and colour system, accessibility |
| 08 | Reports and Dashboard | Report catalogue and owner dashboard |
| 09 | Security, Roles, Offline and Sync | Access control, audit, conflict handling |
| 10 | Testing, Deployment and Roadmap | QA, environments, phases, risks |
| 11 | Items to Confirm with the Client | Questions carried over and added |

---

## 01. Project Overview and Decisions

### 1.1 Vision

Build a cloud bookkeeping and business-management platform that does two jobs:

1. **Bookkeeping core (QuickBooks-style):** chart of accounts, invoices, bills, expenses, payments, bank and cash accounts, double-entry ledger, and financial reports.
2. **Sweet Life Mineral Water operations:** production, warehouse stock, stock issued to sales agents, sales, returns, collections and daily reports, all of which post automatically into the bookkeeping core.

The owner is in China and the staff and agents are in Liberia. The owner needs a trustworthy, near-real-time picture of stock, cash and balances from one web dashboard. Agents and staff need a fast mobile app that works on poor or intermittent connections.

The product is designed as a **multi-company platform** from the start, matching how the business is organised: **Sweet Life Group of Companies** is the parent, with **Sweet Life Mineral Water** and **Sweet Life Cargo** as separate companies, each with its own books, stock, users and accent colour, under one group logo and one group view. That also keeps the door open for other businesses to use the bookkeeping core later without a redesign.

**Cargo and public-company context supplied by the owner (2026-11-29):** Sweet Life Cargo offers sea and air shipping from China to Liberia and Ghana; the owner lists locations in China, Monrovia and Accra. The owner's marketing copy mentions affordable rates, careful handling, reliable delivery, tracking and customer support. These are not verified service-level commitments or application capabilities. Confirm locations, contact details, route availability, schedules, prices and tracking milestones with the owner before publishing operational promises. Treat the supplied Facebook artwork as a read-only reference; do not infer phone numbers from it.

**Public contact details confirmed by the owner for the website:** `ekd@ekddigital.com`; phone and WhatsApp `+8618506832159`; Jacob Town, Paynesville, Montserrado County, Liberia. Office hours and service-level commitments have not been provided.

**MVP scope confirmed by the owner (2026-11-29):** prioritize bookkeeping and day-to-day operations for Sweet Life Mineral Water. Keep the Group and Cargo in brief informational context only; do not expand the MVP into broad group administration or cargo operations. Cargo remains a separately scoped later phase.

### 1.2 What we learned from existing bookkeeping apps

Current roundups of small-business accounting software consistently name **QuickBooks Online, Xero, FreshBooks, Wave, Zoho Books and Sage** as the leading options. The common ground, and what users expect from a product in this category:

| Capability | What users expect |
| --- | --- |
| Invoicing and payments | Create, send, track and mark invoices paid; recurring invoices |
| Expenses and receipts | Capture expenses fast, attach a receipt photo, categorise |
| Bank connection and reconciliation | Match bank or cash records to the books |
| Reports | Profit and loss, balance sheet, cash flow, receivables ageing |
| Multi-user and accountant access | Roles, plus a way for an accountant to review the books |
| Mobile app | Capture sales, expenses and receipts on the go |
| Inventory | Stock levels and cost of goods sold (stronger in some products than others) |

Observations that shape our design:

- General-purpose tools do not model **stock issued to agents and agent remittances**, which is the heart of the water business. That is our differentiator.
- Most general tools assume reliable internet and bank feeds. In Liberia, cash and mobile-money handling and offline capture matter more.
- Wave and Zoho Books offer free plans, so we should not compete on price for generic features. We compete on fit for Sweet Life's real workflow.

*Competitor feature details change often. Before finalising the feature list, re-check each product's current plan features directly with the vendors.*

### 1.3 Differentiators

1. **Agent accountability:** every case or bag issued to an agent is tracked until it is sold, returned or accounted for, with a live agent balance.
2. **Operations post to the books:** a recorded sale, return, remittance or expense creates the correct ledger entries automatically, so the owner never re-types data into accounting software.
3. **Offline-first mobile:** agents record work with no signal and sync later without losing data.
4. **Owner-first dashboard:** one screen for stock, sales, collections, outstanding balances, expenses and cash, filtered by period, product, agent and location.
5. **Dual-currency (USD and LRD), confirmed by the client:** every transaction records its currency and the exchange rate used, and reports can show USD, LRD or both.
6. **Audit trail:** who changed what, when and from which device, which protects the owner when he is far from the operation.

### 1.4 Target users

| Persona | Where | Needs |
| --- | --- | --- |
| Owner | China, web dashboard (and phone) | Trust the numbers, see problems early, approve and review remotely |
| Manager / accountant | Liberia or remote | Run daily operations, review and correct entries, close periods |
| Warehouse / production staff | Liberia, mobile | Record production and stock movements quickly |
| Sales agent | Liberia, mobile, often offline | Record sales, collect money, see own stock and balance, submit daily report |
| Auditor / viewer (optional) | Remote | Read-only access to books and reports |

### 1.5 Scope

**In scope (MVP; primary focus is Sweet Life Mineral Water):**

- Browser-based web dashboard (nothing to install) and mobile apps (iPhone and Android) on one backend, focused on the water company's bookkeeping and operations.
- Users, roles and company boundaries needed to protect the water company's records; Group/Cargo references are informational unless separately approved.
- Mineral water operations: production, inventory, agent stock, sales, returns, collections, expenses, daily reports, basic asset register.
- Bookkeeping core: chart of accounts, automatic posting, cash and bank accounts, customers and suppliers, expenses, manual journals, profit and loss, balance sheet (basic), receivables and agent-balance reports.
- Owner dashboard and email notifications.

**P1:** full invoicing (quotes, recurring invoices, credit notes), supplier bills and payables, bank/cash reconciliation, tax/VAT-style handling **(Confirm local rules)**, budgets, WhatsApp notifications, commission calculation, PDF and Excel export, accountant access.

**P2:** payroll, cargo company operations, bank feed or mobile-money integration, receipt scanning (OCR), customer portal, multi-warehouse transfers, API for third parties. Cargo's initial service context is sea and air shipping from China to Liberia and Ghana; its operational flow and costing still need a separate definition.

**Out of scope for now:** statutory tax filing, regulated payroll tax, point-of-sale hardware, e-commerce storefront.

### 1.6 Proposed decisions (to confirm)

| # | Decision | Reason |
| --- | --- | --- |
| D1 | One backend and one database serve both the web dashboard and the mobile apps through a single versioned REST API. | One source of truth; no duplicated logic. |
| D2 | The ledger is **double-entry**. Operational screens (sales, expenses) post entries automatically; the owner sees simple language, the accountant sees full journals. | QuickBooks-class correctness without forcing accounting jargon on agents. |
| D3 | Money is stored as **integer minor units** with an explicit currency code; never as floating point. | Avoids rounding errors. |
| D4 | Mobile apps are **offline-first**: records are written locally and synced when a connection returns. | Intermittent connectivity in Liberia. |
| D5 | Primary keys are UUIDs (UUIDv7 preferred) so records created offline never collide. | Safe offline creation and sync. |
| D6 | Posted ledger entries are **never edited or deleted**; corrections are made with reversing entries. | Audit integrity. |
| D7 | All timestamps are stored in UTC; screens show the viewer's chosen time zone (owner in China, staff in Liberia). | Avoid date confusion across a time-zone gap of several hours. |
| D8 | Multi-company and role-based access are built in from day one. | Cargo company and other businesses can be added later. |
| D9 | Recommended implementation stack: **PostgreSQL** as the single database of record; a **Go REST API** serving the static build of a **SvelteKit + TypeScript + Tailwind CSS** dashboard from the same process and domain; **Flutter (Dart)** mobile apps (D17); **PowerSync** for mobile sync (D16); API clients generated from one OpenAPI file. | One production service simplifies deployment, domains, same-origin API access and operations while keeping Go business rules on the server. |
| D10 | Keep UI, API clients, domain types and state in focused modules; avoid monolithic files. | Easier review and testing. |
| D11 | Design tokens (colours, type, spacing) are defined once in `packages/ui-tokens`, taken from the Sweet Life Group logo (7.3), and generated for web and mobile. | Consistent look, one place to change, and the brand is correct from the first build. |
| D12 | The first release is deployed on a managed cloud host with daily encrypted backups. | Reliability for a remote owner. |
| D13 | The owner and managers use a **browser-based web dashboard**: no installation, works on laptop, tablet and phone browsers, and updates for everyone at once. | Easiest access from China and for any future manager. |
| D14 | PostgreSQL is the only server-side database. Phones never connect to it directly; they talk to the API. Each phone keeps a small **on-device SQLite offline store** (a cache and queue, not a second server database to manage) so staff can record work with no signal. The mobile app contains no database URL or server credentials. **The client has confirmed this architecture.** | PostgreSQL stays private behind the API; SQLite protects against lost work when signal drops. |
| D15 | **USD and LRD are both supported (confirmed).** USD is the proposed reporting (base) currency **(Confirm)**. Every transaction keeps its own currency, the rate used and the base-currency amount. | Dual-currency trading is how the business operates; the owner needs consistent totals. |
| D16 | Mobile sync uses a dedicated sync engine, **PowerSync recommended** (validated in a short technical spike in phase 0, see 10.6), which streams PostgreSQL changes down to each phone's on-device store. It reads PostgreSQL through logical replication, decides which rows each user receives using **Sync Streams** (the current approach; the older "Sync Rules" are legacy), and can run as **PowerSync Cloud** or **self-hosted** (Open Edition, free but operated by us); the choice is made after the spike on cost, reliability and effort (4.7). Changes made on the phone are queued and sent up through **our own API**, so the posting engine, permissions and audit log still run on the server. A custom-built sync (section 9.6) is the fallback. | Fast, reliable two-way sync without building the hard parts ourselves, while keeping all business rules on the server (A-01, A-02). |
| D17 | **Mobile framework: Flutter (Dart)** for both iPhone and Android, with Android as the priority platform. | Android accounts for roughly 87% of mobile traffic in Liberia (StatCounter, August 2026), so most agents will be on budget and older Android phones. Flutter draws its own interface, so screens look and behave the same across Android versions and phone brands, and it runs well on low-cost hardware. It has a mature offline store and a PowerSync SDK for sync (D16). The generated OpenAPI client (A-08) removes most of the benefit of sharing TypeScript with the web dashboard. |
| D18 | Technology choices are **recommendations, not commitments**. They are reviewed at three gates: the end of discovery (phase 0), the result of the sync technical spike (10.6), and before MVP hardening (phase 10). Any layer may be replaced if testing, cost or the client's needs show a better option. | The client wants the best tools for the job rather than a fixed stack. |
| D19 | **One deployment and one domain:** compile the SvelteKit frontend to static files, embed those files in the Go API binary, and serve both UI and `/api/v1` from the same Go server at `https://sweetlife.ekddigital.com`. Initial deployment testing uses Vercel's Go framework runtime (Beta), with the repository root as the project root. Keep business logic in Go; do not deploy the frontend and API separately. Transactional email is dispatched through EKDSend from API write requests, without a separate or continuously polling worker. Production use requires verified database connectivity, runtime cost, OAuth, and email retry/idle-traffic behavior. | Avoids separate frontend/API deployments and cross-origin API configuration while reusing the BibleStage static-site/Go-server pattern. |
| D20 | **PowerSync Cloud is the default sync host.** Self-hosting the Open Edition needs an always-on container host plus a bucket-storage database, so it is chosen only if the spike shows Cloud is too costly or unreachable. | Keeps operations small for a one-developer team. |

### 1.7 Terminology used in this pack

| Term | Meaning |
| --- | --- |
| Stock issue | Products handed from the warehouse to an agent |
| Agent balance | Value of goods sold by the agent minus money the agent has remitted |
| Remittance | Money an agent hands over or transfers to the company |
| Collection | Money actually received from a customer or agent |
| Ledger | The double-entry record of all financial transactions |
| Period close | Locking a month so entries can no longer be changed |

### 1.8 Risks specific to this project

- **Connectivity and time zones:** the owner and the operation are far apart. Offline mobile and clear sync status are essential.
- **Access from mainland China:** the selected host, domain, email and messaging providers may have different reachability from the owner's network. Self-host fonts and scripts (nothing from third-party CDNs), add automatic retry for failed loads, and test the dashboard from the owner's real network and carrier before committing. Keep a fallback ready if access is slow. **(Confirm the owner's city and carrier.)**
- **Data entry discipline:** the system is only as good as what staff record. Keep mobile forms short and add daily-report and variance checks.
- **Scope growth:** the client draft was a monitoring tool; a full bookkeeping product is a larger build. Phase the work (section 10.4).

### 1.9 Open questions to settle before coding

1. **Scope and budget:** confirm in writing that the project now includes a QuickBooks-style bookkeeping core, and agree the phase plan.
2. **Who is the bookkeeping product for?** Sweet Life only, or also for resale or licensing to other businesses later? This affects multi-tenant hardening and billing.
3. **Exchange rates:** USD and LRD are both used (confirmed). Who sets the rate, how often, and is USD the reporting currency for the owner?
4. **Tax:** does the business collect or pay any sales/goods tax that must appear on invoices and reports?
5. **Mobile money and banks:** which payment methods are used (cash, bank transfer, mobile money), and is an integration wanted?
6. **Hosting and compliance:** where data may be hosted, and any record-retention rules.
7. **Existing data:** the Excel file and sample reports are needed to design imports and the chart of accounts.
8. **Offline recording:** confirmed. The apps keep an on-device offline store (D14), and the owner's dashboard must show clearly what has and has not yet synced (FR-OFF-06 to 10, FR-DSH-05).

---

## 02. Software Requirements Specification (SRS)

### 2.1 Purpose and conventions

This SRS defines what the system must do. "Shall" means mandatory. Each requirement has an ID and priority. Acceptance criteria are in section 2.9. Naming: concise kebab-case for routes and feature directories; PascalCase for types and components; camelCase for functions and variables.

### 2.2 Operating environment

- **Web dashboard:** browser-based, nothing to install; current versions of Chrome, Edge, Safari and Firefox; responsive from phone and tablet to large desktop.
- **Mobile:** iPhone (current and previous two major iOS releases) and Android (current and previous three major releases) **(Assumption)**. **Android is the priority platform**: it is roughly 87% of mobile traffic in Liberia (StatCounter, August 2026), so the app must run well on low-cost, older Android phones. *(This share is a web-traffic estimate; confirm what the agents actually use, question 23.)*
- **Network:** mobile apps shall work with no connection for all recording features; the web dashboard needs a connection.

### 2.3 Functional requirements: Accounts, users and companies

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-AUT-01 | Secure sign-in with email or phone and password; password reset by email. | MVP |
| FR-AUT-02 | Multi-factor authentication (MFA) is optional and off by default. Each user may enable and manage MFA in their own account; only that user's account then requires MFA at sign-in. No system-wide setting can force enrollment or verification. | MVP |
| FR-AUT-03 | Role-based access with at least: Owner, Manager, Accountant, Warehouse staff, Sales agent, Viewer. | MVP |
| FR-AUT-04 | Owner can create, deactivate and re-activate users and reset their access; deactivated users keep their history. | MVP |
| FR-AUT-05 | Fine-grained permissions per role (for example, only Manager may approve expenses; agents see only their own stock). | MVP |
| FR-AUT-06 | Session control: view active devices and sign out a device remotely. | P1 |
| FR-AUT-07 | A user can update their own name and password; email changes require verification of the new address, re-authentication and audit history. | MVP |
| FR-AUT-08 | An authorized Owner can list, invite, update permitted profile fields, change company roles, deactivate and reactivate members; role changes never grant Super Admin access and are audited. | MVP |
| FR-AUT-09 | User lists support validated filters and bounded cursor pagination with stable ordering; each result is scoped to the caller's company permissions. | MVP |
| FR-ORG-01 | An account can hold multiple companies; each company has its own books, users and settings. | MVP |
| FR-ORG-02 | Company profile: legal name, parent group (Sweet Life Group of Companies), address, logo, base currency, financial year start, time zone. | MVP |
| FR-ORG-03 | Multiple locations or warehouses per company. | P1 |
| FR-ORG-04 | Add the Cargo company as a second company without changing the water company's data. | P2 |
| FR-ORG-05 | Group view: the Owner sees the main dashboard figures for each company side by side and combined, in the reporting currency, without mixing the companies' books. **(Confirm)** | P1 |
| FR-ORG-06 | Branding: the group logo appears on sign-in, reports and documents; each company has a display name and an accent colour chosen from the approved set (7.3.4). | MVP |

### 2.4 Functional requirements: Bookkeeping core

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-COA-01 | Chart of accounts with account types (asset, liability, equity, income, expense), codes, names and sub-accounts. | MVP |
| FR-COA-02 | Ship a starter chart of accounts for a water production and distribution business, editable by the Accountant. | MVP |
| FR-COA-03 | Accounts in use cannot be deleted; they can be deactivated. | MVP |
| FR-JRN-01 | Every financial event creates balanced debit and credit lines in the ledger; unbalanced entries are rejected. | MVP |
| FR-JRN-02 | Manual journal entries with description, date, attachments; restricted to Accountant, Manager, Owner. | MVP |
| FR-JRN-03 | Posted entries are immutable; corrections are reversing entries linked to the original. | MVP |
| FR-JRN-04 | Period close: lock a date range; locked periods reject new or changed entries unless reopened by the Owner. | P1 |
| FR-CON-01 | Customers: name, phone, address, credit limit, payment terms, opening balance, notes. | MVP |
| FR-CON-02 | Suppliers: name, contact, payment terms, opening balance. | MVP |
| FR-CON-03 | Agents are a special customer-like party with a stock account and a remittance account. | MVP |
| FR-PAY-01 | Payment accounts: cash on hand, bank accounts, mobile-money wallets; each with currency and opening balance. | MVP |
| FR-PAY-02 | Record money received (from customer or agent) and money paid (to supplier or for expense), applied to invoices or balances. | MVP |
| FR-PAY-03 | Transfer between payment accounts (for example, agent remittance deposited to bank). | MVP |
| FR-EXP-01 | Record expenses with date, category (account), amount, currency, payee, responsible user, description and receipt; direct expenses reference a payment account, while advance expenses reference a fund request. | MVP |
| FR-EXP-02 | Expense approval workflow: submitted, approved or rejected by an Owner/Manager; rejection requires a reason, self-approval is forbidden, and approval posts the balanced journal atomically. | MVP |
| FR-EXP-03 | Recurring expenses (for example, rent, fuel allowance). | P1 |
| FR-FND-01 | Staff can request company funds with a purpose, amount, currency and needed-by date, and see the request status and decision reason. A request is not an expense and creates no ledger entry. | MVP |
| FR-FND-02 | An authorized Owner or Manager can approve or reject a request with an audit trail; rejection requires a reason and nobody may approve their own request. | MVP |
| FR-FND-03 | Disbursement is a separate, idempotent action against an eligible company payment account. Each disbursement posts debit to the staff-advance asset and credit to that payment account; total disbursement cannot exceed the approved amount. | MVP |
| FR-FND-04 | Staff record actual expenses against an advance with date, expense account, amount, currency, payee, description and receipt; an approved expense debits the expense account and credits the advance. Direct expenses use a company payment account instead. | MVP |
| FR-FND-05 | Reconciliation records returned unused funds against a company payment account and closes the advance only when approved expenses plus returns equal disbursements. Overspend must be submitted as a separate expense for approval. | MVP |
| FR-FND-06 | Staff can see only their own fund requests, disbursements and expenses; authorized finance reviewers can see company records and outstanding advances. Every read and transition is company-scoped and permission-checked. | MVP |
| FR-FND-07 | Staff can draft and submit fund requests and expense reports offline; each remains visibly pending until the server confirms it. Approval, disbursement and final reconciliation require an online API response because they change authoritative financial state. | MVP |
| FR-FND-08 | Fund advances, their expenses and returns use the request currency; direct expenses use the selected payment-account currency. USD/LRD transactions differing from company base currency include an exchange rate and source. | MVP |
| FR-INV-01 | Create invoices for customers with line items, quantities, prices, discounts, notes and due date. | MVP |
| FR-INV-02 | Invoice statuses: draft, sent, partly paid, paid, overdue, void. | MVP |
| FR-INV-03 | Share an invoice as PDF by email, WhatsApp link or print. | P1 |
| FR-INV-04 | Quotes/estimates convertible to invoices; credit notes; recurring invoices. | P1 |
| FR-BIL-01 | Record supplier bills and pay them later; payables ageing. | P1 |
| FR-BNK-01 | Reconcile a payment account against a statement: tick matched lines, show difference, lock reconciled items. | P1 |
| FR-BNK-02 | Import a bank statement from CSV and suggest matches. | P1 |
| FR-TAX-01 | Configurable tax rates applied to invoice and expense lines; tax summary report. | P1 |
| FR-CUR-01 | The company has two active currencies, USD and LRD. USD is the proposed reporting (base) currency **(Confirm)**. | MVP |
| FR-CUR-02 | Every transaction stores its currency, amount, the exchange rate used, and the equivalent amount in the base currency. | MVP |
| FR-CUR-03 | The Owner or Manager enters exchange rates with an effective date; a transaction uses the rate in effect on its date. A permitted user may override the rate on a single transaction with a recorded reason. | MVP |
| FR-CUR-04 | Each cash, bank and mobile-money account holds one currency (for example a USD cash box and an LRD cash box); balances show in their own currency and in the base currency. | MVP |
| FR-CUR-05 | Products can have a price in each currency. A sale can be paid in USD, LRD or a mix; each part is recorded with its currency and rate. | MVP |
| FR-CUR-06 | Reports and the dashboard show totals in USD, LRD, or both side by side, and state the currency and rate basis used. | MVP |
| FR-CUR-07 | Settling an invoice or balance at a different rate than when it was booked records the exchange gain or loss. Conversions between a USD account and an LRD account record the rate and any gain or loss. | P1 |
| FR-CUR-08 | Month-end revaluation of foreign-currency balances with a reversing entry. | P2 |
| FR-BUD-01 | Monthly budgets per account and budget-versus-actual report. | P2 |
| FR-ATT-01 | Attach photos or PDFs to transactions; stored securely and viewable on web and mobile. | MVP |

### 2.5 Functional requirements: Mineral water operations

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-PRD-01 | Product catalogue: name, package size, unit (for example bag, case, bottle), selling price(s), cost, active flag. | MVP |
| FR-PRD-02 | Production record: date, product, quantity produced, shift/batch reference, responsible person, notes. | MVP |
| FR-PRD-03 | Production adds finished goods to warehouse stock on approval. | MVP |
| FR-PRD-04 | Record wastage or damaged output at production with reason. | MVP |
| FR-PRD-05 | Raw materials and packaging (bottles, sachets, caps, labels, filters) as stock items; usage per production batch. | P1 |
| FR-PRD-06 | Production cost per unit from materials, labour and overhead. | P2 |
| FR-INV-10 | Warehouse stock level per product and location, calculated from movements. | MVP |
| FR-INV-11 | Stock movements: production in, issue to agent, return from agent, direct sale, damage/write-off, adjustment, transfer. | MVP |
| FR-INV-12 | Stock adjustments require a reason and approval and create an audit entry. | MVP |
| FR-INV-13 | Low-stock alerts per product with configurable thresholds. | MVP |
| FR-INV-14 | Stock count (stocktake): enter counted quantities, show variances, post adjustments. | P1 |
| FR-AGT-01 | Issue stock to an agent: products, quantities, date, issuing staff; agent confirms receipt on the mobile app. | MVP |
| FR-AGT-02 | Agent records sales against issued stock, with customer (optional), quantity, price, payment method and amount received. | MVP |
| FR-AGT-03 | Agent records returned stock (unsold or damaged) and the warehouse confirms it. | MVP |
| FR-AGT-04 | Agent records money remitted (cash handed over or transfer) and the Manager confirms receipt. | MVP |
| FR-AGT-05 | Agent account statement showing issued, sold, returned, remitted, stock in hand and balance owed; visible to the agent and the Manager. | MVP |
| FR-AGT-06 | Commission or fixed payment per agent, with rules (percentage, per unit, fixed) and a commission report. | P1 |
| FR-SAL-01 | Direct sales from the warehouse (walk-in or wholesale), cash or credit. | MVP |
| FR-SAL-02 | Customer credit: sales on credit create receivables; payments later reduce them; credit limit warning. | MVP |
| FR-SAL-03 | Price lists (retail, wholesale, agent price). | P1 |
| FR-COL-01 | Collections: every payment received is recorded with method, amount, payer, date and the receiving person. | MVP |
| FR-COL-02 | Outstanding balances report by customer and by agent with age of debt. | MVP |
| FR-DLY-01 | Daily report forms for staff and agents (sales summary, cash on hand, stock on hand, issues faced). | MVP |
| FR-DLY-02 | Daily report is prefilled from the day's recorded transactions; the user confirms and adds notes. | MVP |
| FR-DLY-03 | Owner sees which users have and have not submitted today's report. | MVP |
| FR-AST-01 | Asset register: asset name, category, purchase date, cost, location, custodian, condition, photos, serial number. | MVP |
| FR-AST-02 | Depreciation schedule (straight-line) posting monthly entries. | P1 |
| FR-AST-03 | Asset disposal or write-off with ledger entry. | P1 |
| FR-AST-04 | Maintenance log and reminders for equipment such as filtration and bottling machines. | P2 |

#### Cargo operations (scoped separately; P2)

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-CAR-01 | Cargo records support sea and air shipping on China-to-Liberia and China-to-Ghana routes. Define quotation, package/consignment data, shipment milestones, delivery evidence, pricing, customs responsibilities and accounting postings with the owner before implementing the operational module. | P2 |

### 2.6 Functional requirements: Dashboard, reports and notifications

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-DSH-01 | Owner dashboard: sales, money collected, outstanding balances, expenses, net result and stock for a chosen period. | MVP |
| FR-DSH-02 | Drill down from any dashboard figure to the underlying transactions. | MVP |
| FR-DSH-03 | Filters by date range, product, agent, customer, location and payment method. | MVP |
| FR-DSH-04 | Exceptions panel: stock variances, overdue balances, unsubmitted reports, large expenses, manual adjustments. | P1 |
| FR-DSH-05 | Data freshness indicator: the time of the latest server update, plus per agent and device the last sync time and the number of records waiting on the phone, so the owner knows what is not yet visible. | MVP |
| FR-DSH-06 | The dashboard refreshes automatically so new records appear without reloading the page (at least every few seconds for the latest activity feed); the owner can also refresh manually. | MVP |
| FR-RPT-01 | Profit and loss, balance sheet (basic), trial balance, general ledger, cash summary. | MVP |
| FR-RPT-02 | Operational reports: production summary, stock movement, agent reconciliation, sales by product/agent/customer, expenses by category. | MVP |
| FR-RPT-03 | Receivables ageing and payables ageing. | MVP / P1 |
| FR-RPT-04 | Export any report to PDF and Excel/CSV. | P1 |
| FR-RPT-05 | Scheduled reports sent to chosen email addresses. | P1 |
| FR-NOT-01 | In-app notifications for submitted reports, stock alerts, approvals needed and overdue balances. | MVP |
| FR-NOT-02 | Email notifications with per-user preferences. | MVP |
| FR-NOT-03 | WhatsApp customer contact and operational notifications use an approved WhatsApp Business provider, verified business number, recipient opt-in and approved templates; provider cost and message recipients are agreed first. | P1 |
| FR-NOT-04 | Push notifications to the mobile apps. | P1 |
| FR-DSH-07 | Dashboard analytics use persisted operational and ledger data, enforce company and role scope, display period/currency/freshness context, and drill down to source records; never substitute sample figures for live results. | MVP |
| FR-WEB-01 | A public, responsive page primarily explains Sweet Life Mineral Water and the bookkeeping platform; it may include brief Group/Cargo context and owner-confirmed Cargo routes, with search metadata and no unverified contact details or service guarantees. | MVP |
| FR-EXP-03 | Authorized administrators can export permitted reports and company data as CSV, XLSX and UTF-8 text; exports are bounded or resumable for large data sets, company-scoped, and recorded in the audit log. | P1 |
| FR-ERR-01 | User-facing errors explain the next safe action and include a request reference where relevant; internal details and secrets are never exposed. Map server field errors to the form, preserve unsent values, and provide clear loading, empty, retry, queued, sync and offline states. | MVP |
| FR-FDB-01 | Signed-in users can submit categorized product feedback with a concise description and optional request reference; submissions are rate-limited, access-controlled and must not contain credentials or tokens. | P1 |

### 2.7 Functional requirements: Mobile, offline and data tools

| ID | Requirement | Pri |
| --- | --- | --- |
| FR-OFF-01 | Mobile apps allow creating sales, collections, expenses, stock records and daily reports with no connection. | MVP |
| FR-OFF-02 | Records created offline are queued and sync automatically when connection returns; the user sees a clear sync status per record. | MVP |
| FR-OFF-03 | Conflicts are detected and resolved by rule (section 9.6); no record is silently lost. | MVP |
| FR-OFF-04 | Agents can see their own current stock and balance offline (last synced figure clearly time-stamped). | MVP |
| FR-OFF-05 | Receipt and photo uploads resume automatically after interruption. | MVP |
| FR-OFF-06 | The server acknowledges every synced record. The phone marks a record `synced` only after that acknowledgement and keeps it queued until then. | MVP |
| FR-OFF-07 | Each device reports its last successful sync time and how many records are still waiting. The dashboard shows both per user and device and highlights anyone who has not synced for a set number of hours. | MVP |
| FR-OFF-08 | Every record keeps the time it was created on the phone and the time the server received it; a large gap or a wrong phone clock is flagged to the Manager. | MVP |
| FR-OFF-09 | The app syncs automatically when opened, when the connection returns, and at regular intervals while open, and reminds the user when records are waiting. Submitting the daily report triggers a final sync first. | MVP |
| FR-OFF-10 | Syncing a record twice never creates a duplicate, and a failed sync never deletes the local record. | MVP |
| FR-OFF-11 | Whenever the app has a connection (for example in the morning on Wi-Fi), it pre-loads everything the user needs for the day: products, prices, customers, current stock and balance, and the exchange rate, so work continues with no signal. | MVP |
| FR-OFF-12 | Sync starts automatically the moment a connection is detected, with no button to press. Business records upload first; photos upload afterwards. | MVP |
| FR-OFF-13 | While online, the app keeps a live connection so changes made on the web (a new stock issue, a price or rate change) reach the phone within seconds. | MVP |
| FR-OFF-14 | Background sync where the phone's operating system allows it; the app never depends on it alone. | P1 |
| FR-OFF-15 | If the server rejects an uploaded record (for example, it fails validation or exceeds a credit limit), the phone shows it as "needs attention" with the reason, the Manager sees it too, and it is never silently dropped. | MVP |
| FR-OFF-16 | A phone only ever receives the data its user is allowed to see (for example, an agent receives only their own stock, customers and records). This is enforced on the server by the sync definitions, and deactivating a user stops their sync immediately. | MVP |
| FR-MOB-01 | Role-aware mobile home: agents see Sell, Collect, Return, My Stock, Daily Report; staff see Production, Stock, Expenses. | MVP |
| FR-MOB-02 | Mobile sale entry completed in no more than a few taps for a repeat product and customer. | MVP |
| FR-MOB-03 | Share a receipt (PDF/image) for a sale or payment from the phone. | P1 |
| FR-IMP-01 | Import opening balances, products, customers and stock from the client's Excel file with a preview and error report. | MVP |
| FR-IMP-02 | Export all company data on request (CSV/Excel). | P1 |
| FR-AUD-01 | Audit log for sign-ins, creates, edits, approvals, voids, stock adjustments and exports, showing user, time, device and before/after values. | MVP |
| FR-AUD-02 | Owner can search and filter the audit log. | MVP |
| FR-BAK-01 | Automatic daily backups of the database with restore procedure tested. | MVP |

### 2.8 Non-functional requirements

| ID | Requirement | Target |
| --- | --- | --- |
| NFR-01 | Mobile recording features work with no network. | 100% of MVP recording flows |
| NFR-02 | Dashboard loads for a month of data. | under 3 s typical |
| NFR-03 | Mobile screen response to a tap (local action). | under 300 ms typical |
| NFR-04 | Sync of a typical day's records on a weak connection. | completes without user action; resumes after drops |
| NFR-05 | Ledger integrity: debits equal credits for every posted entry; totals reconcile to sub-ledgers. | enforced by database constraints and tests |
| NFR-06 | Security: encrypted transport, encrypted backups, hashed passwords, role checks on every API route. | see document 09 |
| NFR-07 | Availability of cloud services. | target set with hosting provider **(Confirm)** |
| NFR-08 | Accessibility: keyboard reachable web UI, WCAG AA contrast, scalable text, clear on small phone screens. | AA |
| NFR-09 | Localisation-ready strings; English first; room for Chinese UI for the owner **(Confirm)**. | i18n from day one |
| NFR-10 | Frontend and backend are modular and typed; behaviour tested at the owning boundary. | no monolithic feature file |
| NFR-11 | Data retention and export: company data can be exported; account deletion process defined. | documented |
| NFR-12 | Mobile install size and battery use tracked per release. | budgets set in document 10 |
| NFR-13 | Time from a phone getting a usable connection to the owner seeing its records on the dashboard. | seconds for a typical sale (target, tested on real Liberian networks, not a guarantee) |
| NFR-14 | The mobile app runs smoothly on low-cost Android phones (a reference low-end test device is agreed with the client) and keeps download and update sizes small to limit mobile-data cost. | tested on the reference device before each release |
| NFR-15 | Public pages provide route-specific titles and descriptions, canonical and social metadata, semantic content and a sitemap; assets stay self-hosted and private workspace/auth routes are not indexed. | verified in generated production HTML |
| NFR-16 | Loading, error, empty and retry states are consistent and accessible; asynchronous work never blocks navigation without visible feedback. | keyboard and small-screen checks |
| NFR-17 | Finance forms remain usable on narrow phones and at large text sizes without clipped fields or unreachable actions. | test at 320 logical pixels and 200% text scaling on iOS and Android |

These are engineering targets to validate by testing, not measured guarantees.

### 2.9 Acceptance criteria for the MVP

1. An agent can be issued stock, record sales (cash and credit), record a return and a remittance, and see a correct statement, all from a phone with the network switched off and then synced.
2. The owner's dashboard totals for a period equal the sum of underlying transactions and the ledger.
3. Every sale, collection, expense, production record, stock issue and return posts balanced ledger entries automatically (document 03).
4. A manager cannot edit a posted entry; a correction creates a linked reversing entry.
5. Profit and loss and balance sheet for a test month match a hand-calculated reference dataset.
6. Role tests pass: an agent cannot see another agent's stock or any company-wide financial report.
7. The client's Excel data imports with a preview and an error report for rejected rows.
8. A user who is offline for a full working day syncs without duplicates or lost records.
9. Daily backup is created and a restore to a clean environment is demonstrated.
10. Audit log shows who made each change, with device and before/after values.
11. A sale priced in USD and paid in LRD (and the reverse) records the correct currency, rate and base-currency amounts; the dashboard totals match in USD, LRD and both views.
12. After a device is offline for a full working day and then syncs, the dashboard shows each record exactly once, with the device's last-sync time updated and zero records waiting.
13. A funds request can be approved/rejected, separately disbursed, expensed with a receipt, and reconciled with any unused return; retries create no duplicates and each posted journal balances.
14. Finance forms pass required-field, invalid-amount, server-validation, permission, retry, offline/reconnect, narrow-screen and large-text tests; users can identify whether each record is saved locally, waiting to sync, accepted or needs attention.

---

## 03. Accounting Model and Posting Rules

### 3.1 Principles

- Every financial event is stored as a **journal entry** with two or more lines whose debits equal credits.
- Operational records (a sale, a stock issue, an expense) are the *source documents*. Each source document stores the id of the journal entry it created.
- Posting happens on the server when a record is approved or synced, using the rules below. The mobile app never writes ledger lines directly.
- Stock is tracked in **quantities** by movement. Stock **value** is added when costing is enabled (P1, average cost by default **(Assumption)**).
- Corrections use reversing entries (D6).

### 3.2 Starter chart of accounts (editable)

| Code | Account | Type |
| --- | --- | --- |
| 1000 | Cash on hand | Asset |
| 1010 | Bank accounts | Asset |
| 1020 | Mobile-money wallets | Asset |
| 1100 | Accounts receivable: customers | Asset |
| 1110 | Agent receivables (goods sold, money not yet remitted) | Asset |
| 1200 | Inventory: finished goods (warehouse) | Asset |
| 1210 | Inventory: stock held by agents | Asset |
| 1220 | Inventory: raw materials and packaging | Asset |
| 1500 | Equipment and machinery | Asset |
| 1510 | Vehicles | Asset |
| 1590 | Accumulated depreciation | Contra-asset |
| 2000 | Accounts payable: suppliers | Liability |
| 2100 | Customer deposits / prepayments | Liability |
| 2200 | Tax payable | Liability |
| 3000 | Owner's equity / capital | Equity |
| 3100 | Retained earnings | Equity |
| 4000 | Sales: mineral water | Income |
| 4100 | Other income | Income |
| 4900 | Sales returns and discounts | Contra-income |
| 4950 | Foreign exchange gain or loss | Income / Expense |
| 5000 | Cost of goods sold | Expense |
| 5100 | Production wastage and damaged stock | Expense |
| 6000 | Salaries and wages | Expense |
| 6010 | Agent commissions | Expense |
| 6100 | Fuel and transport | Expense |
| 6200 | Electricity and utilities | Expense |
| 6300 | Rent | Expense |
| 6400 | Repairs and maintenance | Expense |
| 6500 | Depreciation | Expense |
| 6900 | Other operating expenses | Expense |

*(Assumption)* This is a starting point. The Accountant finalises it with the client's Excel file and current categories.

### 3.3 Posting rules

| Event | Debit | Credit |
| --- | --- | --- |
| Production approved (with costing) | 1200 Inventory: finished goods | 1220 Raw materials / production cost clearing |
| Production approved (quantity only, no costing) | no ledger entry; stock quantity increases | |
| Stock issued to agent | 1210 Inventory: stock held by agents | 1200 Inventory: finished goods |
| Agent sale, cash received | 1000 Cash (or 1020 wallet) | 4000 Sales |
| Agent sale, credit to customer | 1100 Accounts receivable | 4000 Sales |
| Agent sale, money to be remitted later | 1110 Agent receivables | 4000 Sales |
| Cost of goods for a sale (with costing) | 5000 COGS | 1210 or 1200 Inventory |
| Agent returns stock (good condition) | 1200 Inventory: finished goods | 1210 Inventory: stock held by agents |
| Agent returns stock (damaged) | 5100 Wastage and damaged stock | 1210 Inventory: stock held by agents |
| Agent remits money | 1000 Cash / 1010 Bank / 1020 Wallet | 1110 Agent receivables |
| Customer pays an invoice or balance | 1000 / 1010 / 1020 | 1100 Accounts receivable |
| Direct warehouse sale, cash | 1000 Cash (or bank/wallet) | 4000 Sales |
| Direct warehouse sale, credit | 1100 Accounts receivable | 4000 Sales |
| Sales return from customer | 4900 Sales returns | 1100 / cash; stock back into 1200 |
| Expense paid | expense account (6xxx) | 1000 / 1010 / 1020 |
| Expense recorded, paid later (bill) | expense account | 2000 Accounts payable |
| Supplier bill paid | 2000 Accounts payable | 1000 / 1010 |
| Stock write-off or count shortage | 5100 Wastage and damaged stock | 1200 Inventory |
| Agent commission earned | 6010 Agent commissions | 2000 Payable (or 1110 if netted from remittance) |
| Monthly depreciation | 6500 Depreciation | 1590 Accumulated depreciation |
| Transfer between payment accounts (same currency) | destination account | source account |
| Conversion between USD and LRD accounts | receiving account (at the rate used) | sending account; any difference to 4950 Foreign exchange gain or loss |
| Invoice or balance settled at a different rate than booked | cash / bank / wallet at the rate received | 1100 / 1110 at the booked rate; difference to 4950 |

### 3.4 Agent reconciliation formulas

For an agent over any period:

- **Stock in hand** = issued − sold − returned − written off.
- **Value sold** = sum of quantity × selling price for confirmed sales.
- **Expected remittance** = value sold on cash/agent-remit terms − commission netted − credit sales owed by customers (tracked separately).
- **Agent balance owed** = expected remittance − remittances confirmed.
- **Variance** = counted stock in hand − calculated stock in hand (shown to the Manager after a stock count).

Every figure on the agent statement shall be traceable to individual records (FR-AGT-05, FR-DSH-02).

### 3.5 Controls

- Approval states: `draft`, `submitted`, `approved`, `rejected`, `posted`, `reversed`.
- Agent-entered sales post when submitted but are flagged *unconfirmed* until a Manager approves, so the owner can see what is pending.
- Stock adjustments, voids, back-dated entries and entries above a threshold require approval (thresholds configurable).
- A locked period rejects any entry dated inside it (FR-JRN-04).

### 3.6 Currency handling (USD and LRD)

- Each ledger line stores the **transaction currency amount**, the **rate**, and the **base-currency amount**. Entries must balance in the base currency.
- Customer and agent balances are tracked in the currency the sale was made in, so a USD debt stays a USD debt until it is paid.
- Payment accounts have one currency each. Paying a USD balance with LRD cash records the LRD received, the rate used, and the USD amount settled.
- If the rate at payment differs from the rate at sale, the difference is posted to 4950 Foreign exchange gain or loss (P1).
- Stock quantities are never currency-dependent; only the value of sales, costs and balances is.
- Rates are stored with their effective date and who entered them; changing a past rate does not change posted entries.
- Example (symbolic): a sale of USD 20 paid in LRD when 1 USD = R LRD records an LRD receipt of 20 × R, a USD sale of 20, and the rate R on the line.

---

## 04. System Architecture

### 4.1 Runtime environments

| Environment | Components | Responsibility |
| --- | --- | --- |
| Mobile (iPhone and Android) | Flutter app, PowerSync Flutter SDK with an on-device SQLite store, upload queue, secure token storage | Recording for staff and agents, including with no signal |
| Web dashboard (browser-based) | SvelteKit + TypeScript + Tailwind CSS, built to static assets and embedded in the Go server | Owner and manager control, reports, setup, accountant work |
| Cloud API | Go REST API in the same process and deployment as the web assets | Authentication, business rules, ledger posting, accepting phone uploads, issuing sync tokens, serving the public key set, running scheduled job routes |
| Database | Managed PostgreSQL with logical replication enabled (Supabase or Neon, decided in the spike) | The only server-side database and the single source of truth |
| Sync service | PowerSync Cloud (self-hosted Open Edition only if the spike requires it) | Streams each phone's permitted data from PostgreSQL to its on-device store, in near real time |
| Object storage | Encrypted S3-compatible store, accessed with signed URLs | Receipts, photos, report exports, backup dumps |
| Scheduled jobs | A host scheduler or GitHub Actions calling protected job routes | Notifications, scheduled reports, depreciation runs, stock-level verification, backups |
| Messaging | Email provider; WhatsApp provider (P1); push service (P1) | Notifications |

### 4.2 Component diagram

```
 Flutter app (iPhone / Android)         Web dashboard (SvelteKit, in a browser)
 [SQLite store + upload queue]          served by Go, one custom domain
     |                 ^                                |
     | uploads         | downloads (live,               | requests
     | (HTTPS)         | own data only)                 | (HTTPS / REST)
     v                 |                                v
 +-------------------------------+    +---------------------+
 | Cloud API (Go REST service)   |    | PowerSync Cloud     |
 | Go API process                |    | (sync service)      |
 | - auth, roles, rules          |    +----------+----------+
 | - ledger posting              |               ^
 | - POST /sync/upload (planned) |               | reads changes
 | - GET /sync/token + JWKS      |               | (logical replication,
 | - protected job routes        |               |  direct connection)
 +---------------+---------------+               |
                 | pooled connection             |
                 +--------------+----------------+
                                v
                  PostgreSQL (books + operations)
                                |
                 +--------------+---------------+
                 |                              |
          Object storage                 Scheduled jobs
          (receipts, PDFs,               Host scheduler -> API job routes
           backup dumps)                 GitHub Actions -> backup dumps
```

### 4.3 Key architecture rules

- **A-01:** All business rules live on the server. Mobile and web only collect input and display results.
- **A-02:** The posting engine is the only code that writes ledger lines. It runs inside a database transaction together with the source document.
- **A-03:** Mobile apps write to the local store first, then sync. A failed or slow network never blocks recording.
- **A-04:** Every write endpoint accepts an **idempotency key**, so a retried upload never creates a duplicate.
- **A-05:** The API is versioned (`/api/v1`). Breaking changes require a new version so old mobile builds keep working.
- **A-06:** Every company is isolated: all queries are scoped by `company_id` and permission-checked.
- **A-07:** Secrets (provider keys, signing keys) exist only on the server or in a secret store, never in the apps.
- **A-08:** Web and mobile share generated API types from one OpenAPI file, so clients cannot drift from the server.
- **A-09:** Reports read from the ledger and sub-ledgers; they never recompute financial totals with separate logic.
- **A-10:** Frontend features are split by responsibility; shared components and design tokens come from one UI package.
- **A-11:** Phones download data only through the sync service, never by querying PostgreSQL. The sync definitions (Sync Streams) decide which rows each user receives and are treated as part of the authorization model: they are version-controlled, reviewed and tested like code.
- **A-12:** Phones upload changes only through the Cloud API. The sync service never writes to PostgreSQL, so every change passes through validation, permissions, the posting engine and the audit log.
- **A-13:** The web dashboard uses the Cloud API only; it does not connect to the sync service.
- **A-14:** The Go service is a single long-running HTTP process with graceful shutdown, bounded request timeouts, pooled database access and explicit health/readiness endpoints. Long reports, exports and notifications run as resumable jobs rather than blocking user requests.
- **A-15:** The PostgreSQL host must allow logical replication, and the database must never be reachable by phones or browsers except through the API. Any auto-generated database API the host provides (for example Supabase's Data API) is disabled, or every table has row-level security enabled with no public policy.
- **A-16:** Photos and large files go directly between the device or browser and object storage using short-lived signed URLs, never through an API function.
- **A-17:** Nothing the web dashboard loads comes from a third-party CDN (fonts, scripts, icons, analytics); everything is served from our own domain so access from mainland China depends on as few outside services as possible.

### 4.4 Suggested repository layout (monorepo) **(Assumption)**

```
.
├── cmd/api/              # Vercel Go runtime entrypoint
├── apps/
│   ├── web/              # SvelteKit + TypeScript + Tailwind static frontend
│   └── api/              # Go API and the single production server
│       ├── cmd/api/       # Local API server entrypoint
│       ├── server/        # Shared server startup for both entrypoints
│       └── internal/
│           ├── httpapi/  auth/  company/  contacts/  catalog/
│           ├── inventory/  production/  agents/  sales/
│           ├── payments/  expenses/  assets/
│           ├── ledger/  posting/  reports/  sync/
│           └── website/  # embeds the built web assets
├── packages/
│   ├── api-contract/     # OpenAPI file and validation schemas (source of truth for the API contract)
│   ├── api-client/       # Clients generated from OpenAPI (TypeScript for web, Dart for mobile)
│   ├── domain/           # Money helpers, enums, posting-rule tables (TypeScript, used by API and web)
│   └── ui-tokens/        # tokens.json (source of truth), brand assets (logo), generated web CSS and Flutter theme
├── db/
│   └── migrations/       # Versioned SQL migrations
├── infra/                # PowerSync config and Sync Streams, host and backup configuration
├── Docs/                 # This documentation pack
└── tools/                # Import scripts, seed data, CI helpers
```

### 4.5 Mobile architecture

- **On-device offline store:** a small embedded store on the phone (SQLite is the standard choice because PostgreSQL cannot run on a phone) holding only the data the user may see (their products, customers, stock, recent records). It is a cache and queue, not a second system of record: PostgreSQL stays the single database, and the phone never connects to it directly.
- **Confirmed:** the client wants offline recording, so the offline store and sync engine are part of the MVP.
- **Sync queue:** each local change is stored as a queued operation with a client-generated UUID and idempotency key.
- **Sync engine:** a dedicated engine (PowerSync recommended, D16) keeps the on-device store up to date from PostgreSQL over a live connection and uploads the phone's queued changes through our API. If PowerSync is rejected after the spike (10.6), the custom cursor-based sync in 9.6 is used instead. The phone authenticates to PowerSync with a short-lived token issued by our API (`GET /sync/token`). Either way: retries with back-off, small batches, records before photos, and resumable photo uploads.
- **Status indicators:** every record shows `saved on phone`, `syncing`, `synced` or `needs attention`.
- **Secure storage:** refresh token in the device keychain (iOS Keychain, Android Keystore); optional biometric unlock.
- **Time zone:** the app records the device's UTC time plus the company's local time zone.

### 4.6 Web architecture

- **SvelteKit + TypeScript**, built as a client-rendered single-page app and emitted as static files for the Go service to embed. Every screen is behind sign-in, so server-side rendering is not required. Use Tailwind CSS, accessible headless components, a data-table library for large lists, **Apache ECharts** for the dashboard, and form validation aligned with the API's OpenAPI contract.
- **Everything is self-hosted on our domain** (fonts, icons, chart code, scripts) to keep the dashboard working from mainland China (A-17). Failed asset or API loads retry automatically with back-off.
- **Sign-in:** the API sets the refresh token as an `HttpOnly`, `Secure` cookie on the shared parent domain (for example `app.<domain>` and `api.<domain>`), with CSRF protection; the short-lived access token is kept in memory only.
- Routes per module (`/dashboard`, `/sales`, `/stock`, `/agents`, `/expenses`, `/reports`, `/accounting`, `/assets`, `/settings`).
- Server state fetched through the generated API client with caching and background refresh. **Live activity (FR-DSH-06):** the dashboard polls a lightweight `GET /dashboard/activity?since=` endpoint every few seconds or uses server-sent events.
- Print-ready layouts for invoices and reports; PDF generation on the server for consistent output (see 4.8).
- The web dashboard talks only to the Cloud API and never to PowerSync (A-13).

### 4.7 Hosting and operations (provider to confirm)

**Deployment shape**

The SvelteKit build is static output embedded into the Go API binary. One Go process serves the UI and `/api/v1` on one domain. The Vercel Go runtime is the selected initial test host; it is Beta. Set the Vercel project root to this repository, then use the root `vercel.json` build command and `cmd/api/main.go` entrypoint. Keep the current Vercel Git connection unchanged and deploy manually from the local checkout. Do not promote to production until the preview verifies database access, backups, domain/TLS, OAuth and reliable email outbox processing.

| Part | Where | Notes |
| --- | --- | --- |
| Web dashboard and API | One Go service and one custom domain | Static web assets embedded in the binary; REST routes under `/api/v1` |
| PostgreSQL | Managed host with logical replication: **Supabase** or **Neon**, decided after the database and sync spike | PostgreSQL remains the only server-side system of record |
| Sync service | **PowerSync Cloud** by default | Needs a publicly reachable JWKS URL from the Go API |
| Files | S3-compatible object storage, provider to confirm | Signed URLs, encrypted at rest |
| Scheduled jobs | Host scheduler or GitHub Actions calling protected API routes | Job routes reject calls without the secret |
| Monitoring | Go process logs and health checks, PowerSync metrics, database metrics and error tracking | Alert on sync lag, replication-slot growth and failed uploads |

**Go service operations**

- Build one versioned Go binary that contains the web assets. Run it under a process manager or container with a reverse proxy providing TLS; serve the UI and API under the same origin.
- Use separate development, staging and production configuration and secrets. Never commit environment files.
- The service has graceful shutdown, bounded request timeouts, health/readiness endpoints and a PostgreSQL connection pool. Long work runs as resumable jobs.
- Apply reviewed database migrations as a separate deployment step; rehearse them against staging before production.

**PostgreSQL host requirements**

- Version 14 or newer, point-in-time recovery and daily encrypted backups.
- **Logical replication:** `wal_level = logical`, a dedicated least-privilege replication role, and a `powersync` publication listing only tables that sync to phones (never `FOR ALL TABLES`, ledger or audit tables).
- **Neon note:** PowerSync's replication connection keeps a Neon compute running, so its compute may not scale to zero. Enabling logical replication on Neon can be irreversible and may restart compute. **Supabase note:** logical replication is available; keep our own authentication and disable or lock down any generated data API (A-15).
- Unconsumed replication slots hold back WAL and can fill disk; alert on slot lag and document recovery.

**PowerSync hosting (decision D20)**

- *PowerSync Cloud:* use the current free tier for the spike only if its published limits are sufficient; verify current pricing and limits before production approval.
- *Self-hosted Open Edition:* free software, but it requires a separately operated container and bucket-storage database. Choose it only if the spike rejects Cloud on cost or reachability and an appropriate host is available.
- Keep the sync service and PostgreSQL in the same region, and test sync latency from Liberia.

**Operations and costs**

- Keep database, sync and application secrets separate by environment. Backups include point-in-time recovery plus a nightly logical dump in separate object storage; rehearse restore before launch and quarterly (FR-BAK-01).
- Confirm the recurring cost of the selected host, database, PowerSync, object storage, email and messaging, domain, and Apple/Google developer accounts before launch.

### 4.8 Technology choices and alternatives

The client wants the best tools for this project and the team can work in any language. The hosting provider is not yet selected; each choice below is reviewed at the gates in D18.

| Layer | Recommended | Why it fits | Main alternative | Reconsider if |
| --- | --- | --- | --- | --- |
| Mobile | Flutter (Dart) | Most users are on Android, often budget phones; consistent look across Android versions; mature offline tooling; PowerSync Flutter SDK | Kotlin Multiplatform with Compose | Testing on the reference low-end phone shows problems |
| Web dashboard | **SvelteKit + TypeScript + Tailwind, static build embedded in Go** | Keeps the frontend modular while shipping with the API as one service and one domain; no production Node runtime | Vue 3 + Vite + Tailwind, as used by BibleStage | The spike shows SvelteKit's static output or routing does not fit the embedded Go host |
| API | **Go REST API** | Strong typed server-side domain layer; one Go process serves API and embedded web assets; OpenAPI supports generated TypeScript and Dart clients | Other Go HTTP routers | The team cannot operate the selected Go host or the one-binary deployment |
| Database | PostgreSQL 14+ | Transactions and constraints for a ledger; logical replication for PowerSync | none worth considering | n/a |
| Database host | **Supabase** or **Neon**, decided in the spike | Both support logical replication for PowerSync; documented setups exist | AWS RDS or Aurora, Google Cloud SQL, Azure | Cost, region or reachability from Liberia or China |
| Mobile sync | PowerSync Cloud | Postgres-to-SQLite sync with a Flutter SDK; per-user Sync Streams; no always-on service for us to run | ElectricSQL; self-hosted PowerSync; the custom sync in 9.6 | The spike fails, cost is too high, or Cloud is unreachable |
| Authentication | Built into the API (password hashing, two-factor, short-lived tokens) with a public key set so PowerSync can verify tokens | Full control; no extra service | Managed identity provider | Single sign-on or reduced security code becomes a priority |
| Files | S3-compatible object storage with signed URLs | Standard, portable storage; large files do not pass through the application server | Provider-managed object storage | Cost, reachability or security requirements |
| PDFs and exports | Generated by Go or prepared as resumable jobs | Runs with the API and avoids a separate serverless dependency | A dedicated document service | Layout or workload outgrows the in-process implementation |
| Scheduled jobs | Host scheduler or GitHub Actions calling protected job routes | No serverless cron dependency | A queue or workflow service | Job volume or recovery needs require a queue |
| Messaging | Email and WhatsApp behind a provider-neutral interface | Providers can change without code changes | Direct integration | n/a |
| Hosting | One Go process on an existing or client-approved Go-compatible host | Web and API ship together under one domain; no paid serverless platform required | Container or VM running the same Go binary | Host access, cost, reliability or network reachability fail the deployment spike |

**Considered and not chosen:** *Flutter for the web dashboard* (a large first download and weak fit for dense data tables); *Tauri 2* for mobile (desktop-first and a poor fit for an offline-heavy field app); *an online-only mobile app* (rejected because the client wants offline recording); *WebSockets for the live dashboard* (polling or server-sent events are sufficient for the first release).

### 4.9 PowerSync integration design

PowerSync is the sync engine for the mobile apps (D16, D20). This section is the single place that says how it fits together with the Go API and the single-domain deployment.

| Piece | Design |
| --- | --- |
| Phone | Flutter app with the PowerSync Flutter SDK. The SDK keeps a SQLite database on the device and a queue of local changes. The local schema is generated from the synced tables in 5.6. UI-only state (drafts, settings) lives in local-only tables that never sync. |
| Sign-in to PowerSync | The app's connector asks `GET /sync/token` for a short-lived token. The token's subject is the user id and it carries `company_id`, `role` and `device_id`. It is signed with a key held in the API's secret store. PowerSync verifies it against `GET /.well-known/jwks.json`, which must be publicly reachable from PowerSync Cloud. |
| Download | Sync Streams (kept in `infra/`, reviewed and tested like code) choose each user's rows from the token's claims. The role table in 5.6 defines what each role receives. Ledger and audit tables are neither in the publication nor in any stream. |
| Upload | The generic PowerSync connector upload route (`POST /sync/upload`) is planned, not live. The first finance slice replays each original company-scoped REST write with a stable idempotency key; PowerSync never writes to PostgreSQL directly (A-12). |
| Errors on upload | Finance REST writes return field-level API errors; retryable failures keep the outbox item and permanent failures remain visible as "needs attention". Generic `sync_rejections` handling for `POST /sync/upload` remains planned and requires an end-to-end spike before adoption (FR-OFF-15). |
| Ordering and duplicates | Finance receipt uploads complete before the expense POST references their IDs. Every business write carries an idempotency key, so a repeated request is harmless (FR-OFF-10). |
| Files and photos | Not synced through PowerSync. The phone uploads them to object storage with short-lived signed URLs, resuming after interruption (FR-OFF-05); the API verifies the attachment before the expense references it (FR-OFF-12). |
| Server-computed values | Read-only summaries such as `agent_balance_summary` replicate to the phone so stock in hand and balance owed work offline (FR-OFF-04). |
| Deactivating a user | The API stops issuing tokens and rejects uploads at once; the existing token expires within its short lifetime; the app wipes local data at its next contact (9.5). |
| Schema changes | Additive and backward compatible so old app builds keep working (A-05); Sync Streams and migrations ship together and are rehearsed on staging. |
| Replication hygiene | The `powersync` publication lists only synced tables; replication-slot lag and PowerSync lag raise alerts (4.7). |
| Device encryption | The on-device database must be encrypted at rest (9.5). Confirm the Flutter SDK's encryption option in the spike (check 8). |
| Web dashboard | Does not use PowerSync (A-13). It reads PostgreSQL through the API only. |
| Fallback | If the spike fails, the custom cursor-based sync in 9.6 replaces PowerSync, using the same upload endpoint. |

---

## 05. Database Design

### 5.1 Principles

- UUID primary keys (UUIDv7 preferred) on every table.
- Every business table has `company_id`, `created_at`, `updated_at`, `created_by`, and `deleted_at` (soft delete, only for non-posted data).
- Syncable tables also carry `version` (integer) and `device_id` of the last writer.
- Money columns are `BIGINT` minor units plus a `currency` code; exchange rates stored as decimals with the date and source.
- Ledger tables are **append-only**; database permissions and triggers prevent update or delete of posted lines.
- Migrations are versioned SQL files applied transactionally; a failed migration blocks deployment.

### 5.2 PostgreSQL schema (main areas)

| Area | Tables | Key columns |
| --- | --- | --- |
| Identity | `users`, `memberships`, `roles`, `permissions`, `sessions`, `devices` | email/phone, role per company, device id, last seen |
| Company | `companies`, `locations`, `settings`, `number_sequences`, `currencies`, `exchange_rates` | base currency, fiscal year start, time zone, rate and date |
| Contacts | `customers`, `suppliers`, `agents` | name, phone, credit limit, terms, opening balance |
| Catalogue | `products`, `product_prices`, `price_lists`, `units` | package size, unit, price, cost, active |
| Inventory | `stock_items`, `stock_movements`, `stock_counts`, `stock_count_lines` | item, location, quantity delta, movement type, source document |
| Production | `production_batches`, `production_lines`, `production_materials` | date, product, quantity, shift, status |
| Agents | `stock_issues`, `stock_issue_lines`, `agent_returns`, `agent_return_lines`, `remittances`, `commission_rules`, `commission_entries` | agent, product, quantity, status, confirmed_by |
| Sales | `sales`, `sale_lines`, `invoices`, `invoice_lines`, `credit_notes` | customer, agent, totals, status, due date |
| Payments | `payment_accounts`, `payments`, `payment_allocations`, `transfers` | method, amount, currency, account, applied-to |
| Expenses | `expenses`, `expense_lines`, `expense_approvals`, `bills`, `bill_lines` | category account, payee, responsible user |
| Assets | `assets`, `asset_categories`, `depreciation_runs`, `maintenance_logs` | cost, purchase date, custodian, status |
| Ledger | `accounts`, `journal_entries`, `journal_lines`, `period_locks` | entry date, source type and id, debit, credit, account |
| Reporting | `daily_reports`, `daily_report_items`, `report_schedules`, `report_snapshots` | user, date, submitted_at, summary json |
| Files | `attachments` | storage key, content hash, linked record |
| Operations | `audit_log`, `notifications`, `notification_prefs`, `sync_rejections`, `idempotency_keys`, `import_jobs` (and `sync_events` only if the custom sync fallback is used) | actor, action, before/after json, rejection reason |

### 5.3 Core constraints

- `journal_lines`: each line has exactly one of `debit` or `credit` greater than zero; a check at entry level ensures the sum of debits equals the sum of credits per `journal_entry`.
- `stock_movements`: quantity can be positive or negative by movement type; current stock is the sum of movements (cached in `stock_levels` and rebuilt by a job for verification).
- `payments` reference who received the money (`received_by`) and which source document they settle.
- `journal_entries.source_type` and `source_id` link back to the sale, expense, production batch, issue, return or remittance that created them.
- `period_locks` block inserts into `journal_entries` for locked dates.

### 5.4 Mobile on-device offline store

The cloud database is PostgreSQL only. The phone keeps a small embedded store purely so recording keeps working offline; everything in it syncs to PostgreSQL through the API (see 9.6). The client has confirmed that offline recording is required (D14).

- Mirrors the subset of tables above that the user may access, with an extra `sync_state` column (`local`, `queued`, `synced`, `conflict`).
- `sync_queue(id, entity, entity_id, op, payload, idempotency_key, attempts, last_error, created_at)`.
- `sync_cursor(entity, cursor)` per entity type.
- Photos stored in the app sandbox with an upload queue until confirmed by the server.

### 5.5 Indexing and performance

- Composite indexes on `(company_id, date)` for sales, expenses, payments and journal entries.
- Indexes on `(company_id, agent_id, date)` for agent statements.
- Materialised or incrementally maintained summaries for dashboard totals if live queries exceed NFR-02.

### 5.6 Data replicated to phones (PowerSync)

- Every synced table has a UUID `id` primary key and a `company_id`, and uses soft deletes (`deleted_at`) rather than hard deletes.
- Sync Streams, kept in `infra/`, decide who receives what:

| Role | Receives on the phone |
| --- | --- |
| Agent | Own profile; active products and prices; exchange rates; customers assigned to or created by the agent; own stock issues, returns, remittances, sales and payments; own agent balance summary; own daily reports; notifications for them |
| Warehouse / production staff | Products; stock levels for their location; stock issues and returns at their location; production batches for their location; expenses they created |
| Manager | Operational records needed for approvals and reviews (reports are fetched online through the API) |
| Owner | Normally uses the web dashboard; the mobile app shows summaries from the API |

- **Never replicated to phones:** ledger tables (`journal_entries`, `journal_lines`), the audit log, other users' personal data, other agents' records, and any financial data beyond what a role needs.
- **Read-only server-computed summaries** (for example `agent_balance_summary`) are replicated so an agent can see stock in hand and balance owed offline (FR-OFF-04).
- **`sync_rejections`:** the server writes a row when an uploaded record fails validation; it replicates back to the originating phone so the user sees "needs attention" and why (FR-OFF-15).
- **PostgreSQL requirements** for the sync service: logical replication, a publication named `powersync`, and a dedicated replication role (see 4.7).

---

## 06. API Reference (draft)

Routes are versioned under `/api/v1` and return JSON except for documented file exports. Authentication/account routes, initial group/company setup, company member administration, the starter chart of accounts and immutable balanced manual journals are implemented. Water production, stock, sales, collections, expenses and business reporting remain in progress and must not be presented as working features. Authentication uses short-lived access tokens and rotating refresh tokens in secure, HttpOnly cookies scoped to `/api/v1`, plus a readable CSRF cookie/header for authenticated writes. Invitation and password-reset tokens are stored as hashes in auth tables; their email action payloads are encrypted in the transactional outbox with AES-GCM. Business write routes must use idempotency keys; cursor-based pagination, ISO 8601 UTC timestamps and integer minor-unit money remain API requirements.

### 6.1 Authentication and companies

| Method and path | Purpose | Status |
| --- | --- | --- |
| `POST /auth/sessions`, `POST /auth/tokens`, `POST /auth/logout` | Password sign-in, rotating refresh and sign-out | Implemented |
| `GET /auth/session`, `GET /auth/sessions`, `DELETE /auth/sessions/{sessionID}` | Current session and device-session control | Implemented |
| `PATCH /auth/profile`, `PUT /auth/password` | Update the current user's name and password; password changes reauthenticate, revoke other sessions and enqueue a security notice | Implemented |
| `POST /auth/email-changes`, `POST /auth/email-changes/verify` | Reauthenticate, verify a one-time email-change link, notify the old address, and revoke sessions | Implemented when EKDSend and auth rate limiting are configured |
| `POST /auth/email-verifications`, `POST /auth/email-verifications/code`, `POST /auth/email-verifications/verify` | Verify the current email with a one-time link or six-digit code before using it as a Super Admin sign-in backup | Implemented when EKDSend and authentication keys are configured |
| `GET /auth/system/companies` | Cursor-paginated active company identities for Super Admin team administration only | Implemented |
| `GET /auth/system/business-setup`, `PUT /auth/system/business-setup` | Read or initialize the group and first Mineral Water company; the initiating Super Admin receives an explicit Owner membership | Implemented |
| `GET /auth/mfa`, `POST /auth/mfa/enrollments`, `POST /auth/mfa/enrollments/confirm`, `DELETE /auth/mfa` | Per-user MFA status and self-service enrollment, confirmation, recovery-code delivery and disablement; require recent authentication, authenticator possession and recovery-code validation | Implemented for web; Flutter settings remain |
| `PUT /auth/mfa/email-backup` | Enable or disable optional email backup codes, available by default for a verified Super Admin account that has MFA enabled when email delivery is configured | Implemented for web |
| `GET /auth/mfa/options`, `POST /auth/mfa/email-codes`, `POST /auth/mfa/email-codes/verify`, `POST /auth/mfa/challenges` | Verify MFA during sign-in with TOTP or a one-time recovery code; an eligible Super Admin can request an email backup code unless they turn it off | Implemented |
| `GET/POST /auth/google`, `GET /auth/google_oauth2/callback` | Google OIDC sign-in and invitation-bound account creation | Implemented when Google credentials are configured |
| `POST /auth/password-resets`, `POST /auth/password-resets/complete` | Request and complete a single-use email password reset | Implemented |
| `GET/POST /companies/{companyID}/members`, `GET/PATCH/DELETE /companies/{companyID}/members/{userID}` | Company owners and platform Super Admins can list/create/read/update/soft-deactivate memberships; Super Admins do not gain company business-data access. Direct creation hashes passwords and may require a change at first sign-in | Implemented |
| `PUT /companies/{companyID}/members/{userID}/password` | Company owners and platform Super Admins can reset a member password, optionally require a change at next sign-in, and revoke active sessions | Implemented |
| `GET/POST /companies/{companyID}/invitations`, `DELETE /companies/{companyID}/invitations/{invitationID}` | Company owners and platform Super Admins can list, send and revoke invitations; cursor-paginated and audited | Implemented |
| `GET /companies/{companyID}/accounts` | Read the company-scoped chart of accounts with search, type/status filters, stable cursor pagination (30, 50, 100 or 200 rows per page), filtered total count, and parent details | Implemented |
| `POST /companies/{companyID}/accounts`, `PUT /companies/{companyID}/accounts/{accountID}` | Accountant-managed chart entries and subaccounts; idempotent and audited; accounts are deactivated rather than deleted | Implemented |
| `POST /companies/{companyID}/accounts/bulk-status` | Atomically activate or deactivate up to 200 selected accounts, respecting account hierarchy and audit requirements | Implemented |
| `GET /companies/{companyID}/accounts/export?format=csv\|xlsx` | Export all filtered accounts (maximum 10,000 rows); a required business reason is recorded in the company audit log | Implemented |
| `GET /companies/{companyID}/journal-entries`, `POST /companies/{companyID}/journal-entries` | Read posted entries and create immutable, balanced general journals; writes are idempotent and audited | Implemented |
| `GET /companies/{companyID}/reports/trial-balance?asOf=` | Read company-scoped net debit and credit balances through a date; cursor-paginated with full-report totals | Implemented |
| `POST /auth/invitations/accept` | Accept an invitation | Implemented |
| `POST /auth/companies/{companyID}/invitations` | Legacy alias for the company invitation endpoint | Deprecated; retained for compatibility |
| `GET /me` | Current user, companies, roles, permissions | Planned |
| `GET/PUT /companies/{id}` | Company profile and settings | Planned |
| `GET/POST/PATCH /users` | Manage platform users and role assignments | Planned |
| `GET /devices`, `DELETE /devices/{id}` | Device list and remote sign-out | Superseded by session routes above |

Google Cloud Console authorized redirect URIs must match exactly:

- Production: `https://sweetlife.ekddigital.com/api/v1/auth/google_oauth2/callback`
- Local development: `http://localhost:5173/api/v1/auth/google_oauth2/callback`

Set `APP_BASE_URL` to the origin currently serving the application: `http://localhost:5173` for SvelteKit local development, or `https://sweetlife.ekddigital.com` in production. SvelteKit proxies local `/api` calls to the Go API on port 3001. The API uses this origin to select the matching callback and rejects callbacks on another origin. OAuth cookies use `SameSite=Lax` so Google's top-level callback can return OAuth state, while application session cookies remain `SameSite=Strict`.

### 6.2 Master data

| Method and path | Purpose |
| --- | --- |
| `CRUD /products`, `/price-lists` | Products and prices |
| `CRUD /customers`, `/suppliers`, `/agents` | Parties |
| `CRUD /payment-accounts` | Cash, bank, wallet accounts |
| `POST/PUT /accounts` | Create, edit, and deactivate chart accounts; posted history and active subaccounts are protected |
| `CRUD /locations` | Warehouses and locations |
| `GET/POST /exchange-rates` | USD and LRD rates with effective dates |

### 6.3 Operations

The funds-request and expense routes below are a planned implementation contract for the API owner; they are not live endpoints until handlers, migrations, authorization and tests are merged. A request/approval does not post money. Only a separate disbursement, approved expense, or recorded return changes the ledger.

| Method and path | Purpose |
| --- | --- |
| `POST /production-batches`, `POST /production-batches/{id}/approve` | Production records |
| `GET /stock/levels`, `GET /stock/movements` | Stock quantities and history |
| `POST /stock/adjustments`, `POST /stock/counts` | Adjustments and counts |
| `POST /stock-issues`, `POST /stock-issues/{id}/confirm` | Issue to agent and agent confirmation |
| `POST /sales`, `GET /sales` | Record and list sales |
| `POST /agent-returns`, `POST /agent-returns/{id}/confirm` | Agent returns |
| `POST /remittances`, `POST /remittances/{id}/confirm` | Agent remittances |
| `GET /agents/{id}/statement?from=&to=` | Agent reconciliation statement |
| `POST /payments`, `POST /transfers` | Money received, paid, moved |
| `GET/POST /companies/{companyID}/fund-requests` | List permitted requests or submit a staff funds request; list visibility is scoped to the caller's role |
| `GET /companies/{companyID}/fund-requests/{requestID}` | Read an authorized request with decision, disbursement and reconciliation totals |
| `POST /companies/{companyID}/fund-requests/{requestID}/approval` | Owner/Manager approve or reject; rejection requires a reason and self-approval is forbidden |
| `POST /companies/{companyID}/fund-requests/{requestID}/disbursements` | Record a separate advance payout from a company payment account and post its balanced journal |
| `POST /companies/{companyID}/fund-requests/{requestID}/reconciliation` | Record returned unused funds and close only when approved expenses plus returns equal disbursements |
| `GET/POST /companies/{companyID}/expenses` | List authorized expenses or submit an actual direct expense / expense against an advance |
| `GET /companies/{companyID}/expenses/{expenseID}` | Read an authorized expense and its approval, receipt and journal status |
| `POST /companies/{companyID}/expenses/{expenseID}/approval` | Owner/Manager approve or reject; approved expenses post balanced journals |
| `GET /companies/{companyID}/payment-accounts` | List eligible active cash, bank and mobile-money ledger accounts for permitted finance actions |
| `POST /companies/{companyID}/attachments/upload-intents`, `POST /companies/{companyID}/attachments/{attachmentID}/complete` | Create and verify a receipt upload using a short-lived signed storage URL |
| `GET /companies/{companyID}/attachments/{attachmentID}/download` | Get a short-lived download URL after parent-expense authorization |
| `CRUD /assets`, `POST /assets/{id}/dispose` | Asset register |
| `POST /daily-reports`, `GET /daily-reports?date=` | Daily reports |

This initial finance handoff covers funds requests and expense capture only. Income, sales, collections and daily-report workflows remain separate planned slices; no route listed here is live until its API handlers, migrations, authorization and tests are implemented.

### 6.4 Accounting and reports

| Method and path | Purpose |
| --- | --- |
| `POST /companies/{companyID}/journal-entries` | Immutable manual entries with base-currency balancing, explicit USD/LRD exchange rates, audit records, and idempotent posting (implemented) |
| `POST /companies/{companyID}/journal-entries/{id}/reversals` | Reverse a posted entry once without editing its original lines; idempotent and audited |
| `GET /companies/{companyID}/reports/trial-balance?asOf=` | Net account balances through the selected date, with company base-currency totals and cursor pagination (implemented) |
| `CRUD /invoices`, `POST /invoices/{id}/send` | Invoices (P1 for full feature set) |
| `POST /period-locks` | Lock or unlock a period |
| `GET /reports/{name}?from=&to=&filters=` | Other reports: profit and loss, balance sheet, general ledger, ageing and operational reports (planned) |
| `POST /reports/{name}/export` | PDF or Excel export job |
| `GET /dashboard/summary?from=&to=` | Owner dashboard figures |

### 6.5 Sync, files, imports, audit

| Method and path | Purpose |
| --- | --- |
| `POST /sync/upload` | Planned general sync endpoint; not implemented and not used by the initial funds/expense workflow, which replays its original company-scoped REST writes with idempotency keys. |
| `GET /sync/token` | Issue a short-lived token that lets the phone connect to the PowerSync service |
| `GET /.well-known/jwks.json` | Public keys the PowerSync service uses to verify those tokens |
| `POST /sync/push`, `POST /sync/pull` | Used only if the custom sync fallback (9.6) replaces PowerSync |
| `POST /companies/{companyID}/attachments/upload-intents`, `POST /companies/{companyID}/attachments/{attachmentID}/complete` | Start and confirm a resumable receipt/photo upload; signed storage URLs, never database access |
| `POST /imports`, `GET /imports/{id}` | Excel/CSV import with preview and errors |
| `GET /audit-log` | Searchable audit entries |
| `GET/PUT /notification-preferences` | Per-user notification settings |
| `GET /dashboard/activity?since=` | Latest activity feed for the dashboard to poll every few seconds (FR-DSH-06) |
| `POST /internal/jobs/{name}` | Scheduled jobs (notifications, scheduled reports, depreciation, stock verification) called by the configured host scheduler; rejected without the job secret; each run is short and resumable (A-14) |

### 6.6 Standards

- 401 for unauthenticated, 403 for authenticated but not permitted, 409 for conflicts, 422 for validation errors with field-level messages.
- Rate limiting with limits returned in headers.
- Every response includes a request id to help support trace a problem.
- The OpenAPI file is the contract; clients are generated from it (A-08).
- Company-owned resources are nested under `/api/v1/companies/{companyId}/...`; the server derives and checks membership from the authenticated user.
- Collection routes use validated cursor pagination (`limit` defaults to 50 and is capped at 100) and stable ordering with a unique tie-breaker. Responses include `items` and `page.nextCursor`; never return unbounded lists or use offset pagination for changing business data.
- Create resources with `POST`, read with `GET`, partially update with `PATCH`, and use `DELETE` only for permitted soft-deactivation. Posted accounting records are corrected with reversal resources, not updates or deletion.
- Business writes accept an idempotency key. Errors use `application/problem+json` with a request ID; validation failures identify fields without exposing secrets.

---

## 07. UI/UX Design System

### 7.1 Design goals

Clear, calm and fast. The product must feel as professional as a mainstream accounting app, but the daily screens must be as simple as a messaging app, because agents may be using a low-cost phone in bright sunlight, standing, with a weak signal.

- The **owner** wants answers at a glance, then detail on demand.
- The **agent** wants to finish a sale in a few taps and never wonder whether it was saved.
- The **accountant** wants dense, keyboard-friendly tables and full journals.

### 7.2 Principles

1. **Say what is saved:** every screen shows whether data is on the phone, syncing or safely on the server.
2. **Plain language first:** use "Money received" and "Stock in hand" in the daily screens; show ledger terms (debit, credit) only in accounting views.
3. **Few taps for frequent work:** repeat customer and product defaults; big touch targets; numeric keypads for amounts.
4. **Progressive disclosure:** simple by default, advanced options behind clear panels.
5. **Never lose work:** forms autosave drafts; leaving a screen never discards input silently.
6. **Warn before irreversible actions:** voids, adjustments and period locks need a confirm step with a reason.
7. **Colour is never the only signal:** status also uses text and icons.
8. **Light and dark themes** are both designed, not just inverted.

### 7.3 Brand identity and colour system

This section is the source for every colour and logo decision in the web dashboard, the mobile apps, printed documents and emails. Developers use the tokens below and never raw hex values in screens.

#### 7.3.1 The group logo

The logo is the identity of **Sweet Life Group of Companies** (**Confirm the exact legal wording, "Companies" or "Company"**), the parent of Sweet Life Mineral Water and Sweet Life Cargo. A water drop with a green leaf stands for the water business, and the globe, container ship and aircraft stand for cargo. The blue waves join them.

- **File:** `sweet-life-group-logo.png`, 1536 × 1024 pixels, transparent background. It lives at `packages/ui-tokens/assets/logo/` and is the only logo file the build uses until the vector files below are supplied.
- **Where it appears:** sign-in screen (large), top of the web sidebar, mobile splash and sign-in, headers of reports, invoices, receipts and agent statements, and the header of every email.
- **Surfaces:** place the logo on white or `--sl-ice`. The ship hull is dark navy, so on dark surfaces and on the navigation bar place the logo on a white rounded tile, never directly on the dark colour.
- **Clear space:** keep a margin of at least 10% of the logo's width on every side.
- **Minimum size:** 120 px wide on screen and 30 mm wide in print. Below that, use the simple mark (drop and leaf), once supplied.
- **Never:** recolour, stretch, rotate, add shadows or outlines, or place it over photographs or busy backgrounds.
- **Per-company marks:** until separate marks exist, Sweet Life Mineral Water and Sweet Life Cargo use the group logo with the company name written in text beside it **(Confirm)**.
- **Files to request from the client or designer:** vector logo (SVG or PDF), a one-colour navy version and a white version, a square simple mark (drop and leaf), favicon at 32, 192 and 512 pixels, an iOS app icon at 1024 pixels, an Android adaptive-icon foreground, and a one-colour version for thermal receipt printers.

#### 7.3.2 Brand palette

These nine colours come from the logo. Eight were sampled from the logo file by pixel analysis; `--sl-leaf-deep` is a darker green derived from the leaf so green text stays readable. The designer should confirm the exact brand values from the source files **(Confirm)**.

| Token | Hex | Where it appears in the logo | Used for |
| --- | --- | --- | --- |
| `--sl-navy` | `#03246A` | Ship hull, deepest waves | Navigation bar, headings, dark surfaces, print headers |
| `--sl-royal` | `#0142A5` | Globe shading, containers | Hover and pressed states, strong emphasis, focus ring on light |
| `--sl-blue` | `#085DC2` | Main blue of the globe and plane | Primary buttons, links, active items |
| `--sl-water` | `#1084CA` | Water drop | Mineral Water accent, secondary fills, charts |
| `--sl-sky` | `#1CBCEA` | Highlights and wave | Highlights, focus ring on dark, charts (never as text on white) |
| `--sl-mist` | `#BEE0EE` | Pale blue glow | Soft borders, disabled fills, badge backgrounds |
| `--sl-ice` | `#F3FAFD` | Globe glow | Page background, table headers |
| `--sl-leaf` | `#28A906` | Leaf, green containers | Brand green for decoration, Group accent, positive highlights (not for small text) |
| `--sl-leaf-deep` | `#1E7A0C` | Derived from the leaf (darker) | Text-safe green: success text, confirmed states |

**Colours that must not carry small text.** The logo's lighter colours are too pale for text on white. Use them for fills, charts, icons and decoration only.

| Pair (do not use for small text) | Contrast | Rule |
| --- | --- | --- |
| Sky `#1CBCEA` on white | 2.2 : 1 | Fills, charts, icons and decoration only. No small text on it or in it. |
| White on sky `#1CBCEA` | 2.2 : 1 | Fills, charts, icons and decoration only. No small text on it or in it. |
| Leaf `#28A906` on white | 3.1 : 1 | Fills, charts, icons and decoration only. No small text on it or in it. |
| White on leaf `#28A906` | 3.1 : 1 | Fills, charts, icons and decoration only. No small text on it or in it. |
| White on water `#1084CA` | 4.1 : 1 | Fills, charts, icons and decoration only. No small text on it or in it. |
| Navy on water `#1084CA` | 3.5 : 1 | Fills, charts, icons and decoration only. No small text on it or in it. |

#### 7.3.3 Semantic tokens (light and dark themes)

Screens use these tokens, not the brand colours directly. The brand colours feed the tokens; the tokens carry meaning. Both themes are designed, not inverted.

| Token | Light | Dark | Used for |
| --- | --- | --- | --- |
| `--bg` | `#F3FAFD` | `#061633` | Page background |
| `--surface` | `#FFFFFF` | `#0C2148` | Cards, forms, tables, sheets |
| `--surface-tint` | `#E6EFFB` | `#12306A` | Selected rows, table headers, info panels |
| `--border` | `#D3E3EE` | `#1F3A6B` | Dividers and card edges (decorative) |
| `--border-input` | `#6B7F99` | `#6F8AB0` | Borders of inputs and controls |
| `--text` | `#0B1B33` | `#EAF2FB` | Body text |
| `--text-muted` | `#4A5F78` | `#9DB4D0` | Secondary text, captions, placeholders |
| `--primary` | `#085DC2` | `#5AA9FF` | Primary buttons, active controls |
| `--primary-hover` | `#0142A5` | `#8CC4FF` | Primary hover |
| `--primary-pressed` | `#03246A` | `#B5D8FF` | Primary pressed |
| `--on-primary` | `#FFFFFF` | `#061633` | Text and icons on primary buttons |
| `--link` | `#085DC2` | `#5AA9FF` | Links |
| `--focus-ring` | `#0142A5` | `#1CBCEA` | Keyboard focus outline (2 px, with 2 px offset) |
| `--nav-bg` | `#03246A` | `#040E24` | Web sidebar and mobile app bar |
| `--nav-text` | `#EAF2FB` | `#EAF2FB` | Text and icons on the navigation bar |
| `--nav-active-bg` | `#0142A5` | `#12306A` | Selected navigation item |
| `--nav-indicator` | `#1CBCEA` | `#1CBCEA` | Thin bar beside the selected navigation item |
| `--success` | `#1E7A0C` | `#5BD66B` | Paid, confirmed, in stock, synced |
| `--success-bg` | `#E8F6E4` | `#0F3A22` | Background for success badges and banners |
| `--warning` | `#B45309` | `#F5A524` | Pending, low stock, needs approval, saved on phone |
| `--warning-bg` | `#FDF1E0` | `#4A3510` | Background for warning badges and banners |
| `--danger` | `#B3261E` | `#FF6B6B` | Overdue, rejected, variance, negative amounts, destructive actions, needs attention |
| `--danger-bg` | `#FBE9E7` | `#4D1B1B` | Background for danger badges and banners |
| `--info` | `#0142A5` | `#5AA9FF` | Information, syncing, sent |
| `--info-bg` | `#E6EFFB` | `#12306A` | Background for info badges and banners |

Colour is never the only signal: every status also has a text label and an icon.

#### 7.3.4 Company accents

Each company in the group gets an accent so people can see at a glance which business they are looking at. The accent is applied only to: the company switcher chip, a 4 px band at the top of reports, invoices and agent statements, the company header on the group dashboard, and the company's series in group charts. It is **never** used for buttons, links or status colours, so those mean the same thing everywhere. The accent is not a text colour; labels sit on the tint background in `--text` or `--sl-navy`.

| Level | Accent `--company-accent` | Second colour | Tint background | Why |
| --- | --- | --- | --- | --- |
| Sweet Life Group of Companies (group view) | Royal `#0142A5` | Leaf `#28A906` | `#E6EFFB` | The whole logo: blue with the green leaf |
| Sweet Life Mineral Water | Water `#1084CA` | Sky `#1CBCEA` | `#E3F2FB` | The water drop in the logo |
| Sweet Life Cargo | Navy `#03246A` | Sky `#1CBCEA` | `#E6EAF5` | The ship hull in the logo |

The accent is chosen from the company's setting (FR-ORG-06). The build sets `data-company` on the page root and the apps switch the accent tokens, as in the style sheet below.

#### 7.3.5 Where each colour is used

| Place | Tokens | Notes |
| --- | --- | --- |
| Sign-in screen | `--bg` background, logo on a white tile, `--primary` button | Logo shown large; owner and staff see the same screen |
| Web sidebar and mobile app bar | `--nav-bg`, `--nav-text`, `--nav-active-bg`, `--nav-indicator` | Logo sits on a white tile at the top of the sidebar |
| Page and cards | `--bg`, `--surface`, `--border` | Cards separate from the page by colour and a thin border |
| Table headers and selected rows | `--surface-tint` | Sticky headers keep `--text` |
| Primary action (Save, Sell, Approve) | `--primary`, `--on-primary`; hover `--primary-hover`; pressed `--primary-pressed` | One primary action per screen |
| Secondary action | Outline in `--primary` on `--surface` | |
| Destructive action (Void, Delete) | `--danger` outline or fill, with a confirm step | |
| Links and inline actions | `--link` | Underlined in body text |
| Keyboard focus | `--focus-ring`, 2 px with 2 px offset | Always visible (NFR-08) |
| Form fields | `--border-input`; error `--danger` with message text; success `--success` | |
| Banners and toasts | `--info`, `--success`, `--warning`, `--danger` with their `-bg` tokens | Icon and text always present |
| Charts | `--chart-1` to `--chart-7` in order; at most six series per chart | Direct labels or patterns as well as colour |
| Dual-currency charts and totals | USD `--chart-1` (blue), LRD `--chart-3` (green) | Currency code always printed beside the figure |
| Group view with several companies | Each company's accent as its series colour | Legend names the company |
| Money | Negative: minus sign plus `--danger`; unconfirmed or pending: `--warning` | Never colour alone |
| Stock levels | In stock `--success`, low `--warning`, none or negative `--danger` | |
| Invoice status | Draft and void: `--text-muted` (void struck through); sent `--info`; partly paid `--warning`; paid `--success`; overdue `--danger` | |
| Approval status | Submitted `--info`, approved `--success`, rejected `--danger`, posted `--text-muted`, reversed `--warning` | Section 3.5 states |
| Mobile bottom tabs | Selected `--primary`, unselected `--text-muted` on `--surface` | Large touch targets, high contrast for bright sunlight |
| Printed documents and PDFs | `--sl-navy` for headings and rules, `--sl-blue` for emphasis, the company accent as a thin band, no large filled areas | Must read well in greyscale and on thermal printers (7.9) |
| Emails | Logo on white header, `--sl-blue` button, `--sl-navy` headings | Inline styles; no dark-mode dependence |

**Sync status colours** (FR-OFF-02, FR-DSH-05). Each state has a colour, an icon and a word:

| State | Colour | Icon | Word |
| --- | --- | --- | --- |
| Saved on phone | `--warning` | Phone with a dot | Saved on phone |
| Syncing | `--info` | Rotating arrows | Syncing |
| Synced | `--success` | Check mark | Synced |
| Needs attention | `--danger` | Alert triangle | Needs attention |
| Offline (no signal) | `--text-muted` | Cloud with a slash | Offline, last synced at the shown time |

#### 7.3.6 Chart palette

Seven series colours cover every chart. The light-theme values are darker than the brand sky and amber so each series meets the 3 : 1 contrast needed against a white card; the dark-theme values are lighter.

| Series | Token | Light | Dark | Name |
| --- | --- | --- | --- | --- |
| 1 | `--chart-1` | `#085DC2` | `#5AA9FF` | Blue |
| 2 | `--chart-2` | `#0A8DB8` | `#1CBCEA` | Sky |
| 3 | `--chart-3` | `#28A906` | `#4CD137` | Leaf green |
| 4 | `--chart-4` | `#03246A` | `#7F9CD6` | Navy |
| 5 | `--chart-5` | `#B86E00` | `#F5A524` | Amber |
| 6 | `--chart-6` | `#6D4AD8` | `#A58BFF` | Violet |
| 7 | `--chart-7` | `#5B6B7F` | `#9DB4D0` | Slate |

#### 7.3.7 Contrast verification

Every pair below was calculated with the WCAG 2.2 contrast formula when this pack was written. Text pairs need 4.5 : 1 and non-text parts (borders, focus rings, chart series) need 3 : 1. Any later colour change repeats these checks before release.

| Pair | Colours | Result | Required | Status |
| --- | --- | --- | --- | --- |
| Body text on page | `#0B1B33` on `#F3FAFD` | 16.3 : 1 | 4.5 : 1 | Pass |
| Body text on card | `#0B1B33` on `#FFFFFF` | 17.2 : 1 | 4.5 : 1 | Pass |
| Muted text on card | `#4A5F78` on `#FFFFFF` | 6.6 : 1 | 4.5 : 1 | Pass |
| Muted text on page | `#4A5F78` on `#F3FAFD` | 6.2 : 1 | 4.5 : 1 | Pass |
| Muted text on selected row | `#4A5F78` on `#E6EFFB` | 5.7 : 1 | 4.5 : 1 | Pass |
| Primary button text | `#FFFFFF` on `#085DC2` | 6.3 : 1 | 4.5 : 1 | Pass |
| Primary hover button text | `#FFFFFF` on `#0142A5` | 9.0 : 1 | 4.5 : 1 | Pass |
| Link on card | `#085DC2` on `#FFFFFF` | 6.3 : 1 | 4.5 : 1 | Pass |
| Navigation text on bar | `#EAF2FB` on `#03246A` | 12.7 : 1 | 4.5 : 1 | Pass |
| Navigation text on selected item | `#EAF2FB` on `#0142A5` | 8.0 : 1 | 4.5 : 1 | Pass |
| Success text on its background | `#1E7A0C` on `#E8F6E4` | 4.9 : 1 | 4.5 : 1 | Pass |
| Warning text on its background | `#B45309` on `#FDF1E0` | 4.5 : 1 | 4.5 : 1 | Pass |
| Danger text on its background | `#B3261E` on `#FBE9E7` | 5.6 : 1 | 4.5 : 1 | Pass |
| Info text on its background | `#0142A5` on `#E6EFFB` | 7.8 : 1 | 4.5 : 1 | Pass |
| Success text on card | `#1E7A0C` on `#FFFFFF` | 5.5 : 1 | 4.5 : 1 | Pass |
| Warning text on card | `#B45309` on `#FFFFFF` | 5.0 : 1 | 4.5 : 1 | Pass |
| Danger text on card | `#B3261E` on `#FFFFFF` | 6.5 : 1 | 4.5 : 1 | Pass |
| Input border on card (non-text 3:1) | `#6B7F99` on `#FFFFFF` | 4.1 : 1 | 3 : 1 | Pass |
| Input border on page (non-text 3:1) | `#6B7F99` on `#F3FAFD` | 3.9 : 1 | 3 : 1 | Pass |
| Focus ring on card (non-text 3:1) | `#0142A5` on `#FFFFFF` | 9.0 : 1 | 3 : 1 | Pass |
| Chart blue on card (non-text 3:1) | `#085DC2` on `#FFFFFF` | 6.3 : 1 | 3 : 1 | Pass |
| Chart sky on card (non-text 3:1) | `#0A8DB8` on `#FFFFFF` | 3.8 : 1 | 3 : 1 | Pass |
| Chart leaf on card (non-text 3:1) | `#28A906` on `#FFFFFF` | 3.1 : 1 | 3 : 1 | Pass |
| Chart navy on card (non-text 3:1) | `#03246A` on `#FFFFFF` | 14.3 : 1 | 3 : 1 | Pass |
| Chart amber on card (non-text 3:1) | `#B86E00` on `#FFFFFF` | 4.0 : 1 | 3 : 1 | Pass |
| Chart violet on card (non-text 3:1) | `#6D4AD8` on `#FFFFFF` | 5.8 : 1 | 3 : 1 | Pass |
| Chart slate on card (non-text 3:1) | `#5B6B7F` on `#FFFFFF` | 5.4 : 1 | 3 : 1 | Pass |
| Leaf-deep text on white | `#1E7A0C` on `#FFFFFF` | 5.5 : 1 | 4.5 : 1 | Pass |
| Dark: body text on page | `#EAF2FB` on `#061633` | 15.9 : 1 | 4.5 : 1 | Pass |
| Dark: body text on card | `#EAF2FB` on `#0C2148` | 14.0 : 1 | 4.5 : 1 | Pass |
| Dark: muted text on card | `#9DB4D0` on `#0C2148` | 7.4 : 1 | 4.5 : 1 | Pass |
| Dark: muted text on selected row | `#9DB4D0` on `#12306A` | 6.0 : 1 | 4.5 : 1 | Pass |
| Dark: primary button text | `#061633` on `#5AA9FF` | 7.3 : 1 | 4.5 : 1 | Pass |
| Dark: link on card | `#5AA9FF` on `#0C2148` | 6.4 : 1 | 4.5 : 1 | Pass |
| Dark: navigation text on bar | `#EAF2FB` on `#040E24` | 17.0 : 1 | 4.5 : 1 | Pass |
| Dark: navigation text on selected item | `#EAF2FB` on `#12306A` | 11.2 : 1 | 4.5 : 1 | Pass |
| Dark: success text on its background | `#5BD66B` on `#0F3A22` | 6.8 : 1 | 4.5 : 1 | Pass |
| Dark: warning text on its background | `#F5A524` on `#4A3510` | 5.7 : 1 | 4.5 : 1 | Pass |
| Dark: danger text on its background | `#FF6B6B` on `#4D1B1B` | 5.1 : 1 | 4.5 : 1 | Pass |
| Dark: info text on its background | `#5AA9FF` on `#12306A` | 5.2 : 1 | 4.5 : 1 | Pass |
| Dark: input border on card (non-text 3:1) | `#6F8AB0` on `#0C2148` | 4.5 : 1 | 3 : 1 | Pass |
| Dark: focus ring on card (non-text 3:1) | `#1CBCEA` on `#0C2148` | 7.1 : 1 | 3 : 1 | Pass |
| Dark: chart blue on card (non-text 3:1) | `#5AA9FF` on `#0C2148` | 6.4 : 1 | 3 : 1 | Pass |
| Dark: chart sky on card (non-text 3:1) | `#1CBCEA` on `#0C2148` | 7.1 : 1 | 3 : 1 | Pass |
| Dark: chart leaf on card (non-text 3:1) | `#4CD137` on `#0C2148` | 7.9 : 1 | 3 : 1 | Pass |
| Dark: chart navy-tint on card (non-text 3:1) | `#7F9CD6` on `#0C2148` | 5.7 : 1 | 3 : 1 | Pass |
| Dark: chart amber on card (non-text 3:1) | `#F5A524` on `#0C2148` | 7.8 : 1 | 3 : 1 | Pass |
| Dark: chart violet on card (non-text 3:1) | `#A58BFF` on `#0C2148` | 5.8 : 1 | 3 : 1 | Pass |
| Dark: chart slate on card (non-text 3:1) | `#9DB4D0` on `#0C2148` | 7.4 : 1 | 3 : 1 | Pass |

#### 7.3.8 Type, spacing and rules

- Money and quantities use tabular (fixed-width) numerals so columns align.
- Negative amounts are shown with a minus sign and the danger colour, never colour alone.
- Currency is always shown with the amount when more than one currency is in use.
- Type: a clean sans-serif **system font stack** (no web fonts), for speed, offline use and reliable loading in mainland China; base size 16 px on web, scalable on mobile.
- Spacing scale: 4, 8, 12, 16, 24, 32, 48 px. Corner radius: 8 px for cards and fields, 999 px for badges.
- Text and interactive elements meet WCAG AA contrast in both themes (7.3.7).

#### 7.3.9 Token files for the build

`packages/ui-tokens/tokens.json` is the single source. The build generates the web style sheet and the Flutter theme from it, so the two can never drift (D11, A-10). The initial values are the ones in this section:

```css
/* Brand palette: sampled from the Sweet Life Group logo (same in light and dark) */
:root {
  --sl-navy: #03246A;
  --sl-royal: #0142A5;
  --sl-blue: #085DC2;
  --sl-water: #1084CA;
  --sl-sky: #1CBCEA;
  --sl-mist: #BEE0EE;
  --sl-ice: #F3FAFD;
  --sl-leaf: #28A906;
  --sl-leaf-deep: #1E7A0C;

  /* Semantic tokens: light theme (default) */
  --bg: #F3FAFD;
  --surface: #FFFFFF;
  --surface-tint: #E6EFFB;
  --border: #D3E3EE;
  --border-input: #6B7F99;
  --text: #0B1B33;
  --text-muted: #4A5F78;
  --primary: #085DC2;
  --primary-hover: #0142A5;
  --primary-pressed: #03246A;
  --on-primary: #FFFFFF;
  --link: #085DC2;
  --focus-ring: #0142A5;
  --nav-bg: #03246A;
  --nav-text: #EAF2FB;
  --nav-active-bg: #0142A5;
  --nav-indicator: #1CBCEA;
  --success: #1E7A0C;
  --success-bg: #E8F6E4;
  --warning: #B45309;
  --warning-bg: #FDF1E0;
  --danger: #B3261E;
  --danger-bg: #FBE9E7;
  --info: #0142A5;
  --info-bg: #E6EFFB;

  /* Chart series */
  --chart-1: #085DC2;
  --chart-2: #0A8DB8;
  --chart-3: #28A906;
  --chart-4: #03246A;
  --chart-5: #B86E00;
  --chart-6: #6D4AD8;
  --chart-7: #5B6B7F;

  /* Company accent (swapped per company, see 7.3.4) */
  --company-accent: #0142A5;
  --company-accent-2: #28A906;
  --company-accent-tint: #E6EFFB;
}

@media (prefers-color-scheme: dark) {
  :root:not([data-theme="light"]) {
    --bg: #061633;
    --surface: #0C2148;
    --surface-tint: #12306A;
    --border: #1F3A6B;
    --border-input: #6F8AB0;
    --text: #EAF2FB;
    --text-muted: #9DB4D0;
    --primary: #5AA9FF;
    --primary-hover: #8CC4FF;
    --primary-pressed: #B5D8FF;
    --on-primary: #061633;
    --link: #5AA9FF;
    --focus-ring: #1CBCEA;
    --nav-bg: #040E24;
    --nav-active-bg: #12306A;
    --success: #5BD66B;
    --success-bg: #0F3A22;
    --warning: #F5A524;
    --warning-bg: #4A3510;
    --danger: #FF6B6B;
    --danger-bg: #4D1B1B;
    --info: #5AA9FF;
    --info-bg: #12306A;
    --chart-1: #5AA9FF;
    --chart-2: #1CBCEA;
    --chart-3: #4CD137;
    --chart-4: #7F9CD6;
    --chart-5: #F5A524;
    --chart-6: #A58BFF;
    --chart-7: #9DB4D0;
  }
}
:root[data-theme="dark"] {
  --bg: #061633;
  --surface: #0C2148;
  --surface-tint: #12306A;
  --border: #1F3A6B;
  --border-input: #6F8AB0;
  --text: #EAF2FB;
  --text-muted: #9DB4D0;
  --primary: #5AA9FF;
  --primary-hover: #8CC4FF;
  --primary-pressed: #B5D8FF;
  --on-primary: #061633;
  --link: #5AA9FF;
  --focus-ring: #1CBCEA;
  --nav-bg: #040E24;
  --nav-active-bg: #12306A;
  --success: #5BD66B;
  --success-bg: #0F3A22;
  --warning: #F5A524;
  --warning-bg: #4A3510;
  --danger: #FF6B6B;
  --danger-bg: #4D1B1B;
  --info: #5AA9FF;
  --info-bg: #12306A;
  --chart-1: #5AA9FF;
  --chart-2: #1CBCEA;
  --chart-3: #4CD137;
  --chart-4: #7F9CD6;
  --chart-5: #F5A524;
  --chart-6: #A58BFF;
  --chart-7: #9DB4D0;
}

[data-company="water"] { --company-accent: #1084CA; --company-accent-2: #1CBCEA; --company-accent-tint: #E3F2FB; }
[data-company="cargo"] { --company-accent: #03246A; --company-accent-2: #1CBCEA; --company-accent-tint: #E6EAF5; }
```

```dart
// Generated from packages/ui-tokens/tokens.json. Do not edit by hand.
import 'package:flutter/material.dart';

class SlBrand {
  static const navy = Color(0xFF03246A);
  static const royal = Color(0xFF0142A5);
  static const blue = Color(0xFF085DC2);
  static const water = Color(0xFF1084CA);
  static const sky = Color(0xFF1CBCEA);
  static const mist = Color(0xFFBEE0EE);
  static const ice = Color(0xFFF3FAFD);
  static const leaf = Color(0xFF28A906);
  static const leafDeep = Color(0xFF1E7A0C);
}

class SlColors {
  const SlColors({required this.bg, required this.surface, required this.surfaceTint, required this.border, required this.borderInput, required this.text, required this.textMuted, required this.primary, required this.primaryHover, required this.primaryPressed, required this.onPrimary, required this.link, required this.focusRing, required this.navBg, required this.navText, required this.navActiveBg, required this.navIndicator, required this.success, required this.successBg, required this.warning, required this.warningBg, required this.danger, required this.dangerBg, required this.info, required this.infoBg});
  final Color bg;
  final Color surface;
  final Color surfaceTint;
  final Color border;
  final Color borderInput;
  final Color text;
  final Color textMuted;
  final Color primary;
  final Color primaryHover;
  final Color primaryPressed;
  final Color onPrimary;
  final Color link;
  final Color focusRing;
  final Color navBg;
  final Color navText;
  final Color navActiveBg;
  final Color navIndicator;
  final Color success;
  final Color successBg;
  final Color warning;
  final Color warningBg;
  final Color danger;
  final Color dangerBg;
  final Color info;
  final Color infoBg;

  static const light = SlColors(
    bg: Color(0xFFF3FAFD),
    surface: Color(0xFFFFFFFF),
    surfaceTint: Color(0xFFE6EFFB),
    border: Color(0xFFD3E3EE),
    borderInput: Color(0xFF6B7F99),
    text: Color(0xFF0B1B33),
    textMuted: Color(0xFF4A5F78),
    primary: Color(0xFF085DC2),
    primaryHover: Color(0xFF0142A5),
    primaryPressed: Color(0xFF03246A),
    onPrimary: Color(0xFFFFFFFF),
    link: Color(0xFF085DC2),
    focusRing: Color(0xFF0142A5),
    navBg: Color(0xFF03246A),
    navText: Color(0xFFEAF2FB),
    navActiveBg: Color(0xFF0142A5),
    navIndicator: Color(0xFF1CBCEA),
    success: Color(0xFF1E7A0C),
    successBg: Color(0xFFE8F6E4),
    warning: Color(0xFFB45309),
    warningBg: Color(0xFFFDF1E0),
    danger: Color(0xFFB3261E),
    dangerBg: Color(0xFFFBE9E7),
    info: Color(0xFF0142A5),
    infoBg: Color(0xFFE6EFFB),
  );
  static const dark = SlColors(
    bg: Color(0xFF061633),
    surface: Color(0xFF0C2148),
    surfaceTint: Color(0xFF12306A),
    border: Color(0xFF1F3A6B),
    borderInput: Color(0xFF6F8AB0),
    text: Color(0xFFEAF2FB),
    textMuted: Color(0xFF9DB4D0),
    primary: Color(0xFF5AA9FF),
    primaryHover: Color(0xFF8CC4FF),
    primaryPressed: Color(0xFFB5D8FF),
    onPrimary: Color(0xFF061633),
    link: Color(0xFF5AA9FF),
    focusRing: Color(0xFF1CBCEA),
    navBg: Color(0xFF040E24),
    navText: Color(0xFFEAF2FB),
    navActiveBg: Color(0xFF12306A),
    navIndicator: Color(0xFF1CBCEA),
    success: Color(0xFF5BD66B),
    successBg: Color(0xFF0F3A22),
    warning: Color(0xFFF5A524),
    warningBg: Color(0xFF4A3510),
    danger: Color(0xFFFF6B6B),
    dangerBg: Color(0xFF4D1B1B),
    info: Color(0xFF5AA9FF),
    infoBg: Color(0xFF12306A),
  );
}

// ThemeData mapping: primary -> primary, onPrimary -> onPrimary, surface -> surface,
// onSurface -> text, error -> danger, outline -> borderInput, scaffoldBackgroundColor -> bg.
```

### 7.4 Navigation

**Web dashboard (left sidebar, collapsible):**

Dashboard · Sales · Agents · Stock · Production · Money (Payments) · Expenses · Customers and Suppliers · Assets · Accounting (Chart of Accounts, Journals, Reconciliation) · Reports · Daily Reports · Settings (Company, Users and Roles, Products, Notifications, Audit Log)

A global search and command bar (`Ctrl/Cmd+K`) jumps to any customer, agent, invoice, product or screen.

**Mobile (bottom tabs, role-aware):**

- *Agent:* Home · Sell · Collect · My Stock · More (Returns, Remit, Daily Report, Statement)
- *Warehouse / production staff:* Home · Production · Stock · Issue · More
- *Manager:* Home · Approvals · Stock · Reports · More
- *Owner:* Home · Production · Stock · Reports · More
- *Accountant:* Home · Accounting · Reports · More
- *Viewer:* Home · Reports · More

**Mobile interaction and implementation principles:**

- Sign-in is the main gate; after authentication, open the user's active company workspace and put their most common permitted task within one tap. Explain unavailable or offline actions plainly; never make staff infer whether a record was saved or synced.
- Tailor each workspace's navigation, information hierarchy, summaries and primary actions to the user's active role and daily responsibilities. Share the brand and common components, not a generic dashboard for every user type; UI visibility never replaces server-side authorization.
- Share Sweet Life brand tokens and workflow language across web, Android and iOS, while using platform-familiar navigation, dialogs, keyboard behavior, back gestures/buttons and safe-area handling. Prefer Cupertino conventions on iOS and Material 3 conventions on Android; do not force identical chrome where it makes either platform feel unfamiliar.
- Keep Flutter features modular by responsibility. A screen coordinates its state and layout; independently meaningful navigation, dashboard, account and workflow sections live in focused feature modules. Avoid monolithic screen files and unnecessary one-use micro-files.
- Design for the actual phone width, large text, sunlight, intermittent connectivity and one-handed touch. Keep primary actions visible and reachable; communicate loading, saved, syncing, synced, offline and needs-attention states with both labels and icons.

### 7.5 Key screens: web

| Screen | Key elements |
| --- | --- |
| Dashboard | Period picker; tiles for Sales, Money collected, Outstanding, Expenses, Net result, Stock value/quantity; trend chart; stock by product; agent leaderboard; exceptions panel; unsubmitted daily reports |
| Agents list | Each agent with stock in hand, balance owed, last activity, flag for overdue remittance |
| Agent statement | Timeline of issues, sales, returns, remittances; running stock and money balance; confirm buttons for Manager |
| Stock | Levels by product and location; movement history; low-stock badges; adjustment and stock-count actions |
| Production | Batches table; create and approve; wastage; production summary chart |
| Sales and invoices | List with filters; sale detail; invoice editor (P1) with live totals and PDF preview |
| Money | Cash, bank and wallet accounts with balances; receive money, pay money, transfer |
| Expenses | Table with approval status; receipt viewer; category chart |
| Assets | Register table; asset detail with photos, custodian, depreciation (P1) |
| Accounting | Chart of accounts tree; journal list; manual journal form with balance check; reconciliation screen (P1) |
| Reports | Report catalogue; filters; export to PDF/Excel (P1) |
| Settings | Company, roles and permissions matrix, notification rules, import wizard, audit log |

### 7.6 Key screens: mobile

```
 AGENT HOME                         SELL
+-----------------------------+    +-----------------------------+
| Sweet Life        [Synced ✓]|    | New sale          [Saved ✎] |
| Today                       |    | Customer  [ Mama Kemi    v] |
|  Sold   48 bags   $ 96.00   |    | Product   [ 500ml case   v] |
|  Cash in hand     $ 60.00   |    | Quantity  [ - 10 + ]        |
|  Stock in hand    22 bags   |    | Price     $2.00  Total $20  |
|                             |    | Paid now  [ $20.00 ]        |
| [ Sell ] [ Collect ]        |    | Method    (Cash)(Wallet)(Credit)|
| [ My Stock ] [ Return ]     |    |                             |
| [ Remit money ]             |    | [        Save sale        ] |
| [ Daily report ]            |    +-----------------------------+
+-----------------------------+
```

- Large numeric keypad for quantity and amount.
- "Saved on phone" badge turns to "Synced" after upload; failures show a clear "Needs attention" action.
- Receipt photo capture from the Expense and Collection screens.
- Agent statement shows stock in hand and balance owed with the time of the last sync.

### 7.7 Roles and permissions (default matrix)

`SuperAdmin` is a platform-level role, separate from company roles. It is assigned only through the controlled bootstrap process and does not automatically grant access to company books. Company access always requires an active membership and a company permission. Staff signup is invitation-based; Google sign-in requires a verified email and an existing account or valid invitation. OAuth never grants or changes roles.

| Capability | Owner | Manager | Accountant | Warehouse | Agent | Viewer |
| --- | --- | --- | --- | --- | --- | --- |
| View company dashboard and financial reports | ✓ | ✓ | ✓ | – | – | ✓ |
| Record production | ✓ | ✓ | – | ✓ | – | – |
| Approve production and stock adjustments | ✓ | ✓ | – | – | – | – |
| Issue stock to agents | ✓ | ✓ | – | ✓ | – | – |
| Record sales and collections | ✓ | ✓ | – | – | ✓ (own) | – |
| Record returns and remittances | ✓ | ✓ | – | ✓ (confirm) | ✓ (own) | – |
| Request funds / view own requests | ✓ (own) | ✓ (own) | ✓ (own) | ✓ (own) | ✓ (own) | – |
| Review company fund requests | ✓ | ✓ | ✓ | – | – | – |
| Record expenses | ✓ | ✓ | ✓ | ✓ | ✓ (own) | – |
| Disburse and reconcile advances | ✓ | ✓ | ✓ | – | – | – |
| Approve expenses | ✓ | ✓ | – | – | – | – |
| Manual journals and chart of accounts | ✓ | – | ✓ | – | – | – |
| Lock or unlock periods | ✓ | – | – | – | – | – |
| Manage users and roles | ✓ | – | – | – | – | – |
| View audit log | ✓ | ✓ | ✓ | – | – | – |

*(Assumption)* The Owner can adjust this matrix in Settings; changes are written to the audit log.

### 7.8 Accessibility

Full keyboard traversal on web, visible focus rings, semantic landmarks, screen-reader labels on icon buttons, text scaling to 150%, adequate touch targets on mobile, colour never the only indicator, and support for the platform's dark mode.

### 7.9 Printables and documents

Invoices, receipts, agent statements and reports share one template system with the group logo, the company name, address, currency, and the company accent band (7.3.4). Colours follow the print rules in 7.3.5, and a one-colour logo is used on thermal printers. Receipt and statement layouts fit A4 and narrow thermal-style widths **(Confirm printer use)**.

---

## 08. Reports and Dashboard

### 8.1 Report catalogue

| Report | Audience | Pri |
| --- | --- | --- |
| Profit and loss (by month, quarter, year; by product line) | Owner, Accountant | MVP |
| Balance sheet (basic) | Owner, Accountant | MVP |
| Trial balance and general ledger | Accountant | MVP |
| Cash and bank summary (balances and movement) | Owner, Manager | MVP |
| Receivables ageing (customers) and agent balances | Owner, Manager | MVP |
| Payables ageing (suppliers) | Owner, Accountant | P1 |
| Sales by product, agent, customer, day | Owner, Manager | MVP |
| Production summary and wastage | Owner, Manager | MVP |
| Stock levels and movement history | Owner, Manager, Warehouse | MVP |
| Agent reconciliation statement | Owner, Manager, Agent (own) | MVP |
| Expenses by category, payee, person | Owner, Manager, Accountant | MVP |
| Commission report | Owner, Manager | P1 |
| Asset register and depreciation | Owner, Accountant | P1 |
| Tax summary | Accountant | P1 |
| Budget versus actual | Owner | P2 |
| Daily report compliance (who submitted) | Owner, Manager | MVP |

### 8.2 Dashboard definitions

| Figure | Definition |
| --- | --- |
| Total sales | Sum of confirmed and unconfirmed sales in the period, shown with a split |
| Money collected | Sum of payments received in the period |
| Outstanding balances | Customer receivables plus agent balances owed at period end |
| Expenses | Sum of expenses in the period (approved, with pending shown separately) |
| Net result (basic) | Income minus expenses for the period from the ledger |
| Stock | Quantity (and value when costing is on) by product and location |
| Stock with agents | Sum of agents' stock in hand |

Every figure is clickable and drills into the transactions behind it (FR-DSH-02). Figures state which currency, exchange-rate basis and time zone they use. The owner can switch between **USD**, **LRD** and **both side by side**; cash balances are shown per currency and as a base-currency total.

### 8.3 Exceptions the owner should see

Negative stock attempts, large or unusual expenses, stock adjustments, agent balances past a set number of days, voided or back-dated entries, missed daily reports, remittances that do not match expected amounts.

---

## 09. Security, Roles, Offline and Sync

### 9.1 Authentication and secrets

- Passwords use Argon2id with bounded verification parameters. Accept passphrases and spaces; require 8–128 Unicode code points without arbitrary composition rules; screen new passwords against a breached-password source that does not disclose the password to a third party.
- Short-lived access tokens and rotating refresh tokens; persist only token hashes in PostgreSQL and store mobile tokens in the device keychain.
- MFA is optional and disabled by default for every account. Users enable and manage it in their own account; sign-in requires MFA only for accounts that have enabled it. No Super Admin or company-wide policy may force enrollment or verification. Account-level setup must require an authenticated session and reauthentication, confirm possession of the authenticator before activation, display recovery codes only once, and provide a safe recovery path. Encrypt TOTP secrets at rest using a server-held key.
- Verify an existing account email only after the user reauthenticates and completes its single-use email link or six-digit code. Both methods share a 10-minute challenge; allow at most five failed code attempts, store only a keyed code hash, and deliver through the encrypted outbox.
- Email backup codes are available by default only for a Super Admin with MFA enabled and a verified email address when email delivery is configured. They are an optional sign-in choice, not a requirement; the account can turn them off. Send one six-digit code to the verified account email; store only a keyed code hash, encrypt the outbox payload, limit the code to the challenge lifetime and five failed email-code attempts, and never log the code. A new sign-in challenge is required to request another code.
- Use server-only, independently generated 32-byte `MFA_ENCRYPTION_KEY` and `AUTH_RATE_LIMIT_KEY` values. They can be generated locally with `openssl rand -base64 32`; the application accepts padded or unpadded standard Base64. `MFA_ENCRYPTION_KEY` also derives a domain-separated AES-GCM key for action-link payloads in the email outbox, so keep it stable and backed up. Authentication fails closed when the rate-limit key is absent; privileged sign-in fails closed when the MFA encryption key is absent. Never expose these keys to browser or mobile bundles.
- Configure Google OAuth with server-only `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`. The callback is `/api/v1/auth/google_oauth2/callback`; require state, PKCE, nonce and Google's verified-email claim. Existing accounts may link only to the same verified email; new Google accounts require a valid invitation. OAuth never changes roles.
- Staff accounts may be created by accepting a company invitation or directly by an authorized company Owner or platform Super Admin. Direct creation never exposes or emails a password; the administrator shares initial passwords out-of-band. When a password change is required, company API access is blocked until the member changes it. Existing accounts must accept an invitation rather than being recreated. Public sign-up cannot create a company or a SuperAdmin account.
- Transactional email is sent server-side through EKDSend's unified `/api/v1/send` endpoint. Configure `EKDSEND_API_KEY`, `EKDSEND_API_URL`, and a verified bare `EKDSEND_FROM` sender address (`EMAIL_FROM` is accepted as a compatibility fallback). HTML email content uses the provider's `body` field; a successful response includes `success` and `messageId`. Keep all values server-side; never expose the API key to browser code or log credentials, reset links, or provider response bodies. Outbox dispatch runs in a bounded pass during API write requests; no separate or continuous worker is deployed, retryable failures wait for later API writes, and reset emails older than 30 minutes are discarded. Company invitations expose outbox/provider state to owners; "accepted" means the provider accepted the message, not that it reached the inbox. Resending replaces the pending invitation with a fresh link and revokes the previous link.
- Create the initial Super Admin only through the one-time `go run ./apps/api/cmd/bootstrap-admin` command from the `sweetlife` project root after applying database migrations. It reads `SWEETLIFE_BOOTSTRAP_NAME`, `SWEETLIFE_BOOTSTRAP_EMAIL`, and `SWEETLIFE_BOOTSTRAP_PASSWORD`, creates no company membership, and refuses to run once any Super Admin exists. Supply the password through a temporary process environment or secret manager, never commit it or put it in `.env`; MFA remains optional unless that user enables it in their own account.
- Other provider keys (WhatsApp, storage) live only on the server or secret store.

### 9.2 Authorisation

- Role and permission checks on every route, scoped by company (A-06).
- A platform Super Admin may administer company memberships and invitations across active companies, but platform status alone never grants access to company books or business data.
- Agents can only read and write their own records; the server enforces this, not the app.
- Sensitive actions (void, adjustment, period unlock, role change, data export) require a reason and are logged.

### 9.3 Transport, storage and backups

- HTTPS with modern TLS everywhere; no sensitive data in URLs.
- Database and file storage encrypted at rest; encrypted daily backups with a documented, tested restore.
- Uploaded files are scanned for type and size limits and served through short-lived signed URLs.

### 9.4 Audit and monitoring

Audit log entries are append-only and record user, time (UTC), device, action, record and before/after values. Alerts for repeated failed sign-ins, new-device sign-ins for Owner accounts, and unusual export volumes.

### 9.5 Offline behaviour

| Situation | Behaviour |
| --- | --- |
| No signal at launch | App opens; local data shown with "last synced" time; recording works |
| Signal lost mid-entry | Entry saved locally; sync resumes automatically |
| Server unavailable | Same as offline; user told, no data loss |
| Phone lost or stolen | Owner deactivates the user or device; app data is wiped at next contact; local database is encrypted |
| App update required | Old versions keep working until the API version is retired, with advance notice |

### 9.6 Synchronisation design

Mobile sync is planned on PowerSync (D16): downloads stream from PostgreSQL to each phone through Sync Streams. The initial funds/expense workflow queues each original company-scoped REST write and replays it with the same idempotency key when online; receipt uploads complete before the expense submission. The generic `POST /sync/upload` remains planned and is not part of this finance contract. The other behaviours below hold with PowerSync or with the custom fallback described in the cursor bullet.

- **Local-first:** supported drafts are written to the phone, then queued with an idempotency key. A submitted finance record stays pending until the server acknowledges it.
- **Storage boundary:** the phone's local SQLite database holds only the authenticated user's permitted offline cache, drafts and upload queue. It is not a server database or a second source of truth; the Go API alone connects to managed PostgreSQL. The mobile app contains only API configuration and secure-storage-backed auth material, never `DATABASE_URL` or PostgreSQL credentials.
- **Local protection and finance states:** encrypt the SQLite database and its journal files; protect the database key with iOS Keychain / Android Keystore. Offline requests and expense reports show as saved locally, not submitted, until the API acknowledges them. Keep approvals, disbursements and final reconciliation online-only; do not show a successful financial transition until the API confirms it.
- **Downloads:** the sync service streams each user's permitted rows over a live connection and, after a reconnect, sends only what the phone missed. *Fallback if PowerSync is not adopted:* push and pull with cursors, where the server keeps an append-only `sync_events` log and devices pull events after their cursor.
- **Authorization:** the sync definitions are the boundary for what a phone can ever hold (FR-OFF-16, A-11). Tokens are short-lived; a deactivated user cannot obtain a new one.
- **Server rejection:** uploads are applied by our API, which may reject them; rejections come back as `sync_rejections` rows so nothing disappears silently (FR-OFF-15).
- **Conflicts:** the server is authoritative for posted and approved records. For editable drafts, non-overlapping field changes merge; overlapping changes keep both versions and flag the record for the Manager.
- **Stock safety:** stock issues and returns are movements, not edits to a total, so two devices cannot overwrite each other's quantities. If a sale would drive warehouse stock negative on sync, it is accepted but flagged for review rather than dropped.
- **Deletes** are soft deletes; posted data is reversed, never deleted.
- **Large files** upload separately and resume after interruption.
- **Sync assurance:** the server acknowledges each record by its id, and the phone keeps the record until it is acknowledged. Records arrive in PostgreSQL as soon as the phone reaches the internet, and the dashboard reads from PostgreSQL, so the owner sees them as they land. Because the owner cannot see what is still only on a phone, the dashboard shows each device's last sync time and records waiting (FR-OFF-07, FR-DSH-05).

### 9.7 Privacy and data protection

Collect the minimum personal data (staff and customer contact details, work records). Provide data export and an account-closure process. Confirm any local data-protection or record-retention rules for Liberia and for where the owner is based **(Confirm)**.

---

## 10. Testing, Deployment and Roadmap

### 10.1 Testing strategy

| Layer | Focus |
| --- | --- |
| Unit | Posting rules, money arithmetic, agent reconciliation formulas, permission checks |
| Property tests | Any sequence of operations leaves debits equal to credits and stock never double-counted |
| Integration | API against a real PostgreSQL: migrations, ledger constraints, idempotency, period locks |
| Contract | OpenAPI validation so clients and server stay in sync |
| Web UI | Component tests and end-to-end flows (record sale, approve, view report) |
| Mobile | Offline scenarios: airplane mode, interrupted uploads, clock changes, duplicate taps |
| Sync | Two devices editing the same data; retries; large backlog after several days offline |
| Reports | Golden datasets with hand-checked profit and loss, balance sheet and agent statements |
| Security | Dependency audit, secret scanning, role-escape tests, rate-limit tests |
| Performance | Dashboard and report load with a year of realistic data |
| User acceptance | Real agents and staff test on their own phones in Liberia before launch |

### 10.2 Environments and release

- **Development:** local PostgreSQL with logical replication on, plus a PowerSync development instance (free plan) or a local PowerSync container.
- **Staging and production:** separate environment variables and secrets, databases and PowerSync instances; the Go service and embedded frontend are deployed together.
- **Web and API:** every reviewed change installs the npm workspaces from the root lockfile and builds one Go server artifact containing the SvelteKit static assets. Preview deployments use the Vercel Go runtime; the API attempts a bounded outbox dispatch after write requests, with no separate worker service. Production promotion follows successful verification of the database, OAuth, domain/TLS, and email retry behavior. Do not create a separate production frontend.
- CI on every change (GitHub Actions): lint, tests, build, OpenAPI contract check, generated-client check.
- **Database migrations** use the versioned Go migration command as a separate, reviewed step. Each SQL migration and its `schema_migrations` record are applied in one transaction; the web/API server never migrates on startup. Run `npm run db:migrate:remote -- --host <host> --database <database> --user <role>` to connect directly without Vercel; the helper prompts for the password without echoing it, confirms the target, and invokes the same Go migration runner. Rehearse on staging, then apply to production before deploying code that needs the change.
- Mobile builds through the Apple App Store and Google Play; use staged rollout and a beta channel for the first release. Build and test Android first, since most field users are on Android, and keep the app download small.

### 10.3 Training and handover

Role-based quick guides (short, with screenshots from the real app), a one-page agent card for daily use, a recorded walkthrough for the owner, and a support route for the first weeks after launch.

### 10.4 Roadmap and build order

Each phase produces something runnable. Reference requirement IDs in every task.

| Phase | Deliverable | Key requirements |
| --- | --- | --- |
| 0 | Discovery: confirm scope, review Excel file, finalise chart of accounts, roles and products; run the **sync technical spike** (10.6) and review technology choices (D18) | Section 11, D16, D18 |
| 1 | Foundations: monorepo, CI, one Go service with embedded web assets and one domain, database host with logical replication, auth, companies, users and roles, audit log | FR-AUT, FR-ORG, FR-AUD |
| 2 | Ledger core and posting engine with starter chart of accounts and tests | FR-COA, FR-JRN, FR-CUR, NFR-05 |
| 3 | Master data: products, customers, suppliers, agents, payment accounts; Excel import | FR-PRD-01, FR-CON, FR-PAY-01, FR-IMP-01 |
| 4 | Production, inventory and stock movements | FR-PRD, FR-INV-10 to 14 |
| 5 | Agent workflow: issue, sell, return, remit, statement | FR-AGT, FR-SAL, FR-COL |
| 6 | Expenses and payments; attachments | FR-EXP, FR-PAY, FR-ATT |
| 7 | Mobile app with offline storage and PowerSync-based sync for agent and staff roles | FR-OFF, FR-MOB, NFR-13 |
| 8 | Web dashboard, daily reports and core reports | FR-DSH, FR-DLY, FR-RPT-01 to 03 |
| 9 | Assets register and email notifications | FR-AST-01, FR-NOT-01, 02 |
| 10 | **MVP hardening:** user testing in Liberia, performance, security review, backups, store submission | Acceptance criteria 2.9 |
| 11 | Bookkeeping expansion: full invoicing, bills, reconciliation, tax, period close, exports | FR-INV-01 to 04, FR-BIL, FR-BNK, FR-TAX, FR-JRN-04 |
| 12 | Commission, price lists, WhatsApp and push notifications, scheduled reports | FR-AGT-06, FR-SAL-03, FR-NOT-03, 04 |
| 13 | Cargo company module (scoped separately), payroll, mobile-money or bank integrations | P2 |

**Suggested rollout:** run the new system in parallel with the Excel process for a short period with a small group of agents, compare totals, then switch fully.

### 10.5 Risks and mitigations

| Risk | Mitigation |
| --- | --- |
| Scope grows from monitoring tool to full accounting product | Phase the work; gate Phase 11 on MVP acceptance and a signed scope and budget |
| Poor connectivity in the field | Offline-first design; sync status always visible; test on real devices and networks |
| Wrong or late data entry | Short forms, prefilled daily reports, variance and exception alerts |
| Cash handling fraud or error | Confirmation steps (issue, return, remittance), audit log, agent statements, stock counts |
| Ledger mistakes | Posting engine with tests, immutable entries, reconciliation to sub-ledgers |
| Time-zone confusion | UTC storage; show time zone on every report and dashboard |
| Wrong or inconsistent exchange rates | Rates entered by permitted users with effective dates, rate shown on every transaction, override needs a reason, exchange gain or loss reported |
| Service restrictions or slowness from mainland China | The selected host or domain may not be reachable reliably: self-host assets (A-17), automatic retry, test on the owner's real carrier early, and keep a fallback (static mirror or alternative front door) |
| App store review delays | Plan submission early; keep builds compliant; use a beta channel |
| Team is new to Dart and Flutter | Keep the mobile app's scope tight, use a well-known app architecture and the generated API client, code review, and budget learning time in phase 7 |
| Costs of messaging and hosting | Agree providers and budget before enabling WhatsApp and push (P1) |
| Single developer dependency | Documentation pack, code review, automated tests, access to repositories and cloud accounts held by the client |
| Reliance on a third-party sync service (PowerSync) | Sync spike before commitment; the Open Edition can be self-hosted; phones use standard SQLite and the server uses standard PostgreSQL, so data is never locked in; the custom sync fallback is documented in 9.6; budget for service costs and monitor sync lag |
| PostgreSQL host does not allow logical replication | Check this when choosing the host; pick a host that supports it, or self-manage PostgreSQL |
| Single-host availability and operating burden | Run the Go service under a process manager, monitor health, keep encrypted backups and document restore and rollback procedures |
| Vendor concentration (host, database provider, PowerSync) | Data stays in standard PostgreSQL and SQLite; the Go service is portable across VPS/container hosts; document sync fallbacks (9.6, 4.8) |
| Replication slot grows and fills the database disk | Alert on slot and PowerSync lag; written recovery procedure; tested in the spike |
| Hosting cost exceeds the available budget | Select an existing or client-approved Go-compatible host and confirm total cost before deployment |
| Host-specific services constrain portability | Keep the API, database and file-storage interfaces provider-neutral and test the single-binary deployment |

### 10.6 Sync and platform technical spike (before committing to the stack)

Run in phase 0, roughly two weeks **(Estimate)**. Build a small Flutter app, a Go REST service and a SvelteKit static dashboard embedded in that service, against a PostgreSQL instance with logical replication enabled and a PowerSync Cloud instance on an approved trial/free plan, using the real data shapes (sales, stock movements, agent balance). Verify that the UI and API share one domain and one deployable Go artifact. Pass/fail checks:

1. **Per-user streams:** an agent's phone receives only that agent's data; another agent's data never appears.
2. **A day offline:** a full working day of records created with no signal syncs after reconnection with no duplicates and no losses.
3. **Rejection flow:** a record the server rejects (for example, over a credit limit) shows on the phone as "needs attention" with a reason and is visible to the Manager, **and the upload queue keeps moving for the records behind it**.
4. **Speed:** the time from reconnection to the record appearing on the web dashboard, measured on a real Liberian mobile network, is within the NFR-13 target.
5. **Downstream changes:** a change made on the web (for example, a new stock issue) reaches a connected phone within seconds.
6. **Cost:** projected monthly cost at expected users and data volume on PowerSync Cloud versus the effort of self-hosting, plus the cost of Supabase versus Neon (including Neon's always-on compute).
7. **China access:** the dashboard and the API, on custom domains, are checked from mainland China on at least the three main carriers, for speed and reliability, with and without retry.
8. **Security:** phone data is encrypted at rest (confirm the SDK's option), and a deactivated user stops receiving data.
9. **API on the candidate Go host:** a burst of 50 phones uploading at once stays within latency targets, with no connection-pool exhaustion; large photos go directly to object storage.
10. **Posting transaction:** a sale with several lines posts balanced ledger entries atomically with the source record and meets the response-time target.
11. **Web prototype:** a 10,000-row table with filters and three charts meets NFR-02 on a mid-range laptop and from China, using only self-hosted assets. If it fails or components are missing, evaluate Vue 3 with Nuxt.
12. **Scheduled jobs:** the chosen host scheduler or GitHub Actions can run notification and report jobs; failures are visible and retried.
13. **Replication health:** PowerSync Cloud connects reliably to the chosen database host; replication-slot lag is visible and alertable; the recovery procedure works.

**Decision:** keep or change a layer after the spike: Go API and embedded SvelteKit static frontend, chosen database host, PowerSync Cloud or self-hosted, and the production host. Record confirmed choices in D16, D18, D19 and D20.

---

## 11. Items to Confirm with the Client

### 11.1 Carried over from the client's draft

1. **Business names:** is the group name exactly "Sweet Life Group of Companies" (or "Company"), and are "Sweet Life Mineral Water" and "Sweet Life Cargo" the correct names of the two companies? What are the exact legal names for documents and invoices?
2. **First-release scope:** confirm the first release focuses on Sweet Life Mineral Water, with Cargo in a later phase.
3. **Users:** approximately how many staff and sales agents, and what are their roles?
4. **Products and stock:** which products and package sizes are sold, and how is stock currently recorded when produced, stored, issued, sold or returned?
5. **Sales and payments:** how do agents report sales and return money? Are customers sometimes allowed to buy on credit or pay later?
6. **Expenses and commissions:** which expenses must be recorded, and do agents receive commission or a fixed payment? How is it calculated?
7. **Currency and reporting:** USD and LRD are both used (confirmed). Which daily or monthly summaries should appear on the dashboard?
8. **Notifications and existing records:** which updates go by WhatsApp or email, and to whom? Which approved WhatsApp Business provider and verified number should be used, what recipient opt-in and message templates are required, and what is the budget? Please share the existing Excel file, sample reports and forms.

### 11.2 Added for the bookkeeping scope

9. **Accounting depth:** is a full bookkeeping product (invoices, bills, bank reconciliation, financial statements) wanted in the first release, or after the water operations MVP?
10. **Who keeps the books today?** Is there an accountant who should have access, and what formats do they need (Excel, PDF)?
11. **Tax:** are any sales or goods taxes charged or paid? What must appear on invoices and reports?
12. **Payment methods:** cash, bank transfer, mobile money? Is integration wanted, or manual recording?
13. **Exchange rates:** who sets the USD/LRD rate, how often, and should USD be the reporting currency?
14. **Raw materials:** should bottles, sachets, caps, labels and filters be tracked as stock in the first release?
15. **Costing:** does the owner want cost of goods and gross margin per product, and how are production costs known today?
16. **Approvals:** who approves stock adjustments, expenses and period closes, and above what amounts?
17. **Assets:** which assets must be tracked (machines, vehicles, tanks), and is depreciation wanted?
18. **Receipts and printing:** do agents need to give printed or shared receipts? Any printer or format preference?
19. **Languages:** should any screens be available in Chinese for the owner?
20. **Branding:** the group logo has been supplied (7.3.1). Please provide the vector files, one-colour and white versions, a simple square mark, favicon and app-icon files, and any separate logos for Sweet Life Mineral Water and Sweet Life Cargo. Confirm that the colours in 7.3.2 match the brand, and the final product name for the apps and the web dashboard.
21. **Other businesses:** is there any intention to offer the bookkeeping platform to other companies later?
22. **Data and hosting:** any requirement on where data is stored, and how long records must be kept?
23. **Agent phones:** which phone brands and Android versions do the agents use, and will the company supply phones? (This sets the low-end test device in NFR-14.)
24. **Running costs:** is the client comfortable with a recurring monthly budget for hosting, the sync service, email and WhatsApp messaging, and app-store developer-account fees? (See 4.7.)

### 11.3 Added for hosting, sync and database providers

25. **Host ownership:** which client-owned Go-compatible server or hosting account will run the single Go service, and who will hold administrative access?
26. **Domain names:** which domain will be used for the dashboard and the API, and who holds the registrar account?
27. **Cargo workflow:** how are quotes calculated (weight, volume, item type or fixed tariff), when is a consignment considered received in China, which sea/air milestones should be tracked, who handles customs and final delivery, and what proof is required?
28. **Public-company details:** confirm the legal display name and any service-level claims (rates, delivery timing, tracking coverage) before publication. Public email, phone/WhatsApp and Liberia location have been supplied by the owner.
29. **Owner's network in China:** which city and mobile or broadband carrier does the owner use, and can he help test the dashboard in phase 0? What fallback is acceptable if access is slow?
30. **Database and sync providers:** any preference or restriction on the database host (Supabase or Neon), the PowerSync plan, or where data is stored?
31. **BibleStage deployment pattern:** confirm the Go service, embedded frontend, shared domain, Git provider and release workflow that Sweet Life should follow.

---

## Appendix A. Traceability to the client's first draft

| Client draft item | Where it is covered |
| --- | --- |
| Web dashboard for owner and managers | Documents 04, 07, 08; FR-DSH |
| Mobile app for staff and agents (Android and iPhone) | Documents 04, 07; FR-MOB, FR-OFF |
| Secure login and role-based access | FR-AUT, section 7.7, document 09 |
| Production records | FR-PRD |
| Inventory and stock movements | FR-INV-10 to 14 |
| Agent stock: issued, sold, returned | FR-AGT, section 3.4 |
| Sales, payment methods, amounts received, unpaid balances | FR-SAL, FR-COL, FR-PAY |
| Expenses with dates, descriptions, amounts, responsible persons | FR-EXP |
| Daily reports from staff and agents | FR-DLY |
| Dashboard with key financial figures | FR-DSH, section 8.2 |
| Total sales, payments collected, outstanding balances, expenses, remittances, income-and-expense summary | Sections 8.1 and 8.2; FR-RPT |
| Email and WhatsApp notifications | FR-NOT |
| Asset management | FR-AST |
| Cargo operations (later phase) | FR-ORG-04, phase 13 |
| Full accounting, payroll, tax, advanced reporting (not assumed in the draft) | Now in scope as P1/P2: FR-INV, FR-BIL, FR-BNK, FR-TAX, payroll in phase 13 (**scope change to confirm**) |
| Review of existing Excel file and workflow | Phase 0, FR-IMP-01 |
| Training, user guidance and deployment support | Section 10.3 |

## Appendix B. Glossary

| Term | Meaning |
| --- | --- |
| Double-entry | Every transaction is recorded as equal debits and credits |
| Chart of accounts | The list of accounts used to categorise money and stock |
| Journal entry | A balanced set of ledger lines for one event |
| Reversing entry | A new entry that cancels an earlier posted entry |
| Idempotency key | A unique id sent with a write so a retry is not applied twice |
| Offline-first | The app works fully without internet and syncs later |
| Reconciliation | Comparing the books with a bank statement or physical count |
| Period close | Locking past dates so they cannot be changed |
| PowerSync | The service that keeps each phone's on-device database in step with PostgreSQL |
| Sync Streams | The rules that decide which rows each user's phone receives; part of the authorization model |
| Logical replication | A PostgreSQL feature that streams row changes to another service, used by PowerSync |
| Replication slot | A marker in PostgreSQL that remembers how far the sync service has read; if unused it holds back old log files and can fill the disk |
| Signed URL | A temporary web address that allows one upload or download directly to or from file storage |
| Design token | A named design value (a colour, size or font) defined once and reused everywhere, so a change is made in one place |
| Company accent | The colour that identifies one company of the group on screens and documents |
