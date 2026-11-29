<script lang="ts">
	import type { AgentIssueInput, ActiveAgent } from '../../agent-stock-api';
	import type { InventoryLocation } from '../../inventory-api';
	import type { Product } from '../../products-api';

	interface Props {
		agents: ActiveAgent[];
		locations: InventoryLocation[];
		products: Product[];
		loadingMore: 'agents' | 'locations' | 'products' | '';
		hasMoreAgents: boolean;
		hasMoreLocations: boolean;
		hasMoreProducts: boolean;
		saving: boolean;
		onLoadMore: (kind: 'agents' | 'locations' | 'products') => void;
		onSubmit: (input: AgentIssueInput) => Promise<void>;
	}

	let {
		agents,
		locations,
		products,
		loadingMore,
		hasMoreAgents,
		hasMoreLocations,
		hasMoreProducts,
		saving,
		onLoadMore,
		onSubmit
	}: Props = $props();
	let agentUserId = $state('');
	let locationId = $state('');
	let issueDate = $state(new Date().toISOString().slice(0, 10));
	let lines = $state([{ productId: '', quantity: '1' }]);
	let error = $state('');

	let selectedProductIds = $derived(lines.map((line) => line.productId).filter(Boolean));
	let hasMissingProducts = $derived(lines.some((line) => !line.productId));

	function addLine() {
		if (lines.length < 50) lines = [...lines, { productId: '', quantity: '1' }];
	}

	function removeLine(index: number) {
		lines = lines.filter((_, lineIndex) => lineIndex !== index);
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		const parsedLines = lines.map((line) => ({
			productId: line.productId,
			issuedQuantity: Number(line.quantity)
		}));
		if (
			!agentUserId ||
			!locationId ||
			!issueDate ||
			parsedLines.some((line) => !line.productId || !Number.isSafeInteger(line.issuedQuantity) || line.issuedQuantity < 1) ||
			new Set(parsedLines.map((line) => line.productId)).size !== parsedLines.length
		) {
			error = 'Choose an agent, location, and unique products with valid quantities.';
			return;
		}
		try {
			await onSubmit({ agentUserId, locationId, issueDate, lines: parsedLines });
			lines = [{ productId: '', quantity: '1' }];
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'The stock issue could not be saved.';
		}
	}
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="agent-issue-form-title">
	<div class="mb-4">
		<h2 id="agent-issue-form-title" class="mb-1 text-lg font-bold">Issue warehouse stock</h2>
		<p class="mb-0 text-sm text-text-muted">
			Warehouse stock is reduced at dispatch. Agent stock is credited after actual receipt is confirmed.
		</p>
	</div>

	<form class="grid gap-4" onsubmit={submit}>
		<div class="grid gap-3 sm:grid-cols-3">
			<div class="grid gap-1">
				<label for="issue-agent" class="text-xs font-semibold">Agent</label>
				<div class="flex gap-2">
					<select id="issue-agent" bind:value={agentUserId} required class="min-h-10 min-w-0 flex-1 rounded-lg border border-border-input bg-bg px-3 text-sm">
						<option value="">Select an agent</option>
						{#each agents as agent (agent.userId)}
							<option value={agent.userId}>{agent.fullName}</option>
						{/each}
					</select>
					{#if hasMoreAgents}
						<button type="button" class="rounded-lg border border-border px-2 text-xs font-semibold" disabled={loadingMore !== '' || saving} onclick={() => onLoadMore('agents')}>
							{loadingMore === 'agents' ? '…' : 'More'}
						</button>
					{/if}
				</div>
			</div>
			<div class="grid gap-1">
				<label for="issue-location" class="text-xs font-semibold">Warehouse</label>
				<div class="flex gap-2">
					<select id="issue-location" bind:value={locationId} required class="min-h-10 min-w-0 flex-1 rounded-lg border border-border-input bg-bg px-3 text-sm">
						<option value="">Select a location</option>
						{#each locations as location (location.id)}
							<option value={location.id}>{location.name}</option>
						{/each}
					</select>
					{#if hasMoreLocations}
						<button type="button" class="rounded-lg border border-border px-2 text-xs font-semibold" disabled={loadingMore !== '' || saving} onclick={() => onLoadMore('locations')}>
							{loadingMore === 'locations' ? '…' : 'More'}
						</button>
					{/if}
				</div>
			</div>
			<label for="issue-date" class="grid gap-1 text-xs font-semibold">
				Issue date
				<input id="issue-date" type="date" bind:value={issueDate} required class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
			</label>
		</div>

		<div class="grid gap-2">
			<div class="flex items-center justify-between gap-3">
				<h3 class="m-0 text-sm font-bold">Products and quantities</h3>
				{#if hasMoreProducts}
					<button type="button" class="text-xs font-semibold text-primary underline" disabled={loadingMore !== '' || saving} onclick={() => onLoadMore('products')}>
						{loadingMore === 'products' ? 'Loading…' : 'Load more products'}
					</button>
				{/if}
			</div>
			{#each lines as line, index (index)}
				<div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_8rem_auto]">
					<label class="sr-only" for={`issue-product-${index}`}>Product {index + 1}</label>
					<select id={`issue-product-${index}`} bind:value={line.productId} required class="min-h-10 min-w-0 rounded-lg border border-border-input bg-bg px-3 text-sm">
						<option value="">Select a product</option>
						{#each products.filter((product) => product.id === line.productId || !selectedProductIds.includes(product.id)) as product (product.id)}
							<option value={product.id}>{product.sku} · {product.name}</option>
						{/each}
					</select>
					<label class="sr-only" for={`issue-quantity-${index}`}>Quantity for product {index + 1}</label>
					<input id={`issue-quantity-${index}`} bind:value={line.quantity} type="number" min="1" max="1000000000" step="1" required class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm" />
					<button type="button" aria-label={`Remove product ${index + 1}`} class="min-h-10 rounded-lg border border-border px-3 text-sm font-semibold text-danger disabled:opacity-40" disabled={lines.length === 1 || saving} onclick={() => removeLine(index)}>Remove</button>
				</div>
			{/each}
			<button type="button" class="min-h-9 justify-self-start rounded-lg border border-border px-3 text-xs font-semibold text-primary disabled:opacity-50" disabled={lines.length >= 50 || saving || hasMissingProducts} onclick={addLine}>
				Add product line
			</button>
		</div>
		{#if error}
			<p class="m-0 text-sm text-danger" role="alert">{error}</p>
		{/if}
		<button type="submit" class="min-h-10 justify-self-start rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50" disabled={saving || agents.length === 0 || locations.length === 0 || products.length === 0}>
			{saving ? 'Issuing…' : 'Issue stock'}
		</button>
	</form>
</section>
