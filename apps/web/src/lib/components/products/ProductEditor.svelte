<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import {
		createProduct,
		updateProduct,
		type Product,
		type ProductInput
	} from '../../products-api';

	interface Props {
		companyId: string;
		baseCurrency: 'USD' | 'LRD';
		product: Product | null;
		onClose: () => void;
		onSaved: (product: Product, created: boolean) => Promise<void>;
	}

	let { companyId, baseCurrency, product, onClose, onSaved }: Props = $props();
	const initialProduct = untrack(() => product);
	let dialog: HTMLDialogElement;
	let sku = $state(initialProduct?.sku ?? '');
	let name = $state(initialProduct?.name ?? '');
	let packageSize = $state(initialProduct?.packageSize ?? '');
	let unit = $state(initialProduct?.unit ?? '');
	let priceUSD = $state(formatInputMoney(initialProduct?.priceUsdMinor ?? null));
	let priceLRD = $state(formatInputMoney(initialProduct?.priceLrdMinor ?? null));
	let unitCost = $state(formatInputMoney(initialProduct?.unitCostMinor ?? null));
	let isActive = $state(initialProduct?.isActive ?? true);
	let saving = $state(false);
	let error = $state('');
	let pendingPayload = '';
	let pendingIdempotencyKey = '';

	onMount(() => {
		dialog.showModal();
		return () => {
			if (dialog.open) dialog.close();
		};
	});

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving) return;
		error = '';
		const priceUsdMinor = parseMoney(priceUSD);
		const priceLrdMinor = parseMoney(priceLRD);
		const unitCostMinor = parseMoney(unitCost);
		if (
			(priceUSD.trim() !== '' && priceUsdMinor === null) ||
			(priceLRD.trim() !== '' && priceLrdMinor === null) ||
			(unitCost.trim() !== '' && unitCostMinor === null)
		) {
			error = 'Enter each price as a non-negative amount with no more than two decimal places.';
			return;
		}
		const input: ProductInput = {
			sku,
			name,
			packageSize,
			unit,
			priceUsdMinor,
			priceLrdMinor,
			unitCostMinor
		};
		const body = JSON.stringify(product ? { ...input, isActive } : input);
		if (body !== pendingPayload) {
			pendingPayload = body;
			pendingIdempotencyKey = crypto.randomUUID();
		}
		saving = true;
		try {
			const saved = product
				? await updateProduct(
						companyId,
						product.id,
						{ ...input, isActive },
						pendingIdempotencyKey
					)
				: await createProduct(companyId, input, pendingIdempotencyKey);
			await onSaved(saved, !product);
			pendingPayload = '';
			pendingIdempotencyKey = '';
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'The product could not be saved. Check your connection and try again.';
		} finally {
			saving = false;
		}
	}

	function parseMoney(value: string): number | null {
		const normalized = value.trim();
		if (!normalized) return null;
		if (!/^\d{1,13}(\.\d{1,2})?$/.test(normalized)) return null;
		const [whole, fraction = ''] = normalized.split('.');
		const minor = Number(whole) * 100 + Number(fraction.padEnd(2, '0'));
		return Number.isSafeInteger(minor) && minor <= 9_000_000_000_000_000 ? minor : null;
	}

	function formatInputMoney(value: number | null): string {
		return value === null ? '' : (value / 100).toFixed(2);
	}
</script>

<dialog
	bind:this={dialog}
	aria-modal="true"
	aria-labelledby="product-editor-title"
	onclose={onClose}
	class="fixed inset-0 z-50 m-auto grid max-h-[calc(100vh-2rem)] w-[calc(100%-2rem)] max-w-2xl overflow-y-auto rounded-xl border border-border bg-surface p-6 shadow-xl backdrop:bg-black/50 max-sm:p-4"
>
	<div class="mb-5 flex items-start justify-between gap-3">
		<div>
			<h2 id="product-editor-title" class="mb-1 text-xl font-bold">
				{product ? 'Edit product' : 'Add product'}
			</h2>
			<p class="mb-0 text-sm text-text-muted">
				Prices and unit cost can be left blank until confirmed. Cost is recorded in {baseCurrency}.
			</p>
		</div>
		<button
			type="button"
			onclick={onClose}
			aria-label="Close product editor"
			class="rounded-md px-2 py-1 text-lg text-text-muted hover:bg-surface-tint"
		>
			×
		</button>
	</div>

	{#if error}
		<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
			{error}
		</p>
	{/if}

	<form class="grid gap-4" onsubmit={save}>
		<div class="grid gap-4 sm:grid-cols-2">
			<label class="grid gap-1 text-xs font-semibold" for="product-sku">
				Product code / SKU
				<input
					id="product-sku"
					bind:value={sku}
					required
					minlength="1"
					maxlength="40"
					pattern="[A-Za-z0-9][A-Za-z0-9._-]*"
					autocomplete="off"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="product-name">
				Product name
				<input
					id="product-name"
					bind:value={name}
					required
					maxlength="160"
					autocomplete="off"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
		</div>

		<div class="grid gap-4 sm:grid-cols-2">
			<label class="grid gap-1 text-xs font-semibold" for="product-package-size">
				Package size
				<input
					id="product-package-size"
					bind:value={packageSize}
					required
					maxlength="80"
					placeholder="For example, 500 ml"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="product-unit">
				Stock unit
				<input
					id="product-unit"
					bind:value={unit}
					required
					maxlength="40"
					placeholder="For example, bottle, bag, case"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
		</div>

		<div class="grid gap-4 sm:grid-cols-3">
			<label class="grid gap-1 text-xs font-semibold" for="product-price-usd">
				Selling price (USD)
				<input
					id="product-price-usd"
					type="number"
					bind:value={priceUSD}
					min="0"
					max="90000000000000"
					step="0.01"
					inputmode="decimal"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="product-price-lrd">
				Selling price (LRD)
				<input
					id="product-price-lrd"
					type="number"
					bind:value={priceLRD}
					min="0"
					max="90000000000000"
					step="0.01"
					inputmode="decimal"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="product-unit-cost">
				Unit cost ({baseCurrency})
				<input
					id="product-unit-cost"
					type="number"
					bind:value={unitCost}
					min="0"
					max="90000000000000"
					step="0.01"
					inputmode="decimal"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
		</div>
		<p class="-mt-2 mb-0 text-xs text-text-muted">
			Leave values empty when they have not been verified. Prices and cost are stored as integer minor units.
		</p>

		{#if product}
			<label class="flex items-start gap-3 rounded-lg border border-border p-3 text-sm">
				<input type="checkbox" bind:checked={isActive} class="mt-1 accent-primary" />
				<span>
					<strong class="block">Product is active</strong>
					<span class="text-xs text-text-muted">Inactive products remain available in historical records.</span>
				</span>
			</label>
		{/if}

		<div class="mt-2 flex justify-end gap-2">
			<button
				type="button"
				onclick={onClose}
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary"
			>
				Cancel
			</button>
			<button
				type="submit"
				disabled={saving}
				class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
			>
				{saving ? 'Saving…' : product ? 'Save changes' : 'Create product'}
			</button>
		</div>
	</form>
</dialog>
