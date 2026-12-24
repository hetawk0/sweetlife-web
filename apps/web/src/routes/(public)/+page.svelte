<script lang="ts">
	import Seo from '../../lib/components/public/Seo.svelte';
	import ResponsiveImage from '../../lib/components/public/ResponsiveImage.svelte';
	import { companyContact } from '../../lib/config/company-contact';

	const enquiries = [
		{
			title: 'Mineral water',
			detail: 'Ask us about Sweet Life Mineral Water by WhatsApp, phone or email.',
			href: companyContact.whatsappUrl,
			action: 'Message us on WhatsApp'
		},
		{
			title: 'Cargo',
			detail: 'Ask about freight between China, Liberia and Ghana.',
			href: `mailto:${companyContact.email}`,
			action: 'Email us about cargo'
		},
		{
			title: 'Visit us',
			detail: 'Find us in Jacob Town, Paynesville, Montserrado County, Liberia.',
			href: companyContact.mapUrl,
			action: 'View on Google Maps'
		}
	];
</script>

<Seo
	title="Sweet Life Group of Company | Mineral Water and Cargo"
	description="Sweet Life Mineral Water and Sweet Life Cargo, with freight services between China, Liberia and Ghana. Contact us in Paynesville, Liberia."
	path="/"
/>

<main id="main">
	<section class="relative isolate overflow-hidden bg-nav-bg text-white">
		<div class="absolute inset-0 -z-10 bg-gradient-to-br from-sl-navy via-[#0d4c96] to-sl-water opacity-90"></div>
		<div class="mx-auto grid max-w-7xl items-center gap-10 px-5 py-14 sm:px-8 sm:py-20 lg:grid-cols-[1.05fr_0.95fr] lg:gap-16 lg:py-24">
			<div>
				<p class="mb-4 text-xs font-bold tracking-[0.18em] text-white">SWEET LIFE GROUP OF COMPANY</p>
				<h1 class="mb-5 max-w-2xl text-4xl font-bold tracking-tight sm:text-5xl lg:text-6xl">
					Sweet Life Mineral Water
				</h1>
				<p class="max-w-2xl text-base leading-7 text-white/90 sm:text-lg">
					Mineral water from Sweet Life, part of a group that also offers freight services between
					China, Liberia and Ghana.
				</p>
				<div class="mt-8 flex flex-wrap gap-3">
					<a href="/contact" class="rounded-lg bg-white px-5 py-3 font-semibold text-sl-navy hover:bg-white/90">
						Contact us
					</a>
					<a href="/services" class="rounded-lg border border-white/60 px-5 py-3 font-semibold text-white hover:bg-white/10">
						Explore our services
					</a>
				</div>
			</div>

			<figure class="relative mx-auto w-full max-w-2xl overflow-hidden rounded-3xl border border-white/20 bg-white/10 shadow-2xl">
				<ResponsiveImage
					name="water-splash"
					alt="Clear water splashing across a blue surface."
					sizes="(min-width: 1024px) 42rem, 100vw"
					height={853}
					priority
					class="aspect-[4/3] w-full object-cover"
				/>
				<figcaption class="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/60 to-transparent px-6 pb-5 pt-14 text-sm font-semibold text-white">
					Sweet Life Mineral Water
				</figcaption>
			</figure>
		</div>
	</section>

	<section id="water" class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20" aria-labelledby="enquiries-title">
		<div class="mb-8 max-w-2xl">
			<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">GET IN TOUCH</p>
			<h2 id="enquiries-title" class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">How can we help?</h2>
			<p class="m-0 text-sm leading-6 text-text-muted sm:text-base">
				Choose what you need and reach our team directly.
			</p>
		</div>
		<div class="grid gap-4 md:grid-cols-3">
			{#each enquiries as enquiry (enquiry.title)}
				<article class="rounded-2xl border border-border bg-surface p-6 shadow-sm sm:p-7">
					<h3 class="mb-2 text-xl font-bold">{enquiry.title}</h3>
					<p class="mb-4 text-sm leading-6 text-text-muted">{enquiry.detail}</p>
					<a href={enquiry.href} class="font-semibold text-primary underline underline-offset-4">{enquiry.action}</a>
				</article>
			{/each}
		</div>
	</section>

	<section class="border-y border-border bg-surface" aria-labelledby="cargo-title">
		<div class="mx-auto grid max-w-7xl items-center gap-8 px-5 py-12 sm:px-8 sm:py-16 md:grid-cols-2 md:gap-12">
			<ResponsiveImage
				name="container-port-aerial"
				alt="Cargo vessels at a busy container port."
				sizes="(min-width: 768px) 50vw, 100vw"
				height={854}
				class="aspect-[4/3] w-full rounded-2xl object-cover shadow-md"
			/>
			<div>
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">SWEET LIFE CARGO</p>
				<h2 id="cargo-title" class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">
					International freight services
				</h2>
				<p class="mb-6 max-w-xl text-sm leading-6 text-text-muted sm:text-base">
					Sweet Life Cargo connects China with Liberia and Ghana through international freight services.
				</p>
				<a href="/services#cargo" class="font-semibold text-primary underline underline-offset-4">
					Explore Sweet Life Cargo
				</a>
			</div>
		</div>
	</section>

</main>
