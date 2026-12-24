<script lang="ts">
	import type { LayoutProps } from './$types';
	import OrganizationSchema from '../../lib/components/public/OrganizationSchema.svelte';
	import SiteHeader from '../../lib/components/public/SiteHeader.svelte';
	import { companyContact } from '../../lib/config/company-contact';

	let { children }: LayoutProps = $props();
</script>

<OrganizationSchema />

<a
	href="#main"
	class="sr-only z-50 rounded-lg bg-surface px-4 py-3 font-semibold text-text focus:not-sr-only focus:fixed focus:left-4 focus:top-4"
>
	Skip to content
</a>

<div class="min-h-screen bg-bg font-sans text-text">
	<SiteHeader />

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
