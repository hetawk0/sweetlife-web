import { companyFetch, problemDetail } from './auth-api';

export interface Product {
	id: string;
	sku: string;
	name: string;
	packageSize: string;
	unit: string;
	priceUsdMinor: number | null;
	priceLrdMinor: number | null;
	unitCostMinor: number | null;
	isActive: boolean;
}

export interface ProductInput {
	sku: string;
	name: string;
	packageSize: string;
	unit: string;
	priceUsdMinor: number | null;
	priceLrdMinor: number | null;
	unitCostMinor: number | null;
}

export interface ProductUpdateInput extends ProductInput {
	isActive: boolean;
}

export interface ProductFilters {
	search: string;
	status: 'active' | 'inactive' | 'all';
	limit: number;
}

export interface ProductPage {
	items: Product[];
	page: { limit: number; nextCursor: string | null };
	totalCount: number;
	baseCurrency: 'USD' | 'LRD';
}

export function productQueryParams(filters: ProductFilters, cursor?: string): URLSearchParams {
	const params = new URLSearchParams({
		limit: String(filters.limit),
		status: filters.status
	});
	if (filters.search) params.set('search', filters.search);
	if (cursor) params.set('cursor', cursor);
	return params;
}

export async function listProducts(
	companyId: string,
	filters: ProductFilters,
	cursor?: string
): Promise<ProductPage> {
	const response = await companyFetch(
		`/companies/${encodeURIComponent(companyId)}/products?${productQueryParams(filters, cursor)}`
	);
	if (!response.ok) throw new Error(await problemDetail(response));
	const result: unknown = await response.json();
	if (!isProductPage(result)) throw new Error('The product list could not be read.');
	return result;
}

export async function createProduct(
	companyId: string,
	input: ProductInput,
	idempotencyKey: string
): Promise<Product> {
	return writeProduct(
		`/companies/${encodeURIComponent(companyId)}/products`,
		'POST',
		input,
		idempotencyKey
	);
}

export async function updateProduct(
	companyId: string,
	productId: string,
	input: ProductUpdateInput,
	idempotencyKey: string
): Promise<Product> {
	return writeProduct(
		`/companies/${encodeURIComponent(companyId)}/products/${encodeURIComponent(productId)}`,
		'PUT',
		input,
		idempotencyKey
	);
}

export function isProductPage(value: unknown): value is ProductPage {
	return (
		typeof value === 'object' &&
		value !== null &&
		'items' in value &&
		Array.isArray(value.items) &&
		value.items.every(isProduct) &&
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

function isProduct(value: unknown): value is Product {
	return (
		typeof value === 'object' &&
		value !== null &&
		'id' in value &&
		typeof value.id === 'string' &&
		'sku' in value &&
		typeof value.sku === 'string' &&
		'name' in value &&
		typeof value.name === 'string' &&
		'packageSize' in value &&
		typeof value.packageSize === 'string' &&
		'unit' in value &&
		typeof value.unit === 'string' &&
		'priceUsdMinor' in value &&
		isNullableMinor(value.priceUsdMinor) &&
		'priceLrdMinor' in value &&
		isNullableMinor(value.priceLrdMinor) &&
		'unitCostMinor' in value &&
		isNullableMinor(value.unitCostMinor) &&
		'isActive' in value &&
		typeof value.isActive === 'boolean'
	);
}

function isNullableMinor(value: unknown): value is number | null {
	return (
		value === null ||
		(typeof value === 'number' && Number.isSafeInteger(value) && value >= 0)
	);
}

async function writeProduct(
	path: string,
	method: 'POST' | 'PUT',
	input: ProductInput | ProductUpdateInput,
	idempotencyKey: string
): Promise<Product> {
	const response = await companyFetch(path, {
		method,
		headers: { 'Idempotency-Key': idempotencyKey },
		body: JSON.stringify(input)
	});
	if (!response.ok) throw new Error(await problemDetail(response));
	const result: unknown = await response.json();
	if (!isProduct(result)) throw new Error('The saved product could not be read.');
	return result;
}
