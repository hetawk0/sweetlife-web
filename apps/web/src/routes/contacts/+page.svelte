<script lang="ts">
	import { onMount } from 'svelte';
	import ContactDirectory from '../../lib/components/contacts/ContactDirectory.svelte';
	import ContactEditor from '../../lib/components/contacts/ContactEditor.svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { currentSessionResponse, problemDetail } from '../../lib/auth-api';
	import {
		isContactPage,
		listContacts,
		type Contact,
		type ContactFilters,
		type ContactPage,
		type ContactStatus,
		type ContactType
	} from '../../lib/contacts-api';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface ContactSession {
		fullName: string;
		email: string;
		platformRole?: string;
		memberships: Membership[];
	}

	let session = $state<ContactSession | null>(null);
	let membership = $state<Membership | null>(null);
	let type = $state<ContactType>('customer');
	let contacts = $state<Contact[]>([]);
	let nextCursor = $state<string | null>(null);
	let cursorHistory = $state<(string | null)[]>([null]);
	let page = $state(1);
	let totalCount = $state(0);
	let baseCurrency = $state<'USD' | 'LRD'>('USD');
	let search = $state('');
	let status = $state<ContactStatus>('active');
	let pageSize = $state(50);
	let appliedSearch = $state('');
	let appliedStatus = $state<ContactStatus>('active');
	let appliedPageSize = $state(50);
	let checkingSession = $state(true);
	let loading = $state(false);
	let error = $state('');
	let notice = $state('');
	let editingContact = $state<Contact | null | undefined>(undefined);
	let filtersChanged = $derived(
		search.trim() !== appliedSearch || status !== appliedStatus || pageSize !== appliedPageSize
	);
	let canManage = $derived(
		membership !== null &&
			['owner', 'manager', 'accountant', 'agent'].includes(membership.role)
	);
	let canViewSuppliers = $derived(membership?.role !== 'agent');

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
					['owner', 'manager', 'accountant', 'agent'].includes(item.role)
				) ?? null;
			if (!membership) {
				error =
					result.session.memberships.length === 0
						? 'No company workspace is assigned to your account.'
						: 'Your account does not have permission to view company contacts.';
				return;
			}
			await loadContacts(null, currentFilters());
		} catch {
			error = 'Could not load contacts. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	async function selectCompany(companyId: string) {
		const selected = session?.memberships.find((item) => item.companyId === companyId);
		if (!selected || selected.companyId === membership?.companyId) return;
		membership = selected;
		if (selected.role === 'agent') type = 'customer';
		contacts = [];
		cursorHistory = [null];
		page = 1;
		totalCount = 0;
		nextCursor = null;
		editingContact = undefined;
		notice = '';
		await loadContacts(null, currentFilters(), 1);
	}

	async function selectType(nextType: ContactType) {
		if (nextType === type || (nextType === 'supplier' && !canViewSuppliers)) return;
		type = nextType;
		contacts = [];
		cursorHistory = [null];
		page = 1;
		totalCount = 0;
		nextCursor = null;
		editingContact = undefined;
		await loadContacts(null, currentFilters(), 1);
	}

	async function loadContacts(
		cursor: string | null,
		filters: ContactFilters,
		targetPage = page
	): Promise<ContactPage | null> {
		if (!membership || loading) return null;
		loading = true;
		error = '';
		try {
			const result = await listContacts(
				membership.companyId,
				type,
				filters,
				cursor ?? undefined
			);
			contacts = result.items;
			nextCursor = result.page.nextCursor;
			totalCount = result.totalCount;
			baseCurrency = result.baseCurrency;
			page = targetPage;
			return result;
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'Could not load contacts. Check your connection and try again.';
			return null;
		} finally {
			loading = false;
		}
	}

	async function applyFilters(event: SubmitEvent) {
		event.preventDefault();
		const filters = { search: search.trim(), status, limit: pageSize };
		const result = await loadContacts(null, filters, 1);
		if (!result) return;
		appliedSearch = filters.search;
		appliedStatus = filters.status;
		appliedPageSize = filters.limit;
		cursorHistory = [null];
		page = 1;
	}

	async function changePage(direction: -1 | 1) {
		if (loading || filtersChanged) return;
		if (direction === -1) {
			if (page <= 1) return;
			const previousPage = page - 1;
			const result = await loadContacts(
				cursorHistory[previousPage - 1],
				currentFilters(),
				previousPage
			);
			if (result) cursorHistory = cursorHistory.slice(0, previousPage);
			return;
		}
		if (!nextCursor) return;
		const cursor = nextCursor;
		const result = await loadContacts(cursor, currentFilters(), page + 1);
		if (result) cursorHistory = [...cursorHistory.slice(0, page - 1), cursor];
	}

	function currentFilters(): ContactFilters {
		return { search: appliedSearch, status: appliedStatus, limit: appliedPageSize };
	}

	async function contactSaved(saved: Contact, created: boolean) {
		const result = await loadContacts(null, currentFilters(), 1);
		if (!result) {
			throw new Error('The contact was saved, but the list could not be refreshed. Reload to confirm it.');
		}
		cursorHistory = [null];
		page = 1;
		editingContact = undefined;
		notice = created
			? `${type === 'customer' ? 'Customer' : 'Supplier'} ${saved.name} created.`
			: `${type === 'customer' ? 'Customer' : 'Supplier'} ${saved.name} updated.`;
	}

	function isSessionResult(value: unknown): value is { session: ContactSession } {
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
	<title>Sweet Life | Contacts</title>
	<meta name="description" content="Manage company customers and suppliers." />
</svelte:head>

{#if checkingSession}
	<main class="grid min-h-screen place-items-center bg-bg p-6 text-sm text-text-muted" aria-live="polite">
		Checking your Sweet Life workspace…
	</main>
{:else if session && membership}
	<div class="min-h-screen bg-bg text-text md:grid md:grid-cols-[15rem_minmax(0,1fr)]">
		<WorkspaceSidebar
			{session}
			active="contacts"
			selectedCompanyId={membership.companyId}
			onSelectCompany={selectCompany}
		/>
		<main class="min-w-0 p-4 sm:p-6 lg:p-8">
			<header class="mb-6">
				<p class="mb-1 text-xs font-bold uppercase tracking-[0.12em] text-primary">Directory</p>
				<h1 class="mb-2 text-2xl font-bold tracking-tight sm:text-3xl">Contacts</h1>
				<p class="mb-0 text-sm text-text-muted">
					Company records for customers and suppliers. Agent access is limited to customers they created.
				</p>
			</header>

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

			<div class="mb-4 flex gap-2" role="tablist" aria-label="Contact type">
				<button
					type="button"
					role="tab"
					aria-selected={type === 'customer'}
					disabled={loading}
					onclick={() => void selectType('customer')}
					class="min-h-10 rounded-lg px-4 text-sm font-semibold {type === 'customer' ? 'bg-primary text-on-primary' : 'border border-border bg-surface text-primary'} disabled:opacity-50"
				>
					Customers
				</button>
				{#if canViewSuppliers}
					<button
						type="button"
						role="tab"
						aria-selected={type === 'supplier'}
						disabled={loading}
						onclick={() => void selectType('supplier')}
						class="min-h-10 rounded-lg px-4 text-sm font-semibold {type === 'supplier' ? 'bg-primary text-on-primary' : 'border border-border bg-surface text-primary'} disabled:opacity-50"
					>
						Suppliers
					</button>
				{/if}
			</div>

			<ContactDirectory
				{type}
				{contacts}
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
				onCreate={() => (editingContact = null)}
				onEdit={(contact) => (editingContact = contact)}
			/>

			{#if editingContact !== undefined && membership}
				<ContactEditor
					companyId={membership.companyId}
					{type}
					{baseCurrency}
					contact={editingContact}
					onClose={() => (editingContact = undefined)}
					onSaved={contactSaved}
				/>
			{/if}
		</main>
	</div>
{:else}
	<main class="mx-auto max-w-xl p-8 text-center">
		<h1 class="mb-2 text-xl font-bold">Contacts unavailable</h1>
		<p class="mb-0 text-sm text-text-muted">{error || 'No company workspace is assigned to your account.'}</p>
	</main>
{/if}
