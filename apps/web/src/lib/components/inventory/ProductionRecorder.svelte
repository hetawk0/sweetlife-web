<script lang="ts">
	import { createProductionRun, type InventoryLocation, type ProductionInput } from '../../inventory-api';
	import type { Product } from '../../products-api';

	interface Props {
		companyId: string;
		products: Product[];
		locations: InventoryLocation[];
		productsHasMore: boolean;
		loading: boolean;
		saving: boolean;
		onSaveStart: () => void;
		onSaveEnd: () => void;
		onLoadMoreProducts: () => void;
		onSaved: () => Promise<void>;
	}

	let {
		companyId,
		products,
		locations,
		productsHasMore,
		loading,
		saving,
		onSaveStart,
		onSaveEnd,
		onLoadMoreProducts,
		onSaved
	}: Props = $props();
	let productId = $state('');
	let locationId = $state('');
	let productionDate = $state(localDate());
	let quantityProduced = $state('');
	let quantityWasted = $state('0');
	let wasteReason = $state('');
	let batchReference = $state('');
	let responsiblePerson = $state('');
	let notes = $state('');
	let error = $state('');
	let pendingPayload = '';
	let pendingIdempotencyKey = '';

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (saving) return;
		error = '';
		const produced = Number(quantityProduced);
		const wasted = Number(quantityWasted);
		if (
			!productId ||
			!locationId ||
			!productionDate ||
			!responsiblePerson.trim() ||
			!Number.isSafeInteger(produced) ||
			produced < 1 ||
			!Number.isSafeInteger(wasted) ||
			wasted < 0 ||
			wasted > produced
		) {
			error = 'Choose a product and location, then enter valid whole-unit quantities.';
			return;
		}
		if (wasted > 0 && !wasteReason.trim()) {
			error = 'Provide a reason for any damaged or wasted output.';
			return;
		}
		const input: ProductionInput = {
			productId,
			locationId,
			productionDate,
			quantityProduced: produced,
			quantityWasted: wasted,
			wasteReason: wasted > 0 ? wasteReason.trim() : '',
			batchReference: batchReference.trim(),
			responsiblePerson: responsiblePerson.trim(),
			notes: notes.trim()
		};
		const payload = JSON.stringify(input);
		if (payload !== pendingPayload) {
			pendingPayload = payload;
			pendingIdempotencyKey = crypto.randomUUID();
		}
		onSaveStart();
		try {
			await createProductionRun(companyId, input, pendingIdempotencyKey);
			await onSaved();
			productId = '';
			quantityProduced = '';
			quantityWasted = '0';
			wasteReason = '';
			batchReference = '';
			notes = '';
			pendingPayload = '';
			pendingIdempotencyKey = '';
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'The production record could not be saved. Check your connection and try again.';
		} finally {
			onSaveEnd();
		}
	}

	function localDate() {
		const now = new Date();
		const offset = now.getTimezoneOffset() * 60_000;
		return new Date(now.getTime() - offset).toISOString().slice(0, 10);
	}
</script>

<section id="production-records" class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="production-form-title">
	<div class="mb-4">
		<h2 id="production-form-title" class="mb-1 text-lg font-bold">Record production</h2>
		<p class="mb-0 text-sm text-text-muted">
			New records await approval. Approved output updates the selected warehouse balance.
		</p>
	</div>
	{#if products.length === 0}
		<p class="mb-0 rounded-lg border border-warning/40 bg-warning-bg p-3 text-sm text-text-muted" role="status">
			Add an active product in the <a href="/products" class="font-semibold text-primary underline">product catalogue</a> before recording production.
		</p>
	{:else}

	{#if error}
		<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
			{error}
		</p>
	{/if}

	<form class="grid gap-4" onsubmit={submit}>
		<div class="grid gap-4 sm:grid-cols-2">
			<label class="grid gap-1 text-xs font-semibold" for="production-product">
				Product
				<select
					id="production-product"
					bind:value={productId}
					required
					disabled={loading || products.length === 0}
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				>
					<option value="">Choose a product</option>
					{#each products as product (product.id)}
						<option value={product.id}>{product.sku} · {product.name} ({product.unit})</option>
					{/each}
				</select>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="production-location">
				Warehouse location
				<select
					id="production-location"
					bind:value={locationId}
					required
					disabled={loading || locations.length === 0}
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				>
					<option value="">Choose a location</option>
					{#each locations as location (location.id)}
						<option value={location.id}>{location.name}</option>
					{/each}
				</select>
			</label>
		</div>

		{#if productsHasMore}
			<div class="-mt-2 flex flex-wrap gap-2">
				<button type="button" disabled={loading} onclick={onLoadMoreProducts} class="text-xs font-semibold text-primary">
					Load more products
				</button>
			</div>
		{/if}

		<div class="grid gap-4 sm:grid-cols-3">
			<label class="grid gap-1 text-xs font-semibold" for="production-date">
				Production date
				<input
					id="production-date"
					type="date"
					bind:value={productionDate}
					required
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="production-quantity">
				Total output ({products.find((item) => item.id === productId)?.unit ?? 'units'})
				<input
					id="production-quantity"
					type="number"
					bind:value={quantityProduced}
					required
					min="1"
					max="1000000000"
					step="1"
					inputmode="numeric"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="production-waste">
				Wasted / damaged units
				<input
					id="production-waste"
					type="number"
					bind:value={quantityWasted}
					required
					min="0"
					max={quantityProduced || '1000000000'}
					step="1"
					inputmode="numeric"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
		</div>
		<p class="-mt-2 mb-0 text-xs text-text-muted">
			Stock increases by total output less wasted units after approval.
		</p>

		{#if Number(quantityWasted) > 0}
			<label class="grid gap-1 text-xs font-semibold" for="production-waste-reason">
				Waste or damage reason
				<input
					id="production-waste-reason"
					bind:value={wasteReason}
					required
					maxlength="500"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
		{/if}

		<div class="grid gap-4 sm:grid-cols-2">
			<label class="grid gap-1 text-xs font-semibold" for="production-batch">
				Shift / batch reference
				<input
					id="production-batch"
					bind:value={batchReference}
					maxlength="120"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="production-responsible">
				Responsible person
				<input
					id="production-responsible"
					bind:value={responsiblePerson}
					required
					maxlength="160"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
		</div>
		<label class="grid gap-1 text-xs font-semibold" for="production-notes">
			Notes
			<textarea
				id="production-notes"
				bind:value={notes}
				maxlength="2000"
				rows="2"
				class="rounded-lg border border-border-input bg-bg px-3 py-2 text-sm font-normal"
			></textarea>
		</label>

		<button
			type="submit"
			disabled={saving || loading || products.length === 0 || locations.length === 0}
			class="min-h-10 justify-self-start rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
		>
			{saving ? 'Saving…' : 'Save draft for approval'}
		</button>
	</form>
	{/if}
</section>
