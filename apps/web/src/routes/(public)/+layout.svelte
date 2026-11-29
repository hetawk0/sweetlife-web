<script lang="ts">
	import type { LayoutProps } from './$types';
	import logoUrl from '../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';

	let { children }: LayoutProps = $props();
</script>

<a
	href="#main"
	class="sr-only z-50 rounded-lg bg-surface px-4 py-3 font-semibold text-text focus:not-sr-only focus:fixed focus:left-4 focus:top-4"
>
	Skip to content
</a>

<div class="min-h-screen bg-bg font-sans text-text">
	<header class="border-b border-border bg-surface">
		<div class="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-5 py-4 sm:px-8">
			<a href="/" class="flex min-w-0 items-center gap-3" aria-label="Sweet Life home">
				<img src={logoUrl} alt="Sweet Life Group of Company" class="h-12 w-36 object-contain" />
				<span class="hidden border-l border-border pl-3 text-xs font-semibold text-text-muted sm:block">
					Group of Company
				</span>
			</a>
			<nav aria-label="Main navigation" class="flex flex-wrap items-center gap-3 sm:gap-6">
				<a href="/" class="text-sm font-semibold text-text-muted hover:text-primary">Home</a>
				<a href="/about" class="text-sm font-semibold text-text-muted hover:text-primary">About</a>
				<a href="/services" class="text-sm font-semibold text-text-muted hover:text-primary">Services</a>
				<a href="/contact" class="text-sm font-semibold text-text-muted hover:text-primary">Contact</a>
				<a
					href="/login"
					class="rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-on-primary hover:opacity-90"
				>
					Staff sign in
				</a>
			</nav>
		</div>
	</header>

	{@render children()}

	<footer class="border-t border-border bg-surface">
		<div class="mx-auto flex max-w-7xl flex-col gap-4 px-5 py-7 text-sm text-text-muted sm:flex-row sm:items-center sm:justify-between sm:px-8">
			<p class="m-0">Sweet Life Group of Company</p>
			<nav aria-label="Footer navigation" class="flex flex-wrap gap-4">
				<a href="/about" class="hover:text-primary">About</a>
				<a href="/services" class="hover:text-primary">Services</a>
				<a href="/contact" class="hover:text-primary">Contact</a>
				<a href="/login" class="font-semibold text-primary underline">Staff sign in</a>
			</nav>
		</div>
	</footer>
</div>
