<script lang="ts">
	const companyPhotos = [
		{
			src: '/images/water-splash.jpg',
			alt: 'A splash of water across a blue surface.',
			label: 'Mineral water',
			width: 1920,
			height: 1280
		},
		{
			src: '/images/container-ship.jpg',
			alt: 'A cargo ship carrying shipping containers at sea.',
			label: 'Sea cargo',
			width: 1920,
			height: 1280
		},
		{
			src: '/images/water-pouring-into-glass.jpg',
			alt: 'Water being poured into a clear glass.',
			label: 'Water',
			width: 1920,
			height: 1280
		},
		{
			src: '/images/container-port-aerial.jpg',
			alt: 'Cargo ships and container cranes at a port.',
			label: 'Cargo',
			width: 1920,
			height: 1281
		}
	];
</script>

<svelte:head>
	<title>Sweet Life Group of Company | Mineral Water and Cargo</title>
	<meta
		name="description"
		content="Discover Sweet Life Group of Company, home to Sweet Life Mineral Water and Sweet Life Cargo."
	/>
	<meta name="robots" content="index,follow" />
	<link rel="canonical" href="https://sweetlife.ekddigital.com/" />
	<meta property="og:type" content="website" />
	<meta property="og:title" content="Sweet Life Group of Company | Mineral Water and Cargo" />
	<meta
		property="og:description"
		content="Meet Sweet Life Mineral Water and Sweet Life Cargo, the businesses of Sweet Life Group of Company."
	/>
	<meta property="og:url" content="https://sweetlife.ekddigital.com/" />
	<meta name="twitter:card" content="summary" />
</svelte:head>

