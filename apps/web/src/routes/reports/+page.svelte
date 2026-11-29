<script lang="ts">
	import { onMount } from 'svelte';
	import TrialBalanceReport from '../../lib/components/accounting/TrialBalanceReport.svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { currentSessionResponse, problemDetail } from '../../lib/auth-api';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface ReportsSession {
		fullName: string;
		email: string;
		platformRole?: string;
		memberships: Membership[];
	}

	const reportRoles = new Set(['owner', 'manager', 'accountant', 'viewer']);

	let session = $state<ReportsSession | null>(null);
	let membership = $state<Membership | null>(null);
	let checkingSession = $state(true);
	let error = $state('');
	let reportMemberships = $derived(
		session?.memberships.filter((item) => reportRoles.has(item.role)) ?? []
	);
	let sidebarSession = $derived(
		session ? { ...session, memberships: reportMemberships } : null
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
			membership = result.session.memberships.find((item) => reportRoles.has(item.role)) ?? null;
			if (!membership) {
				error = result.session.memberships.length === 0
					? 'No company workspace is assigned to your account.'
					: 'Your account does not have permission to view company reports.';
			}
		} catch {
			error = 'Could not load reports. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	function selectCompany(companyId: string) {
		const selected = reportMemberships.find((item) => item.companyId === companyId);
		if (!selected || selected.companyId === membership?.companyId) return;
		membership = selected;
		error = '';
	}

	function isSessionResult(value: unknown): value is { session: ReportsSession } {
		if (!isRecord(value) || !isRecord(value.session)) return false;
		const candidate = value.session;
		return (
			typeof candidate.fullName === 'string' &&
			typeof candidate.email === 'string' &&
			(candidate.platformRole === undefined || typeof candidate.platformRole === 'string') &&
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
	<title>Reports | Sweet Life</title>
	<meta name="description" content="View company financial reports." />
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if checkingSession}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Checking your secure session…</p>
	</main>
{:else if session && membership && sidebarSession}
	<div class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]">
		<WorkspaceSidebar
			session={sidebarSession}
			active="reports"
			selectedCompanyId={membership.companyId}
			onSelectCompany={selectCompany}
		/>
		<main class="min-w-0">
			<header class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4">
				<div class="flex items-center gap-3 text-xs text-text-muted">
					<a href="/dashboard" class="font-semibold text-primary hover:underline">Workspace</a>
					<span aria-hidden="true">/</span>
					<strong class="font-semibold text-text">Reports</strong>
				</div>
				<strong class="max-w-56 truncate text-xs text-text-muted">{membership.name}</strong>
			</header>

			<div class="mx-auto w-full max-w-[92rem] px-4 pb-8 pt-7 sm:px-6 lg:px-10">
				<header class="mb-6">
					<p class="mb-1 text-xs font-bold uppercase tracking-[0.12em] text-primary">Company reporting</p>
					<h1 class="mb-2 text-2xl font-bold tracking-tight sm:text-3xl">Reports</h1>
					<p class="mb-0 max-w-3xl text-sm text-text-muted">
						Reports use posted, company-scoped records. The trial balance is available now; other reports will appear when their data and APIs are ready.
					</p>
				</header>

				{#if error}
					<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
						{error}
					</p>
				{/if}

				<section aria-label="Trial balance report">
					{#key membership.companyId}
						<TrialBalanceReport companyId={membership.companyId} />
					{/key}
				</section>

				{#if ['owner', 'accountant'].includes(membership.role)}
					<p class="mt-5 text-sm text-text-muted">
						Need to review the chart of accounts or journals?
						<a href="/accounting" class="font-semibold text-primary underline underline-offset-2">Open Accounting</a>.
					</p>
				{/if}
			</div>
		</main>
	</div>
{:else}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<section class="w-full max-w-md rounded-xl border border-border bg-surface p-6 text-center">
			<h1 class="mb-2 text-xl font-bold">Reports unavailable</h1>
			<p class="mb-5 text-sm text-text-muted" role="alert">
				{error || 'Your account does not have access to company reports.'}
			</p>
			<a href="/dashboard" class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary">
				Return to workspace
			</a>
		</section>
	</main>
{/if}
