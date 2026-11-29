<script lang="ts">
	import type { AgentStockBalance } from '../../agent-stock-api';

	interface Props {
		balances: AgentStockBalance[];
		loading: boolean;
		page: number;
		pageSize: number;
		totalCount: number;
		hasPrevious: boolean;
		hasNext: boolean;
		onPage: (direction: -1 | 1) => void;
	}

	let { balances, loading, page, pageSize, totalCount, hasPrevious, hasNext, onPage }: Props = $props();
</script>

<section class="rounded-xl border border-border bg-surface shadow-sm" aria-labelledby="agent-stock-title">
	<div class="flex flex-wrap items-start justify-between gap-3 border-b border-border p-5 max-sm:p-4">
		<div>
			<h2 id="agent-stock-title" class="mb-1 text-lg font-bold">Agent stock balance</h2>
			<p class="m-0 text-sm text-text-muted">{totalCount} products with stock activity</p>
		</div>
		<div class="flex items-center gap-2 text-sm">
			<button type="button" class="min-h-9 rounded-lg border border-border px-3 font-semibold disabled:opacity-40" disabled={!hasPrevious || loading} onclick={() => onPage(-1)}>Previous</button>
			<span class="text-xs text-text-muted">Page {page}</span>
			<button type="button" class="min-h-9 rounded-lg border border-border px-3 font-semibold disabled:opacity-40" disabled={!hasNext || loading} onclick={() => onPage(1)}>Next</button>
		</div>
	</div>
	{#if loading && balances.length === 0}
		<p class="p-5 text-sm text-text-muted" role="status">Loading agent stock…</p>
	{:else if balances.length === 0}
		<p class="p-5 text-sm text-text-muted">No stock movements have been posted for this agent yet.</p>
	{:else}
		<div class="overflow-x-auto">
			<table class="w-full min-w-[32rem] text-left text-sm">
				<thead class="bg-bg text-xs uppercase text-text-muted">
					<tr><th class="px-4 py-3">SKU</th><th class="px-4 py-3">Product</th><th class="px-4 py-3">Unit</th><th class="px-4 py-3 text-right">On hand</th></tr>
				</thead>
				<tbody>
					{#each balances as balance (balance.productId)}
						<tr class="border-t border-border">
							<td class="px-4 py-3 font-semibold">{balance.productSku}</td>
							<td class="px-4 py-3">{balance.productName}</td>
							<td class="px-4 py-3">{balance.unit}</td>
							<td class="px-4 py-3 text-right tabular-nums">{balance.quantityOnHand}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
	<div class="flex items-center justify-between border-t border-border px-5 py-3 text-xs text-text-muted max-sm:px-4">
		<span>Showing {totalCount === 0 ? 0 : (page - 1) * pageSize + 1}–{Math.min(page * pageSize, totalCount)} of {totalCount}</span>
		{#if loading}<span role="status">Updating…</span>{/if}
	</div>
</section>
