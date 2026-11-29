<script lang="ts">
	import type { CompanyInvitation } from '../../company-api';

	interface RoleOption {
		value: string;
		label: string;
	}

	interface Props {
		invitations: CompanyInvitation[];
		invitationCursor: string | null;
		invitationsLoading: boolean;
		invitationsError: string;
		inviteEmail: string;
		inviteRole: string;
		inviting: boolean;
		inviteNotice: string;
		revokingInvitationID: string;
		resendingInvitationID: string;
		roles: RoleOption[];
		onEmailChange: (value: string) => void;
		onRoleChange: (value: string) => void;
		onCreateInvitation: () => void;
		onRevokeInvitation: (invitation: CompanyInvitation) => void;
		onResendInvitation: (invitation: CompanyInvitation) => void;
		onLoadMore: () => void;
	}

	let {
		invitations,
		invitationCursor,
		invitationsLoading,
		invitationsError,
		inviteEmail,
		inviteRole,
		inviting,
		inviteNotice,
		revokingInvitationID,
		resendingInvitationID,
		roles,
		onEmailChange,
		onRoleChange,
		onCreateInvitation,
		onRevokeInvitation,
		onResendInvitation,
		onLoadMore
	}: Props = $props();

	function emailStatusLabel(status: CompanyInvitation['emailDeliveryStatus']): string {
		switch (status) {
			case 'accepted':
				return 'Accepted by email provider — inbox delivery is not confirmed';
			case 'failed':
				return 'Delivery failed after retries; send a fresh invitation';
			case 'missing':
				return 'Email was not queued; send a fresh invitation';
			case 'retrying':
				return 'Delivery needs another attempt';
			case 'sending':
				return 'Sending';
			default:
				return 'Queued for delivery';
		}
	}
</script>

<section class="grid gap-5 lg:grid-cols-[minmax(18rem,0.75fr)_minmax(0,1.25fr)]">
	<div class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
		<h2 class="mb-1 text-lg font-bold">Invite a team member</h2>
		<p class="mb-5 text-sm text-text-muted">They will receive a secure invitation link by email.</p>
		<form
			class="grid gap-4"
			onsubmit={(event) => {
				event.preventDefault();
				onCreateInvitation();
			}}
		>
			<label class="grid gap-1.5 text-sm font-semibold">
				Email address
				<input
					value={inviteEmail}
					type="email"
					required
					maxlength="320"
					autocomplete="email"
					class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
					disabled={inviting}
					oninput={(event) => onEmailChange(event.currentTarget.value)}
				/>
			</label>
			<label class="grid gap-1.5 text-sm font-semibold">
				Company role
				<select
					value={inviteRole}
					class="min-h-11 rounded-lg border border-border-input bg-surface px-3 font-normal"
					disabled={inviting}
					onchange={(event) => onRoleChange(event.currentTarget.value)}
				>
					{#each roles.filter((role) => role.value !== 'owner') as role}
						<option value={role.value}>{role.label}</option>
					{/each}
				</select>
			</label>
			<button
				class="min-h-11 rounded-lg bg-primary px-4 font-semibold text-on-primary disabled:opacity-60"
				disabled={inviting}
			>
				{inviting ? 'Creating invitation…' : 'Send invitation'}
			</button>
		</form>
	</div>

	<div class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
		<div class="mb-4 flex items-start justify-between gap-3">
			<div>
				<h2 class="mb-1 text-lg font-bold">Pending invitations</h2>
				<p class="mb-0 text-sm text-text-muted">
					Invitations expire after seven days. Provider acceptance does not confirm inbox delivery.
				</p>
			</div>
			<span class="rounded-full bg-surface-tint px-3 py-1 text-xs font-semibold">
				{invitations.length}{invitationCursor ? '+' : ''}
			</span>
		</div>
		{#if invitationsError}
			<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
				{invitationsError}
			</p>
		{/if}
		{#if inviteNotice}
			<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
				{inviteNotice}
			</p>
		{/if}
		{#if invitationsLoading && invitations.length === 0}
			<p class="py-8 text-center text-sm text-text-muted" role="status">Loading invitations…</p>
		{:else if invitations.length === 0}
			<p class="rounded-lg bg-surface-tint px-4 py-8 text-center text-sm text-text-muted">
				There are no pending invitations.
			</p>
		{:else}
			<ul class="m-0 divide-y divide-border p-0">
				{#each invitations as invitation (invitation.id)}
					<li class="flex flex-wrap items-center justify-between gap-3 py-3">
						<div class="min-w-0">
							<strong class="block break-all text-sm">{invitation.email}</strong>
							<span class="text-xs capitalize text-text-muted">
								{invitation.role} · expires {new Date(invitation.expiresAt).toLocaleDateString()}
							</span>
							<span class="mt-1 block text-xs {invitation.emailDeliveryStatus === 'accepted' ? 'text-success' : invitation.emailDeliveryStatus === 'failed' || invitation.emailDeliveryStatus === 'missing' ? 'text-danger' : 'text-text-muted'}">
								Email: {emailStatusLabel(invitation.emailDeliveryStatus)}
							</span>
						</div>
						<div class="flex flex-wrap gap-2">
							<button
								class="min-h-9 rounded-md border border-border px-3 text-xs font-semibold text-primary hover:bg-surface-tint disabled:opacity-50"
								disabled={resendingInvitationID !== '' || inviting || invitationsLoading}
								onclick={() => onResendInvitation(invitation)}
							>
								{resendingInvitationID === invitation.id ? 'Sending…' : 'Resend invite'}
							</button>
							<button
								class="min-h-9 rounded-md border border-danger/30 px-3 text-xs font-semibold text-danger hover:bg-danger-bg disabled:opacity-50"
								disabled={revokingInvitationID !== '' || resendingInvitationID !== '' || inviting || invitationsLoading}
								onclick={() => onRevokeInvitation(invitation)}
							>
								{revokingInvitationID === invitation.id ? 'Revoking…' : 'Revoke'}
							</button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
		{#if invitationCursor}
			<div class="mt-4 text-center">
				<button
					class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold hover:bg-surface-tint disabled:opacity-60"
					disabled={invitationsLoading}
					onclick={onLoadMore}
				>
					{invitationsLoading ? 'Loading…' : 'Load more invitations'}
				</button>
			</div>
		{/if}
	</div>
</section>
