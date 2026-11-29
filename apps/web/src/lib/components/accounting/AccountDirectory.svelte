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
		totalCount: number;
		hasMore: boolean;
		search: string;
		typeFilter: AccountType | '';
		statusFilter: AccountStatus;
		selectedIds: string[];
		bulkUpdating: boolean;
		filtersChanged: boolean;
		filtering: boolean;
		loadingNext: boolean;
		exporting: AccountExportFormat | '';
		onCreate: () => void;
		onView: (account: Account) => void;
		onEdit: (account: Account) => void;
		onSelectionChange: (ids: string[]) => void;
		onBulkStatusChange: (accounts: Account[], isActive: boolean) => Promise<string[]>;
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
		totalCount,
		hasMore,
		search,
		typeFilter,
		statusFilter,
		selectedIds,
		bulkUpdating,
		filtersChanged,
		filtering,
		loadingNext,
		exporting,
		onCreate,
		onView,
		onEdit,
		onSelectionChange,
		onBulkStatusChange,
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
	let pendingBulkStatus = $state<boolean | null>(null);
	let selectedAccounts = $derived(accounts.filter((account) => selectedIds.includes(account.id)));
	let allPageSelected = $derived(accounts.length > 0 && selectedAccounts.length === accounts.length);
	let selectedActiveCount = $derived(selectedAccounts.filter((account) => account.isActive).length);
	let selectedInactiveCount = $derived(selectedAccounts.length - selectedActiveCount);
	let bulkTargetAccounts = $derived(
		pendingBulkStatus === null
			? []
			: selectedAccounts.filter((account) => account.isActive !== pendingBulkStatus)
	);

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
		if ([30, 50, 100, 200].includes(size)) {
			onSelectionChange([]);
			onPageSizeChange(size);
		}
	}

	function submitFilters(event: SubmitEvent) {
		onSelectionChange([]);
		onApplyFilters(event);
	}

	function toggleAccount(accountId: string, selected: boolean) {
		onSelectionChange(
			selected
				? [...new Set([...selectedIds, accountId])]
				: selectedIds.filter((id) => id !== accountId)
		);
	}

	function toggleCurrentPage() {
		onSelectionChange(allPageSelected ? [] : accounts.map((account) => account.id));
	}

	function navigatePage(callback: () => void) {
		onSelectionChange([]);
		callback();
	}

	async function confirmBulkStatus() {
		if (pendingBulkStatus === null || bulkTargetAccounts.length === 0 || bulkUpdating) return;
		const previousSelection = [...selectedIds];
		const accountsToUpdate = [...bulkTargetAccounts];
		const failedIds = await onBulkStatusChange(accountsToUpdate, pendingBulkStatus);
		onSelectionChange(failedIds.length > 0 ? previousSelection : []);
		pendingBulkStatus = null;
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
				disabled={filtersChanged || filtering || bulkUpdating}
				onclick={onCreate}
				class="min-h-9 rounded-lg bg-primary px-3 text-xs font-semibold text-on-primary disabled:opacity-50"
			>
				Create account
			</button>
			<span class="rounded-full bg-surface-tint px-3 py-1 text-xs font-semibold">
				{totalCount} matching
			</span>
			<button
				type="button"
				disabled={Boolean(exporting) || filtersChanged || bulkUpdating || exportReason.trim().length < 3}
				onclick={() => onExport('csv', exportReason)}
				class="min-h-9 rounded-lg border border-border px-3 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
			>
				{exporting === 'csv' ? 'Exporting…' : 'Export CSV'}
			</button>
			<button
				type="button"
				disabled={Boolean(exporting) || filtersChanged || bulkUpdating || exportReason.trim().length < 3}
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

	<form class="mb-4 grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_12rem_10rem_8rem_auto]" onsubmit={submitFilters}>
		<label class="grid gap-1 text-xs font-semibold" for="account-search">
			Search accounts
			<input
				id="account-search"
				value={search}
				maxlength="100"
				disabled={bulkUpdating}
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
				disabled={bulkUpdating}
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
				disabled={bulkUpdating}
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
				disabled={bulkUpdating}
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
			disabled={filtering || bulkUpdating}
			class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
		>
			{filtering ? 'Searching…' : 'Apply'}
		</button>
	</form>

	{#if selectedAccounts.length > 0}
		<div class="mb-4 grid gap-3 rounded-lg border border-primary/20 bg-primary/5 p-3 sm:flex sm:items-center sm:justify-between">
			<div>
				<p class="mb-0 text-sm font-semibold" aria-live="polite">
					{selectedAccounts.length} account{selectedAccounts.length === 1 ? '' : 's'} selected on this page
				</p>
				<p class="mb-0 mt-1 text-xs text-text-muted">
					Bulk status changes keep accounts and their ledger history; accounts with active subaccounts cannot be deactivated.
				</p>
			</div>
			<div class="flex flex-wrap gap-2">
				{#if selectedActiveCount > 0}
					<button
						type="button"
						disabled={bulkUpdating || pendingBulkStatus !== null}
						onclick={() => (pendingBulkStatus = false)}
						class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
					>
						{bulkUpdating ? 'Updating…' : `Deactivate ${selectedActiveCount} active`}
					</button>
				{/if}
				{#if selectedInactiveCount > 0}
					<button
						type="button"
						disabled={bulkUpdating}
						onclick={() => (pendingBulkStatus = true)}
						class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50"
					>
						{bulkUpdating ? 'Updating…' : `Reactivate ${selectedInactiveCount} inactive`}
					</button>
				{/if}
				<button
					type="button"
					disabled={bulkUpdating}
					onclick={() => {
						pendingBulkStatus = null;
						onSelectionChange([]);
					}}
					class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50"
				>
					Clear selection
				</button>
			</div>
		</div>
	{/if}

	{#if pendingBulkStatus !== null}
		<div class="mb-4 rounded-lg border border-warning/40 bg-warning/10 p-4" role="alertdialog" aria-labelledby="bulk-account-confirm-title">
			<h3 id="bulk-account-confirm-title" class="mb-1 text-sm font-bold">
			{pendingBulkStatus ? 'Reactivate' : 'Deactivate'} {bulkTargetAccounts.length} selected account{bulkTargetAccounts.length === 1 ? '' : 's'}?
			</h3>
			<p class="mb-3 text-sm text-text-muted">
				{pendingBulkStatus
					? 'Reactivated accounts become available for new entries.'
					: 'Accounts remain in history and cannot be used for new entries while inactive.'}
			</p>
			<div class="flex gap-2">
				<button
					type="button"
					disabled={bulkUpdating || bulkTargetAccounts.length === 0}
					onclick={() => void confirmBulkStatus()}
					class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
				>
					{bulkUpdating ? 'Updating…' : 'Confirm'}
				</button>
				<button
					type="button"
					disabled={bulkUpdating}
					onclick={() => (pendingBulkStatus = null)}
					class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50"
				>
					Cancel
				</button>
			</div>
		</div>
	{/if}

	<div class="overflow-x-auto">
		<table class="w-full min-w-[50rem] border-collapse text-left text-sm">
			<thead>
				<tr class="border-b border-border text-xs text-text-muted">
					<th class="w-10 px-3 py-2 font-semibold">
						<input
							type="checkbox"
							checked={allPageSelected}
							disabled={accounts.length === 0 || bulkUpdating || pendingBulkStatus !== null}
							onchange={toggleCurrentPage}
							aria-label={allPageSelected ? 'Clear selection for this page' : 'Select all accounts on this page'}
							class="accent-primary"
						/>
					</th>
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
						<td class="px-3 py-2.5">
							<input
								type="checkbox"
								checked={selectedIds.includes(account.id)}
								disabled={bulkUpdating}
								onchange={(event) => toggleAccount(account.id, event.currentTarget.checked)}
								aria-label="Select {account.code} {account.name}"
								class="accent-primary"
							/>
						</td>
						<td class="px-3 py-2.5 font-mono text-xs">{account.code}</td>
						<td class="px-3 py-2.5 font-medium">
							<button
								type="button"
								onclick={() => onView(account)}
								class="text-left font-semibold text-primary hover:underline"
							>
								{account.name}
							</button>
						</td>
						<td class="px-3 py-2.5 capitalize text-text-muted">{account.type.replace('_', ' ')}</td>
						<td class="px-3 py-2.5 capitalize text-text-muted">{account.normalBalance}</td>
						<td class="px-3 py-2.5 text-text-muted">
							{account.isActive ? 'Active' : 'Inactive'}{account.isSystem ? ' · System' : ''}
						</td>
						<td class="px-3 py-2.5 text-right">
							<button
								type="button"
								onclick={() => onView(account)}
								class="rounded-md px-2 py-1 text-xs font-semibold text-primary hover:bg-surface-tint"
							>
								View
							</button>
							<button
								type="button"
								disabled={filtersChanged || filtering || bulkUpdating}
								onclick={() => onEdit(account)}
								class="rounded-md px-2 py-1 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
							>
								Edit
							</button>
						</td>
					</tr>
				{:else}
					<tr><td colspan="7" class="px-3 py-8 text-center text-sm text-text-muted">No accounts match these filters.</td></tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
		<p class="mb-0 text-xs text-text-muted" aria-live="polite">
			Page {page} · showing
			{totalCount === 0 ? 0 : (page - 1) * appliedPageSize + 1}–{Math.min(page * appliedPageSize, totalCount)}
			of {totalCount} matching account{totalCount === 1 ? '' : 's'}
		</p>
		<div class="flex gap-2">
			<button
				type="button"
				disabled={page <= 1 || filtersChanged || filtering || loadingNext || bulkUpdating}
				onclick={() => navigatePage(onPreviousPage)}
				aria-label="Go to previous account page"
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
			>
				Previous
			</button>
			<button
				type="button"
				disabled={filtersChanged || filtering || loadingNext || bulkUpdating || (!hasMore && page * appliedPageSize >= totalCount)}
				onclick={() => navigatePage(onNextPage)}
				aria-label="Go to next account page"
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
			>
				{loadingNext ? 'Loading…' : 'Next'}
			</button>
		</div>
	</div>
	{#if filtersChanged}
		<p class="mt-2 mb-0 text-xs text-text-muted">Apply your search or filter changes to refresh the results.</p>
	{/if}
</section>
