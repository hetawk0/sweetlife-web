<script lang="ts">
	import type { Contact, ContactStatus, ContactType } from '../../contacts-api';

	interface Props {
		type: ContactType;
		contacts: Contact[];
		baseCurrency: 'USD' | 'LRD';
		search: string;
		status: ContactStatus;
		pageSize: number;
		page: number;
		totalCount: number;
		hasMore: boolean;
		loading: boolean;
		filtersChanged: boolean;
		canManage: boolean;
		onSearchChange: (value: string) => void;
		onStatusChange: (value: ContactStatus) => void;
		onPageSizeChange: (value: number) => void;
		onApply: (event: SubmitEvent) => void;
		onPrevious: () => void;
		onNext: () => void;
		onCreate: () => void;
		onEdit: (contact: Contact) => void;
	}

	let {
		type,
		contacts,
		baseCurrency,
		search,
		status,
		pageSize,
		page,
		totalCount,
		hasMore,
		loading,
		filtersChanged,
		canManage,
		onSearchChange,
		onStatusChange,
		onPageSizeChange,
		onApply,
		onPrevious,
		onNext,
		onCreate,
		onEdit
	}: Props = $props();

	function formatMoney(minor: number): string {
		return new Intl.NumberFormat(undefined, {
			style: 'currency',
			currency: baseCurrency,
			minimumFractionDigits: 2,
			maximumFractionDigits: 2
		}).format(minor / 100);
	}

	function updateStatus(value: string) {
		if (value === 'active' || value === 'inactive' || value === 'all') onStatusChange(value);
	}

	function updatePageSize(value: string) {
		const size = Number(value);
		if ([30, 50, 100, 200].includes(size)) onPageSizeChange(size);
	}
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="contacts-title">
	<div class="mb-4 flex flex-wrap items-start justify-between gap-3">
		<div>
			<h2 id="contacts-title" class="mb-1 text-lg font-bold">
				{type === 'customer' ? 'Customers' : 'Suppliers'}
			</h2>
			<p class="mb-0 text-sm text-text-muted">
				{type === 'customer'
					? `Credit limits are shown in ${baseCurrency}.`
					: 'Supplier records are kept separate from customer accounts.'}
			</p>
		</div>
		{#if canManage}
			<button
				type="button"
				disabled={loading}
				onclick={onCreate}
				class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
			>
				Add {type}
			</button>
		{/if}
	</div>

	<form class="mb-4 grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_12rem_8rem_auto]" onsubmit={onApply}>
		<label class="grid gap-1 text-xs font-semibold" for="contact-search">
			Search {type}s
			<input
				id="contact-search"
				value={search}
				maxlength="100"
				disabled={loading}
				oninput={(event) => onSearchChange(event.currentTarget.value)}
				placeholder="Name, phone, or email"
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			/>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="contact-status">
			Status
			<select
				id="contact-status"
				value={status}
				disabled={loading}
				onchange={(event) => updateStatus(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			>
				<option value="active">Active</option>
				<option value="inactive">Inactive</option>
				<option value="all">All statuses</option>
			</select>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="contact-page-size">
			Rows per page
			<select
				id="contact-page-size"
				value={pageSize}
				disabled={loading}
				onchange={(event) => updatePageSize(event.currentTarget.value)}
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
			disabled={loading || !filtersChanged}
			class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
		>
			{loading ? 'Loading…' : 'Apply'}
		</button>
	</form>

	<div class="overflow-x-auto">
		<table class="w-full min-w-[48rem] border-collapse text-left text-sm">
			<thead>
				<tr class="border-b border-border text-xs text-text-muted">
					<th class="px-3 py-2 font-semibold">Name</th>
					<th class="px-3 py-2 font-semibold">Phone</th>
					<th class="px-3 py-2 font-semibold">Email</th>
					<th class="px-3 py-2 font-semibold">Address</th>
					{#if type === 'customer'}
						<th class="px-3 py-2 text-right font-semibold">Credit limit ({baseCurrency})</th>
					{/if}
					<th class="px-3 py-2 text-right font-semibold">Terms</th>
					<th class="px-3 py-2 font-semibold">Status</th>
					{#if canManage}<th class="px-3 py-2 text-right font-semibold">Actions</th>{/if}
				</tr>
			</thead>
			<tbody>
				{#each contacts as contact (contact.id)}
					<tr class="border-b border-border last:border-0">
						<td class="px-3 py-2.5 font-medium">{contact.name}</td>
						<td class="px-3 py-2.5 text-text-muted">{contact.phone || '—'}</td>
						<td class="px-3 py-2.5 text-text-muted">{contact.email || '—'}</td>
						<td class="max-w-64 truncate px-3 py-2.5 text-text-muted">{contact.address || '—'}</td>
						{#if type === 'customer'}
							<td class="px-3 py-2.5 text-right tabular-nums">{formatMoney(contact.creditLimitMinor)}</td>
						{/if}
						<td class="px-3 py-2.5 text-right tabular-nums">{contact.paymentTermsDays} days</td>
						<td class="px-3 py-2.5 text-text-muted">{contact.isActive ? 'Active' : 'Inactive'}</td>
						{#if canManage}
							<td class="px-3 py-2.5 text-right">
								<button
									type="button"
									disabled={loading}
									onclick={() => onEdit(contact)}
									class="rounded-md px-2 py-1 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
								>
									Edit
								</button>
							</td>
						{/if}
					</tr>
				{:else}
					<tr>
						<td colspan={canManage ? (type === 'customer' ? 8 : 7) : type === 'customer' ? 7 : 6} class="px-3 py-8 text-center text-sm text-text-muted">
							{loading ? `Loading ${type}s…` : `No ${type}s match these filters.`}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
		<p class="mb-0 text-xs text-text-muted" aria-live="polite">
			Page {page} · showing {contacts.length} {type}{contacts.length === 1 ? '' : 's'}
			· {totalCount} matching {type}{totalCount === 1 ? '' : 's'}
		</p>
		<div class="flex gap-2">
			<button
				type="button"
				disabled={loading || page <= 1 || filtersChanged}
				onclick={onPrevious}
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50"
			>
				Previous
			</button>
			<button
				type="button"
				disabled={loading || filtersChanged || !hasMore}
				onclick={onNext}
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50"
			>
				Next
			</button>
		</div>
	</div>
</section>
