<script lang="ts">
	import { onMount } from 'svelte';
	import logoUrl from '../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';
	import { authFetch, problemDetail } from '../../lib/auth-api';
	import {
		MAX_PASSWORD_LENGTH,
		MIN_PASSWORD_LENGTH,
		PASSWORD_LENGTH_HINT,
		getPasswordLengthError
	} from '../../lib/password-policy';

	let token = $state('');
	let email = $state('');
	let password = $state('');
	let message = $state('');
	let error = $state('');
	let busy = $state(false);
	let resetComplete = $state(false);

	onMount(() => {
		const params = new URLSearchParams(location.search);
		token = params.get('token') ?? '';
		if (token) history.replaceState(null, '', '/reset-password');
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (token) {
			const validationError = getPasswordLengthError(password);
			if (validationError) {
				error = validationError;
				return;
			}
		}
		busy = true;
		error = '';
		message = '';
		try {
			const response = token
				? await authFetch('/password-resets/complete', {
						method: 'POST',
						body: JSON.stringify({ token, password })
					})
				: await authFetch('/password-resets', {
						method: 'POST',
						body: JSON.stringify({ email })
					});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			if (token) {
				message = 'Your password has been changed. Sign in with your new password.';
				token = '';
				password = '';
				resetComplete = true;
			} else {
				message = 'If an active account matches that email, reset instructions will be sent. Check your inbox and spam folder.';
			}
		} catch {
			error = 'The request could not be completed. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head>
	<title>{resetComplete ? 'Password updated' : token ? 'Choose a new password' : 'Reset password'} | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

<main class="grid min-h-screen place-items-center bg-bg px-5 py-10 font-sans text-text">
	<section class="w-full max-w-md rounded-2xl border border-border bg-surface p-7 shadow-sm sm:p-9">
		<a href="/login" class="mb-10 grid h-16 w-44 place-items-center rounded-lg bg-white p-2">
			<img src={logoUrl} alt="Sweet Life Group of Company" class="h-full w-full object-contain" />
		</a>
		<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">ACCOUNT ACCESS</p>
		<h1 class="mb-2 text-2xl font-bold">
			{resetComplete ? 'Password updated' : token ? 'Choose a new password' : 'Reset your password'}
		</h1>
		<p class="mb-6 text-sm leading-6 text-text-muted">
			{resetComplete
				? 'Your password has been updated. You can now sign in with your new password.'
				: token
				? PASSWORD_LENGTH_HINT
				: 'Enter your account email. If it matches an active account, we will send a reset link.'}
		</p>
		{#if error}
			<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">{error}</p>
		{/if}
		{#if message}
			<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">{message}</p>
		{/if}
		{#if !resetComplete}
			<form class="grid gap-4" onsubmit={submit}>
				{#if token}
					<label class="grid gap-1.5 text-sm font-semibold" for="new-password">
						New password
						<input id="new-password" type="password" bind:value={password} minlength={MIN_PASSWORD_LENGTH} maxlength={MAX_PASSWORD_LENGTH} autocomplete="new-password" aria-describedby="new-password-help" required class="min-h-12 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-focus-ring focus:ring-2 focus:ring-focus-ring/20" />
						<span id="new-password-help" class="text-xs font-normal text-text-muted">{PASSWORD_LENGTH_HINT}</span>
					</label>
				{:else}
					<label class="grid gap-1.5 text-sm font-semibold" for="email">
						Account email
						<input id="email" type="email" bind:value={email} autocomplete="email" maxlength="320" required class="min-h-12 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-focus-ring focus:ring-2 focus:ring-focus-ring/20" />
					</label>
				{/if}
				<button disabled={busy} class="min-h-12 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60">
					{busy ? 'Please wait…' : token ? 'Change password' : 'Send reset link'}
				</button>
			</form>
		{/if}
		<a href="/login" class="mt-6 block text-center text-sm font-semibold text-primary underline">Back to sign in</a>
	</section>
</main>
