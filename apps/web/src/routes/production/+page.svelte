<script lang="ts">
	import { onMount } from 'svelte';
	import LocationManager from '../../lib/components/inventory/LocationManager.svelte';
	import ProductionRecorder from '../../lib/components/inventory/ProductionRecorder.svelte';
	import ProductionRunDirectory from '../../lib/components/inventory/ProductionRunDirectory.svelte';
	import StockBalances from '../../lib/components/inventory/StockBalances.svelte';
	import StockAdjustmentManager from '../../lib/components/inventory/StockAdjustmentManager.svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { currentSessionResponse, problemDetail } from '../../lib/auth-api';
	import {
		approveProductionRun,
		createInventoryLocation,
		listInventoryLocations,
		listProductionRuns,
		listStockBalances,
		type InventoryLocation,
		type InventoryPage,
		type ProductionRun,
		type StockBalance
	} from '../../lib/inventory-api';
	import { listProducts, type Product } from '../../lib/products-api';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface WorkspaceSession {
		fullName: string;
		email: string;
		memberships: Membership[];
	}

	let session = $state<WorkspaceSession | null>(null);
	let membership = $state<Membership | null>(null);
	let locations = $state<InventoryLocation[]>([]);
	let selectedLocationId = $state('');
	let locationCursor = $state<string | null>(null);
	let products = $state<Product[]>([]);
	let productCursor = $state<string | null>(null);
	let balances = $state<StockBalance[]>([]);
	let balanceCursor = $state<string | null>(null);
	let balanceCursorHistory = $state<(string | null)[]>([null]);
	let balancePage = $state(1);
	let balanceTotal = $state(0);
	let balanceSearch = $state('');
	let balanceStatus = $state<'active' | 'inactive' | 'all'>('all');
	let balancePageSize = $state(50);
	let appliedBalanceSearch = $state('');
	let appliedBalanceStatus = $state<'active' | 'inactive' | 'all'>('all');
	let appliedBalancePageSize = $state(50);
	let runs = $state<ProductionRun[]>([]);
	let runCursor = $state<string | null>(null);
	let runCursorHistory = $state<(string | null)[]>([null]);
	let runPage = $state(1);
	let runTotal = $state(0);
	let runSearch = $state('');
	let runStatus = $state<'draft' | 'approved' | 'all'>('all');
	let runPageSize = $state(50);
	let appliedRunSearch = $state('');
	let appliedRunStatus = $state<'draft' | 'approved' | 'all'>('all');
	let appliedRunPageSize = $state(50);
	let checkingSession = $state(true);
	let loadingSetup = $state(false);
	let loadingBalances = $state(false);
	let loadingRuns = $state(false);
	let savingLocation = $state(false);
	let savingProduction = $state(false);
	let approvingId = $state('');
	let approvalKeys = $state<Record<string, string>>({});
	let pendingLocationName = '';
	let pendingLocationKey = '';
	let error = $state('');
	let notice = $state('');
	let activeSection = $state<'stock' | 'production'>('production');
	let balanceFiltersChanged = $derived(
		balanceSearch.trim() !== appliedBalanceSearch ||
			balanceStatus !== appliedBalanceStatus ||
			balancePageSize !== appliedBalancePageSize
	);
	let runFiltersChanged = $derived(
		runSearch.trim() !== appliedRunSearch ||
			runStatus !== appliedRunStatus ||
			runPageSize !== appliedRunPageSize
	);
	let canCreateLocation = $derived(
		membership !== null && ['owner', 'manager'].includes(membership.role)
	);
	let canRecordProduction = $derived(
		membership !== null && ['owner', 'manager', 'warehouse'].includes(membership.role)
	);
	let canApproveProduction = $derived(
		membership !== null && ['owner', 'manager'].includes(membership.role)
	);
	let canManageStockAdjustments = $derived(
		membership !== null && ['owner', 'manager'].includes(membership.role)
	);

	onMount(() => {
		const updateActiveSection = () => {
			activeSection = location.hash === '#stock-overview' ? 'stock' : 'production';
		};
		updateActiveSection();
		window.addEventListener('hashchange', updateActiveSection);
		void loadSession();
		return () => window.removeEventListener('hashchange', updateActiveSection);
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
					['owner', 'manager', 'warehouse'].includes(item.role)
				) ?? null;
			if (!membership) {
				error = 'Your account does not have permission to view company inventory.';
				return;
			}
			await loadWorkspace();
		} catch {
			error = 'Could not load inventory. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	async function selectCompany(companyId: string) {
		const selected = session?.memberships.find((item) => item.companyId === companyId);
		if (!selected || !['owner', 'manager', 'warehouse'].includes(selected.role)) return;
		membership = selected;
		locations = [];
		products = [];
		balances = [];
		runs = [];
		selectedLocationId = '';
		locationCursor = null;
		productCursor = null;
		balanceCursorHistory = [null];
		runCursorHistory = [null];
		balancePage = 1;
		runPage = 1;
		notice = '';
		await loadWorkspace();
	}

	async function loadWorkspace() {
		if (!membership || loadingSetup) return;
		loadingSetup = true;
		error = '';
		try {
			const [locationPage, productPage] = await Promise.all([
				listInventoryLocations(membership.companyId, { search: '', status: 'active', limit: 100 }),
				listProducts(membership.companyId, { search: '', status: 'active', limit: 100 })
			]);
			locations = locationPage.items;
			locationCursor = locationPage.page.nextCursor;
			products = productPage.items;
			productCursor = productPage.page.nextCursor;
			if (!locations.some((item) => item.id === selectedLocationId)) {
				selectedLocationId = locations[0]?.id ?? '';
			}
			await Promise.all([
				loadBalancePage(null, currentBalanceFilters(), 1),
				loadRunPage(null, currentRunFilters(), 1)
			]);
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'Could not load inventory and production records.';
		} finally {
			loadingSetup = false;
		}
	}

	async function loadMoreLocations() {
		if (!membership || !locationCursor || loadingSetup) return;
		loadingSetup = true;
		error = '';
		try {
			const result = await listInventoryLocations(
				membership.companyId,
				{ search: '', status: 'active', limit: 100 },
				locationCursor
			);
			locations = [...locations, ...result.items];
			locationCursor = result.page.nextCursor;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load more locations.';
		} finally {
			loadingSetup = false;
		}
	}

	async function loadMoreProducts() {
		if (!membership || !productCursor || loadingSetup) return;
		loadingSetup = true;
		error = '';
		try {
			const result = await listProducts(
				membership.companyId,
				{ search: '', status: 'active', limit: 100 },
				productCursor
			);
			products = [...products, ...result.items];
			productCursor = result.page.nextCursor;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load more products.';
		} finally {
			loadingSetup = false;
		}
	}

	async function createLocation(name: string) {
		if (!membership || !name) return;
		if (name !== pendingLocationName) {
			pendingLocationName = name;
			pendingLocationKey = crypto.randomUUID();
		}
		savingLocation = true;
		error = '';
		try {
			const saved = await createInventoryLocation(
				membership.companyId,
				name,
				pendingLocationKey
			);
			if (!locations.some((item) => item.id === saved.id)) {
				locations = [...locations, saved].sort((a, b) => a.name.localeCompare(b.name));
			}
			selectedLocationId = saved.id;
			pendingLocationName = '';
			pendingLocationKey = '';
			notice = `Location “${saved.name}” is ready.`;
			runCursorHistory = [null];
			await Promise.all([
				refreshBalances(),
				loadRunPage(null, currentRunFilters(), 1)
			]);
		} finally {
			savingLocation = false;
		}
	}

	async function loadBalancePage(
		cursor: string | null,
		filters: { search: string; status: 'active' | 'inactive' | 'all'; limit: number },
		targetPage: number,
	): Promise<InventoryPage<StockBalance> | null> {
		if (!membership || !selectedLocationId) {
			balances = [];
			balanceTotal = 0;
			balanceCursor = null;
			return null;
		}
		if (loadingBalances) return null;
		loadingBalances = true;
		error = '';
		try {
			const result = await listStockBalances(
				membership.companyId,
				{ ...filters, locationId: selectedLocationId },
				cursor ?? undefined
			);
			balances = result.items;
			balanceCursor = result.page.nextCursor;
			balanceTotal = result.totalCount;
			balancePage = targetPage;
			return result;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load stock balances.';
			return null;
		} finally {
			loadingBalances = false;
		}
	}

	async function loadRunPage(
		cursor: string | null,
		filters: { search: string; status: 'draft' | 'approved' | 'all'; limit: number },
		targetPage: number,
	): Promise<InventoryPage<ProductionRun> | null> {
		if (!membership || loadingRuns) return null;
		loadingRuns = true;
		error = '';
		try {
			const result = await listProductionRuns(
				membership.companyId,
				{ ...filters, locationId: selectedLocationId || undefined },
				cursor ?? undefined
			);
			runs = result.items;
			runCursor = result.page.nextCursor;
			runTotal = result.totalCount;
			runPage = targetPage;
			return result;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load production records.';
			return null;
		} finally {
			loadingRuns = false;
		}
	}

	async function applyBalanceFilters(event: SubmitEvent) {
		event.preventDefault();
		const filters = { search: balanceSearch.trim(), status: balanceStatus, limit: balancePageSize };
		const result = await loadBalancePage(null, filters, 1);
		if (!result) return;
		appliedBalanceSearch = filters.search;
		appliedBalanceStatus = filters.status;
		appliedBalancePageSize = filters.limit;
		balanceCursorHistory = [null];
	}

	async function applyRunFilters(event: SubmitEvent) {
		event.preventDefault();
		const filters = { search: runSearch.trim(), status: runStatus, limit: runPageSize };
		const result = await loadRunPage(null, filters, 1);
		if (!result) return;
		appliedRunSearch = filters.search;
		appliedRunStatus = filters.status;
		appliedRunPageSize = filters.limit;
		runCursorHistory = [null];
	}

	async function changeBalancePage(direction: -1 | 1) {
		if (loadingBalances || balanceFiltersChanged) return;
		if (direction === -1) {
			if (balancePage <= 1) return;
			const previous = balancePage - 1;
			const result = await loadBalancePage(
				balanceCursorHistory[previous - 1],
				currentBalanceFilters(),
				previous
			);
			if (result) balanceCursorHistory = balanceCursorHistory.slice(0, previous);
			return;
		}
		if (!balanceCursor) return;
		const cursor = balanceCursor;
		const result = await loadBalancePage(cursor, currentBalanceFilters(), balancePage + 1);
		if (result) balanceCursorHistory = [...balanceCursorHistory.slice(0, balancePage - 1), cursor];
	}

	async function changeRunPage(direction: -1 | 1) {
		if (loadingRuns || runFiltersChanged) return;
		if (direction === -1) {
			if (runPage <= 1) return;
			const previous = runPage - 1;
			const result = await loadRunPage(runCursorHistory[previous - 1], currentRunFilters(), previous);
			if (result) runCursorHistory = runCursorHistory.slice(0, previous);
			return;
		}
		if (!runCursor) return;
		const cursor = runCursor;
		const result = await loadRunPage(cursor, currentRunFilters(), runPage + 1);
		if (result) runCursorHistory = [...runCursorHistory.slice(0, runPage - 1), cursor];
	}

	async function locationSelected(locationId: string) {
		selectedLocationId = locationId;
		balanceCursorHistory = [null];
		runCursorHistory = [null];
		await Promise.all([
			loadBalancePage(null, currentBalanceFilters(), 1),
			loadRunPage(null, currentRunFilters(), 1)
		]);
	}

	async function productionSaved() {
		notice = 'Production record saved as a draft. Stock will update after approval.';
		const result = await loadRunPage(null, currentRunFilters(), 1);
		if (result) runCursorHistory = [null];
		if (!result) throw new Error('Production was saved, but the records list could not be refreshed.');
	}

	async function approveRun(run: ProductionRun) {
		if (!membership || approvingId) return;
		approvingId = run.id;
		error = '';
		try {
			const key = approvalKeys[run.id] ?? crypto.randomUUID();
			approvalKeys = { ...approvalKeys, [run.id]: key };
			await approveProductionRun(membership.companyId, run.id, key);
			const remaining = { ...approvalKeys };
			delete remaining[run.id];
			approvalKeys = remaining;
			notice = `Production record for ${run.productSku} approved. Stock has been updated.`;
			const results = await Promise.all([
				loadRunPage(runCursorHistory[runPage - 1] ?? null, currentRunFilters(), runPage),
				refreshBalances()
			]);
			if (!results[0] || !results[1]) {
				throw new Error('Production was approved, but the displayed inventory could not be refreshed.');
			}
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not approve this production record.';
		} finally {
			approvingId = '';
		}
	}

	async function refreshBalances() {
		const result = await loadBalancePage(
			balanceCursorHistory[balancePage - 1] ?? null,
			currentBalanceFilters(),
			balancePage
		);
		return result !== null;
	}

	async function stockAdjustmentApproved() {
		if (!(await refreshBalances())) {
			throw new Error('The adjustment was approved, but the stock balance could not be refreshed.');
		}
	}

	function currentBalanceFilters() {
		return { search: appliedBalanceSearch, status: appliedBalanceStatus, limit: appliedBalancePageSize };
	}

	function currentRunFilters() {
		return { search: appliedRunSearch, status: appliedRunStatus, limit: appliedRunPageSize };
	}

	function isSessionResult(value: unknown): value is { session: WorkspaceSession } {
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
	<title>Sweet Life | Stock &amp; production</title>
	<meta name="description" content="Record mineral water production and review warehouse stock." />
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if checkingSession}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Checking your secure session…</p>
	</main>
{:else if session}
	<div class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]">
		<WorkspaceSidebar {session} active={activeSection} />
		<main class="min-w-0">
			<header class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4">
				<div class="flex items-center gap-3 text-xs text-text-muted">
					<span>Workspace</span><span aria-hidden="true">/</span>
					<strong class="font-semibold text-text">Stock &amp; production</strong>
				</div>
				{#if session.memberships.length > 1}
					<label class="flex items-center gap-2 text-xs font-semibold">
						<span class="max-sm:hidden">Company</span>
						<select
							value={membership?.companyId ?? ''}
							disabled={loadingSetup}
							onchange={(event) => void selectCompany(event.currentTarget.value)}
							class="min-h-9 max-w-52 rounded-lg border border-border-input bg-bg px-2 text-xs"
						>
							{#each session.memberships.filter((item) => ['owner', 'manager', 'warehouse'].includes(item.role)) as company (company.companyId)}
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
					<h1 class="mb-1 text-3xl font-bold tracking-tight max-sm:text-2xl">Stock &amp; production</h1>
					<p class="mb-0 text-sm text-text-muted">
						Track approved mineral water output and current warehouse balances.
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

				<div class="mb-5">
					<LocationManager
						{locations}
						{selectedLocationId}
						hasMore={locationCursor !== null}
						loading={loadingSetup}
						saving={savingLocation}
						canCreate={canCreateLocation}
						onSelect={(id) => void locationSelected(id)}
						onCreate={createLocation}
						onLoadMore={() => void loadMoreLocations()}
					/>
				</div>

				<div class="mb-5">
					{#if selectedLocationId}
						<StockBalances
							items={balances}
							search={balanceSearch}
							status={balanceStatus}
							pageSize={balancePageSize}
							page={balancePage}
							totalCount={balanceTotal}
							hasMore={balanceCursor !== null}
							loading={loadingSetup || loadingBalances}
							filtersChanged={balanceFiltersChanged}
							onSearchChange={(value) => (balanceSearch = value)}
							onStatusChange={(value) => (balanceStatus = value)}
							onPageSizeChange={(value) => (balancePageSize = value)}
							onApply={applyBalanceFilters}
							onPrevious={() => void changeBalancePage(-1)}
							onNext={() => void changeBalancePage(1)}
						/>
					{:else}
						<section class="rounded-xl border border-border bg-surface p-5 shadow-sm" aria-live="polite">
							<h2 class="mb-1 text-lg font-bold">Set up a warehouse location</h2>
							<p class="mb-0 text-sm text-text-muted">
								An owner or manager can add a location above before production or stock balances can be recorded.
							</p>
						</section>
					{/if}
				</div>

				{#if membership}
					<div class="mb-5">
						{#key `${membership.companyId}:${selectedLocationId}`}
							<StockAdjustmentManager
								companyId={membership.companyId}
								{products}
								{locations}
								{selectedLocationId}
								productsHasMore={productCursor !== null}
								locationsHasMore={locationCursor !== null}
								loadingSetup={loadingSetup}
								canManage={canManageStockAdjustments}
								onLoadMoreProducts={() => void loadMoreProducts()}
								onLoadMoreLocations={() => void loadMoreLocations()}
								onApproved={stockAdjustmentApproved}
							/>
						{/key}
					</div>
				{/if}

				{#if canRecordProduction}
					<div class="mb-5">
						{#key membership?.companyId ?? 'no-company'}
							<ProductionRecorder
								companyId={membership?.companyId ?? ''}
								{products}
								{locations}
								productsHasMore={productCursor !== null}
								loading={loadingSetup}
								saving={savingProduction}
								onSaveStart={() => (savingProduction = true)}
								onSaveEnd={() => (savingProduction = false)}
								onLoadMoreProducts={() => void loadMoreProducts()}
								onSaved={productionSaved}
							/>
						{/key}
					</div>
				{/if}

				<ProductionRunDirectory
					items={runs}
					search={runSearch}
					status={runStatus}
					pageSize={runPageSize}
					page={runPage}
					totalCount={runTotal}
					hasMore={runCursor !== null}
					loading={loadingSetup || loadingRuns}
					filtersChanged={runFiltersChanged}
					canApprove={canApproveProduction}
					{approvingId}
					onSearchChange={(value) => (runSearch = value)}
					onStatusChange={(value) => (runStatus = value)}
					onPageSizeChange={(value) => (runPageSize = value)}
					onApply={applyRunFilters}
					onPrevious={() => void changeRunPage(-1)}
					onNext={() => void changeRunPage(1)}
					onApprove={(run) => void approveRun(run)}
				/>
			</div>
		</main>
	</div>
{:else if error}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<section class="max-w-md rounded-xl border border-border bg-surface p-6 text-center">
			<h1 class="mb-2 text-xl font-bold">Stock &amp; production unavailable</h1>
			<p class="mb-5 text-sm text-text-muted" role="alert">{error}</p>
			<button class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary" onclick={() => void loadSession()}>
				Try again
			</button>
		</section>
	</main>
{/if}
