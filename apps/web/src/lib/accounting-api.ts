import { companyFetch, problemDetail } from './auth-api';

export type AccountType = 'asset' | 'liability' | 'equity' | 'income' | 'expense';
export type AccountStatus = 'active' | 'inactive' | 'all';
export type AccountExportFormat = 'csv' | 'xlsx';

export interface AccountInput {
	code: string;
	name: string;
	type: AccountType;
	normalBalance: 'debit' | 'credit';
	parentAccountId: string;
}

export interface AccountUpdateInput extends AccountInput {
	isActive: boolean;
}

export interface AccountBulkStatusResult {
	items: Account[];
	count: number;
}

export interface Account {
	id: string;
	code: string;
	name: string;
	type: AccountType;
	normalBalance: 'debit' | 'credit';
	parentAccountId?: string;
	parentAccountCode?: string;
	parentAccountName?: string;
	isSystem: boolean;
	isActive: boolean;
}

export interface AccountFilters {
	search: string;
	type: AccountType | '';
	status: AccountStatus;
	limit: number;
}

export interface AccountPage {
	items: Account[];
	page: { limit: number; nextCursor: string | null };
	baseCurrency: string;
	totalCount: number;
}

export const accountTypes: AccountType[] = ['asset', 'liability', 'equity', 'income', 'expense'];
const maxAccountsForEditor = 10_000;

export function accountQueryParams(filters: AccountFilters, cursor?: string): URLSearchParams {
	const params = new URLSearchParams({
		limit: String(filters.limit),
		status: filters.status
	});
	if (filters.search) params.set('search', filters.search);
	if (filters.type) params.set('type', filters.type);
	if (cursor) params.set('cursor', cursor);
	return params;
}

export async function listCompanyAccounts(companyId: string): Promise<Account[]> {
	const accounts: Account[] = [];
	let cursor: string | undefined;
	do {
		const params = accountQueryParams(
			{ search: '', type: '', status: 'all', limit: 200 },
			cursor
		);
		const response = await companyFetch(
			`/companies/${encodeURIComponent(companyId)}/accounts?${params.toString()}`
		);
		if (!response.ok) throw new Error(await problemDetail(response));
		const result: unknown = await response.json();
		if (!isAccountPage(result)) throw new Error('The account list could not be read.');
		accounts.push(...result.items);
		if (accounts.length > maxAccountsForEditor) {
			throw new Error('The chart is too large to load parent-account options.');
		}
		cursor = result.page.nextCursor ?? undefined;
	} while (cursor);
	return accounts;
}

export async function createCompanyAccount(
	companyId: string,
	input: AccountInput,
	idempotencyKey: string
): Promise<Account> {
	return writeCompanyAccount(
		`/companies/${encodeURIComponent(companyId)}/accounts`,
		'POST',
		input,
		idempotencyKey
	);
}

export async function updateCompanyAccount(
	companyId: string,
	accountId: string,
	input: AccountUpdateInput,
	idempotencyKey: string
): Promise<Account> {
	return writeCompanyAccount(
		`/companies/${encodeURIComponent(companyId)}/accounts/${encodeURIComponent(accountId)}`,
		'PUT',
		input,
		idempotencyKey
	);
}

export async function updateCompanyAccountStatuses(
	companyId: string,
	accountIds: string[],
	isActive: boolean,
	idempotencyKey: string
): Promise<Account[]> {
	const response = await companyFetch(
		`/companies/${encodeURIComponent(companyId)}/accounts/bulk-status`,
		{
			method: 'POST',
			headers: { 'Idempotency-Key': idempotencyKey },
			body: JSON.stringify({ accountIds, isActive })
		}
	);
	if (!response.ok) throw new Error(await problemDetail(response));
	const result: unknown = await response.json();
	if (
		typeof result !== 'object' ||
		result === null ||
		!('items' in result) ||
		!Array.isArray(result.items) ||
		!result.items.every(isAccount) ||
		!('count' in result) ||
		typeof result.count !== 'number' ||
		!Number.isSafeInteger(result.count) ||
		result.count !== accountIds.length
	) {
		throw new Error('The account status update result could not be read.');
	}
	return result.items;
}

export function isAccountPage(value: unknown): value is AccountPage {
	return (
		typeof value === 'object' &&
		value !== null &&
		'items' in value &&
		Array.isArray(value.items) &&
		value.items.every(isAccount) &&
		'page' in value &&
		typeof value.page === 'object' &&
		value.page !== null &&
		'limit' in value.page &&
		typeof value.page.limit === 'number' &&
		'nextCursor' in value.page &&
		(value.page.nextCursor === null || typeof value.page.nextCursor === 'string') &&
		'baseCurrency' in value &&
		(value.baseCurrency === 'USD' || value.baseCurrency === 'LRD') &&
		'totalCount' in value &&
		typeof value.totalCount === 'number' &&
		Number.isSafeInteger(value.totalCount) &&
		value.totalCount >= 0
	);
}

async function writeCompanyAccount(
	path: string,
	method: 'POST' | 'PUT',
	input: AccountInput | AccountUpdateInput,
	idempotencyKey: string
): Promise<Account> {
	const response = await companyFetch(path, {
		method,
		headers: { 'Idempotency-Key': idempotencyKey },
		body: JSON.stringify(input)
	});
	if (!response.ok) throw new Error(await problemDetail(response));
	const result: unknown = await response.json();
	if (!isAccount(result)) throw new Error('The saved account could not be read.');
	return result;
}

export async function downloadCompanyAccountExport(
	companyId: string,
	filters: AccountFilters,
	format: AccountExportFormat,
	reason: string
): Promise<void> {
	const params = new URLSearchParams({ format, status: filters.status });
	if (filters.search) params.set('search', filters.search);
	if (filters.type) params.set('type', filters.type);
	const response = await companyFetch(
		`/companies/${encodeURIComponent(companyId)}/accounts/export?${params.toString()}`,
		{ headers: { 'X-Export-Reason': reason.trim() } }
	);
	if (!response.ok) throw new Error(await problemDetail(response));

	const blob = await response.blob();
	const url = URL.createObjectURL(blob);
	const anchor = document.createElement('a');
	const filename = response.headers
		.get('Content-Disposition')
		?.match(/filename="?([^";]+)"?/i)?.[1];
	anchor.href = url;
	anchor.download = filename ?? `chart-of-accounts.${format}`;
	document.body.appendChild(anchor);
	anchor.click();
	anchor.remove();
	window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function isAccount(value: unknown): value is Account {
	return (
		typeof value === 'object' &&
		value !== null &&
		'id' in value &&
		typeof value.id === 'string' &&
		'code' in value &&
		typeof value.code === 'string' &&
		'name' in value &&
		typeof value.name === 'string' &&
		'type' in value &&
		isAccountType(value.type) &&
		'normalBalance' in value &&
		(value.normalBalance === 'debit' || value.normalBalance === 'credit') &&
		'isSystem' in value &&
		typeof value.isSystem === 'boolean' &&
		'isActive' in value &&
		typeof value.isActive === 'boolean' &&
		(!('parentAccountId' in value) || typeof value.parentAccountId === 'string') &&
		(!('parentAccountCode' in value) || typeof value.parentAccountCode === 'string') &&
		(!('parentAccountName' in value) || typeof value.parentAccountName === 'string')
	);
}

function isAccountType(value: unknown): value is AccountType {
	return typeof value === 'string' && accountTypes.some((type) => type === value);
}
