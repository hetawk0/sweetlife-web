<script lang="ts">
	import Seo from '../../../lib/components/public/Seo.svelte';
	import ResponsiveImage from '../../../lib/components/public/ResponsiveImage.svelte';
	import { companyContact } from '../../../lib/config/company-contact';
</script>

<Seo
	title="About Sweet Life Group of Company"
	description="Sweet Life Group of Company brings together Sweet Life Mineral Water and Sweet Life Cargo, based in Paynesville, Liberia."
	path="/about"
/>

<main id="main">
	<section class="relative isolate overflow-hidden bg-nav-bg text-white">
		<div class="absolute inset-0 -z-10 bg-gradient-to-br from-sl-navy via-[#0d4c96] to-sl-water opacity-90"></div>
		<div class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20 lg:py-24">
			<p class="mb-4 text-xs font-bold tracking-[0.18em] text-white">ABOUT SWEET LIFE</p>
			<h1 class="mb-5 max-w-3xl text-4xl font-bold tracking-tight sm:text-5xl lg:text-6xl">
				We are Sweet Life Group of Company.
			</h1>
			<p class="max-w-3xl text-base leading-7 text-white/90 sm:text-lg">
				We bring together Sweet Life Mineral Water and Sweet Life Cargo, with a location in Jacob
				Town, Paynesville, Liberia.
			</p>
		</div>
	</section>

	<section id="water" class="mx-auto grid max-w-7xl items-center gap-8 px-5 py-14 sm:px-8 sm:py-20 md:grid-cols-2 md:gap-12">
		<ResponsiveImage
			name="water-pouring-into-glass"
			alt="Fresh water pouring into a glass."
			sizes="(min-width: 768px) 50vw, 100vw"
			height={853}
			class="aspect-[4/3] w-full rounded-2xl object-cover shadow-md"
		/>
		<div>
			<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">SWEET LIFE MINERAL WATER</p>
			<h2 class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">Our mineral water business</h2>
			<p class="mb-6 text-sm leading-6 text-text-muted sm:text-base">
				For questions about Sweet Life Mineral Water, contact our team by WhatsApp, phone or email.
			</p>
			<a href="/contact" class="font-semibold text-primary underline underline-offset-4">Contact us</a>
		</div>
	</section>

	<section id="group" class="border-y border-border bg-surface">
		<div class="mx-auto grid max-w-7xl items-center gap-8 px-5 py-12 sm:px-8 sm:py-16 md:grid-cols-2 md:gap-12">
			<article class="overflow-hidden rounded-2xl border border-border bg-bg shadow-sm">
				<ResponsiveImage
					name="container-port-aerial"
					alt="Cargo vessels at a container port."
					sizes="(min-width: 768px) 50vw, 100vw"
					height={854}
					class="aspect-[4/3] w-full object-cover"
				/>
				<div class="p-5 sm:p-6">
					<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">SWEET LIFE CARGO</p>
					<h2 class="mb-2 text-2xl font-bold">Sweet Life Cargo</h2>
					<p class="m-0 text-sm leading-6 text-text-muted">
						We provide freight services between China, Liberia and Ghana.
					</p>
				</div>
			</article>

			<div>
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">FIND US</p>
				<h2 class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">Visit or message us</h2>
				<p class="mb-6 text-sm leading-6 text-text-muted sm:text-base">{companyContact.address}</p>
				<a href={companyContact.mapUrl} class="font-semibold text-primary underline underline-offset-4">
					View on Google Maps
				</a>
			</div>
		</div>
	</section>
</main>
