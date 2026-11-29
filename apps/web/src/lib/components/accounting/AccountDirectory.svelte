<script lang="ts">
	import {
		accountTypes,
		type Account,
		type AccountExportFormat,
		type AccountStatus,
		type AccountType
	} from '../../accounting-api';

	interface Props {
		accounts: Account[];
		page: number;
		pageSize: number;
		appliedPageSize: number;
		loadedCount: number;
		hasMore: boolean;
		search: string;
		typeFilter: AccountType | '';
		statusFilter: AccountStatus;
		filtersChanged: boolean;
		filtering: boolean;
		loadingNext: boolean;
		exporting: AccountExportFormat | '';
		onCreate: () => void;
		onEdit: (account: Account) => void;
		onSearchChange: (value: string) => void;
		onTypeChange: (value: AccountType | '') => void;
		onStatusChange: (value: AccountStatus) => void;
		onPageSizeChange: (value: number) => void;
		onApplyFilters: (event: SubmitEvent) => void;
		onExport: (format: AccountExportFormat, reason: string) => void;
		onNextPage: () => void;
		onPreviousPage: () => void;
	}

	let {
		accounts,
		page,
		pageSize,
		appliedPageSize,
		loadedCount,
		hasMore,
		search,
		typeFilter,
		statusFilter,
		filtersChanged,
		filtering,
		loadingNext,
		exporting,
		onCreate,
		onEdit,
		onSearchChange,
		onTypeChange,
		onStatusChange,
		onPageSizeChange,
		onApplyFilters,
		onExport,
		onNextPage,
		onPreviousPage
	}: Props = $props();

	let exportReason = $state('');

	function changeAccountType(value: string) {
		onTypeChange(accountTypes.find((type) => type === value) ?? '');
	}

	function changeAccountStatus(value: string) {
		if (value === 'active' || value === 'inactive' || value === 'all') {
			onStatusChange(value);
		}
	}

	function changePageSize(value: string) {
		const size = Number(value);
		if ([30, 50, 100, 200].includes(size)) onPageSizeChange(size);
	}
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="accounts-title">
	<div class="mb-4 flex flex-wrap items-start justify-between gap-3">
		<div>
			<h2 id="accounts-title" class="mb-1 text-lg font-bold">Chart of accounts</h2>
			<p class="mb-0 text-sm text-text-muted">Search the company chart by code, name, type, or status.</p>
		</div>
		<div class="flex flex-wrap items-center justify-end gap-2">
			<button
				type="button"
				disabled={filtersChanged || filtering}
				onclick={onCreate}
				class="min-h-9 rounded-lg bg-primary px-3 text-xs font-semibold text-on-primary disabled:opacity-50"
			>
				Create account
			</button>
			<span class="rounded-full bg-surface-tint px-3 py-1 text-xs font-semibold">
				{loadedCount}{hasMore ? '+' : ''} matching
			</span>
			<button
				type="button"
				disabled={Boolean(exporting) || filtersChanged || exportReason.trim().length < 3}
				onclick={() => onExport('csv', exportReason)}
				class="min-h-9 rounded-lg border border-border px-3 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
			>
				{exporting === 'csv' ? 'Exporting…' : 'Export CSV'}
			</button>
			<button
				type="button"
				disabled={Boolean(exporting) || filtersChanged || exportReason.trim().length < 3}
				onclick={() => onExport('xlsx', exportReason)}
				class="min-h-9 rounded-lg border border-border px-3 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
			>
				{exporting === 'xlsx' ? 'Exporting…' : 'Export Excel'}
			</button>
		</div>
	</div>

	<label class="mb-4 grid max-w-xl gap-1 text-xs font-semibold" for="account-export-reason">
		Reason for export
		<input
			id="account-export-reason"
			aria-required="true"
			minlength="3"
			maxlength="500"
			value={exportReason}
			oninput={(event) => (exportReason = event.currentTarget.value)}
			placeholder="For example, monthly reconciliation"
			class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
		/>
		<span class="font-normal text-text-muted">Required. Exports are recorded in the company audit log.</span>
	</label>

	<form class="mb-4 grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_12rem_10rem_8rem_auto]" onsubmit={onApplyFilters}>
		<label class="grid gap-1 text-xs font-semibold" for="account-search">
			Search accounts
			<input
				id="account-search"
				value={search}
				maxlength="100"
				placeholder="Code or account name"
				oninput={(event) => onSearchChange(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
			/>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="account-type">
			Account type
			<select
				id="account-type"
				value={typeFilter}
				onchange={(event) => changeAccountType(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			>
				<option value="">All types</option>
				{#each accountTypes as type}
					<option value={type} class="capitalize">{type}</option>
				{/each}
			</select>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="account-status">
			Status
			<select
				id="account-status"
				value={statusFilter}
				onchange={(event) => changeAccountStatus(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			>
				<option value="active">Active</option>
				<option value="inactive">Inactive</option>
				<option value="all">All statuses</option>
			</select>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="account-page-size">
			Rows per page
			<select
				id="account-page-size"
				value={pageSize}
				onchange={(event) => changePageSize(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			>
				<option value="30">30</option>
				<option value="50">50</option>
				<option value="100">100</option>
				<option value="200">200</option>
			</select>
		</label>
		<button
			type="submit"
			disabled={filtering}
			class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
		>
			{filtering ? 'Searching…' : 'Apply'}
		</button>
	</form>

	<div class="overflow-x-auto">
		<table class="w-full min-w-[42rem] border-collapse text-left text-sm">
			<thead>
				<tr class="border-b border-border text-xs text-text-muted">
					<th class="px-3 py-2 font-semibold">Code</th>
					<th class="px-3 py-2 font-semibold">Account</th>
					<th class="px-3 py-2 font-semibold">Type</th>
					<th class="px-3 py-2 font-semibold">Normal balance</th>
					<th class="px-3 py-2 font-semibold">Status</th>
					<th class="px-3 py-2 text-right font-semibold">Actions</th>
				</tr>
			</thead>
			<tbody>
				{#each accounts as account (account.id)}
					<tr class="border-b border-border last:border-0">
						<td class="px-3 py-2.5 font-mono text-xs">{account.code}</td>
						<td class="px-3 py-2.5 font-medium">{account.name}</td>
						<td class="px-3 py-2.5 capitalize text-text-muted">{account.type.replace('_', ' ')}</td>
						<td class="px-3 py-2.5 capitalize text-text-muted">{account.normalBalance}</td>
						<td class="px-3 py-2.5 text-text-muted">
							{account.isActive ? 'Active' : 'Inactive'}{account.isSystem ? ' · System' : ''}
						</td>
						<td class="px-3 py-2.5 text-right">
							<button
								type="button"
								disabled={filtersChanged || filtering}
								onclick={() => onEdit(account)}
								class="rounded-md px-2 py-1 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
							>
								Edit
							</button>
						</td>
					</tr>
				{:else}
					<tr><td colspan="6" class="px-3 py-8 text-center text-sm text-text-muted">No accounts match these filters.</td></tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
		<p class="mb-0 text-xs text-text-muted">
			Page {page} · showing
			{loadedCount === 0 ? 0 : (page - 1) * appliedPageSize + 1}–{Math.min(page * appliedPageSize, loadedCount)}
			of {loadedCount} loaded accounts{hasMore ? ' · more results available' : ''}
		</p>
		<div class="flex gap-2">
			<button
				type="button"
				disabled={page <= 1 || filtersChanged || filtering || loadingNext}
				onclick={onPreviousPage}
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
			>
				Previous
			</button>
			<button
				type="button"
				disabled={filtersChanged || filtering || loadingNext || (!hasMore && page * appliedPageSize >= loadedCount)}
				onclick={onNextPage}
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
			>
				{loadingNext ? 'Loading…' : 'Next'}
			</button>
		</div>
	</div>
	{#if filtersChanged}
		<p class="mt-2 mb-0 text-xs text-text-muted">Apply your search or page-size changes to refresh the results.</p>
	{/if}
</section>
