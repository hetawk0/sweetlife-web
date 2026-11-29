<script lang="ts">
	import { onMount } from 'svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import { authFetch, currentSessionResponse, problemDetail } from '../../lib/auth-api';
	import {
		MAX_PASSWORD_LENGTH,
		MIN_PASSWORD_LENGTH,
		PASSWORD_LENGTH_HINT,
		getPasswordLengthError
	} from '../../lib/password-policy';

	interface Membership {
		companyId: string;
		name: string;
		role: string;
	}

	interface ProfileSession {
		fullName: string;
		email: string;
		emailVerified: boolean;
		platformRole: string;
		memberships: Membership[];
	}

	let session = $state<ProfileSession | null>(null);
	let fullName = $state('');
	let mfaRequired = $state(false);
	let savedMfaRequired = $state(false);
	let mfaSettingsLoaded = $state(false);
	let mfaSettingsBusy = $state(false);
	let mfaSettingsError = $state('');
	let mfaSettingsNotice = $state('');
	let newEmail = $state('');
	let emailCurrentPassword = $state('');
	let verificationCurrentPassword = $state('');
	let verificationCode = $state('');
	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmPassword = $state('');
	let checkingSession = $state(true);
	let loadError = $state('');
	let profileError = $state('');
	let profileNotice = $state('');
	let passwordError = $state('');
	let passwordNotice = $state('');
	let emailError = $state('');
	let emailNotice = $state('');
	let emailVerificationError = $state('');
	let emailVerificationNotice = $state('');
	let savingProfile = $state(false);
	let requestingEmailChange = $state(false);
	let requestingEmailVerification = $state(false);
	let verifyingEmailCode = $state(false);
	let changingPassword = $state(false);

	onMount(() => {
		void loadSession();
	});

	async function loadSession() {
		loadError = '';
		try {
			const response = await currentSessionResponse();
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) {
				loadError = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isProfileSessionResponse(result)) {
				loadError = 'Your account details could not be read. Try again.';
				return;
			}
			session = result.session;
			fullName = result.session.fullName;
			if (result.session.platformRole === 'super_admin') {
				await loadSystemSecuritySettings();
			}
		} catch {
			loadError = 'Could not load your account settings. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	async function loadSystemSecuritySettings() {
		mfaSettingsError = '';
		try {
			const response = await authFetch('/system/security-settings');
			if (!response.ok) {
				mfaSettingsError = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (
				typeof result !== 'object' ||
				result === null ||
				!('mfaRequired' in result) ||
				typeof result.mfaRequired !== 'boolean'
			) {
				mfaSettingsError = 'The sign-in security setting could not be read. Try again.';
				return;
			}
			mfaRequired = result.mfaRequired;
			savedMfaRequired = result.mfaRequired;
			mfaSettingsLoaded = true;
		} catch {
			mfaSettingsError = 'Could not load the sign-in security setting. Check your connection and try again.';
		}
	}

	async function saveSystemSecuritySettings() {
		mfaSettingsError = '';
		mfaSettingsNotice = '';
		mfaSettingsBusy = true;
		try {
			const response = await authFetch('/system/security-settings', {
				method: 'PATCH',
				body: JSON.stringify({ mfaRequired })
			});
			if (!response.ok) {
				mfaSettingsError = await problemDetail(response);
				return;
			}
			savedMfaRequired = mfaRequired;
			mfaSettingsNotice = 'Sign-in security settings have been updated.';
		} catch {
			mfaSettingsError = 'The sign-in security setting could not be saved. Check your connection and try again.';
		} finally {
			mfaSettingsBusy = false;
		}
	}

	async function saveProfile() {
		profileError = '';
		profileNotice = '';
		const name = fullName.trim();
		if (!name || [...name].length > 160) {
			profileError = 'Enter a name between 1 and 160 characters.';
			return;
		}
		savingProfile = true;
		try {
			const response = await authFetch('/profile', {
				method: 'PATCH',
				body: JSON.stringify({ fullName: name })
			});
			if (!response.ok) {
				profileError = await problemDetail(response);
				return;
			}
			if (session) session = { ...session, fullName: name };
			fullName = name;
			profileNotice = 'Your name has been updated.';
		} catch {
			profileError = 'Your name could not be updated. Check your connection and try again.';
		} finally {
			savingProfile = false;
		}
	}

	async function changePassword() {
		passwordError = '';
		passwordNotice = '';
		const validationError = getPasswordLengthError(newPassword);
		if (validationError) {
			passwordError = validationError;
			return;
		}
		if (newPassword !== confirmPassword) {
			passwordError = 'The new password and confirmation do not match.';
			return;
		}
		changingPassword = true;
		try {
			const response = await authFetch('/password', {
				method: 'PUT',
				body: JSON.stringify({ currentPassword, newPassword })
			});
			if (!response.ok) {
				passwordError = await problemDetail(response);
				return;
			}
			currentPassword = '';
			newPassword = '';
			confirmPassword = '';
			passwordNotice = 'Password changed. Other active sessions have been signed out.';
		} catch {
			passwordError = 'Your password could not be changed. Check your connection and try again.';
		} finally {
			changingPassword = false;
		}
	}

	async function requestEmailChange() {
		emailError = '';
		emailNotice = '';
		if (!newEmail.trim() || !emailCurrentPassword) {
			emailError = 'Enter the new email address and your current password.';
			return;
		}
		requestingEmailChange = true;
		try {
			const response = await authFetch('/email-changes', {
				method: 'POST',
				body: JSON.stringify({
					currentPassword: emailCurrentPassword,
					newEmail: newEmail.trim()
				})
			});
			if (!response.ok) {
				emailError = await problemDetail(response);
				return;
			}
			newEmail = '';
			emailCurrentPassword = '';
			emailNotice = 'Check the new email address for a verification link. Your current address remains active until you verify.';
		} catch {
			emailError = 'The verification request could not be sent. Check your connection and try again.';
		} finally {
			requestingEmailChange = false;
		}
	}

	async function requestEmailVerification() {
		emailVerificationError = '';
		emailVerificationNotice = '';
		if (!verificationCurrentPassword) {
			emailVerificationError = 'Enter your current password to verify this email address.';
			return;
		}
		requestingEmailVerification = true;
		try {
			const response = await authFetch('/email-verifications', {
				method: 'POST',
				body: JSON.stringify({ currentPassword: verificationCurrentPassword })
			});
			if (!response.ok) {
				emailVerificationError = await problemDetail(response);
				return;
			}
			verificationCurrentPassword = '';
			emailVerificationNotice = 'A verification email has been queued. Check your inbox and spam folder.';
		} catch {
			emailVerificationError = 'The verification message could not be sent. Check your connection and try again.';
		} finally {
			requestingEmailVerification = false;
		}
	}

	async function verifyEmailCode() {
		emailVerificationError = '';
		emailVerificationNotice = '';
		if (!/^\d{6}$/.test(verificationCode)) {
			emailVerificationError = 'Enter the six-digit code from the verification email.';
			return;
		}
		verifyingEmailCode = true;
		try {
			const response = await authFetch('/email-verifications/code', {
				method: 'POST',
				body: JSON.stringify({ code: verificationCode })
			});
			if (!response.ok) {
				emailVerificationError = await problemDetail(response);
				return;
			}
			if (session) session = { ...session, emailVerified: true };
			verificationCode = '';
			emailVerificationNotice = 'Your email address is verified. Email sign-in backup is now available.';
		} catch {
			emailVerificationError = 'The code could not be verified. Check your connection and try again.';
		} finally {
			verifyingEmailCode = false;
		}
	}

	function isProfileSessionResponse(value: unknown): value is { session: ProfileSession } {
		if (typeof value !== 'object' || value === null || !('session' in value)) return false;
		const candidate = value.session;
		return (
			typeof candidate === 'object' &&
			candidate !== null &&
			'fullName' in candidate &&
			typeof candidate.fullName === 'string' &&
			'email' in candidate &&
			typeof candidate.email === 'string' &&
			'emailVerified' in candidate &&
			typeof candidate.emailVerified === 'boolean' &&
			'platformRole' in candidate &&
			typeof candidate.platformRole === 'string' &&
			'memberships' in candidate &&
			Array.isArray(candidate.memberships) &&
			candidate.memberships.every(
				(membership) =>
					typeof membership === 'object' &&
					membership !== null &&
					'companyId' in membership &&
					typeof membership.companyId === 'string' &&
					'name' in membership &&
					typeof membership.name === 'string' &&
					'role' in membership &&
					typeof membership.role === 'string'
			)
		);
	}
</script>

<svelte:head>
	<title>Account settings | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if checkingSession}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Checking your secure session…</p>
	</main>
{:else if loadError && !session}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<section class="max-w-md rounded-xl border border-border bg-surface p-6 text-center">
			<h1 class="mb-2 text-xl font-bold">Account settings unavailable</h1>
			<p class="mb-5 text-sm text-text-muted" role="alert">{loadError}</p>
			<button
				class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary"
				onclick={() => void loadSession()}
			>
				Try again
			</button>
		</section>
	</main>
{:else if session}
	<div class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]">
		<WorkspaceSidebar session={session} active="profile" />
		<main class="min-w-0">
			<header class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4">
				<div class="flex items-center gap-3 text-xs text-text-muted">
					<a href="/dashboard" class="font-semibold text-primary hover:underline">Workspace</a>
					<span aria-hidden="true">/</span>
					<strong class="font-semibold text-text">Profile &amp; security</strong>
				</div>
				<a href="/dashboard" class="text-sm font-semibold text-primary underline underline-offset-4">
					Back to overview
				</a>
			</header>

			<div class="mx-auto max-w-3xl px-5 py-8 sm:px-8 sm:py-12">
			<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">YOUR ACCOUNT</p>
			<h1 class="mb-2 text-3xl font-bold tracking-tight">Profile &amp; security</h1>
			<p class="mb-8 text-sm leading-6 text-text-muted">
				Manage your personal details and keep your sign-in secure.
			</p>

			<section class="mb-6 rounded-2xl border border-border bg-surface p-5 shadow-sm sm:p-7">
				<h2 class="mb-1 text-lg font-bold">Profile</h2>
				<p class="mb-5 text-sm text-text-muted">Your name is shown to teammates and in account notices.</p>
				{#if profileError}
					<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
						{profileError}
					</p>
				{/if}
				{#if profileNotice}
					<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
						{profileNotice}
					</p>
				{/if}
				<form
					class="grid gap-4"
					onsubmit={(event) => {
						event.preventDefault();
						void saveProfile();
					}}
				>
					<label class="grid gap-1.5 text-sm font-semibold" for="full-name">
						Full name
						<input
							id="full-name"
							bind:value={fullName}
							autocomplete="name"
							maxlength="160"
							required
							class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
						/>
					</label>
					<div class="grid gap-1.5 text-sm">
						<span class="font-semibold">Email address</span>
						<p class="m-0 break-all rounded-lg border border-border-input bg-surface-tint px-3 py-3 text-text-muted">
							{session.email || 'No email address is connected to this account.'}
						</p>
						<p class="m-0 text-xs text-text-muted">
							{session.emailVerified ? 'Verified' : 'Not verified'}
						</p>
					</div>
					<div>
						<button
							type="submit"
							disabled={savingProfile}
							class="min-h-10 rounded-lg bg-primary px-4 font-semibold text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
						>
							{savingProfile ? 'Saving…' : 'Save name'}
						</button>
					</div>
				</form>
			</section>

			{#if session.platformRole === 'super_admin'}
				<section class="mb-6 rounded-2xl border border-border bg-surface p-5 shadow-sm sm:p-7">
					<h2 class="mb-1 text-lg font-bold">Sign-in security</h2>
					<p class="mb-5 text-sm leading-6 text-text-muted">
						Multi-factor authentication is optional and off by default. You can require an extra sign-in step for all accounts here.
					</p>
					{#if mfaSettingsError}
						<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
							{mfaSettingsError}
						</p>
					{/if}
					{#if mfaSettingsNotice}
						<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
							{mfaSettingsNotice}
						</p>
					{/if}
					{#if mfaSettingsLoaded}
						<label class="mb-4 flex items-start gap-3 text-sm">
							<input
								bind:checked={mfaRequired}
								type="checkbox"
								class="mt-1 h-4 w-4 accent-primary"
							/>
							<span>
								<span class="block font-semibold">Require multi-factor authentication</span>
								<span class="mt-1 block leading-5 text-text-muted">
									When enabled, everyone must complete an additional verification step when signing in.
								</span>
							</span>
						</label>
						<button
							type="button"
							disabled={mfaSettingsBusy || mfaRequired === savedMfaRequired}
							onclick={() => void saveSystemSecuritySettings()}
							class="min-h-10 rounded-lg bg-primary px-4 font-semibold text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
						>
							{mfaSettingsBusy ? 'Saving…' : 'Save sign-in security'}
						</button>
					{:else if !mfaSettingsError}
						<p class="text-sm text-text-muted" role="status">Loading sign-in security setting…</p>
					{/if}
				</section>
			{/if}

			{#if !session.emailVerified}
				<section class="mb-6 rounded-2xl border border-border bg-surface p-5 shadow-sm sm:p-7">
					<h2 class="mb-1 text-lg font-bold">Verify your current email</h2>
					<p class="mb-5 text-sm leading-6 text-text-muted">
						Confirm that you can access this address. We’ll send both a one-time link and a six-digit code.
						Verification enables email as a backup sign-in method for Super Admin accounts.
					</p>
					{#if emailVerificationError}
						<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
							{emailVerificationError}
						</p>
					{/if}
					{#if emailVerificationNotice}
						<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
							{emailVerificationNotice}
						</p>
					{/if}
					<form
						class="mb-5 grid gap-4"
						onsubmit={(event) => {
							event.preventDefault();
							void requestEmailVerification();
						}}
					>
						<label class="grid gap-1.5 text-sm font-semibold" for="verification-current-password">
							Current password
							<input
								id="verification-current-password"
								bind:value={verificationCurrentPassword}
								type="password"
								autocomplete="current-password"
								maxlength="128"
								required
								class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
							/>
						</label>
						<div>
							<button
								type="submit"
								disabled={requestingEmailVerification}
								class="min-h-10 rounded-lg bg-primary px-4 font-semibold text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
							>
								{requestingEmailVerification ? 'Sending…' : 'Send verification link and code'}
							</button>
						</div>
					</form>
					<p class="mb-5 text-xs leading-5 text-text-muted">
						If you use Google sign-in and have not set a password, use the
						<a href="/reset-password" class="font-semibold text-primary underline">password reset</a>
						to create one first.
					</p>
					<form
						class="grid gap-4"
						onsubmit={(event) => {
							event.preventDefault();
							void verifyEmailCode();
						}}
					>
						<label class="grid gap-1.5 text-sm font-semibold" for="email-verification-code">
							Verification code
							<input
								id="email-verification-code"
								bind:value={verificationCode}
								inputmode="numeric"
								autocomplete="one-time-code"
								pattern="[0-9]{6}"
								maxlength="6"
								required
								class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal tracking-[0.3em] text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
							/>
						</label>
						<div>
							<button
								type="submit"
								disabled={verifyingEmailCode}
								class="min-h-10 rounded-lg border border-border-input bg-surface px-4 font-semibold text-text hover:bg-surface-tint disabled:cursor-not-allowed disabled:opacity-60"
							>
								{verifyingEmailCode ? 'Verifying…' : 'Verify with code'}
							</button>
						</div>
					</form>
				</section>
			{/if}

			<section class="mb-6 rounded-2xl border border-border bg-surface p-5 shadow-sm sm:p-7">
				<h2 class="mb-1 text-lg font-bold">Change email address</h2>
				<p class="mb-5 text-sm leading-6 text-text-muted">
					We’ll send a verification link to the new address. Your current email stays active until verification is complete.
					You’ll be signed out on all devices after the change.
				</p>
				{#if emailError}
					<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
						{emailError}
					</p>
				{/if}
				{#if emailNotice}
					<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
						{emailNotice}
					</p>
				{/if}
				<form
					class="grid gap-4"
					onsubmit={(event) => {
						event.preventDefault();
						void requestEmailChange();
					}}
				>
					<label class="grid gap-1.5 text-sm font-semibold" for="new-email">
						New email address
						<input
							id="new-email"
							bind:value={newEmail}
							type="email"
							autocomplete="email"
							maxlength="320"
							required
							class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
						/>
					</label>
					<label class="grid gap-1.5 text-sm font-semibold" for="email-current-password">
						Current password
						<input
							id="email-current-password"
							bind:value={emailCurrentPassword}
							type="password"
							autocomplete="current-password"
							maxlength="128"
							required
							class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
						/>
					</label>
					<p class="m-0 text-xs leading-5 text-text-muted">
						If you use Google sign-in and have not set a password, use the
						<a href="/reset-password" class="font-semibold text-primary underline">password reset</a>
						to create one first.
					</p>
					<div>
						<button
							type="submit"
							disabled={requestingEmailChange}
							class="min-h-10 rounded-lg bg-primary px-4 font-semibold text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
						>
							{requestingEmailChange ? 'Sending verification…' : 'Send verification link'}
						</button>
					</div>
				</form>
			</section>

			<section class="rounded-2xl border border-border bg-surface p-5 shadow-sm sm:p-7">
				<h2 class="mb-1 text-lg font-bold">Change password</h2>
				<p class="mb-5 text-sm leading-6 text-text-muted">
					Confirm your current password first. Other active sessions will be signed out after the change.
				</p>
				<p class="mb-5 text-xs leading-5 text-text-muted">
					If you use Google sign-in and have not set a password, use the
					<a href="/reset-password" class="font-semibold text-primary underline">password reset</a>
					to create one first.
				</p>
				{#if passwordError}
					<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
						{passwordError}
					</p>
				{/if}
				{#if passwordNotice}
					<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
						{passwordNotice}
					</p>
				{/if}
				<form
					class="grid gap-4"
					onsubmit={(event) => {
						event.preventDefault();
						void changePassword();
					}}
				>
					<label class="grid gap-1.5 text-sm font-semibold" for="current-password">
						Current password
						<input
							id="current-password"
							bind:value={currentPassword}
							type="password"
							autocomplete="current-password"
							maxlength="128"
							required
							class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
						/>
					</label>
					<label class="grid gap-1.5 text-sm font-semibold" for="new-password">
						New password
						<input
							id="new-password"
							bind:value={newPassword}
							type="password"
							autocomplete="new-password"
							minlength={MIN_PASSWORD_LENGTH}
							maxlength={MAX_PASSWORD_LENGTH}
							aria-describedby="new-password-help"
							required
							class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
						/>
						<span id="new-password-help" class="text-xs font-normal text-text-muted">
							{PASSWORD_LENGTH_HINT}
						</span>
					</label>
					<label class="grid gap-1.5 text-sm font-semibold" for="confirm-password">
						Confirm new password
						<input
							id="confirm-password"
							bind:value={confirmPassword}
							type="password"
							autocomplete="new-password"
							minlength={MIN_PASSWORD_LENGTH}
							maxlength={MAX_PASSWORD_LENGTH}
							required
							class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal text-text outline-none focus:border-primary focus:ring-2 focus:ring-primary/20"
						/>
					</label>
					<div>
						<button
							type="submit"
							disabled={changingPassword}
							class="min-h-10 rounded-lg bg-primary px-4 font-semibold text-on-primary hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
						>
							{changingPassword ? 'Changing password…' : 'Change password'}
						</button>
					</div>
				</form>
			</section>

			{#if loadError}
				<p class="mt-5 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
					{loadError}
				</p>
			{/if}
			</div>
		</main>
	</div>
{/if}
