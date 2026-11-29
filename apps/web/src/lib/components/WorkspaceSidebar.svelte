<script lang="ts">
	import logoUrl from '../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface Props {
		session: {
			fullName: string;
			platformRole?: string;
			memberships: Membership[];
		};
		active: 'overview' | 'products' | 'stock' | 'production' | 'agents' | 'contacts' | 'profile' | 'setup' | 'accounting' | 'reports' | 'team';
		selectedCompanyId?: string;
		onSelectCompany?: (companyId: string) => void;
	}

	let { session, active, selectedCompanyId, onSelectCompany }: Props = $props();

	const sections = [
		{ name: 'Sales', mark: 'SA', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Stock', mark: 'ST', roles: ['owner', 'manager', 'warehouse', 'agent'] },
		{ name: 'Production', mark: 'PR', roles: ['owner', 'manager', 'warehouse'] },
		{ name: 'Money', mark: 'MO', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Expenses', mark: 'EX', roles: ['owner', 'manager', 'accountant', 'agent'] },
		{ name: 'Reports', mark: 'RE', roles: ['owner', 'manager', 'accountant', 'viewer'] }
	];

	const activeLinkClasses =
		'flex min-h-10 items-center gap-3 rounded-lg bg-nav-active-bg px-3 text-sm font-semibold shadow-[inset_3px_0_0_var(--sl-sky)] max-md:min-h-9 max-md:px-2 max-md:text-xs';
	const idleLinkClasses =
		'flex min-h-10 items-center gap-3 rounded-lg px-3 text-sm text-nav-text/80 hover:bg-nav-active-bg hover:text-nav-text max-md:min-h-9 max-md:px-2 max-md:text-xs';
</script>

<aside
	class="sticky top-0 z-30 flex flex-col bg-nav-bg px-4 py-5 text-nav-text shadow-sm max-md:px-3 max-md:py-3 md:h-screen md:self-start md:overflow-y-auto"
	aria-label="Main navigation"
>
	<div class="grid h-28 place-items-center rounded-xl bg-white px-3 py-2 max-md:mx-auto max-md:h-[4.4rem] max-md:w-44">
		<img src={logoUrl} alt="Sweet Life Group of Company" class="block h-full w-full object-contain" />
	</div>

	<div class="my-5 rounded-xl border border-white/20 px-3 py-3 max-md:hidden">
		{#if onSelectCompany && session.memberships.length > 1}
			<label class="grid gap-1 text-[0.65rem] font-semibold text-nav-text/80" for="workspace-company">
				Company
				<select
					id="workspace-company"
					value={selectedCompanyId ?? session.memberships[0]?.companyId ?? ''}
					onchange={(event) => onSelectCompany?.(event.currentTarget.value)}
					class="min-h-9 min-w-0 rounded-lg border border-white/20 bg-nav-bg px-2 text-xs text-nav-text"
				>
					{#each session.memberships as membership (membership.companyId)}
						<option value={membership.companyId}>{membership.name}</option>
					{/each}
				</select>
			</label>
			<small class="mt-1 block capitalize text-xs text-nav-text/80">
				{session.memberships.find((membership) => membership.companyId === selectedCompanyId)?.role ?? session.memberships[0]?.role ?? 'No company role'}
			</small>
		{:else}
			<div class="flex items-center gap-3">
				<span class="size-2 rounded-full bg-sl-leaf" aria-hidden="true"></span>
				<span class="grid min-w-0 flex-1 gap-0.5">
					<strong class="truncate text-[0.82rem]">{session.memberships.find((membership) => membership.companyId === selectedCompanyId)?.name ?? session.memberships[0]?.name ?? 'Sweet Life'}</strong>
					<small class="text-xs capitalize text-nav-text/80">
						{session.memberships.find((membership) => membership.companyId === selectedCompanyId)?.role ?? session.memberships[0]?.role ?? 'No company role'}
					</small>
				</span>
				<span class="text-nav-text/80" aria-hidden="true">⌄</span>
			</div>
		{/if}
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
			class={active === 'overview' ? activeLinkClasses : idleLinkClasses}
			aria-current={active === 'overview' ? 'page' : undefined}
		>
			<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">OV</span>
			<span>Overview</span>
		</a>
		{#if session.memberships.length > 0}
			<a
				href="/products"
				class={active === 'products' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'products' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">PD</span>
				<span>Products</span>
			</a>
		{/if}

		<p class="mb-1 ml-2 mt-5 text-[0.62rem] font-bold tracking-[0.12em] text-nav-text/70 max-md:hidden">
			OPERATIONS
		</p>
		{#if session.memberships.some((membership) => ['owner', 'manager', 'warehouse'].includes(membership.role))}
			<a
				href="/production#stock-overview"
				class={active === 'stock' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'stock' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">ST</span>
				<span>Stock</span>
			</a>
			<a
				href="/production#production-records"
				class={active === 'production' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'production' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">PR</span>
				<span>Production</span>
			</a>
		{/if}
		{#if session.memberships.some((membership) => ['owner', 'manager', 'warehouse', 'agent'].includes(membership.role))}
			<a
				href="/agents"
				class={active === 'agents' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'agents' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">AG</span>
				<span>Agents</span>
			</a>
		{/if}
		{#if session.memberships.some((membership) => ['owner', 'manager', 'accountant', 'agent'].includes(membership.role))}
			<a
				href="/contacts"
				class={active === 'contacts' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'contacts' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">CO</span>
				<span>Contacts</span>
			</a>
		{/if}
		{#each sections.filter((section) => !['Stock', 'Production', 'Reports'].includes(section.name) && session.memberships.some((membership) => section.roles.includes(membership.role))) as section}
			<div
				class="flex min-h-10 items-center gap-3 rounded-lg px-3 text-sm text-nav-text/80 max-md:min-h-9 max-md:px-2 max-md:text-xs"
				aria-disabled="true"
				title="This section is not available yet"
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">{section.mark}</span>
				<span>{section.name}</span>
				<span class="ml-auto text-[0.62rem] text-nav-text/70 max-md:hidden">Soon</span>
			</div>
		{/each}
		{#if session.memberships.some((membership) => ['owner', 'manager', 'accountant', 'viewer'].includes(membership.role))}
			<a
				href="/reports"
				class={active === 'reports' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'reports' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">RE</span>
				<span>Reports</span>
			</a>
		{/if}
		{#if session.memberships.some((membership) => ['owner', 'accountant'].includes(membership.role))}
			<p class="mb-1 ml-2 mt-5 text-[0.62rem] font-bold tracking-[0.12em] text-nav-text/70 max-md:hidden">
				ACCOUNTING
			</p>
			<a
				href="/accounting"
				class={active === 'accounting' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'accounting' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">AC</span>
				<span>Accounting</span>
			</a>
		{/if}

		<p class="mb-1 ml-2 mt-5 text-[0.62rem] font-bold tracking-[0.12em] text-nav-text/70 max-md:hidden">
			ACCOUNT
		</p>
		{#if session.platformRole === 'super_admin' || session.memberships.some((membership) => membership.role === 'owner')}
			<a
				href="/team"
				class={active === 'team' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'team' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">TM</span>
				<span>Team administration</span>
			</a>
		{/if}
		{#if session.platformRole === 'super_admin'}
			<a
				href="/setup"
				class={active === 'setup' ? activeLinkClasses : idleLinkClasses}
				aria-current={active === 'setup' ? 'page' : undefined}
			>
				<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">BS</span>
				<span>Business setup</span>
			</a>
		{/if}
		<a
			href="/settings"
			class={active === 'profile' ? activeLinkClasses : idleLinkClasses}
			aria-current={active === 'profile' ? 'page' : undefined}
		>
			<span class="w-6 text-center text-[0.64rem] font-bold" aria-hidden="true">AC</span>
			<span>Profile &amp; security</span>
		</a>
	</nav>

	<div class="mt-auto flex items-center gap-2 border-t border-white/15 pt-4 text-xs text-nav-text/80 max-md:hidden">
		<span class="size-2 rounded-full bg-warning" aria-hidden="true"></span>
		<span>Sweet Life business workspace</span>
	</div>
</aside>
