<script lang="ts">
	import { onMount } from 'svelte';
	import type { Account } from '../../accounting-api';

	interface Props {
		account: Account;
		onClose: () => void;
		onEdit: (account: Account) => void;
	}

	let { account, onClose, onEdit }: Props = $props();
	let dialog: HTMLDialogElement;

	onMount(() => {
		dialog.showModal();
		return () => {
			if (dialog.open) dialog.close();
		};
	});

	function editAccount() {
		onEdit(account);
	}
</script>

<dialog
	bind:this={dialog}
	aria-modal="true"
	aria-labelledby="account-details-title"
	onclose={onClose}
	class="fixed inset-0 z-50 m-auto grid max-h-[calc(100vh-2rem)] w-[calc(100%-2rem)] max-w-lg overflow-y-auto rounded-xl border border-border bg-surface p-6 shadow-xl backdrop:bg-black/50 max-sm:p-4"
>
	<div class="mb-5 flex items-start justify-between gap-3">
		<div>
			<p class="mb-1 text-xs font-semibold uppercase tracking-wide text-text-muted">
				Account {account.code}
			</p>
			<h2 id="account-details-title" class="mb-1 text-xl font-bold">{account.name}</h2>
			<p class="mb-0 text-sm capitalize text-text-muted">
				{account.type.replace('_', ' ')} · {account.isActive ? 'Active' : 'Inactive'}
				{account.isSystem ? ' · System account' : ''}
			</p>
		</div>
		<button
			type="button"
			onclick={onClose}
			aria-label="Close account details"
			class="rounded-md px-2 py-1 text-lg text-text-muted hover:bg-surface-tint"
		>
			×
		</button>
	</div>

	<dl class="grid gap-3 sm:grid-cols-2">
		<div class="rounded-lg border border-border p-3">
			<dt class="text-xs font-semibold text-text-muted">Normal balance</dt>
			<dd class="mb-0 mt-1 capitalize text-sm">{account.normalBalance}</dd>
		</div>
		<div class="rounded-lg border border-border p-3">
			<dt class="text-xs font-semibold text-text-muted">Parent account</dt>
			<dd class="mb-0 mt-1 text-sm">
				{account.parentAccountId
					? `${account.parentAccountCode} · ${account.parentAccountName}`
					: 'No parent account'}
			</dd>
		</div>
		<div class="rounded-lg border border-border p-3">
			<dt class="text-xs font-semibold text-text-muted">Status</dt>
			<dd class="mb-0 mt-1 text-sm">{account.isActive ? 'Active' : 'Inactive'}</dd>
		</div>
		<div class="rounded-lg border border-border p-3">
			<dt class="text-xs font-semibold text-text-muted">System account</dt>
			<dd class="mb-0 mt-1 text-sm">{account.isSystem ? 'Yes' : 'No'}</dd>
		</div>
	</dl>

	<div class="mt-6 flex justify-end gap-2">
		<button
			type="button"
			onclick={onClose}
			class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary"
		>
			Close
		</button>
		<button
			type="button"
			onclick={editAccount}
			class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary"
		>
			Edit account
		</button>
	</div>
</dialog>
