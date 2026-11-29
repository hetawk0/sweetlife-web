import { companyFetch, problemDetail } from './auth-api';

export interface InventoryLocation {
	id: string;
	name: string;
	isActive: boolean;
}

export interface StockBalance {
	productId: string;
	sku: string;
	productName: string;
	unit: string;
	quantityOnHand: number;
}

export interface ProductionRun {
	id: string;
	productId: string;
	productSku: string;
	productName: string;
	locationId: string;
	locationName: string;
	productionDate: string;
	quantityProduced: number;
	quantityWasted: number;
	wasteReason?: string;
	batchReference?: string;
	responsiblePerson: string;
	notes?: string;
	status: 'draft' | 'approved';
	createdBy: string;
	approvedBy?: string;
	approvedAt?: string;
	createdAt: string;
}

export interface StockAdjustment {
	id: string;
	productId: string;
	productSku: string;
	productName: string;
	locationId: string;
	locationName: string;
	adjustmentDate: string;
	quantityDelta: number;
	reason: string;
	status: 'draft' | 'approved';
	createdBy: string;
	approvedBy?: string;
	approvedAt?: string;
	createdAt: string;
}

export interface InventoryPage<T> {
	items: T[];
	page: { limit: number; nextCursor: string | null };
	totalCount: number;
	locationId?: string;
}

export interface ProductionInput {
	productId: string;
	locationId: string;
	productionDate: string;
	quantityProduced: number;
	quantityWasted: number;
	wasteReason: string;
	batchReference: string;
	responsiblePerson: string;
	notes: string;
}

export interface StockAdjustmentInput {
	productId: string;
	locationId: string;
	adjustmentDate: string;
	quantityDelta: number;
	reason: string;
}

export interface InventoryFilters {
	search: string;
	status: string;
	limit: number;
	locationId?: string;
	productId?: string;
}

export async function listInventoryLocations(
	companyId: string,
	filters: InventoryFilters,
	cursor?: string
): Promise<InventoryPage<InventoryLocation>> {
	const result = await readPage(
		`/companies/${encodeURIComponent(companyId)}/inventory/locations`,
		filters,
		cursor
	);
	if (!isInventoryPage(result, isLocation)) throw new Error('The location list could not be read.');
	return result;
}

export async function createInventoryLocation(
	companyId: string,
	name: string,
	idempotencyKey: string
): Promise<InventoryLocation> {
	const result = await write(
		`/companies/${encodeURIComponent(companyId)}/inventory/locations`,
		'POST',
		{ name },
		idempotencyKey
	);
	if (!isLocation(result)) throw new Error('The saved location could not be read.');
	return result;
}

export async function listStockBalances(
	companyId: string,
	filters: InventoryFilters,
	cursor?: string
): Promise<InventoryPage<StockBalance>> {
	const result = await readPage(
		`/companies/${encodeURIComponent(companyId)}/inventory/balances`,
		filters,
		cursor
	);
	if (!isInventoryPage(result, isBalance) || typeof result.locationId !== 'string') {
		throw new Error('The stock balance list could not be read.');
	}
	return result;
}

export async function listProductionRuns(
	companyId: string,
	filters: InventoryFilters,
	cursor?: string
): Promise<InventoryPage<ProductionRun>> {
	const result = await readPage(
		`/companies/${encodeURIComponent(companyId)}/production-runs`,
		filters,
		cursor
	);
	if (!isInventoryPage(result, isProductionRun)) {
		throw new Error('The production list could not be read.');
	}
	return result;
}

export async function createProductionRun(
	companyId: string,
	input: ProductionInput,
	idempotencyKey: string
): Promise<ProductionRun> {
	const result = await write(
		`/companies/${encodeURIComponent(companyId)}/production-runs`,
		'POST',
		input,
		idempotencyKey
	);
	if (!isProductionRun(result)) throw new Error('The saved production record could not be read.');
	return result;
}

export async function approveProductionRun(
	companyId: string,
	runId: string,
	idempotencyKey: string
): Promise<ProductionRun> {
	const result = await write(
		`/companies/${encodeURIComponent(companyId)}/production-runs/${encodeURIComponent(runId)}/approval`,
		'POST',
		undefined,
		idempotencyKey
	);
	if (!isProductionRun(result)) throw new Error('The approved production record could not be read.');
	return result;
}

export async function listStockAdjustments(
	companyId: string,
	filters: InventoryFilters,
	cursor?: string
): Promise<InventoryPage<StockAdjustment>> {
	const result = await readPage(
		`/companies/${encodeURIComponent(companyId)}/inventory/adjustments`,
		filters,
		cursor
	);
	if (!isInventoryPage(result, isStockAdjustment)) {
		throw new Error('The stock adjustment list could not be read.');
	}
	return result;
}

export async function getStockAdjustment(
	companyId: string,
	adjustmentId: string
): Promise<StockAdjustment> {
	const result = await readResource(
		`/companies/${encodeURIComponent(companyId)}/inventory/adjustments/${encodeURIComponent(adjustmentId)}`
	);
	if (!isStockAdjustment(result)) throw new Error('The stock adjustment could not be read.');
	return result;
}

export async function createStockAdjustment(
	companyId: string,
	input: StockAdjustmentInput,
	idempotencyKey: string
): Promise<StockAdjustment> {
	const result = await write(
		`/companies/${encodeURIComponent(companyId)}/inventory/adjustments`,
		'POST',
		input,
		idempotencyKey
	);
	if (!isStockAdjustment(result)) throw new Error('The saved stock adjustment could not be read.');
	return result;
}

