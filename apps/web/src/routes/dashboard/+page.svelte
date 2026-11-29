<script lang="ts">
	import { onMount } from 'svelte';
	import logoUrl from '../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';
	import { authFetch, currentSessionResponse, problemDetail } from '../../lib/auth-api';

	interface WorkspaceSession {
		fullName: string;
		email: string;
		platformRole: string;
		memberships: { companyId: string; name: string; role: string }[];
	}

	const sections = [
		{ name: 'Sales', mark: 'SA', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Agents', mark: 'AG', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Stock', mark: 'ST', roles: ['owner', 'manager', 'warehouse', 'agent'] },
		{ name: 'Production', mark: 'PR', roles: ['owner', 'manager', 'warehouse'] },
		{ name: 'Money', mark: 'MO', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Expenses', mark: 'EX', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Contacts', mark: 'CO', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Accounting', mark: 'AC', roles: ['owner', 'manager', 'accountant'] },
		{ name: 'Reports', mark: 'RE', roles: ['owner', 'manager', 'accountant', 'viewer', 'agent'] }
	];
	let session = $state<WorkspaceSession | null>(null);
	let checkingSession = $state(true);
	let sessionError = $state('');
	let signingOut = $state(false);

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
	<aside
		class="flex flex-col bg-nav-bg px-4 py-5 text-nav-text max-md:px-3 max-md:py-3 md:min-h-screen"
		aria-label="Main navigation"
	>
		<div class="grid h-28 place-items-center rounded-xl bg-white px-3 py-2 max-md:mx-auto max-md:h-[4.4rem] max-md:w-44">
			<img src={logoUrl} alt="Sweet Life Group of Company" class="block h-full w-full object-contain" />
		</div>

		<div
			class="my-5 flex items-center gap-3 rounded-xl border border-white/20 px-3 py-3 max-md:hidden"
		>
			<span class="size-2 rounded-full bg-sl-leaf" aria-hidden="true"></span>
			<span class="grid min-w-0 flex-1 gap-0.5">
				<strong class="truncate text-[0.82rem]">{session.memberships[0]?.name ?? 'Sweet Life'}</strong>
				<small class="text-xs capitalize text-nav-text/80">{session.memberships[0]?.role ?? 'No company role'}</small>
			</span>
			<span class="text-nav-text/80" aria-hidden="true">⌄</span>
		</div>

		<nav
			class="mt-4 grid gap-1 max-md:flex max-md:overflow-x-auto max-md:pb-1 md:mt-0"
			aria-label="Workspace sections"
		>
			<p class="mb-1 ml-2 mt-3 text-[0.62rem] font-bold tracking-[0.12em] text-nav-text/70 max-md:hidden">
				WORKSPACE
			</p>
			<a
				href="/dashboard"
				class="flex min-h-10 items-center gap-3 rounded-lg bg-nav-active-bg px-3 text-sm font-semibold shadow-[inset_3px_0_0_var(--sl-sky)] max-md:min-h-9 max-md:px-2 max-md:text-xs"
				aria-current="page"
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">OV</span>
				<span>Overview</span>
			</a>
			<p
				class="mb-1 ml-2 mt-5 text-[0.62rem] font-bold tracking-[0.12em] text-nav-text/70 max-md:hidden"
			>
				OPERATIONS
			</p>
			{#each sections.filter((section) => session?.memberships.some((membership) => section.roles.includes(membership.role))) as section}
				<div
					class="flex min-h-10 items-center gap-3 rounded-lg px-3 text-sm text-nav-text/80 max-md:min-h-9 max-md:px-2 max-md:text-xs"
					aria-disabled="true"
					title="This section is not available yet"
				>
					<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">
						{section.mark}
					</span>
					<span>{section.name}</span>
					<span class="ml-auto text-[0.62rem] text-nav-text/70 max-md:hidden">Soon</span>
				</div>
			{/each}
			<p class="mb-1 ml-2 mt-5 text-[0.62rem] font-bold tracking-[0.12em] text-nav-text/70 max-md:hidden">
				ACCOUNT
			</p>
			{#if session.memberships.some((membership) => membership.role === 'owner')}
				<a
					href="/team"
					class="flex min-h-10 items-center gap-3 rounded-lg px-3 text-sm text-nav-text/80 hover:bg-nav-active-bg hover:text-nav-text max-md:min-h-9 max-md:px-2 max-md:text-xs"
				>
					<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">TM</span>
					<span>Team administration</span>
				</a>
			{/if}
			<a
				href="/settings"
				class="flex min-h-10 items-center gap-3 rounded-lg px-3 text-sm text-nav-text/80 hover:bg-nav-active-bg hover:text-nav-text max-md:min-h-9 max-md:px-2 max-md:text-xs"
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">AC</span>
				<span>Profile &amp; security</span>
			</a>
		</nav>

		<div
			class="mt-auto flex items-center gap-2 border-t border-white/15 pt-4 text-xs text-nav-text/80 max-md:hidden"
		>
			<span class="size-2 rounded-full bg-warning" aria-hidden="true"></span>
			<span>Workspace setup in progress</span>
		</div>
	</aside>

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
					<h2 id="setup-title" class="mb-0.5 text-sm font-bold">Business data setup is next</h2>
					<p class="mb-0 max-w-5xl text-xs text-warning">
						Operational records are not yet available. No financial or inventory figures are shown
						until the corresponding business modules are implemented and connected.
					</p>
				</div>
				<span class="rounded-full bg-[#f9dfb5] px-2.5 py-1 text-[0.68rem] font-bold text-warning">
					Setup pending
				</span>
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
							STEP 1 OF 4
						</span>
					</div>
					<ol class="m-0 grid list-none gap-1 p-0">
						<li class="flex items-start gap-3 border-b border-border px-1 py-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full bg-primary text-xs font-bold text-on-primary">1</span>
							<div class="grid flex-1 gap-0.5">
								<strong class="text-xs font-semibold">Complete workspace setup</strong>
								<small class="text-[0.68rem] leading-relaxed text-text-muted">Configure the group, companies, and opening balances before recording operations.</small>
							</div>
							<span class="pt-0.5 text-[0.68rem] font-bold text-primary">Next</span>
						</li>
						<li class="flex items-start gap-3 border-b border-border px-1 py-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full border border-border-input text-xs font-semibold text-text-muted">2</span>
							<div class="grid flex-1 gap-0.5">
								<strong class="text-xs font-semibold">Set up your companies</strong>
								<small class="text-[0.68rem] leading-relaxed text-text-muted">Configure the group, Mineral Water business and company settings.</small>
							</div>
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
				<span>Development workspace · Data will appear when setup is complete</span>
			</footer>
		</div>
	</main>
</div>
{:else}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<a href="/login" class="rounded-lg bg-primary px-5 py-3 font-semibold text-on-primary">Sign in</a>
	</main>
{/if}
