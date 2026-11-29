<script lang="ts">
	import type { LayoutProps } from './$types';
	import logoUrl from '../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';
	import { companyContact } from '../../lib/config/company-contact';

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
			<a href="/" class="flex min-w-0 items-center gap-3" aria-label="Sweet Life Group of Company home">
				<img src={logoUrl} alt="" class="h-10 w-20 object-contain sm:h-12 sm:w-24" />
				<span class="grid gap-0.5 border-l border-border pl-3 leading-tight">
					<strong class="text-sm font-bold text-text">Sweet Life</strong>
					<span class="text-[0.65rem] font-semibold tracking-[0.12em] text-text-muted">
						Group of Company
					</span>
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
			<div>
				<p class="mb-1 font-semibold text-text">Sweet Life Group of Company</p>
				<div class="flex flex-wrap gap-x-4 gap-y-1">
					<a href={`mailto:${companyContact.email}`} class="hover:text-primary">{companyContact.email}</a>
					<a href={companyContact.whatsappUrl} target="_blank" rel="noreferrer" class="hover:text-primary">
						WhatsApp
					</a>
				</div>
			</div>
			<nav aria-label="Footer navigation" class="flex flex-wrap gap-4">
				<a href="/about" class="hover:text-primary">About</a>
				<a href="/services" class="hover:text-primary">Services</a>
				<a href="/contact" class="hover:text-primary">Contact</a>
				<a href="/login" class="font-semibold text-primary underline">Staff sign in</a>
			</nav>
		</div>
	</footer>
</div>
