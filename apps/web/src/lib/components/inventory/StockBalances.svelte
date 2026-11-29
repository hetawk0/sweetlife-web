<script lang="ts">
	import type { StockBalance } from '../../inventory-api';

	interface Props {
		items: StockBalance[];
		search: string;
		status: 'active' | 'inactive' | 'all';
		pageSize: number;
		page: number;
		totalCount: number;
		hasMore: boolean;
		loading: boolean;
		filtersChanged: boolean;
		onSearchChange: (value: string) => void;
		onStatusChange: (value: 'active' | 'inactive' | 'all') => void;
		onPageSizeChange: (value: number) => void;
		onApply: (event: SubmitEvent) => void;
		onPrevious: () => void;
		onNext: () => void;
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
		onSearchChange,
		onStatusChange,
		onPageSizeChange,
		onApply,
		onPrevious,
		onNext
	}: Props = $props();

	function updateStatus(value: string) {
		if (value === 'active' || value === 'inactive' || value === 'all') onStatusChange(value);
	}

	function updatePageSize(value: string) {
		const size = Number(value);
		if ([30, 50, 100, 200].includes(size)) onPageSizeChange(size);
	}
</script>

<section id="stock-overview" class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="stock-title">
	<div class="mb-4">
		<h2 id="stock-title" class="mb-1 text-lg font-bold">Stock on hand</h2>
		<p class="mb-0 text-sm text-text-muted">
			Balances are calculated from approved stock movements. Pending production is not included.
		</p>
	</div>

	<form class="mb-4 grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_12rem_8rem_auto]" onsubmit={onApply}>
		<label class="grid gap-1 text-xs font-semibold" for="stock-search">
			Search products
			<input
				id="stock-search"
				value={search}
				maxlength="100"
				disabled={loading}
				oninput={(event) => onSearchChange(event.currentTarget.value)}
				placeholder="SKU or product name"
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			/>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="stock-status">
			Product status
			<select
				id="stock-status"
				value={status}
				disabled={loading}
				onchange={(event) => updateStatus(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			>
				<option value="all">All products</option>
				<option value="active">Active</option>
				<option value="inactive">Inactive</option>
			</select>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="stock-page-size">
			Rows per page
			<select
				id="stock-page-size"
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
		<table class="w-full min-w-[32rem] border-collapse text-left text-sm">
			<thead>
				<tr class="border-b border-border text-xs text-text-muted">
					<th class="px-3 py-2 font-semibold">SKU</th>
					<th class="px-3 py-2 font-semibold">Product</th>
					<th class="px-3 py-2 font-semibold">Unit</th>
					<th class="px-3 py-2 text-right font-semibold">Quantity on hand</th>
				</tr>
			</thead>
			<tbody>
				{#each items as item (item.productId)}
					<tr class="border-b border-border last:border-0">
						<td class="px-3 py-2.5 font-mono text-xs">{item.sku}</td>
						<td class="px-3 py-2.5 font-medium">{item.productName}</td>
						<td class="px-3 py-2.5 text-text-muted">{item.unit}</td>
						<td class="px-3 py-2.5 text-right font-semibold tabular-nums">{item.quantityOnHand}</td>
					</tr>
				{:else}
					<tr>
						<td colspan="4" class="px-3 py-8 text-center text-sm text-text-muted">
							{loading ? 'Loading stock balances…' : 'No products match these filters.'}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
		<p class="mb-0 text-xs text-text-muted" aria-live="polite">
			Page {page} · {items.length} product{items.length === 1 ? '' : 's'} on this page ·
			{totalCount} matching product{totalCount === 1 ? '' : 's'}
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
