<script lang="ts">
	import { companyContact } from '../../config/company-contact';
	import { siteName, siteOrigin } from '../../config/site';

	const schema = {
		'@context': 'https://schema.org',
		'@type': 'Organization',
		name: siteName,
		url: `${siteOrigin}/`,
		logo: `${siteOrigin}/images/brand/sweet-life-logo.webp`,
		email: companyContact.email,
		telephone: companyContact.phone,
		address: {
			'@type': 'PostalAddress',
			streetAddress: 'Jacob Town',
			addressLocality: 'Paynesville',
			addressRegion: 'Montserrado County',
			addressCountry: 'LR'
		},
		subOrganization: [
			{ '@type': 'Organization', name: 'Sweet Life Mineral Water' },
			{ '@type': 'Organization', name: 'Sweet Life Cargo' }
		]
	};
	const json = JSON.stringify(schema).replaceAll('<', '\\u003c');
</script>

<svelte:head>
	{@html `<script type="application/ld+json">${json}</` + `script>`}
</svelte:head>