export async function approveStockAdjustment(
	companyId: string,
	adjustmentId: string,
	idempotencyKey: string
): Promise<StockAdjustment> {
	const result = await write(
		`/companies/${encodeURIComponent(companyId)}/inventory/adjustments/${encodeURIComponent(adjustmentId)}/approval`,
		'POST',
		undefined,
		idempotencyKey
	);
	if (!isStockAdjustment(result)) throw new Error('The approved stock adjustment could not be read.');
	return result;
}

async function readPage(
	path: string,
	filters: InventoryFilters,
	cursor?: string
): Promise<unknown> {
	const params = new URLSearchParams({
		limit: String(filters.limit),
		status: filters.status
	});
	if (filters.search) params.set('search', filters.search);
	if (filters.locationId) params.set('locationId', filters.locationId);
	if (filters.productId) params.set('productId', filters.productId);
	if (cursor) params.set('cursor', cursor);
	const response = await companyFetch(`${path}?${params}`);
	if (!response.ok) throw new Error(await problemDetail(response));
	return response.json();
}

async function readResource(path: string): Promise<unknown> {
	const response = await companyFetch(path);
	if (!response.ok) throw new Error(await problemDetail(response));
	return response.json();
}

async function write(
	path: string,
	method: 'POST',
	body: object | undefined,
	idempotencyKey: string
): Promise<unknown> {
	const response = await companyFetch(path, {
		method,
		headers: { 'Idempotency-Key': idempotencyKey },
		...(body === undefined ? {} : { body: JSON.stringify(body) })
	});
	if (!response.ok) throw new Error(await problemDetail(response));
	return response.json();
}

function isInventoryPage<T>(
	value: unknown,
	isItem: (candidate: unknown) => candidate is T
): value is InventoryPage<T> {
	return (
		typeof value === 'object' &&
		value !== null &&
		'items' in value &&
		Array.isArray(value.items) &&
		value.items.every(isItem) &&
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
		value.totalCount >= 0
	);
}

function isStockAdjustment(value: unknown): value is StockAdjustment {
	return (
		typeof value === 'object' &&
		value !== null &&
		'id' in value &&
		typeof value.id === 'string' &&
		'productId' in value &&
		typeof value.productId === 'string' &&
		'productSku' in value &&
		typeof value.productSku === 'string' &&
		'productName' in value &&
		typeof value.productName === 'string' &&
		'locationId' in value &&
		typeof value.locationId === 'string' &&
		'locationName' in value &&
		typeof value.locationName === 'string' &&
		'adjustmentDate' in value &&
		typeof value.adjustmentDate === 'string' &&
		'quantityDelta' in value &&
		typeof value.quantityDelta === 'number' &&
		Number.isSafeInteger(value.quantityDelta) &&
		value.quantityDelta !== 0 &&
		'reason' in value &&
		typeof value.reason === 'string' &&
		'status' in value &&
		(value.status === 'draft' || value.status === 'approved') &&
		'createdBy' in value &&
		typeof value.createdBy === 'string' &&
		'createdAt' in value &&
		typeof value.createdAt === 'string'
	);
}

function isLocation(value: unknown): value is InventoryLocation {
	return (
		typeof value === 'object' &&
		value !== null &&
		'id' in value &&
		typeof value.id === 'string' &&
		'name' in value &&
		typeof value.name === 'string' &&
		'isActive' in value &&
		typeof value.isActive === 'boolean'
	);
}

function isBalance(value: unknown): value is StockBalance {
	return (
		typeof value === 'object' &&
		value !== null &&
		'productId' in value &&
		typeof value.productId === 'string' &&
		'sku' in value &&
		typeof value.sku === 'string' &&
		'productName' in value &&
		typeof value.productName === 'string' &&
		'unit' in value &&
		typeof value.unit === 'string' &&
		'quantityOnHand' in value &&
		typeof value.quantityOnHand === 'number' &&
		Number.isSafeInteger(value.quantityOnHand)
	);
}

function isProductionRun(value: unknown): value is ProductionRun {
	return (
		typeof value === 'object' &&
		value !== null &&
		'id' in value &&
		typeof value.id === 'string' &&
		'productId' in value &&
		typeof value.productId === 'string' &&
		'productSku' in value &&
		typeof value.productSku === 'string' &&
		'productName' in value &&
		typeof value.productName === 'string' &&
		'locationId' in value &&
		typeof value.locationId === 'string' &&
		'locationName' in value &&
		typeof value.locationName === 'string' &&
		'productionDate' in value &&
		typeof value.productionDate === 'string' &&
		'quantityProduced' in value &&
		typeof value.quantityProduced === 'number' &&
		Number.isSafeInteger(value.quantityProduced) &&
		'quantityWasted' in value &&
		typeof value.quantityWasted === 'number' &&
		Number.isSafeInteger(value.quantityWasted) &&
		'responsiblePerson' in value &&
		typeof value.responsiblePerson === 'string' &&
		'status' in value &&
		(value.status === 'draft' || value.status === 'approved') &&
		'createdBy' in value &&
		typeof value.createdBy === 'string' &&
		'createdAt' in value &&
		typeof value.createdAt === 'string'
	);
}
