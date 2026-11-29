import { companyFetch, problemDetail } from './auth-api';

export type AgentIssueStatus = 'awaiting_receipt' | 'received' | 'received_variance';

export interface ActiveAgent {
	userId: string;
	fullName: string;
}

export interface AgentStockIssueLine {
	productId: string;
	productSku: string;
	productName: string;
	unit: string;
	issuedQuantity: number;
	receivedQuantity: number | null;
}

export interface AgentStockIssue {
	id: string;
	agentUserId: string;
	agentName: string;
	locationId: string;
	locationName: string;
	issueDate: string;
	status: AgentIssueStatus;
	lineCount: number;
	totalIssuedQuantity: number;
	totalReceivedQuantity: number;
	issuedBy: string;
	receivedBy?: string;
	receivedAt?: string;
	receiptVarianceReason?: string;
	createdAt: string;
	lines?: AgentStockIssueLine[];
}

export interface AgentStockBalance {
	agentUserId: string;
	productId: string;
	productSku: string;
	productName: string;
	unit: string;
	quantityOnHand: number;
}

export interface AgentStockPage<T> {
	items: T[];
	page: { limit: number; nextCursor: string | null };
	totalCount: number;
	agentUserId?: string;
}

export interface AgentIssueInput {
	agentUserId: string;
	locationId: string;
	issueDate: string;
	lines: { productId: string; issuedQuantity: number }[];
}

export interface AgentReceiptInput {
	lines: { productId: string; receivedQuantity: number }[];
	varianceReason?: string;
}

export async function listActiveAgents(
	companyId: string,
	search: string,
	limit: number,
	cursor?: string
): Promise<AgentStockPage<ActiveAgent>> {
	const result = await readPage(
		`/companies/${encodeURIComponent(companyId)}/agents`,
		{ search, limit },
		cursor
	);
	if (!isPage(result, isAgent)) throw new Error('The active agent list could not be read.');
	return result;
}

export async function listAgentIssues(
	companyId: string,
	filters: {
		agentUserId?: string;
		locationId?: string;
		search: string;
		status: AgentIssueStatus | 'all';
		limit: number;
	},
	cursor?: string
): Promise<AgentStockPage<AgentStockIssue>> {
	const result = await readPage(
		`/companies/${encodeURIComponent(companyId)}/inventory/agent-issues`,
		filters,
		cursor
	);
	if (!isPage(result, isIssue)) throw new Error('The agent issue list could not be read.');
	return result;
}

export async function listAgentStock(
	companyId: string,
	agentUserId: string,
	filters: { search: string; status: 'active' | 'inactive' | 'all'; limit: number },
	cursor?: string
): Promise<AgentStockPage<AgentStockBalance>> {
	const result = await readPage(
		`/companies/${encodeURIComponent(companyId)}/inventory/agent-stock`,
		{ ...filters, agentUserId },
		cursor
	);
	if (!isPage(result, isBalance) || result.agentUserId !== agentUserId) {
		throw new Error('The agent stock balance list could not be read.');
	}
	return result;
}

export async function createAgentIssue(
	companyId: string,
	input: AgentIssueInput,
	idempotencyKey: string
): Promise<AgentStockIssue> {
	const result = await write(
		`/companies/${encodeURIComponent(companyId)}/inventory/agent-issues`,
		input,
		idempotencyKey
	);
	if (!isIssue(result)) throw new Error('The saved agent stock issue could not be read.');
	return result;
}

export async function getAgentIssue(companyId: string, issueId: string): Promise<AgentStockIssue> {
	const response = await companyFetch(
		`/companies/${encodeURIComponent(companyId)}/inventory/agent-issues/${encodeURIComponent(issueId)}`
	);
	if (!response.ok) throw new Error(await problemDetail(response));
	const result: unknown = await response.json();
	if (!isIssue(result) || !Array.isArray(result.lines)) {
		throw new Error('The agent stock issue details could not be read.');
	}
	return result;
}

