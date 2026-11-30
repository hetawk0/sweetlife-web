<script lang="ts">
	import {
		MAX_PASSWORD_LENGTH,
		MIN_PASSWORD_LENGTH,
		PASSWORD_LENGTH_HINT,
		getPasswordLengthError
	} from '../../password-policy';

	interface RoleOption {
		value: string;
		label: string;
	}

	interface MemberCreateInput {
		fullName: string;
		email: string;
		role: string;
		password: string;
		passwordChangeRequired: boolean;
	}

	interface Props {
		roles: RoleOption[];
		creating: boolean;
		error: string;
		notice: string;
		onCreate: (input: MemberCreateInput) => Promise<boolean>;
	}

	let { roles, creating, error, notice, onCreate }: Props = $props();
	let fullName = $state('');
	let email = $state('');
	let role = $state('agent');
	let password = $state('');
	let confirmation = $state('');
	let passwordChangeRequired = $state(false);
	let validationError = $state('');

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		validationError = '';
		const passwordError = getPasswordLengthError(password);
		if (passwordError) {
			validationError = passwordError;
			return;
		}
		if (password !== confirmation) {
			validationError = 'The password and confirmation do not match.';
			return;
		}
		const created = await onCreate({
			fullName,
			email,
			role,
			password,
			passwordChangeRequired
		});
		if (created) {
			fullName = '';
			email = '';
			password = '';
			confirmation = '';
			role = 'agent';
			passwordChangeRequired = false;
		}
	}
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
	<h2 class="mb-1 text-lg font-bold">Create a team member</h2>
	<p class="mb-5 text-sm text-text-muted">
		Create an account directly with a company role and password. Existing accounts must accept an invitation instead.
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
	{#if validationError}
		<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
			{validationError}
		</p>
	{/if}
	<form class="grid gap-4 md:grid-cols-2" onsubmit={submit}>
		<label class="grid gap-1.5 text-sm font-semibold">
			Full name
			<input
				bind:value={fullName}
				maxlength="160"
				autocomplete="name"
				required
				class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
				disabled={creating}
			/>
		</label>
		<label class="grid gap-1.5 text-sm font-semibold">
			Email address
			<input
				bind:value={email}
				type="email"
				maxlength="320"
				autocomplete="email"
				required
				class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
				disabled={creating}
			/>
		</label>
		<label class="grid gap-1.5 text-sm font-semibold">
			Company role
			<select
				bind:value={role}
				class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
				disabled={creating}
			>
				{#each roles as option}
					<option value={option.value}>{option.label}</option>
				{/each}
			</select>
		</label>
		<label class="grid gap-1.5 text-sm font-semibold">
			Initial password
			<input
				bind:value={password}
				type="password"
				minlength={MIN_PASSWORD_LENGTH}
				maxlength={MAX_PASSWORD_LENGTH}
				autocomplete="new-password"
				aria-describedby="initial-password-help"
				required
				class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
				disabled={creating}
			/>
			<span id="initial-password-help" class="text-xs font-normal text-text-muted">
				{PASSWORD_LENGTH_HINT}
			</span>
		</label>
		<label class="grid gap-1.5 text-sm font-semibold md:col-span-2">
			Confirm initial password
			<input
				bind:value={confirmation}
				type="password"
				minlength={MIN_PASSWORD_LENGTH}
				maxlength={MAX_PASSWORD_LENGTH}
				autocomplete="new-password"
				required
				class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal md:max-w-md"
				disabled={creating}
			/>
		</label>
		<label class="flex items-start gap-3 text-sm md:col-span-2">
			<input
				bind:checked={passwordChangeRequired}
				type="checkbox"
				class="mt-1 accent-primary"
				disabled={creating}
			/>
			<span>
				<strong class="block">Require a password change at first sign-in (optional)</strong>
				<span class="text-xs text-text-muted">
					Leave this unchecked so the member can use this password or change it later. We recommend choosing a personal password, but it is not required.
				</span>
			</span>
		</label>
		<p class="m-0 text-xs text-warning md:col-span-2">
			Share the initial password through a secure channel. It is never emailed or shown again after creation.
		</p>
		<div class="md:col-span-2">
			<button
				class="min-h-11 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60"
				disabled={creating}
			>
				{creating ? 'Creating member…' : 'Create member'}
			</button>
		</div>
	</form>
</section>