<main id="main">
	<section class="relative isolate overflow-hidden bg-nav-bg text-white">
		<div class="absolute inset-0 -z-10 bg-gradient-to-br from-sl-navy via-[#0d4c96] to-sl-water opacity-90"></div>
		<div class="mx-auto grid max-w-7xl gap-10 px-5 py-16 sm:px-8 sm:py-24 lg:grid-cols-[1.2fr_0.8fr] lg:items-center">
			<div>
				<p class="mb-4 text-xs font-bold tracking-[0.18em] text-white">SWEET LIFE GROUP OF COMPANY</p>
				<h1 class="mb-5 max-w-3xl text-4xl font-bold tracking-tight sm:text-5xl lg:text-6xl">
					Mineral water and cargo, together.
				</h1>
				<p class="max-w-2xl text-base leading-7 text-white/85 sm:text-lg">
					Meet Sweet Life Mineral Water and Sweet Life Cargo: two distinct businesses within one group.
					Explore what each does and confirm current service details directly.
				</p>
				<div class="mt-8 flex flex-wrap gap-3">
					<a href="/services" class="rounded-lg bg-white px-5 py-3 font-semibold text-sl-navy hover:bg-white/90">
						Explore our businesses
					</a>
					<a href="/about" class="rounded-lg border border-white/60 px-5 py-3 font-semibold text-white hover:bg-white/10">
						About Sweet Life
					</a>
				</div>
			</div>

			<div class="grid gap-3 rounded-2xl border border-white/20 bg-white/10 p-5 shadow-xl backdrop-blur-sm sm:p-7">
				<p class="mb-1 text-xs font-bold tracking-[0.14em] text-white">OUR BUSINESSES</p>
				<article class="grid grid-cols-[5.5rem_minmax(0,1fr)] items-center gap-4 rounded-xl border border-white/20 bg-white/10 p-3">
					<img
						src="/images/water-glass-close-up.jpg"
						alt=""
						width="1920"
						height="1920"
						loading="eager"
						decoding="async"
						class="h-24 w-full rounded-lg object-cover"
					/>
					<div>
						<p class="mb-1 text-xs font-bold tracking-wider text-white">MINERAL WATER</p>
						<h2 class="mb-1 text-lg font-bold leading-tight">Sweet Life Mineral Water</h2>
						<p class="m-0 text-sm leading-5 text-white/95">
							The group's primary focus for its operations platform.
						</p>
					</div>
				</article>
				<article class="grid grid-cols-[5.5rem_minmax(0,1fr)] items-center gap-4 rounded-xl border border-white/20 bg-white/10 p-3">
					<img
						src="/images/warehouse-cartons.jpg"
						alt=""
						width="1920"
						height="814"
						loading="eager"
						decoding="async"
						class="h-24 w-full rounded-lg object-cover"
					/>
					<div>
						<p class="mb-1 text-xs font-bold tracking-wider text-white">SHIPPING</p>
						<h2 class="mb-1 text-lg font-bold leading-tight">Sweet Life Cargo</h2>
						<p class="m-0 text-sm leading-5 text-white/95">
							Sea and air shipping from China to Liberia and Ghana. Confirm current availability and details with the team.
						</p>
					</div>
				</article>
				<p class="m-0 text-xs leading-5 text-white/90">
					Photos are illustrative; they do not represent confirmed Sweet Life products, facilities or partners.
				</p>
			</div>
		</div>
	</section>

	<section class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20" aria-labelledby="businesses-title">
		<div class="mb-8 max-w-2xl">
			<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">THE GROUP</p>
			<h2 id="businesses-title" class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">
				Meet the businesses behind Sweet Life
			</h2>
			<p class="m-0 text-sm leading-6 text-text-muted sm:text-base">
				Explore Sweet Life Mineral Water and Sweet Life Cargo, two parts of the group with different areas of focus.
				Please confirm current service availability and commercial details with our team.
			</p>
		</div>
		<div class="grid gap-5 md:grid-cols-2">
			<article class="rounded-2xl border border-border bg-surface p-6 shadow-sm sm:p-8">
				<div class="mb-5 grid size-11 place-items-center rounded-xl bg-[#e3f2fb] text-lg font-bold text-sl-water" aria-hidden="true">W</div>
				<h3 class="mb-3 text-2xl font-bold">Sweet Life Mineral Water</h3>
				<p class="mb-5 text-sm leading-6 text-text-muted">
					The group's mineral water business is the first focus of the operations and bookkeeping platform now being developed.
				</p>
				<a href="/services#mineral-water" class="font-semibold text-primary underline underline-offset-4">
					See water business information
				</a>
			</article>
			<article class="rounded-2xl border border-border bg-surface p-6 shadow-sm sm:p-8">
				<div class="mb-5 grid size-11 place-items-center rounded-xl bg-[#e6eaf5] text-lg font-bold text-sl-navy" aria-hidden="true">C</div>
				<h3 class="mb-3 text-2xl font-bold">Sweet Life Cargo</h3>
				<p class="mb-5 text-sm leading-6 text-text-muted">
					Cargo service information currently covers sea and air shipping between China, Liberia and Ghana. Details must be confirmed before planning a shipment.
				</p>
				<a href="/services#cargo" class="font-semibold text-primary underline underline-offset-4">
					See cargo service information
				</a>
			</article>
		</div>
	</section>

	<section class="border-y border-border bg-surface" aria-labelledby="company-photos-title">
		<div class="mx-auto max-w-7xl px-5 py-12 sm:px-8 sm:py-16">
			<div class="mb-8 max-w-2xl">
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">A VISUAL INTRODUCTION</p>
				<h2 id="company-photos-title" class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">
					Water and cargo, at a glance
				</h2>
				<p class="m-0 text-sm leading-6 text-text-muted">
					These illustrative photos do not represent confirmed Sweet Life products, facilities, carriers or partners.
				</p>
			</div>
			<div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
				{#each companyPhotos as photo}
					<figure class="group overflow-hidden rounded-xl border border-border bg-bg shadow-sm">
						<img
							src={photo.src}
							alt={photo.alt}
							width={photo.width}
							height={photo.height}
							loading="lazy"
							decoding="async"
							class="aspect-[4/3] w-full object-cover transition-transform duration-300 group-hover:scale-105"
						/>
						<figcaption class="px-4 py-3 text-sm font-semibold text-text">{photo.label}</figcaption>
					</figure>
				{/each}
			</div>
		</div>
	</section>

	<section class="border-y border-border bg-surface">
		<div class="mx-auto flex max-w-7xl flex-col gap-5 px-5 py-10 sm:px-8 sm:py-12 md:flex-row md:items-center md:justify-between">
			<div>
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">EXPLORE SWEET LIFE</p>
				<h2 class="mb-1 text-2xl font-bold">Learn more about our businesses.</h2>
				<p class="m-0 text-sm text-text-muted">View the services page for current company information.</p>
			</div>
			<a href="/services" class="inline-flex min-h-11 items-center justify-center rounded-lg bg-primary px-5 font-semibold text-on-primary hover:opacity-90">
				Explore services
			</a>
		</div>
	</section>
</main>
