export function currentBusinessDate(): string {
	const parts = new Intl.DateTimeFormat('en', {
		timeZone: 'Africa/Monrovia',
		year: 'numeric',
		month: '2-digit',
		day: '2-digit'
	}).formatToParts(new Date());
	const get = (type: string) => parts.find((part) => part.type === type)?.value ?? '';
	return `${get('year')}-${get('month')}-${get('day')}`;
}
