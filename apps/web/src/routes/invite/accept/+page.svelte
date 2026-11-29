<script lang="ts">
	import { onMount } from 'svelte';
	import logoUrl from '../../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';
	import { authFetch, problemDetail } from '../../../lib/auth-api';
	import {
		MAX_PASSWORD_LENGTH,
		MIN_PASSWORD_LENGTH,
		PASSWORD_LENGTH_HINT,
		getPasswordLengthError
	} from '../../../lib/password-policy';

	let token = $state('');
	let fullName = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	onMount(() => {
		token =
			new URLSearchParams(location.search).get('token') ??
			sessionStorage.getItem('sl_invitation_token') ??
			'';
		if (token) sessionStorage.setItem('sl_invitation_token', token);
		if (token) history.replaceState(null, '', '/invite/accept');
	});

	async function accept(event: SubmitEvent) {
		event.preventDefault();
		const validationError = getPasswordLengthError(password);
		if (validationError) {
			error = validationError;
			return;
		}
		busy = true;
		error = '';
		try {
			const response = await authFetch('/invitations/accept', {
				method: 'POST',
				body: JSON.stringify({ token, fullName, password })
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			sessionStorage.removeItem('sl_invitation_token');
			location.assign('/login?invitationAccepted=1');
		} catch {
			error = 'The invitation could not be accepted. Check your connection and try again.';
		} finally {
			busy = false;
		}
	}

	async function acceptWithGoogle() {
		busy = true;
		error = '';
		try {
			const response = await authFetch('/google', {
				method: 'POST',
				body: JSON.stringify({ invitationToken: token })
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
</script>

<svelte:head>
	<title>Accept invitation | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

<main class="grid min-h-screen place-items-center bg-bg px-5 py-10 font-sans text-text">
	<section class="w-full max-w-md rounded-2xl border border-border bg-surface p-7 shadow-sm sm:p-9">
		<a href="/login" class="mb-7 grid h-16 w-44 place-items-center rounded-lg bg-white p-2">
			<img src={logoUrl} alt="Sweet Life Group of Company" class="h-full w-full object-contain" />
		</a>
		<p class="mb-2 text-xs font-bold tracking-[0.14em] text-sl-leaf-deep">TEAM ACCESS</p>
		<h1 class="mb-2 text-2xl font-bold">Accept your invitation</h1>
		<p class="mb-6 text-sm leading-6 text-text-muted">
			Create your account to join the company workspace.
		</p>
		{#if !token}
			<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
				This invitation link is missing or invalid. Ask your company owner to send a new one.
			</p>
		{/if}
		{#if error}
			<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">{error}</p>
		{/if}
		<form class="grid gap-4" onsubmit={accept}>
			<label class="grid gap-1.5 text-sm font-semibold" for="full-name">
				Full name
				<input id="full-name" bind:value={fullName} autocomplete="name" maxlength="160" required class="min-h-12 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-focus-ring focus:ring-2 focus:ring-focus-ring/20" />
			</label>
			<label class="grid gap-1.5 text-sm font-semibold" for="new-password">
				Password
				<input id="new-password" type="password" bind:value={password} minlength={MIN_PASSWORD_LENGTH} maxlength={MAX_PASSWORD_LENGTH} autocomplete="new-password" aria-describedby="new-password-help" required class="min-h-12 rounded-lg border border-border-input bg-bg px-3 font-normal outline-none focus:border-focus-ring focus:ring-2 focus:ring-focus-ring/20" />
				<span id="new-password-help" class="text-xs font-normal text-text-muted">{PASSWORD_LENGTH_HINT}</span>
			</label>
			<button disabled={busy || !token} class="min-h-12 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60">
				{busy ? 'Creating account…' : 'Accept invitation'}
			</button>
		</form>
		<div class="my-5 flex items-center gap-3 text-xs text-text-muted">
			<span class="h-px flex-1 bg-border"></span><span>or</span><span class="h-px flex-1 bg-border"></span>
		</div>
		<button
			type="button"
			disabled={busy || !token}
			onclick={() => void acceptWithGoogle()}
			class="flex min-h-12 items-center justify-center rounded-lg border border-border bg-surface px-4 text-sm font-semibold hover:bg-surface-tint"
		>
			Accept with Google
		</button>
		<p class="mt-6 text-center text-xs text-text-muted">
			Already have an account? <a class="font-semibold text-primary underline" href="/login">Sign in to accept</a>
		</p>
	</section>
</main>
