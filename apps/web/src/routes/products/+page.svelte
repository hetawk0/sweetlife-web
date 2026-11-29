<script lang="ts">
	import { onMount } from 'svelte';
	import ProductDirectory from '../../lib/components/products/ProductDirectory.svelte';
	import ProductEditor from '../../lib/components/products/ProductEditor.svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { currentSessionResponse, problemDetail } from '../../lib/auth-api';
	import { isProductPage, listProducts, type Product, type ProductPage } from '../../lib/products-api';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface ProductSession {
		fullName: string;
		email: string;
		platformRole?: string;
		memberships: Membership[];
	}

	let session = $state<ProductSession | null>(null);
	let membership = $state<Membership | null>(null);
	let products = $state<Product[]>([]);
	let nextCursor = $state<string | null>(null);
	let cursorHistory = $state<(string | null)[]>([null]);
	let page = $state(1);
	let totalCount = $state(0);
	let baseCurrency = $state<'USD' | 'LRD'>('USD');
	let search = $state('');
	let status = $state<'active' | 'inactive' | 'all'>('active');
	let pageSize = $state(50);
	let appliedSearch = $state('');
	let appliedStatus = $state<'active' | 'inactive' | 'all'>('active');
	let appliedPageSize = $state(50);
	let checkingSession = $state(true);
	let loading = $state(false);
	let error = $state('');
	let notice = $state('');
	let editingProduct = $state<Product | null | undefined>(undefined);
	let filtersChanged = $derived(
		search.trim() !== appliedSearch || status !== appliedStatus || pageSize !== appliedPageSize
	);
	let canManage = $derived(
		membership !== null && ['owner', 'manager', 'warehouse'].includes(membership.role)
	);

	onMount(() => {
		void loadSession();
	});

	async function loadSession() {
		error = '';
		try {
			const response = await currentSessionResponse();
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isSessionResult(result)) {
				error = 'Your account details could not be read. Reload the page and try again.';
				return;
			}
			session = result.session;
			membership =
				result.session.memberships.find((item) =>
					['owner', 'manager', 'accountant', 'warehouse', 'agent', 'viewer'].includes(item.role)
				) ?? null;
			if (!membership) {
				error =
					result.session.memberships.length === 0
						? 'No company workspace is assigned to your account.'
						: 'Your account does not have permission to view company products.';
				return;
			}
			await loadProducts(null, {
				search: appliedSearch,
				status: appliedStatus,
				limit: appliedPageSize
			});
		} catch {
			error = 'Could not load the product catalogue. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	async function selectCompany(companyId: string) {
		const selected = session?.memberships.find((item) => item.companyId === companyId);
		if (!selected || selected.companyId === membership?.companyId) return;
		membership = selected;
		products = [];
		cursorHistory = [null];
		page = 1;
		totalCount = 0;
		nextCursor = null;
		editingProduct = undefined;
		notice = '';
		await loadProducts(null, {
			search: appliedSearch,
			status: appliedStatus,
			limit: appliedPageSize
		});
	}

	async function loadProducts(
		cursor: string | null,
		filters: { search: string; status: 'active' | 'inactive' | 'all'; limit: number },
		targetPage = page
	): Promise<ProductPage | null> {
		if (!membership || loading) return null;
		loading = true;
		error = '';
		try {
			const result = await listProducts(
				membership.companyId,
				filters,
				cursor ?? undefined
			);
			products = result.items;
			nextCursor = result.page.nextCursor;
			totalCount = result.totalCount;
			baseCurrency = result.baseCurrency;
			page = targetPage;
			return result;
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'Could not load products. Check your connection and try again.';
			return null;
		} finally {
			loading = false;
		}
	}

	async function applyFilters(event: SubmitEvent) {
		event.preventDefault();
		const filters = { search: search.trim(), status, limit: pageSize };
		const result = await loadProducts(null, filters, 1);
		if (!result) return;
		appliedSearch = filters.search;
		appliedStatus = filters.status;
		appliedPageSize = filters.limit;
		cursorHistory = [null];
		page = 1;
		notice = '';
	}

	async function changePage(direction: -1 | 1) {
		if (loading || filtersChanged) return;
		if (direction === -1) {
			if (page <= 1) return;
			const previousPage = page - 1;
			const result = await loadProducts(
				cursorHistory[previousPage - 1],
				currentFilters(),
				previousPage
			);
			if (result) cursorHistory = cursorHistory.slice(0, previousPage);
			return;
		}
		if (!nextCursor) return;
		const cursor = nextCursor;
		const result = await loadProducts(cursor, currentFilters(), page + 1);
		if (result) cursorHistory = [...cursorHistory.slice(0, page - 1), cursor];
	}

	function currentFilters() {
		return { search: appliedSearch, status: appliedStatus, limit: appliedPageSize };
	}

	async function productSaved(saved: Product, created: boolean) {
		const result = await loadProducts(null, currentFilters(), 1);
		if (!result) {
			throw new Error('The product was saved, but the catalogue could not be refreshed. Reload to confirm it.');
		}
		cursorHistory = [null];
		page = 1;
		editingProduct = undefined;
		notice = created
			? `Product ${saved.sku} created. The catalogue has been refreshed.`
			: `Product ${saved.sku} updated. The catalogue has been refreshed.`;
	}

	function isSessionResult(value: unknown): value is { session: ProductSession } {
		if (typeof value !== 'object' || value === null || !('session' in value)) return false;
		const candidate = value.session;
		return (
			typeof candidate === 'object' &&
			candidate !== null &&
			'fullName' in candidate &&
			typeof candidate.fullName === 'string' &&
			'email' in candidate &&
			typeof candidate.email === 'string' &&
			'memberships' in candidate &&
			Array.isArray(candidate.memberships) &&
			candidate.memberships.every(
				(item) =>
					typeof item === 'object' &&
					item !== null &&
					'companyId' in item &&
					typeof item.companyId === 'string' &&
					'name' in item &&
					typeof item.name === 'string' &&
					'role' in item &&
					typeof item.role === 'string'
			)
		);
	}
