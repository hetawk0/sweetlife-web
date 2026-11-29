<script lang="ts">
	const routes = ['China to Liberia', 'China to Ghana'];
	const cargoModes = [
		{
			title: 'Sea shipping',
			detail: 'Sea freight from China to Liberia and Ghana. Ask Sweet Life Cargo to confirm availability, schedules and rates.'
		},
		{
			title: 'Air shipping',
			detail: 'Air freight from China to Liberia and Ghana. Ask Sweet Life Cargo to confirm availability, schedules and rates.'
		}
	];
	const services = [
		{
			title: 'Production and stock',
			detail: 'Connect production records, warehouse stock and movements to the daily business picture.'
		},
		{
			title: 'Agent sales and collections',
			detail: 'Keep agent issues, sales, returns and remittances visible alongside customer balances.'
		},
		{
			title: 'Bookkeeping and reports',
			detail: 'Bring income, expenses and operational records together for clearer financial reporting.'
		}
	];
</script>

<svelte:head>
	<title>About Sweet Life Group of Company | Mineral Water and Cargo</title>
	<meta
		name="description"
		content="Learn about Sweet Life Group of Company, including Sweet Life Mineral Water and Sweet Life Cargo."
	/>
	<meta name="robots" content="index,follow" />
	<link rel="canonical" href="https://sweetlife.ekddigital.com/about" />
	<meta property="og:type" content="website" />
	<meta property="og:title" content="About Sweet Life Group of Company | Mineral Water and Cargo" />
	<meta
		property="og:description"
		content="Meet the two businesses that make up Sweet Life Group of Company."
	/>
	<meta property="og:url" content="https://sweetlife.ekddigital.com/about" />
	<meta name="twitter:card" content="summary" />
</svelte:head>

<main id="main">
		<section class="relative isolate overflow-hidden bg-nav-bg text-white">
			<div class="absolute inset-0 -z-10 bg-gradient-to-br from-sl-navy via-[#0d4c96] to-sl-water opacity-90"></div>
			<div class="mx-auto grid max-w-7xl gap-10 px-5 py-16 sm:px-8 sm:py-24 lg:grid-cols-[1.2fr_0.8fr] lg:items-center">
				<div>
					<p class="mb-4 text-xs font-bold tracking-[0.18em] text-white">SWEET LIFE GROUP OF COMPANY</p>
					<h1 class="mb-5 max-w-3xl text-4xl font-bold tracking-tight sm:text-5xl lg:text-6xl">
						Mineral water and cargo, under one group.
					</h1>
					<p class="max-w-2xl text-base leading-7 text-white/95 sm:text-lg">
						Sweet Life Group of Company brings together Sweet Life Mineral Water and Sweet Life Cargo.
						The operations platform is being developed first around the mineral water business.
					</p>
				</div>

				<div class="rounded-2xl border border-white/20 bg-white/10 p-6 shadow-xl backdrop-blur-sm sm:p-8">
					<p class="mb-2 text-xs font-bold tracking-[0.14em] text-white">WATER OPERATIONS &amp; BOOKKEEPING</p>
					<h2 class="mb-3 text-2xl font-bold">Designed around daily records</h2>
					<p class="mb-6 text-sm leading-6 text-white/95">
						Connect the work on the ground with the books the owner needs to review.
					</p>
					<ul class="grid gap-3 sm:grid-cols-2" aria-label="Water business workflows">
						{#each ['Production', 'Stock movements', 'Agent sales', 'Collections and expenses'] as workflow}
							<li class="rounded-lg border border-white/15 bg-white/10 px-4 py-3 text-sm font-semibold">
								{workflow}
							</li>
						{/each}
					</ul>
				</div>
			</div>
		</section>

		<section id="water" class="mx-auto max-w-7xl px-5 py-14 sm:px-8 sm:py-20">
			<div class="mb-8 max-w-2xl">
				<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">THE WATER BUSINESS FIRST</p>
				<h2 class="mb-3 text-3xl font-bold tracking-tight sm:text-4xl">Bookkeeping connected to daily operations</h2>
				<p class="text-sm leading-6 text-text-muted sm:text-base">
					The product is being built to connect mineral water production, inventory, agent activity,
					collections and expenses with the financial records and reports used to run the business.
				</p>
			</div>
			<div class="grid gap-4 md:grid-cols-3">
				{#each services as service}
					<article class="rounded-2xl border border-border bg-surface p-6 shadow-sm sm:p-8">
						<div class="mb-5 grid size-11 place-items-center rounded-xl bg-company-accent/10 text-company-accent">
							<span class="text-lg font-bold" aria-hidden="true">{service.title.slice(0, 1)}</span>
						</div>
						<h3 class="mb-2 text-xl font-bold">{service.title}</h3>
						<p class="text-sm leading-6 text-text-muted">{service.detail}</p>
					</article>
				{/each}
			</div>
		</section>

		<section id="group" class="border-y border-border bg-surface">
			<div class="mx-auto grid max-w-7xl gap-6 px-5 py-10 sm:px-8 sm:py-12 md:grid-cols-[0.8fr_1.2fr] md:items-center">
				<div>
					<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">ABOUT THE GROUP</p>
					<h2 class="mb-2 text-2xl font-bold tracking-tight">Supporting our mineral water operations</h2>
					<p class="text-sm leading-6 text-text-muted">
						The operations platform is being developed to support Sweet Life Mineral Water. Learn more about
						Sweet Life Cargo and its sea and air shipping services below.
					</p>
				</div>
				<div class="rounded-xl border border-border bg-bg p-5">
					<p class="mb-2 text-sm font-bold text-text">Sweet Life Cargo</p>
					<figure class="mb-3">
						<img
							src="/images/cargo-vessel-docked.jpg"
							alt="A freight vessel docked at a port."
							width="1920"
							height="1279"
							loading="lazy"
							decoding="async"
							class="aspect-[16/9] w-full rounded-lg object-cover"
						/>
						<figcaption class="mt-2 text-xs text-text-muted">
							Illustrative photo; not a confirmed Sweet Life carrier or partner.
						</figcaption>
					</figure>
					<p class="mb-3 text-sm leading-6 text-text-muted">
						Sweet Life Cargo ships goods by sea and air from China to Liberia and Ghana. Contact the team
						to confirm route availability, current rates and schedules before booking.
					</p>
					<div class="mb-3 grid gap-2 sm:grid-cols-2" aria-label="Informational Cargo services">
						{#each cargoModes as mode}
							<div class="rounded-lg border border-border bg-surface p-3">
								<p class="mb-1 text-sm font-semibold text-text">{mode.title}</p>
								<p class="m-0 text-xs leading-5 text-text-muted">{mode.detail}</p>
							</div>
						{/each}
					</div>
					<ul class="flex flex-wrap gap-2 text-xs font-semibold text-text-muted" aria-label="Cargo routes">
						{#each routes as route}
							<li class="rounded-full border border-border bg-surface px-3 py-1.5">{route}</li>
						{/each}
					</ul>
				</div>
			</div>
		</section>
	</main>
