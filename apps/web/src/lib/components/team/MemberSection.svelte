<script lang="ts">
	import type { CompanyMember } from '../../company-api';
	import MemberPasswordEditor from './MemberPasswordEditor.svelte';

	interface RoleOption {
		value: string;
		label: string;
	}

	interface Props {
		members: CompanyMember[];
		memberCursor: string | null;
		memberStatus: string;
		memberRole: string;
		memberSearch: string;
		membersLoading: boolean;
		membersError: string;
		memberNotice: string;
		draftRoles: Record<string, string>;
		draftStatuses: Record<string, string>;
		savingMemberID: string;
		resettingMemberID: string;
		currentUserID: string;
		roles: RoleOption[];
		draftNames: Record<string, string>;
		onStatusChange: (value: string) => void;
		onRoleFilterChange: (value: string) => void;
		onSearchChange: (value: string) => void;
		onApplyFilters: () => void;
		onNameChange: (userID: string, value: string) => void;
		onRoleChange: (userID: string, value: string) => void;
		onMemberStatusChange: (userID: string, value: string) => void;
		onSaveMember: (member: CompanyMember) => void;
		onResetPassword: (
			member: CompanyMember,
			password: string,
			passwordChangeRequired: boolean
		) => Promise<boolean>;
		onLoadMore: () => void;
	}

	let {
		members,
		memberCursor,
		memberStatus,
		memberRole,
		memberSearch,
		membersLoading,
		membersError,
		memberNotice,
		draftRoles,
		draftStatuses,
		savingMemberID,
		resettingMemberID,
		currentUserID,
		roles,
		draftNames,
		onStatusChange,
		onRoleFilterChange,
		onSearchChange,
		onApplyFilters,
		onNameChange,
		onRoleChange,
		onMemberStatusChange,
		onSaveMember,
		onResetPassword,
		onLoadMore
	}: Props = $props();
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4">
	<div class="mb-5 flex flex-wrap items-start justify-between gap-3">
		<div>
			<h2 class="mb-1 text-lg font-bold">Members</h2>
			<p class="mb-0 text-sm text-text-muted">
				Company roles control access. They never grant platform Super Admin privileges.
			</p>
		</div>
		<span class="rounded-full bg-surface-tint px-3 py-1 text-xs font-semibold">
			{members.length}{memberCursor ? '+' : ''} shown
		</span>
	</div>

	<form
		class="mb-4 flex flex-wrap items-end gap-3"
		onsubmit={(event) => {
			event.preventDefault();
			onApplyFilters();
		}}
	>
		<label class="grid gap-1 text-xs font-semibold text-text-muted">
			Status
			<select
				class="min-h-10 rounded-lg border border-border-input bg-surface px-3 text-sm text-text"
				value={memberStatus}
				disabled={membersLoading}
				onchange={(event) => onStatusChange(event.currentTarget.value)}
			>
				<option value="all">All members</option>
				<option value="active">Active</option>
				<option value="deactivated">Deactivated</option>
			</select>
		</label>
		<label class="grid gap-1 text-xs font-semibold text-text-muted">
			Role
			<select
				class="min-h-10 rounded-lg border border-border-input bg-surface px-3 text-sm text-text"
				value={memberRole}
				disabled={membersLoading}
				onchange={(event) => onRoleFilterChange(event.currentTarget.value)}
			>
				<option value="">All roles</option>
				{#each roles as role}
					<option value={role.value}>{role.label}</option>
				{/each}
			</select>
		</label>
		<label class="grid min-w-56 flex-1 gap-1 text-xs font-semibold text-text-muted">
			Search
			<input
				value={memberSearch}
				maxlength="100"
				placeholder="Name or email"
				class="min-h-10 rounded-lg border border-border-input bg-surface px-3 text-sm text-text"
				disabled={membersLoading}
				oninput={(event) => onSearchChange(event.currentTarget.value)}
			/>
		</label>
		<button
			class="min-h-10 rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-60"
			disabled={membersLoading}
		>
			{membersLoading ? 'Loading…' : 'Apply filters'}
		</button>
	</form>

	{#if membersError}
		<p class="mb-4 rounded-lg border border-danger/30 bg-danger-bg p-3 text-sm text-danger" role="alert">
			{membersError}
		</p>
	{/if}
	{#if memberNotice}
		<p class="mb-4 rounded-lg border border-success/30 bg-success-bg p-3 text-sm text-success" role="status">
			{memberNotice}
		</p>
	{/if}

	{#if membersLoading && members.length === 0}
		<p class="py-8 text-center text-sm text-text-muted" role="status">Loading members…</p>
	{:else if members.length === 0}
		<p class="rounded-lg bg-surface-tint px-4 py-8 text-center text-sm text-text-muted">
			No members match these filters.
		</p>
	{:else}
		<div class="overflow-x-auto">
			<table class="w-full min-w-[54rem] border-collapse text-left text-sm">
				<thead class="border-b border-border text-xs text-text-muted">
					<tr>
						<th class="px-3 py-3 font-semibold">Member</th>
						<th class="px-3 py-3 font-semibold">Role</th>
						<th class="px-3 py-3 font-semibold">Status</th>
						<th class="px-3 py-3 font-semibold">Joined</th>
						<th class="px-3 py-3 text-right font-semibold">Actions</th>
					</tr>
				</thead>
				<tbody>
					{#each members as member (member.userId)}
						<tr class="border-b border-border last:border-0">
							<td class="px-3 py-3">
								<input
									value={draftNames[member.userId] ?? member.fullName}
									maxlength="160"
									aria-label={`Name for ${member.fullName}`}
									class="mb-1 min-h-9 w-full rounded-md border border-border-input bg-surface px-2 text-sm font-semibold"
									disabled={savingMemberID !== '' || membersLoading}
									oninput={(event) => onNameChange(member.userId, event.currentTarget.value)}
								/>
								<span class="text-xs text-text-muted">{member.email || 'No email address'}</span>
								{#if member.passwordChangeRequired}
									<span class="mt-1 block text-xs font-semibold text-warning">Password change required</span>
								{/if}
							</td>
							<td class="px-3 py-3">
								<select
									class="min-h-9 rounded-md border border-border-input bg-surface px-2 text-sm"
									value={draftRoles[member.userId] ?? member.role}
									aria-label={`Role for ${member.fullName}`}
									disabled={savingMemberID !== '' || membersLoading}
									onchange={(event) => onRoleChange(member.userId, event.currentTarget.value)}
								>
									{#each roles as role}
										<option value={role.value}>{role.label}</option>
									{/each}
								</select>
							</td>
							<td class="px-3 py-3">
								<select
									class="min-h-9 rounded-md border border-border-input bg-surface px-2 text-sm"
									value={draftStatuses[member.userId] ?? member.status}
									aria-label={`Status for ${member.fullName}`}
									disabled={savingMemberID !== '' || membersLoading}
									onchange={(event) => onMemberStatusChange(member.userId, event.currentTarget.value)}
								>
									<option value="active">Active</option>
									<option value="deactivated">Deactivated</option>
								</select>
							</td>
							<td class="px-3 py-3 text-xs text-text-muted">
								{new Date(member.joinedAt).toLocaleDateString()}
							</td>
							<td class="px-3 py-3 text-right align-top">
								<div class="grid justify-items-end">
									<button
										class="min-h-9 rounded-md border border-border px-3 text-xs font-semibold hover:bg-surface-tint disabled:opacity-50"
										disabled={savingMemberID !== '' || membersLoading}
										onclick={() => onSaveMember(member)}
									>
										{savingMemberID === member.userId ? 'Saving…' : 'Save'}
									</button>
									<MemberPasswordEditor
										{member}
										{currentUserID}
										resetting={resettingMemberID === member.userId}
										onReset={onResetPassword}
									/>
								</div>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}

	{#if memberCursor}
		<div class="mt-4 text-center">
			<button
				class="min-h-10 rounded-lg border border-border px-4 text-sm font-semibold hover:bg-surface-tint disabled:opacity-60"
				disabled={membersLoading}
				onclick={onLoadMore}
			>
				{membersLoading ? 'Loading…' : 'Load more members'}
			</button>
		</div>
	{/if}
</section>
