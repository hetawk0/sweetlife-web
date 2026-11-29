<script lang="ts">
	import { onMount } from 'svelte';
	import {
		approveStockAdjustment,
		createStockAdjustment,
		listStockAdjustments,
		type InventoryLocation,
		type InventoryPage,
		type StockAdjustment,
		type StockAdjustmentInput
	} from '../../inventory-api';
	import type { Product } from '../../products-api';

	interface Props {
		companyId: string;
		products: Product[];
		locations: InventoryLocation[];
		selectedLocationId: string;
		productsHasMore: boolean;
		locationsHasMore: boolean;
		loadingSetup: boolean;
		canManage: boolean;
		onLoadMoreProducts: () => void;
		onLoadMoreLocations: () => void;
		onApproved: () => Promise<void>;
	}

	let {
		companyId,
		products,
		locations,
		selectedLocationId,
		productsHasMore,
		locationsHasMore,
		loadingSetup,
		canManage,
		onLoadMoreProducts,
		onLoadMoreLocations,
		onApproved
	}: Props = $props();

	let items = $state<StockAdjustment[]>([]);
	let search = $state('');
	let status = $state<'draft' | 'approved' | 'all'>('all');
	let pageSize = $state(50);
	let appliedSearch = $state('');
	let appliedStatus = $state<'draft' | 'approved' | 'all'>('all');
	let appliedPageSize = $state(50);
	let cursor = $state<string | null>(null);
	let cursorHistory = $state<(string | null)[]>([null]);
	let page = $state(1);
	let totalCount = $state(0);
	let loading = $state(false);
	let saving = $state(false);
	let approvingId = $state('');
	let approvalKeys = $state<Record<string, string>>({});
	let error = $state('');
	let notice = $state('');
	let productId = $state('');
	let locationId = $state('');
	let adjustmentDate = $state(localDate());
	let quantityDelta = $state('');
	let reason = $state('');
	let pendingPayload = '';
	let pendingIdempotencyKey = '';
	let filtersChanged = $derived(
		search.trim() !== appliedSearch || status !== appliedStatus || pageSize !== appliedPageSize
	);

	onMount(() => {
		locationId = selectedLocationId;
		void loadPage(null, currentFilters(), 1);
	});

	async function loadPage(
		nextCursor: string | null,
		filters: { search: string; status: 'draft' | 'approved' | 'all'; limit: number },
		targetPage: number
	): Promise<InventoryPage<StockAdjustment> | null> {
		if (!companyId || loading) return null;
		loading = true;
		error = '';
		try {
			const result = await listStockAdjustments(
				companyId,
				{ ...filters, locationId: selectedLocationId || undefined },
				nextCursor ?? undefined
			);
			items = result.items;
			cursor = result.page.nextCursor;
			totalCount = result.totalCount;
			page = targetPage;
			return result;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load stock adjustments.';
			return null;
		} finally {
			loading = false;
		}
	}

	async function applyFilters(event: SubmitEvent) {
		event.preventDefault();
		const filters = { search: search.trim(), status, limit: pageSize };
		const result = await loadPage(null, filters, 1);
		if (!result) return;
		appliedSearch = filters.search;
		appliedStatus = filters.status;
		appliedPageSize = filters.limit;
		cursorHistory = [null];
	}

	async function changePage(direction: -1 | 1) {
		if (loading || filtersChanged) return;
		if (direction === -1) {
			if (page <= 1) return;
			const previous = page - 1;
			const result = await loadPage(cursorHistory[previous - 1], currentFilters(), previous);
			if (result) cursorHistory = cursorHistory.slice(0, previous);
			return;
		}
		if (!cursor) return;
		const nextCursor = cursor;
		const result = await loadPage(nextCursor, currentFilters(), page + 1);
		if (result) cursorHistory = [...cursorHistory.slice(0, page - 1), nextCursor];
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!canManage || saving) return;
		error = '';
		notice = '';
		const delta = Number(quantityDelta);
		if (
			!productId ||
			!(locations.some((item) => item.id === locationId)) ||
			!adjustmentDate ||
			!Number.isSafeInteger(delta) ||
			delta === 0 ||
			Math.abs(delta) > 1_000_000_000 ||
			!reason.trim()
		) {
			error = 'Choose a product and location, enter a valid non-zero whole-unit change, and provide a reason.';
			return;
		}
		const input: StockAdjustmentInput = {
			productId,
			locationId,
			adjustmentDate,
			quantityDelta: delta,
			reason: reason.trim()
		};
		const payload = JSON.stringify(input);
		if (payload !== pendingPayload) {
			pendingPayload = payload;
			pendingIdempotencyKey = crypto.randomUUID();
		}
		saving = true;
		try {
			await createStockAdjustment(companyId, input, pendingIdempotencyKey);
			const result = await loadPage(null, currentFilters(), 1);
			if (!result) throw new Error('The adjustment was saved, but its list could not be refreshed.');
			cursorHistory = [null];
			notice = 'Stock adjustment request saved. It will not affect stock until approved.';
			productId = '';
			quantityDelta = '';
			reason = '';
			pendingPayload = '';
			pendingIdempotencyKey = '';
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'Could not save this stock adjustment. Check your connection and try again.';
		} finally {
			saving = false;
		}
	}

	async function approve(item: StockAdjustment) {
		if (!canManage || approvingId) return;
		error = '';
		notice = '';
		approvingId = item.id;
		try {
			const key = approvalKeys[item.id] ?? crypto.randomUUID();
			approvalKeys = { ...approvalKeys, [item.id]: key };
			await approveStockAdjustment(companyId, item.id, key);
			const remaining = { ...approvalKeys };
			delete remaining[item.id];
			approvalKeys = remaining;
			const targetPage = appliedStatus === 'draft' ? 1 : page;
			const result = await loadPage(
				targetPage === 1 ? null : cursorHistory[targetPage - 1] ?? null,
				currentFilters(),
				targetPage
			);
			if (!result) throw new Error('Adjustment approved, but the list could not be refreshed.');
			if (targetPage === 1) cursorHistory = [null];
			await onApproved();
			notice = `Adjustment for ${item.productSku} approved and posted to stock.`;
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'Could not approve this stock adjustment. Check your connection and try again.';
		} finally {
			approvingId = '';
		}
	}

	function currentFilters() {
		return { search: appliedSearch, status: appliedStatus, limit: appliedPageSize };
	}

	function updateStatus(value: string) {
		if (value === 'draft' || value === 'approved' || value === 'all') status = value;
	}

	function updatePageSize(value: string) {
		const size = Number(value);
		if ([30, 50, 100, 200].includes(size)) pageSize = size;
	}

	function formatDate(value: string) {
		const [year, month, day] = value.split('-').map(Number);
		return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(
			new Date(year, month - 1, day)
		);
	}

	function localDate() {
		const now = new Date();
		return new Date(now.getTime() - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 10);
	}
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="stock-adjustments-title">
	<div class="mb-4">
		<h2 id="stock-adjustments-title" class="mb-1 text-lg font-bold">Stock adjustments</h2>
		<p class="mb-0 text-sm text-text-muted">
			Record count variances or damaged stock. Approved adjustments are audited and posted to the stock ledger.
		</p>
	</div>

	{#if error}
		<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
			{error}
		</p>
	{/if}
	{#if notice}
		<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
			{notice}
		</p>
	{/if}

	{#if canManage}
		<form class="mb-6 grid gap-4 border-b border-border pb-5" onsubmit={submit}>
			<h3 class="mb-0 text-sm font-bold">Request an adjustment</h3>
			<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
				<label class="grid gap-1 text-xs font-semibold" for="adjustment-product">
					Product
					<select id="adjustment-product" bind:value={productId} required disabled={loadingSetup || saving || products.length === 0}
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
						<option value="">Choose a product</option>
						{#each products as product (product.id)}
							<option value={product.id}>{product.sku} · {product.name}</option>
						{/each}
					</select>
				</label>
				<label class="grid gap-1 text-xs font-semibold" for="adjustment-location">
					Warehouse location
					<select id="adjustment-location" bind:value={locationId} required disabled={loadingSetup || saving || locations.length === 0}
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
						<option value="">Choose a location</option>
						{#each locations as location (location.id)}
							<option value={location.id}>{location.name}</option>
						{/each}
					</select>
				</label>
				<label class="grid gap-1 text-xs font-semibold" for="adjustment-date">
					Adjustment date
					<input id="adjustment-date" type="date" bind:value={adjustmentDate} required disabled={saving}
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
				</label>
				<label class="grid gap-1 text-xs font-semibold" for="adjustment-quantity">
					Quantity change (+ or −)
					<input id="adjustment-quantity" type="number" step="1" min="-1000000000" max="1000000000"
						bind:value={quantityDelta} required disabled={saving}
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
				</label>
			</div>
			<label class="grid gap-1 text-xs font-semibold" for="adjustment-reason">
				Reason
				<textarea id="adjustment-reason" bind:value={reason} required maxlength="500" rows="2" disabled={saving}
					placeholder="Explain the stock count or loss that requires this change."
					class="rounded-lg border border-border-input bg-bg px-3 py-2 text-sm font-normal"></textarea>
			</label>
			<div class="flex flex-wrap items-center justify-between gap-3">
				<p class="mb-0 text-xs text-text-muted">
					Negative adjustments cannot reduce on-hand stock below zero. Drafts do not change balances.
				</p>
				<button type="submit" disabled={saving || loadingSetup || products.length === 0 || locations.length === 0}
					class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50">
					{saving ? 'Saving…' : 'Save draft'}
				</button>
			</div>
			{#if productsHasMore || locationsHasMore}
				<div class="flex flex-wrap gap-3 text-xs">
					{#if productsHasMore}
						<button type="button" disabled={loadingSetup} onclick={onLoadMoreProducts} class="font-semibold text-primary underline">
							Load more products
						</button>
					{/if}
					{#if locationsHasMore}
						<button type="button" disabled={loadingSetup} onclick={onLoadMoreLocations} class="font-semibold text-primary underline">
							Load more locations
						</button>
					{/if}
				</div>
			{/if}
		</form>
	{/if}

	<form class="mb-4 grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_12rem_8rem_auto]" onsubmit={applyFilters}>
		<label class="grid gap-1 text-xs font-semibold" for="adjustment-search">
			Search adjustments
			<input id="adjustment-search" value={search} maxlength="100" disabled={loading}
				oninput={(event) => (search = event.currentTarget.value)}
				placeholder="SKU, product, location, or reason"
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="adjustment-status">
			Approval status
			<select id="adjustment-status" value={status} disabled={loading}
				onchange={(event) => updateStatus(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
				<option value="all">All adjustments</option>
				<option value="draft">Pending approval</option>
				<option value="approved">Approved</option>
			</select>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="adjustment-page-size">
			Rows per page
			<select id="adjustment-page-size" value={pageSize} disabled={loading}
				onchange={(event) => updatePageSize(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
				<option value="30">30</option><option value="50">50</option>
				<option value="100">100</option><option value="200">200</option>
			</select>
		</label>
		<button type="submit" disabled={loading || !filtersChanged}
			class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50">
			{loading ? 'Loading…' : 'Apply'}
		</button>
	</form>

	<div class="overflow-x-auto">
		<table class="w-full min-w-[58rem] border-collapse text-left text-sm">
			<thead>
				<tr class="border-b border-border text-xs text-text-muted">
					<th class="px-3 py-2 font-semibold">Date</th>
					<th class="px-3 py-2 font-semibold">Product</th>
					<th class="px-3 py-2 font-semibold">Location</th>
					<th class="px-3 py-2 text-right font-semibold">Change</th>
					<th class="px-3 py-2 font-semibold">Reason</th>
					<th class="px-3 py-2 font-semibold">Status</th>
					{#if canManage}<th class="px-3 py-2 text-right font-semibold">Action</th>{/if}
				</tr>
			</thead>
			<tbody>
				{#each items as item (item.id)}
					<tr class="border-b border-border last:border-0 align-top">
						<td class="px-3 py-2.5">{formatDate(item.adjustmentDate)}</td>
						<td class="px-3 py-2.5">
							<span class="block font-medium">{item.productName}</span>
							<span class="mt-1 block font-mono text-xs text-text-muted">{item.productSku}</span>
						</td>
						<td class="px-3 py-2.5 text-text-muted">{item.locationName}</td>
						<td class={`px-3 py-2.5 text-right font-semibold tabular-nums ${item.quantityDelta < 0 ? 'text-danger' : 'text-success'}`}>
							{item.quantityDelta > 0 ? '+' : ''}{item.quantityDelta}
						</td>
						<td class="max-w-72 whitespace-normal px-3 py-2.5">{item.reason}</td>
						<td class="px-3 py-2.5">
							<span class={item.status === 'approved' ? 'text-success' : 'text-warning'}>
								{item.status === 'approved' ? 'Approved' : 'Pending approval'}
							</span>
						</td>
						{#if canManage}
							<td class="px-3 py-2.5 text-right">
								{#if item.status === 'draft'}
									<button type="button" disabled={loading || approvingId !== ''}
										onclick={() => void approve(item)}
										class="rounded-md px-2 py-1 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50">
										{approvingId === item.id ? 'Approving…' : 'Approve'}
									</button>
								{:else}
									<span class="text-xs text-text-muted">Posted</span>
								{/if}
							</td>
						{/if}
					</tr>
				{:else}
					<tr>
						<td colspan={canManage ? 7 : 6} class="px-3 py-8 text-center text-sm text-text-muted">
							{loading ? 'Loading stock adjustments…' : 'No stock adjustments match these filters.'}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
		<p class="mb-0 text-xs text-text-muted" aria-live="polite">
			Page {page} · {items.length} adjustment{items.length === 1 ? '' : 's'} on this page ·
			{totalCount} matching adjustment{totalCount === 1 ? '' : 's'}
		</p>
		<div class="flex gap-2">
			<button type="button" disabled={loading || page <= 1 || filtersChanged}
				onclick={() => void changePage(-1)}
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50">
				Previous
			</button>
			<button type="button" disabled={loading || filtersChanged || !cursor}
				onclick={() => void changePage(1)}
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50">
				Next
			</button>
		</div>
	</div>
</section>
