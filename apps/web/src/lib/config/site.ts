export const siteOrigin = 'https://sweetlife.ekddigital.com';
export const siteName = 'Sweet Life Group of Company';

/** Public marketing pages, in menu order. Keep static/sitemap.xml in step. */
export const publicPages = [
	{ href: '/', label: 'Home' },
	{ href: '/about', label: 'About' },
	{ href: '/services', label: 'Services' },
	{ href: '/contact', label: 'Contact' }
] as const;
