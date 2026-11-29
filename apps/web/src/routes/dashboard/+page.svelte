<script lang="ts">
	import { onMount } from 'svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { authFetch, currentSessionResponse, problemDetail } from '../../lib/auth-api';

	interface WorkspaceSession {
		fullName: string;
		email: string;
		platformRole: string;
		memberships: { companyId: string; name: string; role: string }[];
	}

	let session = $state<WorkspaceSession | null>(null);
	let checkingSession = $state(true);
	let sessionError = $state('');
	let signingOut = $state(false);
	let businessSetupConfigured = $state(false);

	onMount(() => {
		void loadSession();
	});

	async function loadSession() {
		try {
			const response = await currentSessionResponse();
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) {
				sessionError = await problemDetail(response);
				return;
			}
			const result: { session: WorkspaceSession } = await response.json();
			session = result.session;
			if (session.platformRole === 'super_admin') {
				const setupResponse = await authFetch('/system/business-setup');
				if (setupResponse.ok) {
					const setupResult: unknown = await setupResponse.json();
					if (
						typeof setupResult === 'object' &&
						setupResult !== null &&
						'configured' in setupResult &&
						typeof setupResult.configured === 'boolean'
					) {
						businessSetupConfigured = setupResult.configured;
					} else {
						sessionError = 'Business setup status could not be read. Try reloading the workspace.';
					}
				} else {
					sessionError = await problemDetail(setupResponse);
				}
			}
			sessionStorage.removeItem('sl_invitation_token');
		} catch {
			sessionError = 'Could not load your workspace session. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	async function signOut() {
		signingOut = true;
		sessionError = '';
		try {
			const response = await authFetch('/logout', { method: 'POST' });
			if (!response.ok) {
				sessionError = await problemDetail(response);
				return;
			}
			location.assign('/login');
		} catch {
			sessionError = 'Sign-out could not be completed. Check your connection and try again.';
		} finally {
			signingOut = false;
		}
	}
</script>

<svelte:head>
	<title>Sweet Life | Business overview</title>
	<meta
		name="description"
		content="Business management and bookkeeping for Sweet Life Group of Company."
	/>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if checkingSession}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Checking your secure session…</p>
	</main>
{:else if sessionError && !session}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<section class="max-w-md rounded-xl border border-border bg-surface p-6 text-center">
			<h1 class="mb-2 text-xl font-bold">Workspace unavailable</h1>
			<p class="mb-5 text-sm text-text-muted" role="alert">{sessionError}</p>
			<button class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary" onclick={() => void loadSession()}>
				Try again
			</button>
		</section>
	</main>
{:else if session}
<div
	class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]"
	data-company="group"
