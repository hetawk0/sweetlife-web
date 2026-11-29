<script lang="ts">
	import { onMount } from 'svelte';
	import logoUrl from '../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';
	import { authFetch, problemDetail } from '../../lib/auth-api';

	let step = $state('');
	let identifier = $state('');
	let password = $state('');
	let passwordVisible = $state(false);
	let code = $state('');
	let emailCodeAvailable = $state(false);
	let emailCodeRequested = $state(false);
	let useEmailCode = $state(false);
	let enrollment = $state<{ secret: string; provisioningUri: string } | null>(null);
	let recoveryCodes = $state<string[]>([]);
	let invitationToken = $state('');
	let error = $state('');
	let successMessage = $state('');
	let busy = $state(false);

	onMount(() => {
		const params = new URLSearchParams(location.search);
		step = params.get('step') ?? '';
		invitationToken =
			params.get('invitationToken') ?? sessionStorage.getItem('sl_invitation_token') ?? '';
		if (params.get('invitationAccepted') === '1') {
			error = '';
			successMessage = 'Your invitation was accepted. Sign in to continue.';
		}
		const oauthError = params.get('error');
		if (oauthError === 'invitation_required' || oauthError === 'invitation_invalid') {
			error = 'Use the Google sign-in button from a valid company invitation.';
		} else if (oauthError === 'account_exists') {
			error = 'An account already exists. Sign in with that account, then accept the invitation.';
		} else if (oauthError) {
			error = 'Google sign-in could not be completed. Please try again.';
		}
		if (step === 'enroll_mfa') void beginEnrollment();
		if (step === 'verify_mfa') void loadMFAOptions();
	});

	async function beginEnrollment() {
		try {
			const response = await authFetch('/mfa/enrollments', { method: 'POST' });
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			enrollment = await response.json();
		} catch {
			error = 'Could not load multi-factor enrollment. Check your connection and try again.';
		}
	}

	async function loadMFAOptions() {
		try {
			const response = await authFetch('/mfa/options');
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const options: { emailCodeAvailable: boolean; emailCodeRequested: boolean } =
				await response.json();
			emailCodeAvailable = options.emailCodeAvailable;
			emailCodeRequested = options.emailCodeRequested;
			useEmailCode = options.emailCodeRequested;
		} catch {
			error = 'Could not load sign-in security options. Check your connection and try again.';
		}
	}

	async function requestMFAEmailCode() {
		busy = true;
		error = '';
		successMessage = '';
		try {
			const response = await authFetch('/mfa/email-codes', { method: 'POST' });
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const options: { emailCodeAvailable: boolean; emailCodeRequested: boolean } =
				await response.json();
			emailCodeAvailable = options.emailCodeAvailable;
			emailCodeRequested = options.emailCodeRequested;
			useEmailCode = true;
			successMessage = 'Email code request submitted. Check your verified email and spam folder.';
		} catch {
			error = 'Could not request an email code. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	async function submitLogin(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		successMessage = '';
		try {
			const response = await authFetch('/sessions', {
				method: 'POST',
				body: JSON.stringify({ identifier, password, deviceName: 'Web browser' })
			});
			if (response.status === 202) {
				const result: { nextStep: string } = await response.json();
				location.assign(`/login?step=${encodeURIComponent(result.nextStep)}`);
				return;
			}
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const loginResult: unknown = await response.json();
			const passwordChangeRequired =
				isRecord(loginResult) &&
				isRecord(loginResult.session) &&
				loginResult.session.passwordChangeRequired === true;
			if (invitationToken) {
				const accepted = await authFetch('/invitations/accept', {
					method: 'POST',
					body: JSON.stringify({ token: invitationToken })
				});
				if (!accepted.ok) {
					error = await problemDetail(accepted);
					return;
				}
				sessionStorage.removeItem('sl_invitation_token');
			}
			location.assign(passwordChangeRequired ? '/force-password-change' : '/dashboard');
		} catch {
			error = 'Sign-in could not be completed. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	async function submitMfa(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		successMessage = '';
		try {
			const enrollmentStep = step === 'enroll_mfa';
			const response = await authFetch(
				enrollmentStep
					? '/mfa/enrollments/confirm'
					: useEmailCode
						? '/mfa/email-codes/verify'
						: '/mfa/challenges',
				{
					method: 'POST',
					body: JSON.stringify({ code, deviceName: 'Web browser' })
				}
			);
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			if (enrollmentStep) {
				const result: { recoveryCodes: string[] } = await response.json();
				recoveryCodes = result.recoveryCodes;
				step = 'recovery_codes';
				return;
			}
			location.assign('/dashboard');
		} catch {
			error = 'Verification could not be completed. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	async function beginGoogleSignIn() {
		if (!invitationToken) {
			location.assign('/api/v1/auth/google');
			return;
		}
		busy = true;
		error = '';
		try {
			const response = await authFetch('/google', {
				method: 'POST',
				body: JSON.stringify({ invitationToken })
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: { authorizationUrl: string } = await response.json();
			location.assign(result.authorizationUrl);
		} catch {
			error = 'Google sign-in could not be started. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	function isRecord(value: unknown): value is Record<string, unknown> {
		return typeof value === 'object' && value !== null;
	}
</script>

<svelte:head>
	<title>Sign in | Sweet Life</title>
	<meta name="description" content="Secure sign-in for Sweet Life business workspaces." />
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

<main class="grid min-h-screen bg-bg font-sans text-text lg:grid-cols-[minmax(0,1.05fr)_minmax(28rem,0.95fr)]">
	<section class="hidden items-center justify-center bg-nav-bg p-12 text-white lg:flex">
		<div class="max-w-xl">
			<div class="mb-10 grid h-28 w-72 place-items-center rounded-2xl bg-white p-3">
				<img src={logoUrl} alt="Sweet Life Group of Company" class="h-full w-full object-contain" />
			</div>
			<p class="mb-3 text-xs font-bold tracking-[0.18em] text-white">SWEET LIFE GROUP OF COMPANY</p>
			<h1 class="mb-4 text-4xl font-bold tracking-tight">One trusted place for your business.</h1>
			<p class="max-w-lg text-sm leading-7 text-white/75">
				Sign in to manage your company workspace, team access and business operations.
			</p>
		</div>
	</section>

	<section class="flex items-center justify-center px-5 py-10 sm:px-10">
		<div class="w-full max-w-md">
			<a href="/" class="mb-8 inline-grid h-16 w-44 place-items-center rounded-xl bg-white p-2 shadow-sm lg:hidden">
				<img src={logoUrl} alt="Sweet Life Group of Company" class="h-full w-full object-contain" />
			</a>
			<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">SWEET LIFE BOOKS</p>
			<h2 class="mb-2 text-3xl font-bold tracking-tight">
				{step === 'enroll_mfa'
					? 'Secure your account'
					: step === 'verify_mfa'
						? 'Verify it’s you'
						: step === 'recovery_codes'
							? 'Save your recovery codes'
							: 'Welcome back'}
			</h2>
			<p class="mb-7 text-sm leading-6 text-text-muted">
				{step === 'enroll_mfa'
					? 'Scan the setup link with an authenticator app, then enter its six-digit code.'
					: step === 'verify_mfa'
							? useEmailCode
								? 'Enter the one-time code sent to your verified email address.'
								: 'Enter a code from your authenticator app or one unused recovery code.'
						: step === 'recovery_codes'
							? 'These codes are shown once. Store them somewhere private and secure.'
							: 'Sign in with your account details to continue to your workspace.'}
			</p>

			{#if error}
				<div class="mb-5 rounded-lg border border-danger/30 bg-danger-bg px-4 py-3 text-sm text-danger" role="alert">
					{error}
				</div>
			{/if}
			{#if successMessage}
				<div class="mb-5 rounded-lg border border-success/30 bg-success-bg px-4 py-3 text-sm text-success" role="status">
					{successMessage}
				</div>
			{/if}

			{#if step === 'recovery_codes'}
				<ul class="mb-6 grid grid-cols-2 gap-2 rounded-xl border border-border bg-surface p-4 font-mono text-sm">
					{#each recoveryCodes as recoveryCode}
						<li>{recoveryCode}</li>
					{/each}
				</ul>
				<button class="min-h-12 w-full rounded-lg bg-primary px-4 font-semibold text-on-primary" onclick={() => location.assign('/dashboard')}>
					Continue to workspace
				</button>
			{:else if step === 'enroll_mfa' || step === 'verify_mfa'}
				{#if step === 'enroll_mfa' && enrollment}
					<div class="mb-5 rounded-xl border border-border bg-surface p-4">
						<p class="mb-2 text-xs font-semibold text-text-muted">Manual setup key</p>
						<p class="mb-3 break-all font-mono text-sm font-bold">{enrollment.secret}</p>
						<a class="text-sm font-semibold text-primary underline" href={enrollment.provisioningUri}>Open authenticator setup</a>
					</div>
				{/if}
				<form class="grid gap-4" onsubmit={submitMfa}>
					<label class="grid gap-1.5 text-sm font-semibold" for="mfa-code">
						{useEmailCode ? 'Email verification code' : 'Authentication code'}
						<input
							id="mfa-code"
							bind:value={code}
							autocomplete="one-time-code"
							inputmode={useEmailCode ? 'numeric' : 'text'}
							pattern={useEmailCode ? '[0-9]{6}' : '[A-Za-z0-9-]{6,32}'}
							required
							class="min-h-12 rounded-lg border border-border-input bg-surface px-3 font-normal outline-none focus:border-focus-ring focus:ring-2 focus:ring-focus-ring/20"
						/>
					</label>
					<button disabled={busy || (step === 'enroll_mfa' && !enrollment)} class="min-h-12 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60">
						{busy ? 'Please wait…' : step === 'enroll_mfa' ? 'Enable and continue' : 'Verify and sign in'}
					</button>
				</form>
				{#if step === 'verify_mfa' && emailCodeAvailable}
					{#if emailCodeRequested}
						<button
							type="button"
							disabled={busy}
							onclick={() => {
								useEmailCode = !useEmailCode;
								code = '';
							}}
							class="mt-3 min-h-12 w-full rounded-lg border border-border bg-surface px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-60"
						>
							{useEmailCode
								? 'Use authenticator or recovery code instead'
								: 'Use the email backup code'}
						</button>
					{:else}
						<button
							type="button"
							disabled={busy}
							onclick={() => void requestMFAEmailCode()}
							class="mt-3 min-h-12 w-full rounded-lg border border-border bg-surface px-4 text-sm font-semibold text-primary hover:bg-surface-tint disabled:opacity-60"
						>
							Send a backup code to my email
						</button>
					{/if}
				{/if}
			{:else}
				<form class="grid gap-4" onsubmit={submitLogin}>
					<label class="grid gap-1.5 text-sm font-semibold" for="identifier">
						Email or phone
						<input
							id="identifier"
							bind:value={identifier}
							autocomplete="username"
							required
							class="min-h-12 rounded-lg border border-border-input bg-surface px-3 font-normal outline-none focus:border-focus-ring focus:ring-2 focus:ring-focus-ring/20"
						/>
					</label>
					<div class="grid gap-1.5">
						<label class="text-sm font-semibold" for="password">Password</label>
						<div class="relative">
							<input
								id="password"
								type={passwordVisible ? 'text' : 'password'}
								bind:value={password}
								autocomplete="current-password"
								required
								class="min-h-12 w-full rounded-lg border border-border-input bg-surface px-3 pr-12 font-normal outline-none focus:border-focus-ring focus:ring-2 focus:ring-focus-ring/20"
							/>
							<button
								type="button"
								aria-label={passwordVisible ? 'Hide password' : 'Show password'}
								aria-pressed={passwordVisible}
								aria-controls="password"
								onclick={() => (passwordVisible = !passwordVisible)}
								class="absolute right-1 top-1/2 flex h-10 w-10 -translate-y-1/2 items-center justify-center rounded-md text-text-muted hover:text-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring"
							>
								{#if passwordVisible}
									<svg
										aria-hidden="true"
										class="h-5 w-5"
										viewBox="0 0 24 24"
										fill="none"
										stroke="currentColor"
										stroke-width="1.8"
										stroke-linecap="round"
										stroke-linejoin="round"
									>
										<path d="m3 3 18 18" />
										<path d="M10.6 10.6a2 2 0 0 0 2.8 2.8" />
										<path d="M9.9 5.2A10.8 10.8 0 0 1 12 5c6.5 0 9.75 7 9.75 7a13.6 13.6 0 0 1-3 3.8" />
										<path d="M6.6 6.6C3.7 8.3 2.25 12 2.25 12s3.25 7 9.75 7a10.9 10.9 0 0 0 4.1-.8" />
									</svg>
								{:else}
									<svg
										aria-hidden="true"
										class="h-5 w-5"
										viewBox="0 0 24 24"
										fill="none"
										stroke="currentColor"
										stroke-width="1.8"
										stroke-linecap="round"
										stroke-linejoin="round"
									>
										<path d="M2.25 12s3.25-7 9.75-7 9.75 7 9.75 7-3.25 7-9.75 7-9.75-7-9.75-7Z" />
										<circle cx="12" cy="12" r="3" />
									</svg>
								{/if}
							</button>
						</div>
					</div>
					<div class="-mt-1 text-right">
						<a class="text-sm font-semibold text-primary underline" href="/reset-password">Forgot password?</a>
					</div>
					<button disabled={busy} class="min-h-12 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60">
						{busy ? 'Signing in…' : 'Sign in'}
					</button>
				</form>
				<div class="my-5 flex items-center gap-3 text-xs text-text-muted">
					<span class="h-px flex-1 bg-border"></span><span>or</span><span class="h-px flex-1 bg-border"></span>
				</div>
				<button
					type="button"
					disabled={busy}
					onclick={() => void beginGoogleSignIn()}
					class="flex min-h-12 w-full items-center justify-center rounded-lg border border-border bg-surface px-4 text-base font-semibold hover:bg-surface-tint disabled:opacity-60"
				>
					Continue with Google
				</button>
				<p class="mt-6 text-center text-xs leading-5 text-text-muted">
					New accounts are created from a company invitation. Public registration is not available.
				</p>
				<p class="mt-4 text-center text-xs">
					<a class="font-semibold text-primary underline" href="/about">About Sweet Life</a>
				</p>
			{/if}
		</div>
	</section>
</main>
