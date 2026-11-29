<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import {
		createContact,
		updateContact,
		type Contact,
		type ContactInput,
		type ContactType
	} from '../../contacts-api';

	interface Props {
		companyId: string;
		type: ContactType;
		baseCurrency: 'USD' | 'LRD';
		contact: Contact | null;
		onClose: () => void;
		onSaved: (contact: Contact, created: boolean) => Promise<void>;
	}

	let { companyId, type, baseCurrency, contact, onClose, onSaved }: Props = $props();
	const initialContact = untrack(() => contact);
	let dialog: HTMLDialogElement;
	let name = $state(initialContact?.name ?? '');
	let phone = $state(initialContact?.phone ?? '');
	let email = $state(initialContact?.email ?? '');
	let address = $state(initialContact?.address ?? '');
	let creditLimit = $state(formatInputMoney(initialContact?.creditLimitMinor ?? 0));
	let paymentTermsDays = $state(String(initialContact?.paymentTermsDays ?? 0));
	let notes = $state(initialContact?.notes ?? '');
	let isActive = $state(initialContact?.isActive ?? true);
	let saving = $state(false);
	let error = $state('');
	let pendingPayload = '';
	let pendingIdempotencyKey = '';

	onMount(() => {
		dialog.showModal();
		return () => {
			if (dialog.open) dialog.close();
		};
	});

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving) return;
		error = '';
		const limitMinor = type === 'customer' ? parseMoney(creditLimit) : 0;
		const terms = Number(paymentTermsDays);
		if (
			(type === 'customer' && limitMinor === null) ||
			!Number.isInteger(terms) ||
			terms < 0 ||
			terms > 3650
		) {
			error = 'Enter a valid credit limit and payment term (0–3650 days).';
			return;
		}
		const input: ContactInput = {
			name,
			phone,
			email,
			address,
			creditLimitMinor: limitMinor ?? 0,
			paymentTermsDays: terms,
			notes
		};
		const body = JSON.stringify(contact ? { ...input, isActive } : input);
		if (body !== pendingPayload) {
			pendingPayload = body;
			pendingIdempotencyKey = crypto.randomUUID();
		}
		saving = true;
		try {
			const saved = contact
				? await updateContact(
						companyId,
						type,
						contact.id,
						{ ...input, isActive },
						pendingIdempotencyKey
					)
				: await createContact(companyId, type, input, pendingIdempotencyKey);
			await onSaved(saved, !contact);
			pendingPayload = '';
			pendingIdempotencyKey = '';
		} catch (cause) {
			error =
				cause instanceof Error
					? cause.message
					: `The ${type} could not be saved. Check your connection and try again.`;
		} finally {
			saving = false;
		}
	}

	function parseMoney(value: string): number | null {
		const normalized = value.trim();
		if (!/^\d{1,13}(\.\d{1,2})?$/.test(normalized)) return null;
		const [whole, fraction = ''] = normalized.split('.');
		const minor = Number(whole) * 100 + Number(fraction.padEnd(2, '0'));
		return Number.isSafeInteger(minor) && minor <= 9_000_000_000_000_000 ? minor : null;
	}

	function formatInputMoney(value: number): string {
		return (value / 100).toFixed(2);
	}
</script>

<dialog
	bind:this={dialog}
	aria-modal="true"
	aria-labelledby="contact-editor-title"
	onclose={onClose}
	class="fixed inset-0 z-50 m-auto grid max-h-[calc(100vh-2rem)] w-[calc(100%-2rem)] max-w-2xl overflow-y-auto rounded-xl border border-border bg-surface p-6 shadow-xl backdrop:bg-black/50 max-sm:p-4"
>
	<div class="mb-5 flex items-start justify-between gap-3">
		<div>
			<h2 id="contact-editor-title" class="mb-1 text-xl font-bold">
				{contact ? `Edit ${type}` : `Add ${type}`}
			</h2>
			<p class="mb-0 text-sm text-text-muted">
				Customer credit limits use the company base currency ({baseCurrency}).
			</p>
		</div>
		<button
			type="button"
			onclick={onClose}
			aria-label={`Close ${type} editor`}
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

	<form class="grid gap-4" onsubmit={save}>
		<div class="grid gap-4 sm:grid-cols-2">
			<label class="grid gap-1 text-xs font-semibold" for="contact-name">
				Name
				<input id="contact-name" bind:value={name} required maxlength="160" autocomplete="organization" class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="contact-phone">
				Phone
				<input id="contact-phone" bind:value={phone} maxlength="40" autocomplete="tel" class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
			</label>
		</div>
		<div class="grid gap-4 sm:grid-cols-2">
			<label class="grid gap-1 text-xs font-semibold" for="contact-email">
				Email
				<input id="contact-email" bind:value={email} type="email" maxlength="254" autocomplete="email" class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
			</label>
			<label class="grid gap-1 text-xs font-semibold" for="contact-terms">
				Payment terms (days)
				<input id="contact-terms" bind:value={paymentTermsDays} type="number" min="0" max="3650" step="1" required class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
			</label>
		</div>
		{#if type === 'customer'}
			<label class="grid gap-1 text-xs font-semibold" for="contact-credit-limit">
				Credit limit ({baseCurrency})
				<input id="contact-credit-limit" bind:value={creditLimit} inputmode="decimal" required class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal" />
			</label>
		{/if}
		<label class="grid gap-1 text-xs font-semibold" for="contact-address">
			Address
			<textarea id="contact-address" bind:value={address} maxlength="500" rows="2" class="rounded-lg border border-border-input bg-bg px-3 py-2 text-sm font-normal"></textarea>
		</label>
		<label class="grid gap-1 text-xs font-semibold" for="contact-notes">
			Notes
			<textarea id="contact-notes" bind:value={notes} maxlength="2000" rows="3" class="rounded-lg border border-border-input bg-bg px-3 py-2 text-sm font-normal"></textarea>
		</label>
		{#if contact}
			<label class="flex min-h-10 items-center gap-2 text-sm">
				<input bind:checked={isActive} type="checkbox" class="size-4 accent-primary" />
				Active contact
			</label>
		{/if}
		<div class="mt-2 flex justify-end gap-2">
			<button type="button" disabled={saving} onclick={onClose} class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold text-primary disabled:opacity-50">Cancel</button>
			<button type="submit" disabled={saving} class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50">
				{saving ? 'Saving…' : 'Save contact'}
			</button>
		</div>
	</form>
</dialog>
