export interface CompanyMember {
	userId: string;
	fullName: string;
	email: string;
	role: string;
	status: 'active' | 'deactivated';
	joinedAt: string;
	updatedAt: string;
}

export interface CompanyInvitation {
	id: string;
	email: string;
	role: string;
	inviterName: string;
	emailDeliveryStatus: 'missing' | 'queued' | 'sending' | 'accepted' | 'retrying' | 'failed';
	createdAt: string;
	expiresAt: string;
}

export interface CursorPage<T> {
	items: T[];
	page: {
		limit: number;
		nextCursor: string | null;
	};
}

export function isMemberPage(value: unknown): value is CursorPage<CompanyMember> {
	return isCursorPage(value, isCompanyMember);
}

export function isInvitationPage(value: unknown): value is CursorPage<CompanyInvitation> {
	return isCursorPage(value, isCompanyInvitation);
}

export function isCompanyMember(value: unknown): value is CompanyMember {
	return (
		isRecord(value) &&
		typeof value.userId === 'string' &&
		typeof value.fullName === 'string' &&
		typeof value.email === 'string' &&
		typeof value.role === 'string' &&
		(value.status === 'active' || value.status === 'deactivated') &&
		typeof value.joinedAt === 'string' &&
		typeof value.updatedAt === 'string'
	);
}

export function isCompanyInvitation(value: unknown): value is CompanyInvitation {
	return (
		isRecord(value) &&
		typeof value.id === 'string' &&
		typeof value.email === 'string' &&
		typeof value.role === 'string' &&
		typeof value.inviterName === 'string' &&
		(value.emailDeliveryStatus === 'missing' ||
			value.emailDeliveryStatus === 'queued' ||
			value.emailDeliveryStatus === 'sending' ||
			value.emailDeliveryStatus === 'accepted' ||
			value.emailDeliveryStatus === 'retrying' ||
			value.emailDeliveryStatus === 'failed') &&
		typeof value.createdAt === 'string' &&
		typeof value.expiresAt === 'string'
	);
}

function isCursorPage<T>(
	value: unknown,
	isItem: (item: unknown) => item is T
): value is CursorPage<T> {
	if (!isRecord(value) || !Array.isArray(value.items) || !isRecord(value.page)) return false;
	return (
		typeof value.page.limit === 'number' &&
		(value.page.nextCursor === null || typeof value.page.nextCursor === 'string') &&
		value.items.every(isItem)
	);
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null;
}
