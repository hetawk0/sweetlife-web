<script lang="ts">
	import type { AgentReceiptInput, AgentStockIssue } from '../../agent-stock-api';

	interface Props {
		issue: AgentStockIssue | null;
		saving: boolean;
		onSubmit: (input: AgentReceiptInput) => Promise<void>;
	}

	let { issue, saving, onSubmit }: Props = $props();
	let quantities = $state<Record<string, string>>({});
	let varianceReason = $state('');
	let error = $state('');
	let lines = $derived(issue?.lines ?? []);
	let hasVariance = $derived(
		lines.some((line) => quantities[line.productId] !== String(line.issuedQuantity))
	);

	$effect(() => {
		quantities = Object.fromEntries(
			lines.map((line) => [line.productId, String(line.issuedQuantity)])
		);
		varianceReason = '';
		error = '';
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!issue || issue.status !== 'awaiting_receipt') return;
		error = '';
		const receivedLines = lines.map((line) => ({
			productId: line.productId,
			receivedQuantity: Number(quantities[line.productId])
		}));
		if (
			receivedLines.some(
				(line) => !Number.isSafeInteger(line.receivedQuantity) || line.receivedQuantity < 0
			) ||
			(hasVariance && !varianceReason.trim())
		) {
			error = hasVariance
				? 'Enter a reason for the quantity variance and valid received quantities.'
				: 'Enter valid received quantities.';
			return;
		}
		try {
			await onSubmit({
				lines: receivedLines,
				...(hasVariance ? { varianceReason: varianceReason.trim() } : {})
			});
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'The receipt could not be confirmed.';
		}
	}
</script>

{#if issue}
	<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="receipt-title">
		<div class="mb-4">
			<h2 id="receipt-title" class="mb-1 text-lg font-bold">Confirm agent receipt</h2>
			<p class="mb-0 text-sm text-text-muted">
				{issue.agentName} · Issue {issue.issueDate} · {issue.locationName}
			</p>
		</div>
		{#if issue.status !== 'awaiting_receipt'}
			<p class="mb-0 rounded-lg bg-bg p-3 text-sm text-text-muted">
				This issue was received{issue.status === 'received_variance' ? ' with a recorded variance' : ''}.
				{#if issue.receiptVarianceReason}<span class="mt-1 block">Reason: {issue.receiptVarianceReason}</span>{/if}
			</p>
		{:else}
			<form class="grid gap-3" onsubmit={submit}>
				<div class="overflow-x-auto rounded-lg border border-border">
					<table class="w-full min-w-[34rem] text-left text-sm">
						<thead class="bg-bg text-xs uppercase text-text-muted">
							<tr><th class="px-3 py-2">Product</th><th class="px-3 py-2">Issued</th><th class="px-3 py-2">Actually received</th></tr>
						</thead>
						<tbody>
							{#each lines as line (line.productId)}
								<tr class="border-t border-border">
									<td class="px-3 py-2"><strong>{line.productSku}</strong><span class="block text-xs text-text-muted">{line.productName}</span></td>
									<td class="px-3 py-2">{line.issuedQuantity} {line.unit}</td>
									<td class="px-3 py-2">
										<label class="sr-only" for={`receipt-${line.productId}`}>Actual quantity received for {line.productName}</label>
										<input id={`receipt-${line.productId}`} type="number" min="0" max={line.issuedQuantity} step="1" required bind:value={quantities[line.productId]} class="min-h-9 w-32 rounded-lg border border-border-input bg-bg px-2" />
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				{#if hasVariance}
					<label class="grid gap-1 text-xs font-semibold" for="receipt-variance-reason">
						Variance reason <span class="font-normal text-text-muted">Required when actual quantities differ.</span>
						<textarea id="receipt-variance-reason" bind:value={varianceReason} required minlength="1" maxlength="500" rows="2" class="rounded-lg border border-border-input bg-bg px-3 py-2 text-sm font-normal"></textarea>
					</label>
				{/if}
				{#if error}<p class="m-0 text-sm text-danger" role="alert">{error}</p>{/if}
				<button type="submit" class="min-h-10 justify-self-start rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50" disabled={saving || lines.length === 0}>
					{saving ? 'Confirming…' : 'Confirm receipt'}
				</button>
			</form>
		{/if}
	</section>
{/if}
