<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import {
		accountTypes,
		createCompanyAccount,
		listCompanyAccounts,
		updateCompanyAccount,
		type Account,
		type AccountInput,
		type AccountType
	} from '../../accounting-api';

	interface Props {
		companyId: string;
		account: Account | null;
		onClose: () => void;
		onSaved: (account: Account, created: boolean) => Promise<void>;
	}

	let { companyId, account, onClose, onSaved }: Props = $props();
	const initialAccount = untrack(() => account);
	let dialog: HTMLDialogElement;
	let code = $state(initialAccount?.code ?? '');
	let name = $state(initialAccount?.name ?? '');
	let type = $state<AccountType>(initialAccount?.type ?? 'asset');
	let normalBalance = $state<'debit' | 'credit'>(initialAccount?.normalBalance ?? 'debit');
	let parentAccountId = $state(initialAccount?.parentAccountId ?? '');
	let isActive = $state(initialAccount?.isActive ?? true);
	let parentAccounts = $state<Account[]>([]);
	let loadingParents = $state(true);
	let parentError = $state('');
	let saving = $state(false);
	let error = $state('');
	let pendingPayload = '';
	let pendingIdempotencyKey = '';
	let eligibleParents = $derived(
		parentAccounts.filter(
			(parent) =>
				parent.type === type &&
				(parent.isActive || parent.id === account?.parentAccountId) &&
				parent.id !== account?.id &&
				(!account || !isAccountDescendant(parent.id, account.id, parentAccounts))
		)
	);

	onMount(() => {
		dialog.showModal();
		void loadParents();
		return () => {
			if (dialog.open) dialog.close();
		};
	});

	async function loadParents() {
		loadingParents = true;
		parentError = '';
		try {
			parentAccounts = await listCompanyAccounts(companyId);
		} catch (cause) {
			parentError =
				cause instanceof Error
					? cause.message
					: 'Could not load parent accounts. Check your connection and try again.';
		} finally {
			loadingParents = false;
		}
	}

	function changeType(value: string) {
		const selected = accountTypes.find((accountType) => accountType === value);
		if (!selected) return;
		type = selected;
		if (!eligibleParents.some((parent) => parent.id === parentAccountId)) {
			parentAccountId = '';
		}
	}

	async function saveAccount(event: SubmitEvent) {
		event.preventDefault();
		if (saving || loadingParents || parentError) return;
		error = '';
		const input: AccountInput = {
			code,
			name,
			type,
			normalBalance,
			parentAccountId
		};
		const payload = JSON.stringify(account ? { ...input, isActive } : input);
		if (payload !== pendingPayload) {
			pendingPayload = payload;
			pendingIdempotencyKey = crypto.randomUUID();
		}
		saving = true;
		try {
			const saved = account
				? await updateCompanyAccount(
						companyId,
						account.id,
						{ ...input, isActive },
						pendingIdempotencyKey
					)
				: await createCompanyAccount(companyId, input, pendingIdempotencyKey);
			await onSaved(saved, !account);
			pendingPayload = '';
			pendingIdempotencyKey = '';
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: 'The account could not be saved. Check your connection and try again.';
		} finally {
			saving = false;
		}
	}

	function isAccountDescendant(candidateId: string, ancestorId: string, accounts: Account[]): boolean {
		const byId = new Map(accounts.map((item) => [item.id, item]));
		const visited = new Set<string>();
		let current = byId.get(candidateId);
		while (current?.parentAccountId) {
			if (current.parentAccountId === ancestorId) return true;
			if (visited.has(current.id)) return true;
			visited.add(current.id);
			current = byId.get(current.parentAccountId);
		}
		return false;
	}
</script>

<dialog
	bind:this={dialog}
	aria-modal="true"
	aria-labelledby="account-editor-title"
	onclose={onClose}
	class="fixed inset-0 z-50 m-auto grid max-h-[calc(100vh-2rem)] w-[calc(100%-2rem)] max-w-xl overflow-y-auto rounded-xl border border-border bg-surface p-6 shadow-xl backdrop:bg-black/50 max-sm:p-4"
