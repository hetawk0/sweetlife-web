<script lang="ts">
	import { onMount } from 'svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { companyFetch, currentSessionResponse, problemDetail } from '../../lib/auth-api';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface WorkspaceSession {
		fullName: string;
		email: string;
		platformRole: string;
		memberships: Membership[];
	}

	interface Account {
		id: string;
		code: string;
		name: string;
		type: 'asset' | 'liability' | 'equity' | 'income' | 'expense';
		normalBalance: 'debit' | 'credit';
		isSystem: boolean;
		isActive: boolean;
	}

	interface JournalEntry {
		id: string;
		date: string;
		memo: string;
		sourceType: string;
		createdAt: string;
		lineCount: number;
		debitTotalMinor: number;
		creditTotalMinor: number;
	}

	interface PageResult<T> {
		items: T[];
		page: { limit: number; nextCursor: string | null };
	}

	interface AccountPage extends PageResult<Account> {
		baseCurrency: string;
	}

	interface JournalDraftLine {
		key: string;
		accountId: string;
		side: 'debit' | 'credit';
		amount: string;
	}

	const accountTypes: Account['type'][] = ['asset', 'liability', 'equity', 'income', 'expense'];

	let session = $state<WorkspaceSession | null>(null);
	let companyId = $state('');
	let companyName = $state('');
	let currency = $state('USD');
	let accounts = $state<Account[]>([]);
	let visibleAccounts = $state<Account[]>([]);
	let nextAccountCursor = $state<string | null>(null);
	let accountSearch = $state('');
	let accountTypeFilter = $state<Account['type'] | ''>('');
	let accountStatusFilter = $state<'active' | 'inactive' | 'all'>('active');
	let journalEntries = $state<JournalEntry[]>([]);
	let nextJournalCursor = $state<string | null>(null);
	let loading = $state(true);
	let loadingMoreAccounts = $state(false);
	let filteringAccounts = $state(false);
	let loadingMore = $state(false);
	let posting = $state(false);
	let error = $state('');
	let notice = $state('');
	let journalDate = $state(currentBusinessDate());
	let memo = $state('');
	let draftLines = $state<JournalDraftLine[]>([newLine('debit'), newLine('credit')]);
	let pendingIdempotencyKey = '';
	let pendingPayload = '';

	onMount(() => {
		void loadAccounting();
	});

	async function loadAccounting() {
		loading = true;
		error = '';
		try {
			const response = await currentSessionResponse();
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const sessionResult: unknown = await response.json();
			if (!isSessionResult(sessionResult)) {
				error = 'Your account details could not be read. Reload the page and try again.';
				return;
			}
			session = sessionResult.session;
			const membership = session.memberships.find((item) => ['owner', 'accountant'].includes(item.role));
			if (!membership) {
				error = session.platformRole === 'super_admin'
					? 'Create the Mineral Water workspace before opening its accounts.'
					: 'Your account does not have permission to view company accounting.';
				return;
			}
			companyId = membership.companyId;
			companyName = membership.name;

			const [accountResponse, journalResponse] = await Promise.all([
				companyFetch(`/companies/${companyId}/accounts?${accountQueryParams().toString()}`),
				companyFetch(`/companies/${companyId}/journal-entries?limit=20`)
			]);
			if (!accountResponse.ok) {
				error = await problemDetail(accountResponse);
				return;
			}
			if (!journalResponse.ok) {
				error = await problemDetail(journalResponse);
				return;
			}
			const accountResult: unknown = await accountResponse.json();
			const journalResult: unknown = await journalResponse.json();
			if (!isAccountPage(accountResult) || !isPageResult(journalResult, isJournalEntry)) {
				error = 'Accounting data could not be read. Reload the page and try again.';
				return;
			}
			accounts = accountResult.items;
			visibleAccounts = accountResult.items;
			nextAccountCursor = accountResult.page.nextCursor;
			currency = accountResult.baseCurrency;
			journalEntries = journalResult.items;
			nextJournalCursor = journalResult.page.nextCursor;
			const currencyAccount = accounts[0];
			if (currencyAccount && draftLines.some((line) => !line.accountId)) {
				draftLines = draftLines.map((line) => ({
					...line,
					accountId: line.accountId || currencyAccount.id
				}));
			}
		} catch {
			error = 'Could not load accounting data. Check your connection and try again.';
		} finally {
			loading = false;
		}
	}

	async function loadMoreAccounts() {
		if (!nextAccountCursor || loadingMoreAccounts) return;
		loadingMoreAccounts = true;
		error = '';
		try {
			const response = await companyFetch(
				`/companies/${companyId}/accounts?${accountQueryParams(nextAccountCursor).toString()}`
			);
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isAccountPage(result)) {
				error = 'The next account page could not be read. Try again.';
				return;
			}
			visibleAccounts = [...visibleAccounts, ...result.items];
			if (accountStatusFilter === 'active' && accountSearch.trim() === '' && !accountTypeFilter) {
				accounts = [...accounts, ...result.items];
			}
			nextAccountCursor = result.page.nextCursor;
		} catch {
			error = 'Could not load more accounts. Check your connection and try again.';
		} finally {
			loadingMoreAccounts = false;
		}
	}

	async function applyAccountFilters(event: SubmitEvent) {
		event.preventDefault();
		if (!companyId || filteringAccounts) return;
		filteringAccounts = true;
		error = '';
		try {
			const response = await companyFetch(
				`/companies/${companyId}/accounts?${accountQueryParams().toString()}`
			);
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isAccountPage(result)) {
				error = 'The filtered account list could not be read. Try again.';
				return;
			}
			visibleAccounts = result.items;
			nextAccountCursor = result.page.nextCursor;
		} catch {
			error = 'Could not search accounts. Check your connection and try again.';
		} finally {
			filteringAccounts = false;
		}
	}

	function accountQueryParams(cursor?: string) {
		const params = new URLSearchParams({ limit: '50', status: accountStatusFilter });
		const search = accountSearch.trim();
		if (search) params.set('search', search);
		if (accountTypeFilter) params.set('type', accountTypeFilter);
		if (cursor) params.set('cursor', cursor);
		return params;
	}

	async function loadMoreJournals() {
		if (!nextJournalCursor || loadingMore) return;
		loadingMore = true;
		error = '';
		try {
			const response = await companyFetch(
				`/companies/${companyId}/journal-entries?limit=20&cursor=${encodeURIComponent(nextJournalCursor)}`
			);
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isPageResult(result, isJournalEntry)) {
				error = 'The next journal page could not be read. Try again.';
				return;
			}
			journalEntries = [...journalEntries, ...result.items];
			nextJournalCursor = result.page.nextCursor;
		} catch {
			error = 'Could not load earlier journal entries. Check your connection and try again.';
		} finally {
			loadingMore = false;
		}
	}

	async function submitJournal(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		notice = '';
		const lines: {
			accountId: string;
			side: 'debit' | 'credit';
			currency: string;
			amountMinor: number;
		}[] = [];
		for (const line of draftLines) {
			const amountMinor = amountToMinor(line.amount);
			if (!line.accountId || amountMinor === null) {
				error = 'Choose an account and enter a valid amount for every line.';
				return;
			}
			lines.push({
				accountId: line.accountId,
				side: line.side,
				currency,
				amountMinor
			});
		}
		const body = JSON.stringify({ date: journalDate, memo, lines });
		if (body !== pendingPayload) {
			pendingPayload = body;
			pendingIdempotencyKey = crypto.randomUUID();
		}

		posting = true;
		try {
			const response = await companyFetch(`/companies/${companyId}/journal-entries`, {
				method: 'POST',
				headers: { 'Idempotency-Key': pendingIdempotencyKey },
				body
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			notice = 'Journal entry posted. The record is saved in the company ledger.';
			pendingPayload = '';
			pendingIdempotencyKey = '';
			memo = '';
			journalDate = currentBusinessDate();
			draftLines = [newLine('debit'), newLine('credit')].map((line) => ({
				...line,
				accountId: accounts[0]?.id ?? ''
			}));
			await refreshJournals();
		} catch {
			error = 'The result could not be confirmed. Retry without changing this entry to avoid duplicates.';
		} finally {
			posting = false;
		}
	}

	async function refreshJournals() {
		const response = await companyFetch(`/companies/${companyId}/journal-entries?limit=20`);
		if (!response.ok) {
			error = await problemDetail(response);
			return;
		}
		const result: unknown = await response.json();
		if (!isPageResult(result, isJournalEntry)) {
			error = 'The journal list could not be refreshed.';
			return;
		}
		journalEntries = result.items;
		nextJournalCursor = result.page.nextCursor;
	}

	function addLine() {
		if (draftLines.length < 100) {
			draftLines = [...draftLines, { ...newLine('debit'), accountId: accounts[0]?.id ?? '' }];
		}
	}

	function removeLine(key: string) {
		if (draftLines.length > 2) draftLines = draftLines.filter((line) => line.key !== key);
	}

	function updateLine(key: string, field: 'accountId' | 'side' | 'amount', value: string) {
		draftLines = draftLines.map((line) =>
			line.key === key ? { ...line, [field]: value } : line
		);
	}

	function totalFor(side: JournalDraftLine['side']) {
		return draftLines.reduce((total, line) => {
			if (line.side !== side) return total;
			const amount = amountToMinor(line.amount);
			return amount === null ? total : total + amount;
		}, 0);
	}

	function amountToMinor(value: string): number | null {
		if (!/^\d{1,13}(\.\d{1,2})?$/.test(value.trim())) return null;
		const [whole, fraction = ''] = value.trim().split('.');
		const amount = Number(whole) * 100 + Number(fraction.padEnd(2, '0'));
		return Number.isSafeInteger(amount) && amount > 0 && amount <= 9_000_000_000_000_000
			? amount
			: null;
	}

	function formatMoney(minor: number) {
		return new Intl.NumberFormat(undefined, {
			style: 'currency',
			currency,
			minimumFractionDigits: 2,
			maximumFractionDigits: 2
		}).format(minor / 100);
	}

	function newLine(side: JournalDraftLine['side']): JournalDraftLine {
		return { key: crypto.randomUUID(), accountId: '', side, amount: '' };
	}

	function currentBusinessDate() {
		const parts = new Intl.DateTimeFormat('en', {
			timeZone: 'Africa/Monrovia',
			year: 'numeric',
			month: '2-digit',
			day: '2-digit'
		}).formatToParts(new Date());
		const get = (type: string) => parts.find((part) => part.type === type)?.value ?? '';
		return `${get('year')}-${get('month')}-${get('day')}`;
	}

	function isSessionResult(value: unknown): value is { session: WorkspaceSession } {
		if (typeof value !== 'object' || value === null || !('session' in value)) return false;
		const candidate = value.session;
		return (
			typeof candidate === 'object' &&
			candidate !== null &&
			'fullName' in candidate &&
			typeof candidate.fullName === 'string' &&
			'email' in candidate &&
			typeof candidate.email === 'string' &&
			'platformRole' in candidate &&
			typeof candidate.platformRole === 'string' &&
			'memberships' in candidate &&
			Array.isArray(candidate.memberships) &&
			candidate.memberships.every(
				(item) =>
					typeof item === 'object' &&
					item !== null &&
					'companyId' in item &&
					typeof item.companyId === 'string' &&
					'name' in item &&
					typeof item.name === 'string' &&
					'role' in item &&
					typeof item.role === 'string'
			)
		);
	}

	function isAccount(value: unknown): value is Account {
		return (
			typeof value === 'object' &&
			value !== null &&
			'id' in value &&
			typeof value.id === 'string' &&
			'code' in value &&
			typeof value.code === 'string' &&
			'name' in value &&
			typeof value.name === 'string' &&
			'type' in value &&
			isAccountType(value.type) &&
			'normalBalance' in value &&
			(value.normalBalance === 'debit' || value.normalBalance === 'credit') &&
			'isSystem' in value &&
			typeof value.isSystem === 'boolean' &&
			'isActive' in value &&
			typeof value.isActive === 'boolean'
		);
	}

	function isAccountType(value: unknown): value is Account['type'] {
		return typeof value === 'string' && accountTypes.some((type) => type === value);
	}

	function isAccountPage(value: unknown): value is AccountPage {
		return (
			isPageResult(value, isAccount) &&
			'baseCurrency' in value &&
			(value.baseCurrency === 'USD' || value.baseCurrency === 'LRD')
		);
	}

	function isJournalEntry(value: unknown): value is JournalEntry {
		return (
			typeof value === 'object' &&
			value !== null &&
			'id' in value &&
			typeof value.id === 'string' &&
			'date' in value &&
			typeof value.date === 'string' &&
			'memo' in value &&
			typeof value.memo === 'string' &&
			'sourceType' in value &&
			typeof value.sourceType === 'string' &&
			'createdAt' in value &&
			typeof value.createdAt === 'string' &&
			'lineCount' in value &&
			typeof value.lineCount === 'number' &&
			'debitTotalMinor' in value &&
			typeof value.debitTotalMinor === 'number' &&
			'creditTotalMinor' in value &&
			typeof value.creditTotalMinor === 'number'
		);
	}

	function isPageResult<T>(
		value: unknown,
		isItem: (item: unknown) => item is T
	): value is PageResult<T> {
		return (
			typeof value === 'object' &&
			value !== null &&
			'items' in value &&
			Array.isArray(value.items) &&
			value.items.every(isItem) &&
			'page' in value &&
			typeof value.page === 'object' &&
			value.page !== null &&
			'limit' in value.page &&
			typeof value.page.limit === 'number' &&
			'nextCursor' in value.page &&
			(value.page.nextCursor === null || typeof value.page.nextCursor === 'string')
		);
	}
</script>

<svelte:head>
	<title>Accounting | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if loading}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Loading accounting records…</p>
	</main>
{:else if session}
	<div class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]">
		<WorkspaceSidebar {session} active="accounting" />
		<main class="min-w-0">
			<header class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4">
				<div class="flex items-center gap-3 text-xs text-text-muted">
					<a href="/dashboard" class="font-semibold text-primary hover:underline">Workspace</a>
					<span aria-hidden="true">/</span>
					<strong class="font-semibold text-text">Accounting</strong>
				</div>
				<a href="/dashboard" class="text-sm font-semibold text-primary underline underline-offset-4">Back to overview</a>
			</header>

			<div class="mx-auto grid max-w-[92rem] gap-6 px-10 py-8 max-md:px-4 max-md:py-6">
				<section>
					<p class="mb-1 text-[0.66rem] font-bold tracking-[0.12em] text-sl-leaf-deep">MINERAL WATER BOOKKEEPING</p>
					<h1 class="mb-1 text-3xl font-bold tracking-tight max-sm:text-2xl">Accounts and journals</h1>
					<p class="mb-0 text-sm text-text-muted">{companyName} · Reporting in {currency}</p>
				</section>

				{#if error}
					<div class="flex items-start justify-between gap-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
						<p class="mb-0">{error}</p>
						<button class="shrink-0 font-semibold underline" onclick={() => void loadAccounting()}>Retry</button>
					</div>
				{/if}
				{#if notice}
					<p class="mb-0 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">{notice}</p>
				{/if}

				{#snippet accountDirectory()}
				<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="accounts-title">
					<div class="mb-4 flex items-start justify-between gap-3">
						<div>
							<h2 id="accounts-title" class="mb-1 text-lg font-bold">Chart of accounts</h2>
							<p class="mb-0 text-sm text-text-muted">Search the company chart by code, name, type, or status.</p>
						</div>
						<span class="rounded-full bg-surface-tint px-3 py-1 text-xs font-semibold">{visibleAccounts.length} shown</span>
					</div>
					<form class="mb-4 grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_12rem_10rem_auto]" onsubmit={applyAccountFilters}>
						<label class="grid gap-1 text-xs font-semibold" for="account-search">
							Search accounts
							<input
								id="account-search"
								bind:value={accountSearch}
								maxlength="100"
								placeholder="Code or account name"
								oninput={() => { nextAccountCursor = null; }}
								class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
							/>
						</label>
						<label class="grid gap-1 text-xs font-semibold" for="account-type">
							Account type
							<select id="account-type" bind:value={accountTypeFilter} onchange={() => { nextAccountCursor = null; }} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
								<option value="">All types</option>
								{#each accountTypes as type}
									<option value={type} class="capitalize">{type}</option>
								{/each}
							</select>
						</label>
						<label class="grid gap-1 text-xs font-semibold" for="account-status">
							Status
							<select id="account-status" bind:value={accountStatusFilter} onchange={() => { nextAccountCursor = null; }} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
								<option value="active">Active</option>
								<option value="inactive">Inactive</option>
								<option value="all">All statuses</option>
							</select>
						</label>
						<button type="submit" disabled={filteringAccounts} class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50">
							{filteringAccounts ? 'Searching…' : 'Search'}
						</button>
					</form>
					<div class="overflow-x-auto">
						<table class="w-full min-w-[36rem] border-collapse text-left text-sm">
							<thead>
								<tr class="border-b border-border text-xs text-text-muted">
									<th class="px-3 py-2 font-semibold">Code</th>
									<th class="px-3 py-2 font-semibold">Account</th>
									<th class="px-3 py-2 font-semibold">Type</th>
									<th class="px-3 py-2 font-semibold">Normal balance</th>
									<th class="px-3 py-2 font-semibold">Status</th>
								</tr>
							</thead>
							<tbody>
								{#each visibleAccounts as account (account.id)}
									<tr class="border-b border-border last:border-0">
										<td class="px-3 py-2.5 font-mono text-xs">{account.code}</td>
										<td class="px-3 py-2.5 font-medium">{account.name}</td>
										<td class="px-3 py-2.5 capitalize text-text-muted">{account.type.replace('_', ' ')}</td>
										<td class="px-3 py-2.5 capitalize text-text-muted">{account.normalBalance}</td>
										<td class="px-3 py-2.5 text-text-muted">{account.isActive ? 'Active' : 'Inactive'}{account.isSystem ? ' · System' : ''}</td>
									</tr>
								{:else}
									<tr><td colspan="5" class="px-3 py-8 text-center text-sm text-text-muted">No accounts match these filters.</td></tr>
								{/each}
							</tbody>
						</table>
					</div>
					{#if nextAccountCursor}
						<button
							disabled={loadingMoreAccounts}
							onclick={() => void loadMoreAccounts()}
							class="mt-4 min-h-10 w-full rounded-lg border border-border px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
						>
							{loadingMoreAccounts ? 'Loading…' : 'Load more accounts'}
						</button>
					{/if}
				</section>
				{/snippet}

				<section class="grid gap-6 xl:grid-cols-[minmax(0,1.15fr)_minmax(20rem,0.85fr)]">
					<article class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
						<h2 class="mb-1 text-lg font-bold">Post a journal entry</h2>
						<p class="mb-5 text-sm leading-6 text-text-muted">
							Use verified company records for opening balances. Debits and credits must balance before the entry is saved.
						</p>
						{#if accounts.length > 0}
							<form class="grid gap-4" onsubmit={submitJournal}>
								<div class="grid gap-4 sm:grid-cols-[12rem_minmax(0,1fr)]">
									<label class="grid gap-1.5 text-sm font-semibold" for="journal-date">
										Entry date
										<input id="journal-date" type="date" bind:value={journalDate} required class="min-h-10 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20" />
									</label>
									<label class="grid gap-1.5 text-sm font-semibold" for="journal-memo">
										Description
										<input id="journal-memo" bind:value={memo} maxlength="500" required placeholder="For example, opening cash balance" class="min-h-10 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20" />
									</label>
								</div>

								<div class="grid gap-3">
									{#each draftLines as line, index (line.key)}
										<div class="grid items-end gap-3 rounded-lg border border-border p-3 sm:grid-cols-[minmax(0,1.5fr)_8rem_10rem_auto]">
											<label class="grid min-w-0 gap-1 text-xs font-semibold" for="account-{line.key}">
												Account
												<select id="account-{line.key}" value={line.accountId} onchange={(event) => updateLine(line.key, 'accountId', event.currentTarget.value)} required class="min-h-10 min-w-0 rounded-lg border border-border-input bg-bg px-2 text-sm font-normal">
													<option value="" disabled>Choose an account</option>
													{#each accounts as account (account.id)}
														<option value={account.id}>{account.code} · {account.name}</option>
													{/each}
												</select>
											</label>
											<label class="grid gap-1 text-xs font-semibold" for="side-{line.key}">
												Side
												<select id="side-{line.key}" value={line.side} onchange={(event) => updateLine(line.key, 'side', event.currentTarget.value)} class="min-h-10 rounded-lg border border-border-input bg-bg px-2 text-sm font-normal">
													<option value="debit">Debit</option>
													<option value="credit">Credit</option>
												</select>
											</label>
											<label class="grid gap-1 text-xs font-semibold" for="amount-{line.key}">
												Amount ({currency})
												<input id="amount-{line.key}" type="number" min="0.01" step="0.01" bind:value={line.amount} required class="min-h-10 rounded-lg border border-border-input bg-bg px-2 text-right text-sm font-normal" />
											</label>
											<button type="button" aria-label="Remove journal line {index + 1}" disabled={draftLines.length <= 2} onclick={() => removeLine(line.key)} class="min-h-10 rounded-lg border border-border px-3 text-sm font-semibold text-text-muted hover:bg-surface-tint disabled:cursor-not-allowed disabled:opacity-40">Remove</button>
										</div>
									{/each}
									<button type="button" disabled={draftLines.length >= 100} onclick={addLine} class="min-h-9 justify-self-start rounded-lg border border-border px-3 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-50">Add another line</button>
								</div>

								<div class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-surface-tint px-4 py-3 text-sm">
									<span>Debits <strong>{formatMoney(totalFor('debit'))}</strong></span>
									<span>Credits <strong>{formatMoney(totalFor('credit'))}</strong></span>
									<span class={totalFor('debit') === totalFor('credit') && totalFor('debit') > 0 ? 'font-semibold text-success' : 'font-semibold text-warning'}>
										{totalFor('debit') === totalFor('credit') && totalFor('debit') > 0 ? 'Balanced' : 'Not balanced'}
									</span>
								</div>
								<button type="submit" disabled={posting || accounts.length === 0 || totalFor('debit') === 0 || totalFor('debit') !== totalFor('credit')} class="min-h-11 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:cursor-not-allowed disabled:opacity-60">
									{posting ? 'Posting…' : 'Post journal entry'}
								</button>
								<p class="mb-0 text-xs leading-5 text-text-muted">
									Posted entries are permanent. Correct an error with a reversing entry; do not enter guessed figures.
								</p>
							</form>
						{:else}
							<p class="mb-0 rounded-lg bg-surface-tint p-4 text-sm text-text-muted">
								The account list will appear once the Mineral Water workspace has been initialized.
							</p>
						{/if}
					</article>

					<article class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
						<div class="mb-4">
							<h2 class="mb-1 text-lg font-bold">Recent journal entries</h2>
							<p class="mb-0 text-sm text-text-muted">Posted transactions are saved to the company ledger.</p>
						</div>
						<div class="grid gap-3">
							{#each journalEntries as entry (entry.id)}
								<div class="rounded-lg border border-border p-3">
									<div class="flex items-start justify-between gap-3">
										<div class="min-w-0">
											<p class="mb-1 truncate text-sm font-semibold">{entry.memo}</p>
											<p class="mb-0 text-xs text-text-muted">{entry.date} · {entry.lineCount} lines</p>
										</div>
										<strong class="shrink-0 text-sm">{formatMoney(entry.debitTotalMinor)}</strong>
									</div>
								</div>
							{:else}
								<p class="mb-0 rounded-lg bg-surface-tint p-4 text-sm text-text-muted">
									No journal entries have been posted yet. Opening balances should only be entered from verified company records.
								</p>
							{/each}
						</div>
						{#if nextJournalCursor}
							<button disabled={loadingMore} onclick={() => void loadMoreJournals()} class="mt-4 min-h-10 w-full rounded-lg border border-border px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-50">
								{loadingMore ? 'Loading…' : 'Load earlier entries'}
							</button>
						{/if}
					</article>
				</section>
				{@render accountDirectory()}
			</div>
		</main>
	</div>
{:else}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<section class="max-w-md rounded-xl border border-border bg-surface p-6 text-center">
			<h1 class="mb-2 text-xl font-bold">Accounting unavailable</h1>
			<p class="mb-5 text-sm text-text-muted" role="alert">{error || 'Sign in to continue.'}</p>
			{#if error.includes('Create the Mineral Water workspace')}
				<a href="/setup" class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary">Set up workspace</a>
			{:else}
				<a href="/login" class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary">Sign in</a>
			{/if}
		</section>
	</main>
{/if}
