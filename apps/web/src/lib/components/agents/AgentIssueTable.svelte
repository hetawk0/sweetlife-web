<script lang="ts">
	import type { AgentStockIssue } from '../../agent-stock-api';

	interface Props {
		issues: AgentStockIssue[];
		selectedIssueId: string;
		loading: boolean;
		page: number;
		pageSize: number;
		totalCount: number;
		hasPrevious: boolean;
		hasNext: boolean;
		onSelect: (issue: AgentStockIssue) => void;
		onPage: (direction: -1 | 1) => void;
	}

	let {
		issues,
		selectedIssueId,
		loading,
		page,
		pageSize,
		totalCount,
		hasPrevious,
		hasNext,
		onSelect,
		onPage
	}: Props = $props();

	function statusLabel(status: AgentStockIssue['status']) {
		if (status === 'awaiting_receipt') return 'Awaiting receipt';
		if (status === 'received_variance') return 'Received with variance';
		return 'Received';
	}
</script>

<section class="rounded-xl border border-border bg-surface shadow-sm" aria-labelledby="agent-issues-title">
	<div class="flex flex-wrap items-start justify-between gap-3 border-b border-border p-5 max-sm:p-4">
		<div>
			<h2 id="agent-issues-title" class="mb-1 text-lg font-bold">Stock issues</h2>
			<p class="m-0 text-sm text-text-muted">{totalCount} matching issue{totalCount === 1 ? '' : 's'}</p>
		</div>
		<div class="flex items-center gap-2 text-sm">
			<button type="button" class="min-h-9 rounded-lg border border-border px-3 font-semibold disabled:opacity-40" disabled={!hasPrevious || loading} onclick={() => onPage(-1)}>Previous</button>
			<span class="text-xs text-text-muted">Page {page}</span>
			<button type="button" class="min-h-9 rounded-lg border border-border px-3 font-semibold disabled:opacity-40" disabled={!hasNext || loading} onclick={() => onPage(1)}>Next</button>
		</div>
	</div>
	{#if loading && issues.length === 0}
		<p class="p-5 text-sm text-text-muted" role="status">Loading issues…</p>
	{:else if issues.length === 0}
		<p class="p-5 text-sm text-text-muted">No stock issues match these filters.</p>
	{:else}
		<div class="overflow-x-auto">
			<table class="w-full min-w-[44rem] text-left text-sm">
				<thead class="bg-bg text-xs uppercase text-text-muted">
					<tr>
						<th class="px-4 py-3">Issue date</th>
						<th class="px-4 py-3">Agent</th>
						<th class="px-4 py-3">Warehouse</th>
						<th class="px-4 py-3">Items / quantity</th>
						<th class="px-4 py-3">Status</th>
						<th class="px-4 py-3"><span class="sr-only">Actions</span></th>
					</tr>
				</thead>
				<tbody>
					{#each issues as issue (issue.id)}
						<tr class="border-t border-border">
							<td class="px-4 py-3">{issue.issueDate}</td>
							<td class="px-4 py-3 font-semibold">{issue.agentName}</td>
							<td class="px-4 py-3">{issue.locationName}</td>
							<td class="px-4 py-3">{issue.lineCount} / {issue.totalIssuedQuantity}</td>
							<td class="px-4 py-3">{statusLabel(issue.status)}</td>
							<td class="px-4 py-3">
								<button type="button" class="font-semibold text-primary underline" aria-pressed={selectedIssueId === issue.id} onclick={() => onSelect(issue)}>
									{selectedIssueId === issue.id ? 'Selected' : 'Review'}
								</button>
							</td>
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
