<script lang="ts">
	import type { ProductionRun } from '../../inventory-api';

	interface Props {
		items: ProductionRun[];
		search: string;
		status: 'draft' | 'approved' | 'all';
		pageSize: number;
		page: number;
		totalCount: number;
		hasMore: boolean;
		loading: boolean;
		filtersChanged: boolean;
		canApprove: boolean;
		approvingId: string;
		onSearchChange: (value: string) => void;
		onStatusChange: (value: 'draft' | 'approved' | 'all') => void;
		onPageSizeChange: (value: number) => void;
		onApply: (event: SubmitEvent) => void;
		onPrevious: () => void;
		onNext: () => void;
		onApprove: (run: ProductionRun) => void;
	}

	let {
		items,
		search,
		status,
		pageSize,
		page,
		totalCount,
		hasMore,
		loading,
		filtersChanged,
		canApprove,
		approvingId,
		onSearchChange,
		onStatusChange,
		onPageSizeChange,
		onApply,
		onPrevious,
		onNext,
		onApprove
	}: Props = $props();

	function updateStatus(value: string) {
		if (value === 'draft' || value === 'approved' || value === 'all') onStatusChange(value);
	}

	function updatePageSize(value: string) {
		const size = Number(value);
		if ([30, 50, 100, 200].includes(size)) onPageSizeChange(size);
	}

	function formatDate(value: string) {
		const [year, month, day] = value.split('-').map(Number);
		return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(
			new Date(year, month - 1, day)
		);
	}
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="production-list-title">
	<div class="mb-4">
		<h2 id="production-list-title" class="mb-1 text-lg font-bold">Production records</h2>
		<p class="mb-0 text-sm text-text-muted">
			Review drafts and confirm approved output has entered the warehouse stock ledger.
		</p>
	</div>

	<form class="mb-4 grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_12rem_8rem_auto]" onsubmit={onApply}>
		<label class="grid gap-1 text-xs font-semibold" for="production-search">
			Search production records
			<input
				id="production-search"
				value={search}
				maxlength="100"
				disabled={loading}
				oninput={(event) => onSearchChange(event.currentTarget.value)}
				placeholder="SKU, batch, product, or person"
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			/>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="production-status">
			Approval status
			<select
				id="production-status"
				value={status}
				disabled={loading}
				onchange={(event) => updateStatus(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			>
				<option value="all">All records</option>
				<option value="draft">Pending approval</option>
				<option value="approved">Approved</option>
			</select>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="production-page-size">
			Rows per page
			<select
				id="production-page-size"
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
		<table class="w-full min-w-[68rem] border-collapse text-left text-sm">
			<thead>
				<tr class="border-b border-border text-xs text-text-muted">
					<th class="px-3 py-2 font-semibold">Date / batch</th>
					<th class="px-3 py-2 font-semibold">Product</th>
					<th class="px-3 py-2 font-semibold">Location</th>
					<th class="px-3 py-2 text-right font-semibold">Produced</th>
					<th class="px-3 py-2 text-right font-semibold">Wasted</th>
					<th class="px-3 py-2 font-semibold">Responsible person</th>
					<th class="px-3 py-2 font-semibold">Status</th>
					{#if canApprove}<th class="px-3 py-2 text-right font-semibold">Action</th>{/if}
				</tr>
			</thead>
			<tbody>
				{#each items as item (item.id)}
					<tr class="border-b border-border last:border-0 align-top">
						<td class="px-3 py-2.5">
							<span class="block">{formatDate(item.productionDate)}</span>
							{#if item.batchReference}
								<span class="mt-1 block font-mono text-xs text-text-muted">{item.batchReference}</span>
							{/if}
						</td>
						<td class="px-3 py-2.5">
							<span class="block font-medium">{item.productName}</span>
							<span class="mt-1 block font-mono text-xs text-text-muted">{item.productSku}</span>
						</td>
						<td class="px-3 py-2.5 text-text-muted">{item.locationName}</td>
						<td class="px-3 py-2.5 text-right tabular-nums">{item.quantityProduced}</td>
						<td class="px-3 py-2.5 text-right tabular-nums">
							{item.quantityWasted}
							{#if item.wasteReason}<span class="mt-1 block max-w-36 text-xs text-text-muted">{item.wasteReason}</span>{/if}
						</td>
						<td class="px-3 py-2.5">{item.responsiblePerson}</td>
						<td class="px-3 py-2.5">
							<span class={item.status === 'approved' ? 'text-success' : 'text-warning'}>
								{item.status === 'approved' ? 'Approved' : 'Pending approval'}
							</span>
						</td>
						{#if canApprove}
							<td class="px-3 py-2.5 text-right">
								{#if item.status === 'draft'}
									<button
										type="button"
										disabled={loading || approvingId !== ''}
										onclick={() => onApprove(item)}
										class="rounded-md px-2 py-1 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
									>
										{approvingId === item.id ? 'Approving…' : 'Approve'}
									</button>
								{:else}
									<span class="text-xs text-text-muted">Stock posted</span>
								{/if}
							</td>
						{/if}
					</tr>
					{#if item.notes}
						<tr class="border-b border-border last:border-0">
							<td colspan={canApprove ? 8 : 7} class="px-3 pb-3 pt-0 text-xs text-text-muted">
								Notes: {item.notes}
							</td>
						</tr>
					{/if}
				{:else}
					<tr>
						<td colspan={canApprove ? 8 : 7} class="px-3 py-8 text-center text-sm text-text-muted">
							{loading ? 'Loading production records…' : 'No production records match these filters.'}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
		<p class="mb-0 text-xs text-text-muted" aria-live="polite">
			Page {page} · {items.length} record{items.length === 1 ? '' : 's'} on this page ·
			{totalCount} matching record{totalCount === 1 ? '' : 's'}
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
