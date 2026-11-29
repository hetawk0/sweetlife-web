import { companyFetch, problemDetail } from './auth-api';

export type ContactType = 'customer' | 'supplier';
export type ContactStatus = 'active' | 'inactive' | 'all';

export interface Contact {
	id: string;
	type: ContactType;
	name: string;
	phone: string;
	email: string;
	address: string;
	creditLimitMinor: number;
	paymentTermsDays: number;
	notes: string;
	isActive: boolean;
	createdAt: string;
}

export interface ContactInput {
	name: string;
	phone: string;
	email: string;
	address: string;
	creditLimitMinor: number;
	paymentTermsDays: number;
	notes: string;
}

export interface ContactUpdateInput extends ContactInput {
	isActive: boolean;
}

export interface ContactFilters {
	search: string;
	status: ContactStatus;
	limit: number;
}

export interface ContactPage {
	items: Contact[];
	page: { limit: number; nextCursor: string | null };
	totalCount: number;
	baseCurrency: 'USD' | 'LRD';
}

export function contactQueryParams(filters: ContactFilters, cursor?: string): URLSearchParams {
	const params = new URLSearchParams({
		limit: String(filters.limit),
		status: filters.status
	});
	if (filters.search) params.set('search', filters.search);
	if (cursor) params.set('cursor', cursor);
	return params;
}

export async function listContacts(
	companyId: string,
	type: ContactType,
	filters: ContactFilters,
	cursor?: string
): Promise<ContactPage> {
	const response = await companyFetch(
		`/companies/${encodeURIComponent(companyId)}/${type}s?${contactQueryParams(filters, cursor)}`
	);
	if (!response.ok) throw new Error(await problemDetail(response));
	const result: unknown = await response.json();
	if (!isContactPage(result)) throw new Error('The contact list could not be read.');
	return result;
}

export async function createContact(
	companyId: string,
	type: ContactType,
	input: ContactInput,
	idempotencyKey: string
): Promise<Contact> {
	return writeContact(
		`/companies/${encodeURIComponent(companyId)}/${type}s`,
		'POST',
		input,
		idempotencyKey
	);
}

export async function updateContact(
	companyId: string,
	type: ContactType,
	contactId: string,
	input: ContactUpdateInput,
	idempotencyKey: string
): Promise<Contact> {
	return writeContact(
		`/companies/${encodeURIComponent(companyId)}/${type}s/${encodeURIComponent(contactId)}`,
		'PUT',
		input,
		idempotencyKey
	);
}

export function isContactPage(value: unknown): value is ContactPage {
	return (
		typeof value === 'object' &&
		value !== null &&
		'items' in value &&
		Array.isArray(value.items) &&
		value.items.every(isContact) &&
		'page' in value &&
		typeof value.page === 'object' &&
		value.page !== null &&
		'limit' in value.page &&
		typeof value.page.limit === 'number' &&
		Number.isInteger(value.page.limit) &&
		value.page.limit >= 1 &&
		value.page.limit <= 200 &&
		'nextCursor' in value.page &&
		(value.page.nextCursor === null || typeof value.page.nextCursor === 'string') &&
		'totalCount' in value &&
		typeof value.totalCount === 'number' &&
		Number.isSafeInteger(value.totalCount) &&
		value.totalCount >= 0 &&
		'baseCurrency' in value &&
		(value.baseCurrency === 'USD' || value.baseCurrency === 'LRD')
	);
}

function isContact(value: unknown): value is Contact {
	return (
		typeof value === 'object' &&
		value !== null &&
		'id' in value &&
		typeof value.id === 'string' &&
		'type' in value &&
		(value.type === 'customer' || value.type === 'supplier') &&
		'name' in value &&
		typeof value.name === 'string' &&
		'phone' in value &&
		typeof value.phone === 'string' &&
		'email' in value &&
		typeof value.email === 'string' &&
		'address' in value &&
		typeof value.address === 'string' &&
		'creditLimitMinor' in value &&
		typeof value.creditLimitMinor === 'number' &&
		Number.isSafeInteger(value.creditLimitMinor) &&
		value.creditLimitMinor >= 0 &&
		'paymentTermsDays' in value &&
		typeof value.paymentTermsDays === 'number' &&
		Number.isInteger(value.paymentTermsDays) &&
		'notes' in value &&
		typeof value.notes === 'string' &&
		'isActive' in value &&
		typeof value.isActive === 'boolean' &&
		'createdAt' in value &&
		typeof value.createdAt === 'string'
	);
}

async function writeContact(
	path: string,
	method: 'POST' | 'PUT',
	input: ContactInput | ContactUpdateInput,
	idempotencyKey: string
): Promise<Contact> {
	const response = await companyFetch(path, {
		method,
		headers: { 'Idempotency-Key': idempotencyKey },
		body: JSON.stringify(input)
	});
	if (!response.ok) throw new Error(await problemDetail(response));
	const result: unknown = await response.json();
	if (!isContact(result)) throw new Error('The saved contact could not be read.');
	return result;
}
