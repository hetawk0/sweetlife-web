<script lang="ts">
	const waterOperations = [
		{
			title: 'Production and stock',
			detail: 'Keep production records and stock movements connected.'
		},
		{
			title: 'Agent sales',
			detail: 'Follow stock issued to agents, sales and returns.'
		},
		{
			title: 'Bookkeeping and reports',
			detail: 'Bring collections, expenses and bookkeeping into view.'
		}
	];
</script>

<svelte:head>
	<title>Sweet Life Group of Company | Mineral Water and Cargo</title>
	<meta
		name="description"
		content="Sweet Life Group of Company brings together Sweet Life Mineral Water and Sweet Life Cargo, with a focus on the daily work of the water business."
	/>
	<meta name="robots" content="index,follow" />
	<link rel="canonical" href="https://sweetlife.ekddigital.com/" />
	<meta property="og:type" content="website" />
	<meta property="og:title" content="Sweet Life Group of Company | Mineral Water and Cargo" />
	<meta
		property="og:description"
		content="Discover Sweet Life Mineral Water, the group's primary business focus, and learn about Sweet Life Cargo."
	/>
	<meta property="og:url" content="https://sweetlife.ekddigital.com/" />
	<meta name="twitter:card" content="summary" />
</svelte:head>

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
					We are building an operations platform for Sweet Life Mineral Water to manage production,
					stock, agent sales and bookkeeping.
				</p>
				<div class="mt-8 flex flex-wrap gap-3">
					<a href="/about#water" class="rounded-lg bg-white px-5 py-3 font-semibold text-sl-navy hover:bg-white/90">
						About Sweet Life
					</a>
					<a href="/services" class="rounded-lg border border-white/60 px-5 py-3 font-semibold text-white hover:bg-white/10">
						Explore our services
					</a>
				</div>
			</div>

			<figure class="relative mx-auto w-full max-w-2xl overflow-hidden rounded-3xl border border-white/20 bg-white/10 shadow-2xl">
				<img
					src="/images/water-splash.jpg"
					alt="Clear water splashing across a blue surface."
					width="1920"
					height="1280"
					loading="eager"
					decoding="async"
					class="aspect-[4/3] w-full object-cover"
				/>
				<figcaption class="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/60 to-transparent px-6 pb-5 pt-14 text-sm font-semibold text-white">
					Sweet Life Mineral Water
				</figcaption>
			</figure>
		</div>
	</section>

	<section id="water" class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20" aria-labelledby="water-operations-title">
		<div class="mb-8 max-w-2xl">
			<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">WATER OPERATIONS</p>
			<h2 id="water-operations-title" class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">
				Designed for everyday operations
			</h2>
			<p class="m-0 text-sm leading-6 text-text-muted sm:text-base">
				Our platform is focused on the records and routines that keep Sweet Life Mineral Water moving.
			</p>
		</div>
		<div class="grid gap-4 md:grid-cols-3">
			{#each waterOperations as operation}
				<article class="rounded-2xl border border-border bg-surface p-6 shadow-sm sm:p-7">
					<h3 class="mb-2 text-xl font-bold">{operation.title}</h3>
					<p class="m-0 text-sm leading-6 text-text-muted">{operation.detail}</p>
				</article>
			{/each}
		</div>
	</section>

	<section class="border-y border-border bg-surface" aria-labelledby="cargo-title">
		<div class="mx-auto grid max-w-7xl items-center gap-8 px-5 py-12 sm:px-8 sm:py-16 md:grid-cols-2 md:gap-12">
			<img
				src="/images/container-port-aerial.jpg"
				alt="Cargo vessels at a busy container port."
				width="1920"
				height="1281"
				loading="lazy"
				decoding="async"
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
