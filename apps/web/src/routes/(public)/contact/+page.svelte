<script lang="ts">
	import { companyContact } from '../../../lib/config/company-contact';
</script>

<svelte:head>
	<title>Contact | Sweet Life Group of Company</title>
	<meta
		name="description"
		content="Contact Sweet Life Group of Company by email, phone or WhatsApp, or find us in Jacob Town, Paynesville."
	/>
	<meta name="robots" content="index,follow" />
	<link rel="canonical" href="https://sweetlife.ekddigital.com/contact" />
	<meta property="og:type" content="website" />
	<meta property="og:title" content="Contact | Sweet Life Group of Company" />
	<meta
		property="og:description"
		content="Reach Sweet Life Group of Company by email, phone or WhatsApp."
	/>
	<meta property="og:url" content="https://sweetlife.ekddigital.com/contact" />
	<meta name="twitter:card" content="summary" />
</svelte:head>

<main id="main">
	<section class="bg-nav-bg text-white">
		<div class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20">
			<p class="mb-3 text-xs font-bold tracking-[0.18em] text-white">GET IN TOUCH</p>
			<h1 class="mb-4 max-w-3xl text-4xl font-bold tracking-tight sm:text-5xl">We'd be glad to hear from you.</h1>
			<p class="m-0 max-w-2xl text-base leading-7 text-white/95">
				For questions about Sweet Life Mineral Water, Sweet Life Cargo or the group, reach us through any of the channels below.
			</p>
		</div>
	</section>

	<section class="mx-auto max-w-7xl px-5 py-12 sm:px-8 sm:py-16">
		<div class="grid gap-5 md:grid-cols-3">
			<article class="rounded-xl border border-border bg-surface p-5 shadow-sm">
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">EMAIL</p>
				<h2 class="mb-3 text-xl font-bold">Send us a message</h2>
				<a class="font-semibold text-primary underline underline-offset-4" href={`mailto:${companyContact.email}`}>
					{companyContact.email}
				</a>
			</article>
			<article class="rounded-xl border border-border bg-surface p-5 shadow-sm">
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">PHONE &amp; WHATSAPP</p>
				<h2 class="mb-3 text-xl font-bold">Speak with our team</h2>
				<div class="flex flex-col items-start gap-2">
					<a class="font-semibold text-primary underline underline-offset-4" href={`tel:${companyContact.phone}`}>
						{companyContact.phoneDisplay}
					</a>
					<a
						class="font-semibold text-primary underline underline-offset-4"
						href={companyContact.whatsappUrl}
						target="_blank"
						rel="noreferrer"
					>
						Message us on WhatsApp
					</a>
				</div>
			</article>
			<article class="rounded-xl border border-border bg-surface p-5 shadow-sm">
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">LOCATION</p>
				<h2 class="mb-3 text-xl font-bold">Visit us</h2>
				<p class="mb-3 text-sm leading-6 text-text-muted">{companyContact.address}</p>
				<a
					class="font-semibold text-primary underline underline-offset-4"
					href={companyContact.mapUrl}
					target="_blank"
					rel="noreferrer"
				>
					View on Google Maps
				</a>
			</article>
		</div>
	</section>
</main>
