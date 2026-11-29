<script lang="ts">
	import { onMount } from 'svelte';
	import logoUrl from '../../../../../packages/ui-tokens/assets/logo/SweetLife.webp';
	import { authFetch, problemDetail } from '../../lib/auth-api';

	let verifying = $state(true);
	let verified = $state(false);
	let error = $state('');

	onMount(() => {
		void verifyEmail();
	});

	async function verifyEmail() {
		const token = new URLSearchParams(location.hash.slice(1)).get('token');
		if (!token) {
			error = 'This email verification link is missing its token.';
			verifying = false;
			return;
		}
		history.replaceState(history.state, '', location.pathname + location.search);
		try {
			const response = await authFetch('/email-verifications/verify', {
				method: 'POST',
				body: JSON.stringify({ token })
			});
			if (!response.ok) {
				error = await problemDetail(response);
				return;
			}
			verified = true;
		} catch {
			error = 'The email address could not be verified. Check your connection and try again.';
		} finally {
			verifying = false;
		}
	}
</script>

<svelte:head>
	<title>Verify email | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

<main class="grid min-h-screen place-items-center bg-bg px-5 py-10 font-sans text-text">
	<section class="w-full max-w-md rounded-2xl border border-border bg-surface p-6 text-center shadow-sm sm:p-8">
		<a href="/" aria-label="Sweet Life home" class="mx-auto mb-6 block h-16 w-44">
			<img src={logoUrl} alt="Sweet Life Group of Company" class="h-full w-full object-contain" />
		</a>
		{#if verifying}
			<h1 class="mb-2 text-2xl font-bold">Verifying your email</h1>
			<p class="text-sm text-text-muted" role="status">Please wait while we confirm this address…</p>
		{:else if verified}
			<h1 class="mb-2 text-2xl font-bold">Email address verified</h1>
			<p class="mb-6 text-sm leading-6 text-text-muted">
				You can now use this address for account security and Super Admin email sign-in backup.
			</p>
			<a href="/settings" class="inline-flex min-h-11 items-center rounded-lg bg-primary px-5 font-semibold text-on-primary">
				Return to account settings
			</a>
		{:else}
			<h1 class="mb-2 text-2xl font-bold">Email verification failed</h1>
			<p class="mb-6 text-sm leading-6 text-danger" role="alert">{error}</p>
			<a href="/settings" class="font-semibold text-primary underline underline-offset-4">
				Return to account settings
			</a>
		{/if}
	</section>
</main>
