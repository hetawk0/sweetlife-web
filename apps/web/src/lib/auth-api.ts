export async function currentSessionResponse(): Promise<Response> {
	let response = await authFetch('/session');
	if (response.status === 401) {
		const refreshed = await authFetch('/tokens', { method: 'POST' });
		if (refreshed.ok) response = await authFetch('/session');
	}
	return response;
}

export async function authFetch(path: string, init: RequestInit = {}): Promise<Response> {
	return apiFetch(`/api/v1/auth${path}`, init);
}

export async function companyFetch(path: string, init: RequestInit = {}): Promise<Response> {
	return apiFetch(`/api/v1${path}`, init);
}

async function apiFetch(path: string, init: RequestInit): Promise<Response> {
	const headers = new Headers(init.headers);
	const method = (init.method ?? 'GET').toUpperCase();

	if (init.body && !headers.has('Content-Type')) {
		headers.set('Content-Type', 'application/json');
	}
	if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
		const csrfToken = document.cookie
			.split('; ')
			.find((cookie) => cookie.startsWith('sl_csrf='))
			?.slice('sl_csrf='.length);
		if (csrfToken) headers.set('X-CSRF-Token', decodeURIComponent(csrfToken));
	}

	return fetch(path, {
		...init,
		headers,
		credentials: 'same-origin'
	});
}

export async function problemDetail(response: Response): Promise<string> {
	const body: unknown = await response.json();
	if (
		typeof body === 'object' &&
		body !== null &&
		'detail' in body &&
		typeof body.detail === 'string' &&
		body.detail.trim() !== ''
	) {
		return body.detail;
	}
	return `The request failed (${response.status}).`;
}