>
	<WorkspaceSidebar {session} active="overview" />

	<main class="min-w-0">
		<header
			class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4"
		>
			<div class="flex items-center gap-3 text-xs text-text-muted">
				<span>Workspace</span>
				<span aria-hidden="true">/</span>
				<strong class="font-semibold text-text">Overview</strong>
			</div>
			<div class="flex items-center gap-3">
				<span
					class="rounded-full border border-border px-2.5 py-1 text-[0.68rem] text-text-muted max-sm:hidden"
				>
					Workspace setup
				</span>
				<details class="relative">
					<summary
						class="flex min-h-9 cursor-pointer list-none items-center gap-2 rounded-lg border border-border px-3 text-xs font-semibold text-text hover:bg-surface-tint [&::-webkit-details-marker]:hidden"
					>
						<span class="max-w-36 truncate max-sm:max-w-24">{session.fullName}</span>
						<span aria-hidden="true">⌄</span>
					</summary>
					<div class="absolute right-0 top-full z-20 mt-2 grid w-64 gap-2 rounded-xl border border-border bg-surface p-3 shadow-xl">
						<p class="mb-1 break-all text-xs text-text-muted">{session.email}</p>
						<a href="/settings" class="rounded-lg px-3 py-2 text-sm font-semibold hover:bg-surface-tint">
							Account settings
						</a>
						<button
							class="rounded-lg border border-border px-3 py-2 text-left text-sm font-semibold text-text hover:bg-surface-tint disabled:opacity-60"
							disabled={signingOut}
							onclick={() => void signOut()}
						>
							{signingOut ? 'Signing out…' : 'Sign out'}
						</button>
					</div>
				</details>
			</div>
		</header>

		<div class="mx-auto w-full max-w-[92rem] px-10 pb-6 pt-9 max-md:px-4 max-md:pt-6">
				{#if sessionError}
					<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">{sessionError}</p>
				{/if}
				{#if session.memberships.length === 0}
					<section class="mb-5 rounded-xl border border-warning/40 bg-warning-bg p-4">
						<h2 class="mb-1 text-sm font-bold">No company workspace is assigned</h2>
						<p class="mb-0 text-xs text-warning">Ask a company owner to invite you. Platform access does not automatically grant access to company records.</p>
					</section>
				{/if}
			<section class="mb-6 flex items-end justify-between gap-5 max-sm:flex-col max-sm:items-start">
				<div>
					<p class="mb-1 text-[0.66rem] font-bold tracking-[0.1em] text-sl-leaf-deep">
						SWEET LIFE GROUP OF COMPANY
					</p>
					<h1 class="mb-1 text-3xl font-bold tracking-tight max-sm:text-2xl">Business overview</h1>
					<p class="mb-0 text-sm text-text-muted">
						A clearer view of your operations, stock and money starts here.
					</p>
				</div>
				<div
					class="inline-flex items-center gap-2 rounded-lg border border-border bg-surface px-3 py-2 text-xs text-text-muted"
				>
					<span class="text-sl-blue" aria-hidden="true">▦</span>
					<span>Workspace setup</span>
				</div>
			</section>

			<section
				class="mb-5 flex items-center gap-4 rounded-xl border border-[#edc990] bg-warning-bg p-4 max-sm:flex-wrap max-sm:p-3"
				aria-labelledby="setup-title"
			>
				<div
					class="grid size-8 shrink-0 place-items-center rounded-full bg-[#f5a524] font-extrabold text-[#332000]"
					aria-hidden="true">!</div
				>
				<div class="min-w-0 flex-1">
					<h2 id="setup-title" class="mb-0.5 text-sm font-bold">
						{businessSetupConfigured ? 'Organization setup complete' : 'Set up your business workspace'}
					</h2>
					<p class="mb-0 max-w-5xl text-xs text-warning">
						{businessSetupConfigured
							? 'Your group and Mineral Water company are saved. Review the starter accounts and enter verified opening balances before recording business activity.'
							: 'Create the company workspace and set its reporting currency and financial year before entering business records.'}
					</p>
				</div>
				{#if session.platformRole === 'super_admin'}
					<a
						href="/setup"
						class="shrink-0 rounded-lg bg-[#f9dfb5] px-3 py-2 text-xs font-bold text-warning hover:underline"
					>
						{businessSetupConfigured ? 'View setup' : 'Start setup'}
					</a>
				{:else}
					<span class="rounded-full bg-[#f9dfb5] px-2.5 py-1 text-[0.68rem] font-bold text-warning">
						Awaiting setup
					</span>
				{/if}
			</section>

			<section class="mb-5 grid grid-cols-4 gap-4 max-xl:grid-cols-2 max-sm:gap-2.5" aria-label="Dashboard data status">
				<article class="min-h-32 rounded-xl border border-border bg-surface p-4 shadow-sm max-sm:p-3">
					<div class="flex items-center justify-between text-xs font-semibold text-text-muted">
						<span>Sales</span>
						<span class="grid size-7 place-items-center rounded-lg bg-info-bg text-xs font-extrabold text-sl-blue" aria-hidden="true">S</span>
					</div>
					<p class="mb-0 mt-2 text-2xl font-bold tracking-tight">—</p>
					<p class="mb-0 mt-1 text-[0.68rem] text-text-muted">Waiting for business data</p>
				</article>
				<article class="min-h-32 rounded-xl border border-border bg-surface p-4 shadow-sm max-sm:p-3">
					<div class="flex items-center justify-between text-xs font-semibold text-text-muted">
						<span>Money collected</span>
						<span class="grid size-7 place-items-center rounded-lg bg-success-bg text-xs font-extrabold text-success" aria-hidden="true">M</span>
					</div>
					<p class="mb-0 mt-2 text-2xl font-bold tracking-tight">—</p>
					<p class="mb-0 mt-1 text-[0.68rem] text-text-muted">USD and LRD reporting</p>
				</article>
				<article class="min-h-32 rounded-xl border border-border bg-surface p-4 shadow-sm max-sm:p-3">
					<div class="flex items-center justify-between text-xs font-semibold text-text-muted">
						<span>Outstanding</span>
						<span class="grid size-7 place-items-center rounded-lg bg-warning-bg text-xs font-extrabold text-warning" aria-hidden="true">O</span>
					</div>
					<p class="mb-0 mt-2 text-2xl font-bold tracking-tight">—</p>
					<p class="mb-0 mt-1 text-[0.68rem] text-text-muted">Customer and agent balances</p>
				</article>
				<article class="min-h-32 rounded-xl border border-border bg-surface p-4 shadow-sm max-sm:p-3">
					<div class="flex items-center justify-between text-xs font-semibold text-text-muted">
						<span>Stock on hand</span>
						<span class="grid size-7 place-items-center rounded-lg bg-surface-tint text-xs font-extrabold text-sl-navy" aria-hidden="true">I</span>
					</div>
					<p class="mb-0 mt-2 text-2xl font-bold tracking-tight">—</p>
					<p class="mb-0 mt-1 text-[0.68rem] text-text-muted">Warehouse and agent stock</p>
				</article>
			</section>

			<section class="grid grid-cols-[minmax(0,1.4fr)_minmax(18rem,0.9fr)] gap-4 max-lg:grid-cols-1" aria-label="Business modules">
				<article class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
					<div class="mb-3 flex items-start justify-between gap-3">
						<div>
							<h2 class="mb-1 text-base font-bold tracking-tight">Getting started</h2>
							<p class="mb-0 text-xs text-text-muted">Build the essentials in a safe order.</p>
						</div>
						<span class="rounded-full bg-surface-tint px-2 py-1 text-[0.6rem] font-bold tracking-wider text-sl-navy">
							{businessSetupConfigured ? 'ORGANIZATION READY' : 'SETUP INCOMPLETE'}
						</span>
					</div>
					<ol class="m-0 grid list-none gap-1 p-0">
						<li class="flex items-start gap-3 border-b border-border px-1 py-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full bg-primary text-xs font-bold text-on-primary">1</span>
							<div class="grid flex-1 gap-0.5">
								<strong class="text-xs font-semibold">Set up your business workspace</strong>
								<small class="text-[0.68rem] leading-relaxed text-text-muted">Save the group, Mineral Water company, reporting currency and financial year.</small>
							</div>
							{#if session.platformRole === 'super_admin'}
								<a href="/setup" class="pt-0.5 text-[0.68rem] font-bold text-primary hover:underline">
									{businessSetupConfigured ? 'Review' : 'Start'}
								</a>
							{/if}
						</li>
						<li class="flex items-start gap-3 border-b border-border px-1 py-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full border border-border-input text-xs font-semibold text-text-muted">2</span>
							<div class="grid flex-1 gap-0.5">
								<strong class="text-xs font-semibold">Set up accounts and opening balances</strong>
								<small class="text-[0.68rem] leading-relaxed text-text-muted">Use verified starting figures before creating financial reports.</small>
							</div>
							{#if session.memberships.some((membership) => ['owner', 'accountant'].includes(membership.role))}
								<a href="/accounting" class="pt-0.5 text-[0.68rem] font-bold text-primary hover:underline">
									Open
								</a>
							{/if}
						</li>
						<li class="flex items-start gap-3 border-b border-border px-1 py-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full border border-border-input text-xs font-semibold text-text-muted">3</span>
							<div class="grid flex-1 gap-0.5">
								<strong class="text-xs font-semibold">Invite your team</strong>
								<small class="text-[0.68rem] leading-relaxed text-text-muted">Add users with the right company roles and permissions.</small>
								{#if session.memberships.some((membership) => membership.role === 'owner')}
									<a href="/team" class="mt-1 text-xs font-semibold text-primary hover:underline">Manage team</a>
								{/if}
							</div>
						</li>
						<li class="flex items-start gap-3 px-1 py-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full border border-border-input text-xs font-semibold text-text-muted">4</span>
							<div class="grid flex-1 gap-0.5">
								<strong class="text-xs font-semibold">Set up products and opening stock</strong>
								<small class="text-[0.68rem] leading-relaxed text-text-muted">Prepare the catalogue before recording operations.</small>
							</div>
						</li>
					</ol>
				</article>

				<article class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
					<div class="mb-3 flex items-start justify-between gap-3">
						<div>
							<h2 class="mb-1 text-base font-bold tracking-tight">Your businesses</h2>
							<p class="mb-0 text-xs text-text-muted">Keep each company's books separate.</p>
						</div>
						<span class="rounded-full bg-surface-tint px-2 py-1 text-[0.6rem] font-bold tracking-wider text-sl-navy">GROUP</span>
					</div>
					<div class="flex items-center gap-3 border-b border-border py-3">
						<span class="grid size-8 shrink-0 place-items-center rounded-lg bg-[#e3f2fb] text-sm font-extrabold text-sl-water" aria-hidden="true">W</span>
						<div class="grid min-w-0 flex-1 gap-0.5">
							<strong class="truncate text-xs font-semibold">Sweet Life Mineral Water</strong>
							<small class="text-[0.66rem] text-text-muted">Primary business · MVP</small>
						</div>
						<span class="h-7 w-1 rounded-full bg-sl-water" aria-hidden="true"></span>
					</div>
					<div class="flex items-center gap-3 border-b border-border py-3 opacity-75">
						<span class="grid size-8 shrink-0 place-items-center rounded-lg bg-[#e6eaf5] text-sm font-extrabold text-sl-navy" aria-hidden="true">C</span>
						<div class="grid min-w-0 flex-1 gap-0.5">
							<strong class="truncate text-xs font-semibold">Sweet Life Cargo</strong>
							<small class="text-[0.66rem] text-text-muted">Planned for a later phase</small>
						</div>
						<span class="h-7 w-1 rounded-full bg-sl-navy" aria-hidden="true"></span>
					</div>
					<div class="mt-4 flex items-center gap-2 rounded-lg bg-surface-tint px-3 py-2.5 text-[0.68rem] text-text-muted">
						<span class="text-base text-primary" aria-hidden="true">↗</span>
						<span>Separate company records. One group identity.</span>
					</div>
				</article>
			</section>

			<footer class="mt-5 flex justify-between gap-4 text-[0.65rem] text-text-muted max-sm:flex-col max-sm:gap-1">
				<span>Sweet Life Group of Company</span>
				<span>Business figures appear after verified company records are entered</span>
			</footer>
		</div>
	</main>
</div>
{:else}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<a href="/login" class="rounded-lg bg-primary px-5 py-3 font-semibold text-on-primary">Sign in</a>
	</main>
{/if}