export async function confirmAgentReceipt(
	companyId: string,
	issueId: string,
	input: AgentReceiptInput,
	idempotencyKey: string
): Promise<AgentStockIssue> {
	const result = await write(
		`/companies/${encodeURIComponent(companyId)}/inventory/agent-issues/${encodeURIComponent(issueId)}/receipt`,
		input,
		idempotencyKey
	);
	if (!isIssue(result)) throw new Error('The confirmed receipt could not be read.');
	return result;
}

async function readPage(
	path: string,
	filters: Record<string, string | number | undefined>,
	cursor?: string
): Promise<unknown> {
	const params = new URLSearchParams();
	for (const [key, value] of Object.entries(filters)) {
		if (value !== undefined && value !== '') params.set(key, String(value));
	}
	if (cursor) params.set('cursor', cursor);
	const response = await companyFetch(`${path}?${params}`);
	if (!response.ok) throw new Error(await problemDetail(response));
	return response.json();
}

async function write(path: string, input: object, idempotencyKey: string): Promise<unknown> {
	const response = await companyFetch(path, {
		method: 'POST',
		headers: { 'Idempotency-Key': idempotencyKey },
		body: JSON.stringify(input)
	});
	if (!response.ok) throw new Error(await problemDetail(response));
	return response.json();
}

function isPage<T>(
	value: unknown,
	isItem: (candidate: unknown) => candidate is T
): value is AgentStockPage<T> {
	return (
		isRecord(value) &&
		Array.isArray(value.items) &&
		value.items.every(isItem) &&
		isRecord(value.page) &&
		typeof value.page.limit === 'number' &&
		Number.isInteger(value.page.limit) &&
		value.page.limit >= 1 &&
		value.page.limit <= 200 &&
		(value.page.nextCursor === null || typeof value.page.nextCursor === 'string') &&
		typeof value.totalCount === 'number' &&
		Number.isSafeInteger(value.totalCount) &&
		value.totalCount >= 0
	);
}

function isAgent(value: unknown): value is ActiveAgent {
	return isRecord(value) && typeof value.userId === 'string' && typeof value.fullName === 'string';
}

function isIssue(value: unknown): value is AgentStockIssue {
	return (
		isRecord(value) &&
		typeof value.id === 'string' &&
		typeof value.agentUserId === 'string' &&
		typeof value.agentName === 'string' &&
		typeof value.locationId === 'string' &&
		typeof value.locationName === 'string' &&
		typeof value.issueDate === 'string' &&
		isIssueStatus(value.status) &&
		isSafeInteger(value.lineCount, 1) &&
		isSafeInteger(value.totalIssuedQuantity, 1) &&
		isSafeInteger(value.totalReceivedQuantity, 0) &&
		typeof value.issuedBy === 'string' &&
		typeof value.createdAt === 'string' &&
		(value.receivedBy === undefined || typeof value.receivedBy === 'string') &&
		(value.receivedAt === undefined || typeof value.receivedAt === 'string') &&
		(value.lines === undefined || (Array.isArray(value.lines) && value.lines.every(isIssueLine))) &&
		(value.receiptVarianceReason === undefined || typeof value.receiptVarianceReason === 'string')
	);
}

function isIssueLine(value: unknown): value is AgentStockIssueLine {
	return (
		isRecord(value) &&
		typeof value.productId === 'string' &&
		typeof value.productSku === 'string' &&
		typeof value.productName === 'string' &&
		typeof value.unit === 'string' &&
		isSafeInteger(value.issuedQuantity, 1) &&
		(value.receivedQuantity === null || isSafeInteger(value.receivedQuantity, 0))
	);
}

function isBalance(value: unknown): value is AgentStockBalance {
	return (
		isRecord(value) &&
		typeof value.agentUserId === 'string' &&
		typeof value.productId === 'string' &&
		typeof value.productSku === 'string' &&
		typeof value.productName === 'string' &&
		typeof value.unit === 'string' &&
		isSafeInteger(value.quantityOnHand, 0)
	);
}

function isIssueStatus(value: unknown): value is AgentIssueStatus {
	return value === 'awaiting_receipt' || value === 'received' || value === 'received_variance';
}

function isSafeInteger(value: unknown, min: number): value is number {
	return typeof value === 'number' && Number.isSafeInteger(value) && value >= min;
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null;
}