>
		<div class="mb-5 flex items-start justify-between gap-3">
			<div>
				<h2 id="account-editor-title" class="mb-1 text-xl font-bold">
					{account ? 'Edit account' : 'Create account'}
				</h2>
				<p class="mb-0 text-sm text-text-muted">
					{account
						? 'Update this chart entry or deactivate it without removing its ledger history.'
						: 'Add an account to the company chart. New accounts are active by default.'}
				</p>
			</div>
			<button
				type="button"
				onclick={onClose}
				aria-label="Close account editor"
				class="rounded-md px-2 py-1 text-lg text-text-muted hover:bg-surface-tint"
			>
				×
			</button>
		</div>

		{#if error}
			<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
				{error}
			</p>
		{/if}

		{#if parentError}
			<div class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
				<p class="mb-2">{parentError}</p>
				<button type="button" disabled={loadingParents} onclick={() => void loadParents()} class="font-semibold underline">
					{loadingParents ? 'Loading…' : 'Retry'}
				</button>
			</div>
		{/if}

		<form class="grid gap-4" onsubmit={saveAccount}>
			<div class="grid gap-4 sm:grid-cols-2">
				<label class="grid gap-1 text-xs font-semibold" for="account-code">
					Account code
					<input
						id="account-code"
						bind:value={code}
						required
						minlength="1"
						maxlength="20"
						pattern="[A-Za-z0-9.-]+"
						autocomplete="off"
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
					/>
				</label>
				<label class="grid gap-1 text-xs font-semibold" for="account-name">
					Account name
					<input
						id="account-name"
						bind:value={name}
						required
						maxlength="120"
						autocomplete="off"
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
					/>
				</label>
			</div>

			<div class="grid gap-4 sm:grid-cols-2">
				<label class="grid gap-1 text-xs font-semibold" for="account-editor-type">
					Account type
					<select
						id="account-editor-type"
						value={type}
						onchange={(event) => changeType(event.currentTarget.value)}
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
					>
						{#each accountTypes as accountType}
							<option value={accountType} class="capitalize">{accountType}</option>
						{/each}
					</select>
				</label>
				<label class="grid gap-1 text-xs font-semibold" for="account-normal-balance">
					Normal balance
					<select
						id="account-normal-balance"
						bind:value={normalBalance}
						class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
					>
						<option value="debit">Debit</option>
						<option value="credit">Credit</option>
					</select>
				</label>
			</div>

			<label class="grid gap-1 text-xs font-semibold" for="account-parent">
				Parent account (optional)
				<select
					id="account-parent"
					bind:value={parentAccountId}
					disabled={loadingParents || Boolean(parentError)}
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal disabled:opacity-60"
				>
					<option value="">No parent account</option>
					{#each eligibleParents as parent (parent.id)}
						<option value={parent.id}>{parent.code} · {parent.name}</option>
					{/each}
				</select>
				<span class="font-normal text-text-muted">
					Subaccounts must have the same type as their parent.
					{loadingParents ? 'Loading account list…' : ''}
				</span>
			</label>

			{#if account}
				<label class="flex items-start gap-3 rounded-lg border border-border p-3 text-sm">
					<input type="checkbox" bind:checked={isActive} class="mt-1 accent-primary" />
					<span>
						<strong class="block">Account is active</strong>
						<span class="text-xs text-text-muted">
							Inactive accounts remain available in posted transaction history.
						</span>
					</span>
				</label>
			{/if}

			<div class="mt-2 flex justify-end gap-2">
				<button
					type="button"
					onclick={onClose}
					class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary"
				>
					Cancel
				</button>
				<button
					type="submit"
					disabled={saving || loadingParents || Boolean(parentError)}
					class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
				>
					{saving ? 'Saving…' : account ? 'Save changes' : 'Create account'}
				</button>
			</div>
		</form>
</dialog>
