<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import logoUrl from '../../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';
	import { publicPages } from '../../config/site';

	let open = $state(false);
	let toggle: HTMLButtonElement;

	afterNavigate(() => {
		open = false;
	});

	function onKeydown(event: KeyboardEvent) {
		if (event.key !== 'Escape' || !open) return;
		open = false;
		toggle.focus();
	}
</script>

<svelte:window onkeydown={onKeydown} />

<header class="border-b border-border bg-surface">
	<div class="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-x-4 px-5 py-3 sm:px-8 md:py-4">
		<a href="/" class="flex min-w-0 items-center gap-3" aria-label="Sweet Life Group of Company home">
			<img src={logoUrl} alt="" width="480" height="320" class="h-10 w-20 object-contain sm:h-12 sm:w-24" />
			<span class="grid gap-0.5 border-l border-border pl-3 leading-tight">
				<strong class="text-sm font-bold text-text">Sweet Life</strong>
				<span class="text-[0.65rem] font-semibold tracking-[0.12em] text-text-muted">
					Group of Company
				</span>
			</span>
		</a>
		<button
			bind:this={toggle}
			type="button"
			class="grid size-11 place-items-center rounded-lg border border-border text-text md:hidden"
			aria-expanded={open}
			aria-controls="site-menu"
			aria-label={open ? 'Close menu' : 'Open menu'}
			onclick={() => (open = !open)}
		>
			<svg viewBox="0 0 24 24" class="size-6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
				<path d={open ? 'M6 6l12 12M18 6L6 18' : 'M4 7h16M4 12h16M4 17h16'} />
			</svg>
		</button>
		<nav
			id="site-menu"
			aria-label="Main navigation"
			class={[
				'w-full flex-col gap-1 pt-3 md:flex md:w-auto md:flex-row md:items-center md:gap-6 md:pt-0',
				open ? 'flex' : 'hidden'
			]}
		>
			{#each publicPages as item (item.href)}
				<a
					href={item.href}
					aria-current={page.url.pathname === item.href ? 'page' : undefined}
					class="rounded-lg px-3 py-3 text-sm font-semibold text-text-muted hover:text-primary aria-[current=page]:text-primary md:p-0"
				>
					{item.label}
				</a>
			{/each}
			<a
				href="/login"
				class="rounded-lg bg-primary px-4 py-3 text-center text-sm font-semibold text-on-primary hover:opacity-90 md:py-2"
			>
				Staff sign in
			</a>
		</nav>
	</div>
</header>
