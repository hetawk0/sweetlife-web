<script lang="ts">
	const workflows = [
		{
			title: 'Production and inventory',
			detail: 'Keep production records and stock movements connected.'
		},
		{
			title: 'Sales and collections',
			detail: 'Follow agent activity, customer balances, returns and collections.'
		},
		{
			title: 'Bookkeeping and reporting',
			detail: 'Bring income, expenses and operational records into one clear view.'
		}
	];
</script>

<svelte:head>
	<title>About Sweet Life Group of Company</title>
	<meta
		name="description"
		content="Learn about Sweet Life Group of Company and our focus on the daily work of Sweet Life Mineral Water."
	/>
	<meta name="robots" content="index,follow" />
	<link rel="canonical" href="https://sweetlife.ekddigital.com/about" />
	<meta property="og:type" content="website" />
	<meta property="og:title" content="About Sweet Life Group of Company" />
	<meta
		property="og:description"
		content="Our story, our mineral water business and the work shaping Sweet Life Group of Company."
	/>
	<meta property="og:url" content="https://sweetlife.ekddigital.com/about" />
	<meta name="twitter:card" content="summary" />
</svelte:head>

<main id="main">
	<section class="relative isolate overflow-hidden bg-nav-bg text-white">
		<div class="absolute inset-0 -z-10 bg-gradient-to-br from-sl-navy via-[#0d4c96] to-sl-water opacity-90"></div>
		<div class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20 lg:py-24">
			<p class="mb-4 text-xs font-bold tracking-[0.18em] text-white">ABOUT SWEET LIFE</p>
			<h1 class="mb-5 max-w-3xl text-4xl font-bold tracking-tight sm:text-5xl lg:text-6xl">
				We are Sweet Life Group of Company.
			</h1>
			<p class="max-w-3xl text-base leading-7 text-white/90 sm:text-lg">
				We bring together Sweet Life Mineral Water and Sweet Life Cargo. Our operations platform is
				designed around production, stock, agent sales and bookkeeping for Sweet Life Mineral Water.
			</p>
		</div>
	</section>

	<section id="water" class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20">
		<div class="mb-8 max-w-2xl">
			<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">SWEET LIFE MINERAL WATER</p>
			<h2 class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">Our mineral water operations</h2>
			<p class="text-sm leading-6 text-text-muted sm:text-base">
				We are building tools to manage production, inventory, agent activity, collections and bookkeeping.
			</p>
		</div>
		<div class="grid gap-4 md:grid-cols-3">
			{#each workflows as workflow}
				<article class="rounded-2xl border border-border bg-surface p-6 shadow-sm sm:p-7">
					<h3 class="mb-2 text-xl font-bold">{workflow.title}</h3>
					<p class="m-0 text-sm leading-6 text-text-muted">{workflow.detail}</p>
				</article>
			{/each}
		</div>
	</section>

	<section id="group" class="border-y border-border bg-surface">
		<div class="mx-auto grid max-w-7xl items-center gap-8 px-5 py-12 sm:px-8 sm:py-16 md:grid-cols-2 md:gap-12">
			<article class="overflow-hidden rounded-2xl border border-border bg-bg shadow-sm">
				<img
					src="/images/container-port-aerial.jpg"
					alt="Cargo vessels at a container port."
					width="1920"
					height="1281"
					loading="lazy"
					decoding="async"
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
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">OUR APPROACH</p>
				<h2 class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">How we support the water business</h2>
				<p class="mb-6 text-sm leading-6 text-text-muted sm:text-base">
					Our platform is designed to connect production, stock, agent sales, collections and bookkeeping
					for Sweet Life Mineral Water.
				</p>
				<a href="/services#mineral-water" class="font-semibold text-primary underline underline-offset-4">
					Explore the water business
				</a>
			</div>
		</div>
	</section>
</main>
