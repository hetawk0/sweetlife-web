import { companyFetch, problemDetail } from './auth-api';

export type AccountType = 'asset' | 'liability' | 'equity' | 'income' | 'expense';
export type AccountStatus = 'active' | 'inactive' | 'all';
export type AccountExportFormat = 'csv' | 'xlsx';

export interface Account {
	id: string;
	code: string;
	name: string;
	type: AccountType;
	normalBalance: 'debit' | 'credit';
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
}

export const accountTypes: AccountType[] = ['asset', 'liability', 'equity', 'income', 'expense'];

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
		(value.baseCurrency === 'USD' || value.baseCurrency === 'LRD')
	);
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
		typeof value.isActive === 'boolean'
	);
}

function isAccountType(value: unknown): value is AccountType {
	return typeof value === 'string' && accountTypes.some((type) => type === value);
}
