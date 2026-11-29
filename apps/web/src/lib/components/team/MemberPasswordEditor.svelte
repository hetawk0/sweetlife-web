<script lang="ts">
	import type { CompanyMember } from '../../company-api';
	import {
		MAX_PASSWORD_LENGTH,
		MIN_PASSWORD_LENGTH,
		PASSWORD_LENGTH_HINT,
		getPasswordLengthError
	} from '../../password-policy';

	interface Props {
		member: CompanyMember;
		currentUserID: string;
		resetting: boolean;
		onReset: (member: CompanyMember, password: string, passwordChangeRequired: boolean) => Promise<boolean>;
	}

	let { member, currentUserID, resetting, onReset }: Props = $props();
	let password = $state('');
	let confirmation = $state('');
	let passwordChangeRequired = $state(true);
	let error = $state('');

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		const validationError = getPasswordLengthError(password);
		if (validationError) {
			error = validationError;
			return;
		}
		if (password !== confirmation) {
			error = 'The password and confirmation do not match.';
			return;
		}
		if (await onReset(member, password, passwordChangeRequired)) {
			password = '';
			confirmation = '';
			passwordChangeRequired = true;
		} else {
			error = 'The password could not be reset. Review the error above and try again.';
		}
	}
</script>

{#if member.userId !== currentUserID}
	<details class="mt-2 text-left">
		<summary class="cursor-pointer text-xs font-semibold text-primary">Reset password</summary>
		<form class="mt-2 grid min-w-64 gap-2" onsubmit={submit}>
			<label class="grid gap-1 text-xs font-semibold">
				New password
				<input
					bind:value={password}
					type="password"
					minlength={MIN_PASSWORD_LENGTH}
					maxlength={MAX_PASSWORD_LENGTH}
					autocomplete="new-password"
					aria-describedby="member-password-help"
					required
					class="min-h-9 rounded-md border border-border-input bg-surface px-2 text-xs font-normal"
					disabled={resetting}
				/>
				<span id="member-password-help" class="text-[11px] font-normal text-text-muted">
					{PASSWORD_LENGTH_HINT}
				</span>
			</label>
			<label class="grid gap-1 text-xs font-semibold">
				Confirm password
				<input
					bind:value={confirmation}
					type="password"
					minlength={MIN_PASSWORD_LENGTH}
					maxlength={MAX_PASSWORD_LENGTH}
					autocomplete="new-password"
					required
					class="min-h-9 rounded-md border border-border-input bg-surface px-2 text-xs font-normal"
					disabled={resetting}
				/>
			</label>
			<label class="flex items-start gap-2 text-xs">
				<input bind:checked={passwordChangeRequired} type="checkbox" class="mt-0.5 accent-primary" disabled={resetting} />
				<span>Require change at next sign-in</span>
			</label>
			{#if error}
				<p class="m-0 text-xs text-danger" role="alert">{error}</p>
			{/if}
			<button
				class="min-h-9 rounded-md border border-border px-3 text-xs font-semibold hover:bg-surface-tint disabled:opacity-50"
				disabled={resetting}
			>
				{resetting ? 'Resetting…' : 'Set password'}
			</button>
		</form>
	</details>
{/if}
