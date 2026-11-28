<script lang="ts">
	import logoUrl from '../../../../packages/ui-tokens/assets/logo/SweetLife.webp';

	const sections = [
		{ name: 'Sales', mark: 'SA' },
		{ name: 'Agents', mark: 'AG' },
		{ name: 'Stock', mark: 'ST' },
		{ name: 'Production', mark: 'PR' },
		{ name: 'Money', mark: 'MO' },
		{ name: 'Expenses', mark: 'EX' },
		{ name: 'Contacts', mark: 'CO' },
		{ name: 'Accounting', mark: 'AC' },
		{ name: 'Reports', mark: 'RE' },
		{ name: 'Settings', mark: 'SE' }
	];
</script>

<svelte:head>
	<title>Sweet Life | Business overview</title>
	<meta
		name="description"
		content="Business management and bookkeeping for Sweet Life Group of Company."
	/>
</svelte:head>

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
				<strong class="truncate text-[0.82rem]">Sweet Life Group</strong>
				<small class="text-xs text-nav-text/80">Company workspace</small>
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
				href="/"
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
			{#each sections as section}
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
				<span
					class="grid size-8 place-items-center rounded-full bg-surface-tint text-xs font-bold text-sl-navy"
					aria-hidden="true">SL</span
				>
			</div>
		</header>

		<div class="mx-auto w-full max-w-[92rem] px-10 pb-6 pt-9 max-md:px-4 max-md:pt-6">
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
					<h2 id="setup-title" class="mb-0.5 text-sm font-bold">Database setup is next</h2>
					<p class="mb-0 max-w-5xl text-xs text-warning">
						The development database has not been provisioned yet. No business figures are shown
						until PostgreSQL and the API are connected.
					</p>
				</div>
				<span class="rounded-full bg-[#f9dfb5] px-2.5 py-1 text-[0.68rem] font-bold text-warning">
					Not connected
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
								<strong class="text-xs font-semibold">Connect PostgreSQL</strong>
								<small class="text-[0.68rem] leading-relaxed text-text-muted">Provision the development database and apply reviewed migrations.</small>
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
