<script lang="ts">
	import { onMount } from 'svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { authFetch, currentSessionResponse, problemDetail } from '../../lib/auth-api';

	interface SetupSession {
		fullName: string;
		email: string;
		platformRole: string;
		memberships: { companyId: string; name: string; role: string }[];
	}

	interface BusinessSetup {
		groupId: string;
		groupName: string;
		companyId: string;
		companyName: string;
		baseCurrency: string;
		financialYearStartMonth: number;
		financialYearStartDay: number;
		timeZone: string;
	}

	let session = $state<SetupSession | null>(null);
	let setup = $state<BusinessSetup | null>(null);
	let groupName = $state('Sweet Life Group of Company');
	let companyName = $state('Sweet Life Mineral Water');
	let baseCurrency = $state('USD');
	let financialYearStartMonth = $state(1);
	let financialYearStartDay = $state(1);
	let checking = $state(true);
	let saving = $state(false);
	let error = $state('');
	let notice = $state('');

	onMount(() => {
		void loadSetup();
	});

	async function loadSetup() {
		error = '';
		try {
			const sessionResponse = await currentSessionResponse();
			if (sessionResponse.status === 401) {
				location.replace('/login');
				return;
			}
			if (!sessionResponse.ok) {
				error = await problemDetail(sessionResponse);
				return;
			}
			const sessionResult: unknown = await sessionResponse.json();
			if (!isSessionResult(sessionResult)) {
				error = 'Your account details could not be read. Try again.';
				return;
			}
			session = sessionResult.session;
			if (session.platformRole !== 'super_admin') {
				error = 'Business setup is managed by the Super Admin.';
				return;
			}

			const response = await authFetch('/system/business-setup');
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isSetupResult(result)) {
				error = 'Business setup details could not be read. Try again.';
				return;
			}
			setup = result.setup ?? null;
			if (setup) {
				groupName = setup.groupName;
				companyName = setup.companyName;
				baseCurrency = setup.baseCurrency;
				financialYearStartMonth = setup.financialYearStartMonth;
				financialYearStartDay = setup.financialYearStartDay;
			}
		} catch {
			error = 'Could not load business setup. Check your connection and try again.';
		} finally {
			checking = false;
		}
	}

	async function saveSetup(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		notice = '';
		saving = true;
		try {
			const response = await authFetch('/system/business-setup', {
				method: 'PUT',
				body: JSON.stringify({
					groupName,
					companyName,
					baseCurrency,
					financialYearStartMonth,
					financialYearStartDay
				})
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isSetupResult(result) || !result.configured || !result.setup) {
				error = 'The business setup could not be confirmed. Refresh and check its status.';
				return;
			}
			setup = result.setup;
			const refreshedSession = await currentSessionResponse();
			if (refreshedSession.ok) {
				const sessionResult: unknown = await refreshedSession.json();
				if (isSessionResult(sessionResult)) session = sessionResult.session;
			}
			notice = 'Your business workspace is ready. You are now its company owner.';
		} catch {
			error = 'Business setup could not be saved. Check your connection and try again.';
		} finally {
			saving = false;
		}
	}

	function isSessionResult(value: unknown): value is { session: SetupSession } {
		if (typeof value !== 'object' || value === null || !('session' in value)) return false;
		const candidate = value.session;
		return (
			typeof candidate === 'object' &&
			candidate !== null &&
			'fullName' in candidate &&
			typeof candidate.fullName === 'string' &&
			'email' in candidate &&
			typeof candidate.email === 'string' &&
			'platformRole' in candidate &&
			typeof candidate.platformRole === 'string' &&
			'memberships' in candidate &&
			Array.isArray(candidate.memberships)
		);
	}

	function isSetupResult(
		value: unknown
	): value is { configured: boolean; setup?: BusinessSetup } {
		if (typeof value !== 'object' || value === null || !('configured' in value)) return false;
		if (typeof value.configured !== 'boolean') return false;
		if (!value.configured) return true;
		if (!('setup' in value) || typeof value.setup !== 'object' || value.setup === null) return false;
		const candidate = value.setup;
		return (
			'groupId' in candidate &&
			typeof candidate.groupId === 'string' &&
			'groupName' in candidate &&
			typeof candidate.groupName === 'string' &&
			'companyId' in candidate &&
			typeof candidate.companyId === 'string' &&
			'companyName' in candidate &&
			typeof candidate.companyName === 'string' &&
			'baseCurrency' in candidate &&
			typeof candidate.baseCurrency === 'string' &&
			'financialYearStartMonth' in candidate &&
			typeof candidate.financialYearStartMonth === 'number' &&
			'financialYearStartDay' in candidate &&
			typeof candidate.financialYearStartDay === 'number' &&
			'timeZone' in candidate &&
			typeof candidate.timeZone === 'string'
		);
	}
</script>

<svelte:head>
	<title>Business setup | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if checking}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Loading business setup…</p>
	</main>
{:else if session?.platformRole === 'super_admin'}
	<div class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]">
		<WorkspaceSidebar {session} active="setup" />
		<main class="min-w-0">
			<header class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4">
				<div class="flex items-center gap-3 text-xs text-text-muted">
					<a href="/dashboard" class="font-semibold text-primary hover:underline">Workspace</a>
					<span aria-hidden="true">/</span>
					<strong class="font-semibold text-text">Business setup</strong>
				</div>
				<a href="/dashboard" class="text-sm font-semibold text-primary underline underline-offset-4">
					Back to overview
				</a>
			</header>
			<div class="mx-auto max-w-3xl px-5 py-8 sm:px-8 sm:py-12">
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">FIRST-TIME SETUP</p>
				<h1 class="mb-2 text-3xl font-bold tracking-tight">Set up your business workspace</h1>
				<p class="mb-8 text-sm leading-6 text-text-muted">
					Start with Sweet Life Mineral Water. We’ll use USD as the reporting currency and Monrovia time.
					You can enter real opening balances after the accounting setup is in place.
				</p>

				{#if error}
					<p class="mb-5 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
						{error}
					</p>
				{/if}
				{#if notice}
					<p class="mb-5 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
						{notice}
					</p>
				{/if}

				{#if setup}
					<section class="mb-6 rounded-2xl border border-success/30 bg-surface p-5 shadow-sm sm:p-7">
						<h2 class="mb-4 text-lg font-bold">Workspace configured</h2>
						<dl class="grid gap-3 text-sm sm:grid-cols-2">
							<div><dt class="text-text-muted">Group</dt><dd class="font-semibold">{setup.groupName}</dd></div>
							<div><dt class="text-text-muted">Company</dt><dd class="font-semibold">{setup.companyName}</dd></div>
							<div><dt class="text-text-muted">Reporting currency</dt><dd class="font-semibold">{setup.baseCurrency}</dd></div>
							<div><dt class="text-text-muted">Financial year begins</dt><dd class="font-semibold">{new Intl.DateTimeFormat('en', { month: 'long' }).format(new Date(2025, setup.financialYearStartMonth - 1, setup.financialYearStartDay))} {setup.financialYearStartDay}</dd></div>
						</dl>
						<p class="mb-0 mt-5 text-sm leading-6 text-text-muted">
							Your account has the company Owner role. Review the starter accounts and enter verified opening balances before recording daily business activity.
						</p>
						<a
							href="/accounting"
							class="mt-4 inline-flex min-h-10 items-center rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary"
						>
							Review accounts and balances
						</a>
					</section>
				{:else}
					<section class="rounded-2xl border border-border bg-surface p-5 shadow-sm sm:p-7">
						<h2 class="mb-1 text-lg font-bold">Organization details</h2>
						<p class="mb-5 text-sm leading-6 text-text-muted">
							This creates the group and the first company workspace. The setup is saved once and cannot be duplicated.
						</p>
						<form class="grid gap-5" onsubmit={saveSetup}>
							<label class="grid gap-1.5 text-sm font-semibold" for="group-name">
								Group name
								<input id="group-name" bind:value={groupName} maxlength="160" required class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20" />
							</label>
							<label class="grid gap-1.5 text-sm font-semibold" for="company-name">
								First company
								<input id="company-name" bind:value={companyName} maxlength="160" required class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20" />
							</label>
							<div class="grid gap-4 sm:grid-cols-2">
								<label class="grid gap-1.5 text-sm font-semibold" for="base-currency">
									Reporting currency
									<select id="base-currency" bind:value={baseCurrency} class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20">
										<option value="USD">US dollar (USD)</option>
										<option value="LRD">Liberian dollar (LRD)</option>
									</select>
								</label>
								<label class="grid gap-1.5 text-sm font-semibold" for="year-start">
									Financial year begins
									<select id="year-start" bind:value={financialYearStartMonth} class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-primary focus:ring-2 focus:ring-primary/20">
										<option value={1}>January 1</option>
										<option value={2}>February 1</option>
										<option value={3}>March 1</option>
										<option value={4}>April 1</option>
										<option value={5}>May 1</option>
										<option value={6}>June 1</option>
										<option value={7}>July 1</option>
										<option value={8}>August 1</option>
										<option value={9}>September 1</option>
										<option value={10}>October 1</option>
										<option value={11}>November 1</option>
										<option value={12}>December 1</option>
									</select>
								</label>
							</div>
							<p class="mb-0 text-xs leading-5 text-text-muted">
								We'll start the financial year on the first day of your selected month. Confirm this matches your company records before continuing.
							</p>
							<button disabled={saving} class="min-h-11 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:cursor-not-allowed disabled:opacity-60">
								{saving ? 'Setting up…' : 'Create business workspace'}
							</button>
						</form>
					</section>
				{/if}
			</div>
		</main>
	</div>
{:else}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="alert">{error || 'Business setup is unavailable.'}</p>
	</main>
{/if}
