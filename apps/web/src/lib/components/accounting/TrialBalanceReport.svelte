<script lang="ts">
	import { onMount } from 'svelte';
	import { currentBusinessDate } from '../../business-date';
	import { companyFetch, problemDetail } from '../../auth-api';

	interface TrialBalanceRow {
		accountId: string;
		accountCode: string;
		accountName: string;
		accountType: string;
		debitMinor: number;
		creditMinor: number;
	}

	interface TrialBalance {
		asOf: string;
		baseCurrency: string;
		items: TrialBalanceRow[];
		page: { limit: number; nextCursor: string | null };
		totalCount: number;
		totalDebitsMinor: number;
		totalCreditsMinor: number;
		balanced: boolean;
	}

	let { companyId }: { companyId: string } = $props();
	let asOf = $state(currentBusinessDate());
	let report = $state<TrialBalance | null>(null);
	let rows = $state<TrialBalanceRow[]>([]);
	let nextCursor = $state<string | null>(null);
	let page = $state(1);
	let pageSize = $state(50);
	let loading = $state(false);
	let loadingMore = $state(false);
	let error = $state('');
	let pageRows = $derived(rows.slice((page - 1) * pageSize, page * pageSize));

	onMount(() => {
		void fetchPage(null, true);
	});

	async function applyDate(event: SubmitEvent) {
		event.preventDefault();
		await fetchPage(null, true);
	}

	async function fetchPage(cursor: string | null, reset: boolean): Promise<boolean> {
		if (!companyId || loading || loadingMore) return false;
		if (reset) {
			loading = true;
			report = null;
			rows = [];
			nextCursor = null;
			page = 1;
		} else {
			loadingMore = true;
		}
		error = '';
		try {
			const query = new URLSearchParams({ asOf, limit: '100' });
			if (cursor) query.set('cursor', cursor);
			const response = await companyFetch(
				`/companies/${companyId}/reports/trial-balance?${query.toString()}`
			);
			if (!response.ok) {
				error = await problemDetail(response);
				return false;
			}
			const result: unknown = await response.json();
			if (!isTrialBalance(result)) {
				error = 'The trial balance response could not be read. Try again.';
				return false;
			}
			report = result;
			rows = reset ? result.items : [...rows, ...result.items];
			nextCursor = result.page.nextCursor;
			return true;
		} catch {
			error = 'Could not load the trial balance. Check your connection and try again.';
			return false;
		} finally {
			loading = false;
			loadingMore = false;
		}
	}

	async function showNextPage() {
		if (loading || loadingMore) return;
		const nextPageStart = page * pageSize;
		if (nextPageStart < rows.length) {
			page += 1;
			return;
		}
		if (nextCursor && await fetchPage(nextCursor, false) && nextPageStart < rows.length) {
			page += 1;
		}
	}

	function formatMoney(minor: number): string {
		return new Intl.NumberFormat(undefined, {
			style: 'currency',
			currency: report?.baseCurrency ?? 'USD',
			minimumFractionDigits: 2,
			maximumFractionDigits: 2
		}).format(minor / 100);
	}

	function isTrialBalance(value: unknown): value is TrialBalance {
		if (typeof value !== 'object' || value === null) return false;
		if (
			!('asOf' in value) || typeof value.asOf !== 'string' ||
			!('baseCurrency' in value) || typeof value.baseCurrency !== 'string' ||
			(value.baseCurrency !== 'USD' && value.baseCurrency !== 'LRD') ||
			!('items' in value) || !Array.isArray(value.items) ||
			!value.items.every(isTrialBalanceRow) ||
			!('page' in value) || typeof value.page !== 'object' || value.page === null ||
			!('limit' in value.page) || typeof value.page.limit !== 'number' ||
			!Number.isInteger(value.page.limit) ||
			value.page.limit < 1 || value.page.limit > 100 ||
			!('nextCursor' in value.page) ||
			(value.page.nextCursor !== null && typeof value.page.nextCursor !== 'string') ||
			!('totalCount' in value) || typeof value.totalCount !== 'number' ||
			!Number.isSafeInteger(value.totalCount) || value.totalCount < 0 ||
			!('totalDebitsMinor' in value) || typeof value.totalDebitsMinor !== 'number' ||
			!Number.isSafeInteger(value.totalDebitsMinor) || value.totalDebitsMinor < 0 ||
			!('totalCreditsMinor' in value) || typeof value.totalCreditsMinor !== 'number' ||
			!Number.isSafeInteger(value.totalCreditsMinor) || value.totalCreditsMinor < 0 ||
			!('balanced' in value) || typeof value.balanced !== 'boolean'
		) {
			return false;
		}
		return true;
	}

	function isTrialBalanceRow(value: unknown): value is TrialBalanceRow {
		return (
			typeof value === 'object' && value !== null &&
			'accountId' in value && typeof value.accountId === 'string' &&
			'accountCode' in value && typeof value.accountCode === 'string' &&
			'accountName' in value && typeof value.accountName === 'string' &&
			'accountType' in value && typeof value.accountType === 'string' &&
			['asset', 'liability', 'equity', 'income', 'expense'].includes(value.accountType) &&
			'debitMinor' in value && typeof value.debitMinor === 'number' &&
			Number.isSafeInteger(value.debitMinor) && value.debitMinor >= 0 &&
			'creditMinor' in value && typeof value.creditMinor === 'number' &&
			Number.isSafeInteger(value.creditMinor) && value.creditMinor >= 0
		);
	}
