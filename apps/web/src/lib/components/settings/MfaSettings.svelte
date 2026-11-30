<script lang="ts">
	import { onMount } from 'svelte';
	import { authFetch, problemDetail } from '../../auth-api';

	interface Enrollment {
		secret: string;
		provisioningUri: string;
	}

	let enabled = $state(false);
	let emailBackupAvailable = $state(false);
	let emailBackupEnabled = $state(false);
	let loaded = $state(false);
	let loadFailed = $state(false);
	let busy = $state(false);
	let error = $state('');
	let notice = $state('');
	let currentPassword = $state('');
	let emailBackupPassword = $state('');
	let code = $state('');
	let enrollment = $state<Enrollment | null>(null);
	let recoveryCodes = $state<string[]>([]);

	onMount(() => {
		void loadSettings();
	});

	async function loadSettings() {
		error = '';
		loadFailed = false;
		try {
			const response = await authFetch('/mfa');
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) {
				error = await problemDetail(response);
				loadFailed = true;
				return;
			}
			const result: unknown = await response.json();
			if (
				!isRecord(result) ||
				typeof result.enabled !== 'boolean' ||
				typeof result.emailBackupAvailable !== 'boolean' ||
				typeof result.emailBackupEnabled !== 'boolean'
			) {
				error = 'Your multi-factor setting could not be read. Try again.';
				loadFailed = true;
				return;
			}
			enabled = result.enabled;
			emailBackupAvailable = result.emailBackupAvailable;
			emailBackupEnabled = result.emailBackupEnabled;
			loaded = true;
		} catch {
			error = 'Could not load your multi-factor setting. Check your connection and try again.';
			loadFailed = true;
		}
	}

	async function startEnrollment() {
		error = '';
		notice = '';
		busy = true;
		try {
			const response = await authFetch('/mfa/enrollments', {
				method: 'POST',
				body: JSON.stringify({ currentPassword })
			});
			if (!response.ok) {
				const detail = await problemDetail(response);
				if (response.status === 409) await loadSettings();
				error = detail;
				return;
			}
			const result: unknown = await response.json();
			if (
				!isRecord(result) ||
				typeof result.secret !== 'string' ||
				typeof result.provisioningUri !== 'string'
			) {
				error = 'The authenticator setup could not be read. Try again.';
				return;
			}
			enrollment = { secret: result.secret, provisioningUri: result.provisioningUri };
			currentPassword = '';
		} catch {
			error = 'Could not start authenticator setup. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	async function confirmEnrollment(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		notice = '';
		if (!/^\d{6}$/.test(code)) {
			error = 'Enter the six-digit code from your authenticator app.';
			return;
		}
		busy = true;
		try {
			const response = await authFetch('/mfa/enrollments/confirm', {
				method: 'POST',
				body: JSON.stringify({ code })
			});
			if (!response.ok) {
				const detail = await problemDetail(response);
				if (response.status === 409) {
					enrollment = null;
					code = '';
					await loadSettings();
				}
				error = detail;
				return;
			}
			const result: unknown = await response.json();
			if (
				!isRecord(result) ||
				result.enabled !== true ||
				!isStringArray(result.recoveryCodes)
			) {
				error = 'Multi-factor authentication could not be confirmed. Try again.';
				return;
			}
			enabled = true;
			enrollment = null;
			code = '';
			recoveryCodes = result.recoveryCodes;
			await loadSettings();
			notice = 'Multi-factor authentication is on. Save these recovery codes now; they will not be shown again.';
		} catch {
			error = 'The authenticator code could not be verified. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	async function setEmailBackup(nextEnabled: boolean) {
		error = '';
		notice = '';
		busy = true;
		try {
			const response = await authFetch('/mfa/email-backup', {
				method: 'PUT',
				body: JSON.stringify({
					enabled: nextEnabled,
					currentPassword: emailBackupPassword
				})
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (
				!isRecord(result) ||
				typeof result.emailBackupAvailable !== 'boolean' ||
				typeof result.emailBackupEnabled !== 'boolean'
			) {
				error = 'The email backup setting could not be read. Try again.';
				return;
			}
			emailBackupAvailable = result.emailBackupAvailable;
			emailBackupEnabled = result.emailBackupEnabled;
			emailBackupPassword = '';
			notice = emailBackupEnabled
				? 'Email backup codes are enabled for your account.'
				: 'Email backup codes are off for your account.';
		} catch {
			error = 'The email backup setting could not be changed. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	async function disableMfa(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		notice = '';
		if (!code.trim()) {
			error = 'Enter an authenticator code or an unused recovery code.';
			return;
		}
		busy = true;
		try {
			const response = await authFetch('/mfa', {
				method: 'DELETE',
				body: JSON.stringify({ currentPassword, code })
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			enabled = false;
			currentPassword = '';
			code = '';
			recoveryCodes = [];
			notice = 'Multi-factor authentication has been turned off.';
		} catch {
			error = 'Multi-factor authentication could not be turned off. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	function isRecord(value: unknown): value is Record<string, unknown> {
		return typeof value === 'object' && value !== null;
	}

	function isStringArray(value: unknown): value is string[] {
		return Array.isArray(value) && value.every((item) => typeof item === 'string');
	}
</script>

<section class="mb-6 rounded-2xl border border-border bg-surface p-5 shadow-sm sm:p-7">
	<h2 class="mb-1 text-lg font-bold">Multi-factor authentication</h2>
	<p class="mb-5 text-sm leading-6 text-text-muted">
		This extra sign-in step is optional and applies only to your account. When it is on, use an authenticator app or one of your recovery codes to sign in.
	</p>
	{#if error}
		<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
			{error}
		</p>
	{/if}
	{#if notice}
		<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
			{notice}
		</p>
	{/if}
	{#if recoveryCodes.length}
		<div class="mb-5 rounded-xl border border-warning/40 bg-warning-bg p-4">
			<p class="mb-2 text-sm font-semibold">Save your recovery codes</p>
			<p class="mb-3 text-xs leading-5 text-text-muted">
				Keep these somewhere private. Each code works once if you cannot access your authenticator.
			</p>
			<ul class="mb-4 grid grid-cols-2 gap-2 font-mono text-sm">
				{#each recoveryCodes as recoveryCode}
					<li>{recoveryCode}</li>
				{/each}
			</ul>
			<button
				type="button"
				class="min-h-10 rounded-lg border border-border bg-surface px-4 text-sm font-semibold"
				onclick={() => (recoveryCodes = [])}
			>
				I’ve saved these codes
			</button>
		</div>
	{/if}

	{#if !loaded}
		{#if loadFailed}
			<button
				type="button"
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold"
				onclick={() => void loadSettings()}
			>
				Try again
			</button>
		{:else}
			<p class="text-sm text-text-muted" role="status">Loading your security setting…</p>
		{/if}
	{:else if enrollment}
		<div class="mb-5 rounded-xl border border-border bg-surface-tint p-4">
			<p class="mb-2 text-sm font-semibold">Add Sweet Life to your authenticator app</p>
			<p class="mb-3 text-xs leading-5 text-text-muted">
				Open the setup link if your authenticator supports it, or enter this private setup key in your authenticator app.
			</p>
			<p class="mb-3 break-all font-mono text-sm font-bold">{enrollment.secret}</p>
			<a class="text-sm font-semibold text-primary underline" href={enrollment.provisioningUri}>
				Open authenticator setup
			</a>
		</div>
		<form class="grid gap-4 sm:max-w-md" onsubmit={confirmEnrollment}>
			<label class="grid gap-1.5 text-sm font-semibold" for="mfa-enrollment-code">
				Six-digit authenticator code
				<input
					id="mfa-enrollment-code"
					bind:value={code}
					autocomplete="one-time-code"
					inputmode="numeric"
					pattern="[0-9]{6}"
					maxlength="6"
					required
					class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
					disabled={busy}
				/>
			</label>
			<button
				type="submit"
				disabled={busy}
				class="min-h-10 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60"
			>
				{busy ? 'Checking code…' : 'Confirm and enable'}
			</button>
		</form>
	{:else if enabled}
		<p class="mb-4 text-sm font-semibold text-success">Status: on for your account</p>
		{#if emailBackupAvailable}
			<div class="mb-5 rounded-xl border border-border bg-surface-tint p-4 sm:max-w-xl">
				<h3 class="mb-1 text-sm font-bold">Optional Super Admin email backup</h3>
				<p class="mb-3 text-xs leading-5 text-text-muted">
					Available by default for verified Super Admin accounts with MFA enabled when email delivery is configured. A one-time code can be sent to your verified email when you sign in. This is optional and does not replace your authenticator or recovery codes.
				</p>
				<p class="mb-3 text-xs font-semibold">
					Status: {emailBackupEnabled ? 'on for your account' : 'off for your account'}
				</p>
				<form
					class="grid gap-3"
					onsubmit={(event) => {
						event.preventDefault();
						void setEmailBackup(!emailBackupEnabled);
					}}
				>
					<label class="grid gap-1.5 text-sm font-semibold" for="mfa-email-backup-password">
						Current password
						<input
							id="mfa-email-backup-password"
							bind:value={emailBackupPassword}
							type="password"
							autocomplete="current-password"
							class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
							disabled={busy}
						/>
						<span class="text-xs font-normal text-text-muted">
							Google sign-in accounts without a password can continue after signing in again.
						</span>
					</label>
					<button
						type="submit"
						disabled={busy}
						class="min-h-10 w-fit rounded-lg border border-border px-4 font-semibold text-text disabled:opacity-60"
					>
						{busy
							? 'Saving…'
							: emailBackupEnabled
								? 'Turn off email backup'
								: 'Enable email backup'}
					</button>
				</form>
			</div>
		{/if}
		<form class="grid gap-4 sm:max-w-md" onsubmit={disableMfa}>
			<label class="grid gap-1.5 text-sm font-semibold" for="mfa-disable-password">
				Current password
				<input
					id="mfa-disable-password"
					bind:value={currentPassword}
					type="password"
					autocomplete="current-password"
					class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
					disabled={busy}
				/>
				<span class="text-xs font-normal text-text-muted">
					Google sign-in accounts without a password can continue after signing in again.
				</span>
			</label>
			<label class="grid gap-1.5 text-sm font-semibold" for="mfa-disable-code">
				Authenticator or unused recovery code
				<input
					id="mfa-disable-code"
					bind:value={code}
					autocomplete="one-time-code"
					maxlength="32"
					required
					class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
					disabled={busy}
				/>
			</label>
			<button
				type="submit"
				disabled={busy}
				class="min-h-10 w-fit rounded-lg border border-border px-4 font-semibold text-text disabled:opacity-60"
			>
				{busy ? 'Turning off…' : 'Turn off for my account'}
			</button>
		</form>
	{:else}
		<p class="mb-4 text-sm font-semibold text-text-muted">Status: off for your account</p>
		<form class="grid gap-4 sm:max-w-md" onsubmit={(event) => {
			event.preventDefault();
			void startEnrollment();
		}}>
			<label class="grid gap-1.5 text-sm font-semibold" for="mfa-enable-password">
				Current password
				<input
					id="mfa-enable-password"
					bind:value={currentPassword}
					type="password"
					autocomplete="current-password"
					class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
					disabled={busy}
				/>
				<span class="text-xs font-normal text-text-muted">
					Confirm with your password. Google sign-in accounts without a password can continue after signing in again.
				</span>
			</label>
			<button
				type="submit"
				disabled={busy}
				class="min-h-10 w-fit rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60"
			>
				{busy ? 'Starting setup…' : 'Set up authenticator'}
			</button>
		</form>
	{/if}
</section>
