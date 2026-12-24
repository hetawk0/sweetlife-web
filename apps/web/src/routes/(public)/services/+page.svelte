<script lang="ts">
	import Seo from '../../../lib/components/public/Seo.svelte';
	import ResponsiveImage from '../../../lib/components/public/ResponsiveImage.svelte';
</script>

<Seo
	title="Services | Sweet Life Group of Company"
	description="Sweet Life Mineral Water, and Sweet Life Cargo freight services between China, Liberia and Ghana."
	path="/services"
/>

<main id="main">
	<section class="bg-nav-bg text-white">
		<div class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20">
			<p class="mb-3 text-xs font-bold tracking-[0.18em] text-white">WHAT WE DO</p>
			<h1 class="mb-4 max-w-3xl text-4xl font-bold tracking-tight sm:text-5xl">Our services</h1>
			<p class="m-0 max-w-2xl text-base leading-7 text-white/95">
				Sweet Life Mineral Water, and freight services between China, Liberia and Ghana from Sweet Life Cargo.
			</p>
		</div>
	</section>

	<section class="mx-auto max-w-7xl px-5 py-12 sm:px-8 sm:py-16" aria-label="Company services">
		<article id="mineral-water" class="scroll-mt-8 grid items-center gap-8 border-b border-border pb-12 sm:pb-16 md:grid-cols-2 md:gap-12">
			<ResponsiveImage
				name="water-pouring-into-glass"
				alt="Fresh water pouring into a glass."
				sizes="(min-width: 768px) 50vw, 100vw"
				height={853}
				class="aspect-[4/3] w-full rounded-2xl object-cover shadow-md"
			/>
			<div>
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">MINERAL WATER</p>
				<h2 class="mb-3 text-3xl font-bold sm:text-4xl">Sweet Life Mineral Water</h2>
				<p class="mb-5 max-w-xl text-sm leading-6 text-text-muted sm:text-base">
					Ask us about Sweet Life Mineral Water. Reach our team by WhatsApp, phone or email.
				</p>
				<a href="/contact" class="font-semibold text-primary underline underline-offset-4">
					Ask about our water
				</a>
			</div>
		</article>

		<article id="cargo" class="scroll-mt-8 grid items-center gap-8 pt-12 sm:pt-16 md:grid-cols-2 md:gap-12">
			<div class="md:order-2">
				<ResponsiveImage
					name="container-port-aerial"
					alt="Cargo vessels at a container port."
					sizes="(min-width: 768px) 50vw, 100vw"
					height={854}
					class="aspect-[4/3] w-full rounded-2xl object-cover shadow-md"
				/>
			</div>
			<div class="md:order-1">
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">INTERNATIONAL FREIGHT</p>
				<h2 class="mb-3 text-3xl font-bold sm:text-4xl">Sweet Life Cargo</h2>
				<p class="mb-5 max-w-xl text-sm leading-6 text-text-muted sm:text-base">
					We provide international freight services between China, Liberia and Ghana.
				</p>
				<a href="/contact" class="font-semibold text-primary underline underline-offset-4">
					Contact Sweet Life Cargo
				</a>
			</div>
		</article>
	</section>
</main>