</script>

<section class="grid gap-4 rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
	<div class="flex flex-wrap items-start justify-between gap-4">
		<div>
			<h2 class="mb-1 text-lg font-bold">Trial balance</h2>
			<p class="mb-0 text-sm text-text-muted">
				Account totals from posted journal entries, through the selected date.
			</p>
		</div>
		<form class="flex flex-wrap items-end gap-2" onsubmit={applyDate}>
			<label class="grid gap-1 text-xs font-semibold" for="trial-balance-date">
				As of
				<input id="trial-balance-date" type="date" bind:value={asOf} required class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
			</label>
			<button type="submit" disabled={loading || loadingMore} class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50">
				{loading ? 'Loading…' : 'Run report'}
			</button>
		</form>
	</div>

	{#if error}
		<p class="mb-0 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">{error}</p>
	{/if}
	{#if loading && !report}
		<p class="mb-0 text-sm text-text-muted" role="status">Loading trial balance…</p>
	{:else if report}
		<div class="grid gap-3 sm:grid-cols-3">
			<div class="rounded-lg bg-surface-tint p-3">
				<p class="mb-1 text-xs text-text-muted">Total debits · {report.baseCurrency}</p>
				<strong class="text-sm">{formatMoney(report.totalDebitsMinor)}</strong>
			</div>
			<div class="rounded-lg bg-surface-tint p-3">
				<p class="mb-1 text-xs text-text-muted">Total credits · {report.baseCurrency}</p>
				<strong class="text-sm">{formatMoney(report.totalCreditsMinor)}</strong>
			</div>
			<div class="rounded-lg bg-surface-tint p-3">
				<p class="mb-1 text-xs text-text-muted">Report status · as of {report.asOf}</p>
				<strong class={report.balanced ? 'text-sm text-success' : 'text-sm text-danger'}>
					{report.balanced ? 'Balanced' : 'Out of balance'}
				</strong>
			</div>
		</div>

		<div class="overflow-x-auto rounded-lg border border-border">
			<table class="w-full min-w-[42rem] text-left text-sm">
				<caption class="sr-only">Trial balance accounts and debit and credit totals as of {report.asOf}</caption>
				<thead class="bg-surface-tint text-xs text-text-muted">
					<tr>
						<th scope="col" class="px-3 py-2.5 font-semibold">Code</th>
						<th scope="col" class="px-3 py-2.5 font-semibold">Account</th>
						<th scope="col" class="px-3 py-2.5 font-semibold">Type</th>
						<th scope="col" class="px-3 py-2.5 text-right font-semibold">Debit</th>
						<th scope="col" class="px-3 py-2.5 text-right font-semibold">Credit</th>
					</tr>
				</thead>
				<tbody class="divide-y divide-border">
					{#each pageRows as row (row.accountId)}
						<tr>
							<td class="px-3 py-2.5 font-mono text-xs">{row.accountCode}</td>
							<td class="px-3 py-2.5 font-medium">{row.accountName}</td>
							<td class="px-3 py-2.5 capitalize text-text-muted">{row.accountType}</td>
							<td class="px-3 py-2.5 text-right tabular-nums">{formatMoney(row.debitMinor)}</td>
							<td class="px-3 py-2.5 text-right tabular-nums">{formatMoney(row.creditMinor)}</td>
						</tr>
					{:else}
						<tr><td colspan="5" class="px-3 py-8 text-center text-text-muted">No chart-of-account records are available.</td></tr>
					{/each}
				</tbody>
			</table>
		</div>

		<div class="flex flex-wrap items-center justify-between gap-3">
			<label class="flex items-center gap-2 text-sm text-text-muted" for="trial-balance-page-size">
				Rows per page
				<select id="trial-balance-page-size" value={pageSize} onchange={(event) => {
					const size = Number(event.currentTarget.value);
					if ([30, 50, 100].includes(size)) {
						pageSize = size;
						page = 1;
					}
				}} class="min-h-9 rounded-lg border border-border-input bg-bg px-2 text-text">
					<option value="30">30</option>
					<option value="50">50</option>
					<option value="100">100</option>
				</select>
				<span>Showing {rows.length === 0 ? 0 : (page - 1) * pageSize + 1}–{Math.min(page * pageSize, rows.length)} of {report.totalCount}</span>
			</label>
			<div class="flex gap-2">
				<button type="button" disabled={page <= 1 || loadingMore} onclick={() => (page -= 1)} class="min-h-9 rounded-lg border border-border px-3 text-sm font-semibold disabled:opacity-50">Previous</button>
				<button type="button" disabled={loadingMore || (page * pageSize >= rows.length && !nextCursor)} onclick={() => void showNextPage()} class="min-h-9 rounded-lg border border-border px-3 text-sm font-semibold text-primary disabled:opacity-50">
					{loadingMore ? 'Loading…' : 'Next'}
				</button>
			</div>
		</div>
	{/if}
</section>