</script>

<svelte:head>
	<title>Sweet Life | Products</title>
	<meta name="description" content="Manage the company product catalogue." />
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if checkingSession}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Checking your secure session…</p>
	</main>
{:else if session}
	<div class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]">
		<WorkspaceSidebar {session} active="products" />
		<main class="min-w-0">
			<header
				class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4"
			>
				<div class="flex items-center gap-3 text-xs text-text-muted">
					<span>Workspace</span><span aria-hidden="true">/</span>
					<strong class="font-semibold text-text">Products</strong>
				</div>
				{#if session.memberships.length > 1}
					<label class="flex items-center gap-2 text-xs font-semibold">
						<span class="max-sm:hidden">Company</span>
						<select
							value={membership?.companyId ?? ''}
							disabled={loading}
							onchange={(event) => void selectCompany(event.currentTarget.value)}
							class="min-h-9 max-w-52 rounded-lg border border-border-input bg-bg px-2 text-xs"
						>
							{#each session.memberships as company (company.companyId)}
								<option value={company.companyId}>{company.name}</option>
							{/each}
						</select>
					</label>
				{:else if membership}
					<span class="max-w-56 truncate text-xs text-text-muted">{membership.name}</span>
				{/if}
			</header>

			<div class="mx-auto w-full max-w-[92rem] px-10 pb-8 pt-9 max-md:px-4 max-md:pt-6">
				<section class="mb-6">
					<p class="mb-1 text-[0.66rem] font-bold tracking-[0.1em] text-sl-leaf-deep">
						SWEET LIFE GROUP OF COMPANY
					</p>
					<h1 class="mb-1 text-3xl font-bold tracking-tight max-sm:text-2xl">Products</h1>
					<p class="mb-0 text-sm text-text-muted">
						Company catalogue for mineral water and other products.
					</p>
				</section>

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
				{#if membership}
					<ProductDirectory
						{products}
						{baseCurrency}
						{search}
						{status}
						{pageSize}
						{page}
						{totalCount}
						hasMore={nextCursor !== null}
						{loading}
						{filtersChanged}
						{canManage}
						onSearchChange={(value) => (search = value)}
						onStatusChange={(value) => (status = value)}
						onPageSizeChange={(value) => (pageSize = value)}
						onApply={applyFilters}
						onPrevious={() => void changePage(-1)}
						onNext={() => void changePage(1)}
						onCreate={() => (editingProduct = null)}
						onEdit={(product) => (editingProduct = product)}
					/>
				{/if}
			</div>
		</main>
	</div>
	{#if editingProduct !== undefined && membership}
		{#key editingProduct?.id ?? 'new'}
			<ProductEditor
				companyId={membership.companyId}
				{baseCurrency}
				product={editingProduct}
				onClose={() => (editingProduct = undefined)}
				onSaved={productSaved}
			/>
		{/key}
	{/if}
{:else if error}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<section class="max-w-md rounded-xl border border-border bg-surface p-6 text-center">
			<h1 class="mb-2 text-xl font-bold">Product catalogue unavailable</h1>
			<p class="mb-5 text-sm text-text-muted" role="alert">{error}</p>
			<button
				class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary"
				onclick={() => void loadSession()}
			>
				Try again
			</button>
		</section>
	</main>
{/if}
