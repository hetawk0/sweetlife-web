<script lang="ts">
	import { onMount } from 'svelte';
	import { authFetch, currentSessionResponse, problemDetail } from '../../lib/auth-api';
	import {
		MAX_PASSWORD_LENGTH,
		MIN_PASSWORD_LENGTH,
		PASSWORD_LENGTH_HINT,
		getPasswordLengthError
	} from '../../lib/password-policy';

	let checking = $state(true);
	let busy = $state(false);
	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmPassword = $state('');
	let error = $state('');
	let notice = $state('');

	onMount(() => {
		void checkSession();
	});

	async function checkSession() {
		try {
			const response = await currentSessionResponse();
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (
				!isRecord(result) ||
				!isRecord(result.session) ||
				typeof result.session.passwordChangeRequired !== 'boolean'
			) {
				error = 'Your account security status could not be read. Try signing in again.';
				return;
			}
			if (!result.session.passwordChangeRequired) location.replace('/dashboard');
		} catch {
			error = 'Could not verify your account. Check your connection and try again.';
		} finally {
			checking = false;
		}
	}

	async function changePassword(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		notice = '';
		const validationError = getPasswordLengthError(newPassword);
		if (validationError) {
			error = validationError;
			return;
		}
		if (newPassword !== confirmPassword) {
			error = 'The new password and confirmation do not match.';
			return;
		}
		busy = true;
		try {
			const response = await authFetch('/password', {
				method: 'PUT',
				body: JSON.stringify({ currentPassword, newPassword })
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			notice = 'Password updated. Opening your workspace…';
			location.replace('/dashboard');
		} catch {
			error = 'Your password could not be updated. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	function isRecord(value: unknown): value is Record<string, unknown> {
		return typeof value === 'object' && value !== null;
	}
</script>

<svelte:head>
	<title>Change your password | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

<main class="grid min-h-screen place-items-center bg-bg px-5 py-10 font-sans text-text">
	<section class="w-full max-w-lg rounded-2xl border border-border bg-surface p-7 shadow-sm sm:p-9">
		<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">ACCOUNT SECURITY</p>
		<h1 class="mb-2 text-2xl font-bold">Change your password</h1>
		{#if checking}
			<p class="text-sm text-text-muted" role="status">Checking your secure session…</p>
		{:else}
			<p class="mb-6 text-sm leading-6 text-text-muted">
				Your company owner set a temporary password. Change it before continuing to company data.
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
			<form class="grid gap-4" onsubmit={changePassword}>
				<label class="grid gap-1.5 text-sm font-semibold">
					Temporary password
					<input
						type="password"
						bind:value={currentPassword}
						autocomplete="current-password"
						required
						class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal"
					/>
				</label>
				<label class="grid gap-1.5 text-sm font-semibold">
					New password
					<input
						id="new-password"
						type="password"
						bind:value={newPassword}
						autocomplete="new-password"
						minlength={MIN_PASSWORD_LENGTH}
						maxlength={MAX_PASSWORD_LENGTH}
						aria-describedby="new-password-help"
						required
						class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal"
					/>
					<span id="new-password-help" class="text-xs font-normal text-text-muted">
						{PASSWORD_LENGTH_HINT}
					</span>
				</label>
				<label class="grid gap-1.5 text-sm font-semibold">
					Confirm new password
					<input
						type="password"
						bind:value={confirmPassword}
						autocomplete="new-password"
						minlength={MIN_PASSWORD_LENGTH}
						maxlength={MAX_PASSWORD_LENGTH}
						required
						class="min-h-11 rounded-lg border border-border-input bg-bg px-3 font-normal"
					/>
				</label>
				<button
					class="min-h-11 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60"
					disabled={busy}
				>
					{busy ? 'Updating password…' : 'Update password and continue'}
				</button>
			</form>
			<button
				class="mt-4 w-full rounded-lg border border-border px-4 py-2 text-sm font-semibold"
				disabled={busy}
				onclick={() => void authFetch('/logout', { method: 'POST' }).finally(() => location.replace('/login'))}
			>
				Sign out
			</button>
		{/if}
	</section>
</main>
