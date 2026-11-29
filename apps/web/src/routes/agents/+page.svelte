<script lang="ts">
	import { onMount } from 'svelte';
	import AgentIssueForm from '../../lib/components/agents/AgentIssueForm.svelte';
	import AgentIssueTable from '../../lib/components/agents/AgentIssueTable.svelte';
	import AgentReceiptForm from '../../lib/components/agents/AgentReceiptForm.svelte';
	import AgentStockTable from '../../lib/components/agents/AgentStockTable.svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { currentSessionResponse, problemDetail } from '../../lib/auth-api';
	import {
		confirmAgentReceipt,
		createAgentIssue,
		getAgentIssue,
		listActiveAgents,
		listAgentIssues,
		listAgentStock,
		type ActiveAgent,
		type AgentIssueInput,
		type AgentIssueStatus,
		type AgentReceiptInput,
		type AgentStockBalance,
		type AgentStockIssue,
		type AgentStockPage
	} from '../../lib/agent-stock-api';
	import {
		listInventoryLocations,
		type InventoryLocation
	} from '../../lib/inventory-api';
	import { listProducts, type Product } from '../../lib/products-api';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface AgentSession {
		userId: string;
		fullName: string;
		platformRole?: string;
		memberships: Membership[];
	}

	const pageSizes = [30, 50, 100, 200];
	let session = $state<AgentSession | null>(null);
	let membership = $state<Membership | null>(null);
	let checkingSession = $state(true);
	let loadingSetup = $state(false);
	let loadingAgents = $state(false);
	let loadingIssues = $state(false);
	let loadingBalances = $state(false);
	let loadingIssueDetail = $state(false);
	let loadingMore = $state<'agents' | 'locations' | 'products' | ''>('');
	let savingIssue = $state(false);
	let confirmingIssueId = $state('');
	let error = $state('');
	let notice = $state('');

	let agents = $state<ActiveAgent[]>([]);
	let agentCursor = $state<string | null>(null);
	let locations = $state<InventoryLocation[]>([]);
	let locationCursor = $state<string | null>(null);
	let products = $state<Product[]>([]);
	let productCursor = $state<string | null>(null);
	let selectedAgentId = $state('');
	let issueFilterAgentId = $state('');
	let selectedIssue = $state<AgentStockIssue | null>(null);
	let issues = $state<AgentStockIssue[]>([]);
	let issueCursor = $state<string | null>(null);
	let issueCursorHistory = $state<(string | null)[]>([null]);
	let issuePage = $state(1);
	let issueTotal = $state(0);
	let issueSearch = $state('');
	let issueStatus = $state<AgentIssueStatus | 'all'>('all');
	let issuePageSize = $state(50);
	let appliedIssueSearch = $state('');
	let appliedIssueStatus = $state<AgentIssueStatus | 'all'>('all');
	let appliedIssueAgentId = $state('');
	let appliedIssuePageSize = $state(50);
	let balances = $state<AgentStockBalance[]>([]);
	let balanceCursor = $state<string | null>(null);
	let balanceCursorHistory = $state<(string | null)[]>([null]);
	let balancePage = $state(1);
	let balanceTotal = $state(0);
	let balanceSearch = $state('');
	let balanceStatus = $state<'active' | 'inactive' | 'all'>('active');
	let balancePageSize = $state(50);
	let appliedBalanceSearch = $state('');
	let appliedBalanceStatus = $state<'active' | 'inactive' | 'all'>('active');
	let appliedBalancePageSize = $state(50);
	let pendingIssueKey = '';
	let receiptKeys = $state<Record<string, string>>({});

	let canIssue = $derived(
		membership !== null && ['owner', 'manager', 'warehouse'].includes(membership.role)
	);
	let canConfirmReceipt = $derived(
		membership !== null && ['owner', 'manager', 'agent'].includes(membership.role)
	);
	let isAgent = $derived(membership?.role === 'agent');
	let issueFiltersChanged = $derived(
		issueSearch.trim() !== appliedIssueSearch ||
			issueStatus !== appliedIssueStatus ||
			issueFilterAgentId !== appliedIssueAgentId ||
			issuePageSize !== appliedIssuePageSize
	);
	let balanceFiltersChanged = $derived(
		balanceSearch.trim() !== appliedBalanceSearch ||
			balanceStatus !== appliedBalanceStatus ||
			balancePageSize !== appliedBalancePageSize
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
					['owner', 'manager', 'warehouse', 'agent'].includes(item.role)
				) ?? null;
			if (!membership) {
				error = 'Your account does not have permission to view agent stock.';
				return;
			}
			selectedAgentId = isRoleAgent(membership.role) ? result.session.userId : '';
			await loadWorkspace();
		} catch {
			error = 'Could not load agent stock. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	async function selectCompany(companyId: string) {
		if (loadingSetup || savingIssue || confirmingIssueId !== '') return;
		const selected = session?.memberships.find((item) => item.companyId === companyId);
		if (!selected || !['owner', 'manager', 'warehouse', 'agent'].includes(selected.role)) return;
		membership = selected;
		agents = [];
		locations = [];
		products = [];
		issues = [];
		balances = [];
		selectedIssue = null;
		selectedAgentId = isRoleAgent(selected.role) ? session?.userId ?? '' : '';
		issueFilterAgentId = '';
		appliedIssueAgentId = '';
		agentCursor = null;
		locationCursor = null;
		productCursor = null;
		issueCursorHistory = [null];
		balanceCursorHistory = [null];
		issuePage = 1;
		balancePage = 1;
		issueTotal = 0;
		balanceTotal = 0;
		notice = '';
		await loadWorkspace();
	}

	async function loadWorkspace() {
		if (!membership || loadingSetup) return;
		loadingSetup = true;
		error = '';
		try {
			if (membership.role === 'agent') {
				agents = [];
				locations = [];
				products = [];
			} else {
				const [agentPage, locationPage, productPage] = await Promise.all([
					loadAgentDirectory(),
					listInventoryLocations(membership.companyId, { search: '', status: 'active', limit: 200 }),
					listProducts(membership.companyId, { search: '', status: 'active', limit: 200 })
				]);
				agents = agentPage.items;
				agentCursor = agentPage.page.nextCursor;
				locations = locationPage.items;
				locationCursor = locationPage.page.nextCursor;
				products = productPage.items;
				productCursor = productPage.page.nextCursor;
				if (!agents.some((item) => item.userId === selectedAgentId)) {
					selectedAgentId = agents[0]?.userId ?? '';
				}
			}
			await Promise.all([
				loadIssuePage(null, currentIssueFilters(), 1),
				loadBalancePage(null, currentBalanceFilters(), 1)
			]);
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load agent operations.';
		} finally {
			loadingSetup = false;
		}
	}

	async function loadAgentDirectory(): Promise<AgentStockPage<ActiveAgent>> {
		if (!membership) throw new Error('Select a company workspace.');
		loadingAgents = true;
		try {
			return await listActiveAgents(membership.companyId, '', 200);
		} finally {
			loadingAgents = false;
		}
	}

	async function loadMore(kind: 'agents' | 'locations' | 'products') {
		if (!membership || loadingMore) return;
		const cursor =
			kind === 'agents' ? agentCursor : kind === 'locations' ? locationCursor : productCursor;
		if (!cursor) return;
		loadingMore = kind;
		error = '';
		try {
			if (kind === 'agents') {
				const result = await listActiveAgents(membership.companyId, '', 200, cursor);
				agents = [...agents, ...result.items];
				agentCursor = result.page.nextCursor;
			} else if (kind === 'locations') {
				const result = await listInventoryLocations(
					membership.companyId,
					{ search: '', status: 'active', limit: 200 },
					cursor
				);
				locations = [...locations, ...result.items];
				locationCursor = result.page.nextCursor;
			} else {
				const result = await listProducts(
					membership.companyId,
					{ search: '', status: 'active', limit: 200 },
					cursor
				);
				products = [...products, ...result.items];
				productCursor = result.page.nextCursor;
			}
		} catch (cause) {
			error = cause instanceof Error ? cause.message : `Could not load more ${kind}.`;
		} finally {
			loadingMore = '';
		}
	}

	async function loadIssuePage(
		cursor: string | null,
		filters: {
			search: string;
			status: AgentIssueStatus | 'all';
			agentUserId: string;
			limit: number;
		},
		targetPage: number
	): Promise<AgentStockPage<AgentStockIssue> | null> {
		if (!membership || loadingIssues) return null;
		loadingIssues = true;
		error = '';
		try {
			const result = await listAgentIssues(
				membership.companyId,
				{
					search: filters.search,
					status: filters.status,
					agentUserId: isAgent ? undefined : filters.agentUserId || undefined,
					limit: filters.limit
				},
				cursor ?? undefined
			);
			issues = result.items;
			issueCursor = result.page.nextCursor;
			issueTotal = result.totalCount;
			issuePage = targetPage;
			return result;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load agent stock issues.';
			return null;
		} finally {
			loadingIssues = false;
		}
	}

	async function loadBalancePage(
		cursor: string | null,
		filters: { search: string; status: 'active' | 'inactive' | 'all'; limit: number },
		targetPage: number
	): Promise<AgentStockPage<AgentStockBalance> | null> {
		if (!membership || !selectedAgentId || loadingBalances) {
			if (!selectedAgentId) {
				balances = [];
				balanceTotal = 0;
				balanceCursor = null;
			}
			return null;
		}
		loadingBalances = true;
		error = '';
		try {
			const result = await listAgentStock(membership.companyId, selectedAgentId, filters, cursor ?? undefined);
			balances = result.items;
			balanceCursor = result.page.nextCursor;
			balanceTotal = result.totalCount;
			balancePage = targetPage;
			return result;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load agent stock balances.';
			return null;
		} finally {
			loadingBalances = false;
		}
	}

	async function applyIssueFilters(event: SubmitEvent) {
		event.preventDefault();
		const filters = currentIssueFilters({
			search: issueSearch.trim(),
			status: issueStatus,
			agentUserId: issueFilterAgentId,
			limit: issuePageSize
		});
		const result = await loadIssuePage(null, filters, 1);
		if (!result) return;
		appliedIssueSearch = filters.search;
		appliedIssueStatus = filters.status;
		appliedIssueAgentId = filters.agentUserId;
		appliedIssuePageSize = filters.limit;
		issueCursorHistory = [null];
		issuePage = 1;
		selectedIssue = null;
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
		balancePage = 1;
	}

	async function changeIssuePage(direction: -1 | 1) {
		if (loadingIssues || issueFiltersChanged) return;
		if (direction === -1) {
			if (issuePage <= 1) return;
			const previous = issuePage - 1;
			const result = await loadIssuePage(
				issueCursorHistory[previous - 1],
				currentIssueFilters(),
				previous
			);
			if (result) issueCursorHistory = issueCursorHistory.slice(0, previous);
			return;
		}
		if (!issueCursor) return;
		const cursor = issueCursor;
		const result = await loadIssuePage(cursor, currentIssueFilters(), issuePage + 1);
		if (result) issueCursorHistory = [...issueCursorHistory.slice(0, issuePage - 1), cursor];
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

	async function chooseAgent(agentId: string) {
		selectedAgentId = agentId;
		balanceCursorHistory = [null];
		balancePage = 1;
		await loadBalancePage(null, currentBalanceFilters(), 1);
	}

	async function chooseIssue(issue: AgentStockIssue) {
		if (!membership || loadingIssueDetail) return;
		selectedIssue = issue;
		selectedAgentId = issue.agentUserId;
		balanceCursorHistory = [null];
		balancePage = 1;
		loadingIssueDetail = true;
		error = '';
		try {
			selectedIssue = await getAgentIssue(membership.companyId, issue.id);
			await loadBalancePage(null, currentBalanceFilters(), 1);
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'Could not load issue details.';
		} finally {
			loadingIssueDetail = false;
		}
	}

	async function saveIssue(input: AgentIssueInput) {
		if (!membership) return;
		savingIssue = true;
		error = '';
		try {
			pendingIssueKey ||= crypto.randomUUID();
			const created = await createAgentIssue(membership.companyId, input, pendingIssueKey);
			pendingIssueKey = '';
			notice = `Stock issue for ${created.agentName} was recorded. Warehouse stock has been reduced.`;
			selectedAgentId = created.agentUserId;
			issueFilterAgentId = isAgent ? '' : created.agentUserId;
			issueStatus = 'all';
			appliedIssueAgentId = issueFilterAgentId;
			appliedIssueStatus = 'all';
			selectedIssue = created;
			const result = await loadIssuePage(null, currentIssueFilters(), 1);
			issueCursorHistory = [null];
			if (!result) {
				error = 'The issue was saved, but the issues list could not be refreshed.';
			}
			if (!(await loadBalancePage(null, currentBalanceFilters(), 1))) {
				error = 'The issue was saved, but the agent balance could not be refreshed.';
			}
		} finally {
			savingIssue = false;
		}
	}

	async function confirmReceipt(input: AgentReceiptInput) {
		if (!membership || !selectedIssue) return;
		const issue = selectedIssue;
		confirmingIssueId = issue.id;
		error = '';
		try {
			const key = receiptKeys[issue.id] ?? crypto.randomUUID();
			receiptKeys = { ...receiptKeys, [issue.id]: key };
			const saved = await confirmAgentReceipt(membership.companyId, issue.id, input, key);
			const remaining = { ...receiptKeys };
			delete remaining[issue.id];
			receiptKeys = remaining;
			selectedIssue = saved;
			notice = `Receipt confirmed for ${saved.agentName}. Agent stock now reflects actual quantities received.`;
			const [issueResult, balanceResult] = await Promise.all([
				loadIssuePage(
					issueCursorHistory[issuePage - 1] ?? null,
					currentIssueFilters(),
					issuePage
				),
				loadBalancePage(null, currentBalanceFilters(), 1)
			]);
			if (!issueResult || !balanceResult) {
				error = 'Receipt was confirmed, but the displayed stock could not be refreshed.';
			}
			balanceCursorHistory = [null];
			balancePage = 1;
		} finally {
			confirmingIssueId = '';
		}
	}

	function currentIssueFilters(
		overrides: {
			search?: string;
			status?: AgentIssueStatus | 'all';
			agentUserId?: string;
			limit?: number;
		} = {}
	) {
		return {
			search: overrides.search ?? appliedIssueSearch,
			status: overrides.status ?? appliedIssueStatus,
			agentUserId: overrides.agentUserId ?? appliedIssueAgentId,
			limit: overrides.limit ?? appliedIssuePageSize
		};
	}

	function currentBalanceFilters() {
		return {
			search: appliedBalanceSearch,
			status: appliedBalanceStatus,
			limit: appliedBalancePageSize
		};
	}

	function isRoleAgent(role: string) {
		return role === 'agent';
	}

	function isSessionResult(value: unknown): value is { session: AgentSession } {
		if (!isRecord(value) || !isRecord(value.session)) return false;
		const candidate = value.session;
		return (
			typeof candidate.userId === 'string' &&
			typeof candidate.fullName === 'string' &&
			Array.isArray(candidate.memberships) &&
			candidate.memberships.every(
				(item) =>
					isRecord(item) &&
					typeof item.companyId === 'string' &&
					typeof item.name === 'string' &&
					typeof item.role === 'string'
			)
		);
	}

	function isRecord(value: unknown): value is Record<string, unknown> {
		return typeof value === 'object' && value !== null;
	}
</script>

<svelte:head>
	<title>Agents · Sweet Life</title>
	<meta name="description" content="Manage agent stock issues, receipt confirmations, and balances." />
</svelte:head>

<div class="min-h-screen bg-bg text-text md:grid md:grid-cols-[15rem_minmax(0,1fr)]">
	{#if session}
		<WorkspaceSidebar
			session={session}
			active="agents"
			selectedCompanyId={membership?.companyId}
			onSelectCompany={selectCompany}
		/>
	{/if}
	<main class="min-w-0 p-4 sm:p-6 lg:p-8">
		<div class="mx-auto grid max-w-7xl gap-5">
			<header class="flex flex-wrap items-end justify-between gap-3">
				<div>
					<p class="mb-1 text-xs font-bold uppercase tracking-[0.14em] text-primary">Operations</p>
					<h1 class="mb-1 text-2xl font-bold sm:text-3xl">Agents</h1>
					<p class="m-0 text-sm text-text-muted">
						Issue warehouse stock, record actual receipts, and review agent balances.
					</p>
				</div>
				{#if membership}
					<p class="m-0 rounded-lg border border-border bg-surface px-3 py-2 text-sm">
						{membership.name} <span class="capitalize text-text-muted">· {membership.role}</span>
					</p>
				{/if}
			</header>

			{#if checkingSession || loadingSetup}
				<p class="rounded-xl border border-border bg-surface p-5 text-sm text-text-muted" role="status">Loading agent operations…</p>
			{/if}
			{#if error}
				<p class="m-0 rounded-lg border border-danger/30 bg-surface p-3 text-sm text-danger" role="alert">{error}</p>
			{/if}
			{#if notice}
				<p class="m-0 rounded-lg border border-sl-leaf/30 bg-surface p-3 text-sm" role="status">{notice}</p>
			{/if}

			{#if canIssue}
				<AgentIssueForm
					{agents}
					{locations}
					{products}
					{loadingMore}
					hasMoreAgents={agentCursor !== null}
					hasMoreLocations={locationCursor !== null}
					hasMoreProducts={productCursor !== null}
					saving={savingIssue}
					onLoadMore={loadMore}
					onSubmit={saveIssue}
				/>
			{/if}

			<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-label="Agent stock filters">
				<form class="grid gap-3 sm:grid-cols-2 lg:grid-cols-5" onsubmit={applyIssueFilters}>
					{#if !isAgent}
						<label class="grid gap-1 text-xs font-semibold" for="issue-agent-filter">
							Agent
							<select id="issue-agent-filter" bind:value={issueFilterAgentId} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
								<option value="">All agents</option>
								{#each agents as agent (agent.userId)}
									<option value={agent.userId}>{agent.fullName}</option>
								{/each}
							</select>
						</label>
					{/if}
					<label class="grid gap-1 text-xs font-semibold" for="issue-search">
						Search
						<input id="issue-search" bind:value={issueSearch} maxlength="100" placeholder="Agent or product" class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
					</label>
					<label class="grid gap-1 text-xs font-semibold" for="issue-status">
						Status
						<select id="issue-status" bind:value={issueStatus} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
							<option value="all">All statuses</option>
							<option value="awaiting_receipt">Awaiting receipt</option>
							<option value="received">Received</option>
							<option value="received_variance">Received with variance</option>
						</select>
					</label>
					<label class="grid gap-1 text-xs font-semibold" for="issue-page-size">
						Rows per page
						<select id="issue-page-size" bind:value={issuePageSize} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
							{#each pageSizes as size}<option value={size}>{size}</option>{/each}
						</select>
					</label>
					<button type="submit" class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50" disabled={loadingIssues || !membership}>Apply filters</button>
				</form>
				{#if issueFiltersChanged}
					<p class="mb-0 mt-2 text-xs text-warning" role="status">Apply the changed filters before changing pages.</p>
				{/if}
			</section>

			<AgentIssueTable
				{issues}
				selectedIssueId={selectedIssue?.id ?? ''}
				loading={loadingIssues}
				page={issuePage}
				pageSize={appliedIssuePageSize}
				totalCount={issueTotal}
				hasPrevious={issuePage > 1 && !issueFiltersChanged}
				hasNext={issueCursor !== null && !issueFiltersChanged}
				onSelect={chooseIssue}
				onPage={changeIssuePage}
			/>

			{#if loadingIssueDetail}
				<p class="m-0 text-sm text-text-muted" role="status">Loading issue details…</p>
			{/if}
			{#if canConfirmReceipt}
				<AgentReceiptForm
					issue={selectedIssue}
					saving={confirmingIssueId === selectedIssue?.id}
					onSubmit={confirmReceipt}
				/>
			{/if}

			{#if !isAgent}
				<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-label="Agent balance filters">
					<div class="mb-3">
						<h2 class="mb-1 text-lg font-bold">Review agent balance</h2>
						<p class="m-0 text-sm text-text-muted">Select an agent to view their current stock ledger balance.</p>
					</div>
					<form class="grid gap-3 sm:grid-cols-2 lg:grid-cols-5" onsubmit={applyBalanceFilters}>
						<label class="grid gap-1 text-xs font-semibold" for="balance-agent">
							Agent
							<select id="balance-agent" value={selectedAgentId} disabled={loadingAgents || agents.length === 0} onchange={(event) => void chooseAgent(event.currentTarget.value)} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
								<option value="">Select an agent</option>
								{#each agents as agent (agent.userId)}
									<option value={agent.userId}>{agent.fullName}</option>
								{/each}
							</select>
						</label>
						<label class="grid gap-1 text-xs font-semibold" for="balance-search">
							Product search
							<input id="balance-search" bind:value={balanceSearch} maxlength="100" placeholder="SKU or product" class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
						</label>
						<label class="grid gap-1 text-xs font-semibold" for="balance-status">
							Product status
							<select id="balance-status" bind:value={balanceStatus} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
								<option value="active">Active</option><option value="inactive">Inactive</option><option value="all">All</option>
							</select>
						</label>
						<label class="grid gap-1 text-xs font-semibold" for="balance-page-size">
							Rows per page
							<select id="balance-page-size" bind:value={balancePageSize} class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal">
								{#each pageSizes as size}<option value={size}>{size}</option>{/each}
							</select>
						</label>
						<button type="submit" class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50" disabled={loadingBalances || !selectedAgentId}>Apply filters</button>
					</form>
					{#if balanceFiltersChanged}
						<p class="mb-0 mt-2 text-xs text-warning" role="status">Apply the changed filters before changing pages.</p>
					{/if}
				</section>
			{/if}
			<AgentStockTable
				{balances}
				loading={loadingBalances}
				page={balancePage}
				pageSize={appliedBalancePageSize}
				totalCount={balanceTotal}
				hasPrevious={balancePage > 1 && !balanceFiltersChanged}
				hasNext={balanceCursor !== null && !balanceFiltersChanged}
				onPage={changeBalancePage}
			/>
		</div>
	</main>
</div>
