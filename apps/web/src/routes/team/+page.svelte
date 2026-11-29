<script lang="ts">
	import { onMount } from 'svelte';
	import WorkspaceSidebar from '../../lib/components/WorkspaceSidebar.svelte';
	import InvitationSection from '../../lib/components/team/InvitationSection.svelte';
	import MemberCreateSection from '../../lib/components/team/MemberCreateSection.svelte';
	import MemberSection from '../../lib/components/team/MemberSection.svelte';
	import { authFetch, companyFetch, currentSessionResponse, problemDetail } from '../../lib/auth-api';
	import {
		isAdminCompanyPage,
		isCompanyMember,
		isInvitationPage,
		isMemberPage,
		type AdminCompany,
		type CompanyInvitation,
		type CompanyMember
	} from '../../lib/company-api';

	interface TeamSession {
		userId: string;
		fullName: string;
		email: string;
		platformRole?: string;
		memberships: { companyId: string; name: string; role: string }[];
	}

	const roles = [
		{ value: 'manager', label: 'Manager' },
		{ value: 'accountant', label: 'Accountant' },
		{ value: 'warehouse', label: 'Warehouse' },
		{ value: 'agent', label: 'Agent' },
		{ value: 'viewer', label: 'Viewer' },
		{ value: 'owner', label: 'Owner' }
	];
	const memberPageSize = 30;

	let session = $state<TeamSession | null>(null);
	let checkingSession = $state(true);
	let sessionError = $state('');
	let selectedCompanyID = $state('');
	let adminCompanies = $state<AdminCompany[]>([]);
	let adminCompanyCursor = $state<string | null>(null);
	let adminCompanySearch = $state('');
	let adminCompaniesLoading = $state(false);
	let adminCompaniesError = $state('');
	let members = $state<CompanyMember[]>([]);
	let memberCursor = $state<string | null>(null);
	let memberStatus = $state('all');
	let memberRole = $state('');
	let memberSearch = $state('');
	let membersLoading = $state(false);
	let membersError = $state('');
	let memberNotice = $state('');
	let createMemberError = $state('');
	let createMemberNotice = $state('');
	let creatingMember = $state(false);
	let resettingMemberID = $state('');
	let draftRoles = $state<Record<string, string>>({});
	let draftStatuses = $state<Record<string, string>>({});
	let draftNames = $state<Record<string, string>>({});
	let savingMemberID = $state('');
	let invitations = $state<CompanyInvitation[]>([]);
	let invitationCursor = $state<string | null>(null);
	let invitationsLoading = $state(false);
	let invitationsError = $state('');
	let inviteEmail = $state('');
	let inviteRole = $state('agent');
	let inviting = $state(false);
	let resendingInvitationID = $state('');
	let inviteNotice = $state('');
	let revokingInvitationID = $state('');

	let ownerMemberships = $derived(
		session?.memberships.filter((membership) => membership.role === 'owner') ?? []
	);
	let isSuperAdmin = $derived(session?.platformRole === 'super_admin');
	let selectedCompanyName = $derived(
		isSuperAdmin
			? adminCompanies.find((company) => company.companyId === selectedCompanyID)?.name
			: ownerMemberships.find((membership) => membership.companyId === selectedCompanyID)?.name
	);

	onMount(() => {
		void loadSession();
	});

	async function loadSession() {
		sessionError = '';
		try {
			const response = await currentSessionResponse();
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) {
				sessionError = await problemDetail(response);
				return;
			}
			const result: unknown = await response.json();
			if (!isTeamSessionResponse(result)) {
				sessionError = 'Your account details could not be read. Try again.';
				return;
			}
			session = result.session;
			if (result.session.platformRole === 'super_admin') {
				await loadAdminCompanies(true);
			} else {
				selectedCompanyID =
					result.session.memberships.find((membership) => membership.role === 'owner')?.companyId ??
					'';
				if (selectedCompanyID) await loadCompanyData();
			}
		} catch {
			sessionError = 'Could not load team administration. Check your connection and try again.';
		} finally {
			checkingSession = false;
		}
	}

	async function loadAdminCompanies(reset: boolean) {
		if (adminCompaniesLoading) return;
		if (!reset && !adminCompanyCursor) return;
		adminCompaniesLoading = true;
		adminCompaniesError = '';
		try {
			const query = new URLSearchParams({ limit: String(memberPageSize) });
			if (adminCompanySearch.trim()) query.set('search', adminCompanySearch.trim());
			if (!reset && adminCompanyCursor) query.set('cursor', adminCompanyCursor);
			const response = await authFetch(`/system/companies?${query}`);
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			const result: unknown = await response.json();
			if (!isAdminCompanyPage(result)) {
				throw new Error('The company directory response was invalid.');
			}
			const currentCompanyIsListed = result.items.some(
				(company) => company.companyId === selectedCompanyID
			);
			adminCompanies = reset ? result.items : [...adminCompanies, ...result.items];
			adminCompanyCursor = result.page.nextCursor;
			if (reset && result.items.length === 0) {
				selectedCompanyID = '';
				members = [];
				invitations = [];
			} else if (reset && !currentCompanyIsListed) {
				await selectCompany(result.items[0].companyId);
			}
		} catch (error) {
			adminCompaniesError = errorMessage(error, 'The company directory could not be loaded.');
		} finally {
			adminCompaniesLoading = false;
		}
	}

	async function selectCompany(companyID: string) {
		selectedCompanyID = companyID;
		members = [];
		invitations = [];
		draftRoles = {};
		draftStatuses = {};
		draftNames = {};
		memberCursor = null;
		invitationCursor = null;
		memberNotice = '';
		createMemberError = '';
		createMemberNotice = '';
		inviteNotice = '';
		await loadCompanyData();
	}

	async function loadCompanyData() {
		await Promise.all([loadMembers(true), loadInvitations(true)]);
	}

	async function loadMembers(reset: boolean) {
		if (!selectedCompanyID || membersLoading) return;
		if (!reset && !memberCursor) return;
		membersLoading = true;
		membersError = '';
		if (reset) memberNotice = '';
		try {
			const query = new URLSearchParams({
				limit: String(memberPageSize),
				status: memberStatus
			});
			if (memberRole) query.set('role', memberRole);
			if (memberSearch.trim()) query.set('search', memberSearch.trim());
			if (!reset && memberCursor) query.set('cursor', memberCursor);
			const response = await companyFetch(
				`/companies/${encodeURIComponent(selectedCompanyID)}/members?${query}`
			);
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			const result: unknown = await response.json();
			if (!isMemberPage(result)) throw new Error('The member list response was invalid.');
			members = reset ? result.items : [...members, ...result.items];
			memberCursor = result.page.nextCursor;
		} catch (error) {
			membersError = errorMessage(error, 'The member list could not be loaded.');
		} finally {
			membersLoading = false;
		}
	}

	async function loadInvitations(reset: boolean) {
		if (!selectedCompanyID || invitationsLoading) return;
		if (!reset && !invitationCursor) return;
		invitationsLoading = true;
		invitationsError = '';
		try {
			const query = new URLSearchParams({ limit: String(memberPageSize) });
			if (!reset && invitationCursor) query.set('cursor', invitationCursor);
			const response = await companyFetch(
				`/companies/${encodeURIComponent(selectedCompanyID)}/invitations?${query}`
			);
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			const result: unknown = await response.json();
			if (!isInvitationPage(result)) throw new Error('The invitation list response was invalid.');
			invitations = reset ? result.items : [...invitations, ...result.items];
			invitationCursor = result.page.nextCursor;
		} catch (error) {
			invitationsError = errorMessage(error, 'Pending invitations could not be loaded.');
		} finally {
			invitationsLoading = false;
		}
	}

	async function saveMember(member: CompanyMember) {
		membersError = '';
		memberNotice = '';
		const role = draftRoles[member.userId] ?? member.role;
		const status = draftStatuses[member.userId] ?? member.status;
		const fullName = draftNames[member.userId] ?? member.fullName;
		const changes: { fullName?: string; role?: string; status?: string } = {};
		if (fullName.trim() !== member.fullName) changes.fullName = fullName.trim();
		if (role !== member.role) changes.role = role;
		if (status !== member.status) changes.status = status;
		if (Object.keys(changes).length === 0) return;

		savingMemberID = member.userId;
		try {
			const response = await companyFetch(
				`/companies/${encodeURIComponent(selectedCompanyID)}/members/${encodeURIComponent(member.userId)}`,
				{ method: 'PATCH', body: JSON.stringify(changes) }
			);
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			const result: unknown = await response.json();
			if (!isCompanyMember(result)) throw new Error('The updated member response was invalid.');
			if (
				result.userId === session?.userId &&
				(result.role !== 'owner' || result.status !== 'active')
			) {
				location.assign('/dashboard');
				return;
			}
			members = members.map((item) => (item.userId === result.userId ? result : item));
			delete draftRoles[member.userId];
			delete draftStatuses[member.userId];
			delete draftNames[member.userId];
			memberNotice = `${result.fullName}'s company access was updated.`;
		} catch (error) {
			membersError = errorMessage(error, 'The member could not be updated.');
		} finally {
			savingMemberID = '';
		}
	}

	async function createMember(input: {
		fullName: string;
		email: string;
		role: string;
		password: string;
		passwordChangeRequired: boolean;
	}): Promise<boolean> {
		createMemberError = '';
		createMemberNotice = '';
		creatingMember = true;
		try {
			const response = await companyFetch(
				`/companies/${encodeURIComponent(selectedCompanyID)}/members`,
				{ method: 'POST', body: JSON.stringify(input) }
			);
			if (response.status === 401) {
				location.replace('/login');
				return false;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			const result: unknown = await response.json();
			if (!isCompanyMember(result)) throw new Error('The created member response was invalid.');
			createMemberNotice = `${result.fullName} was added to the company team.`;
			await loadMembers(true);
			return true;
		} catch (error) {
			createMemberError = errorMessage(error, 'The member could not be created.');
			return false;
		} finally {
			creatingMember = false;
		}
	}

	async function resetMemberPassword(
		member: CompanyMember,
		password: string,
		passwordChangeRequired: boolean
	): Promise<boolean> {
		membersError = '';
		memberNotice = '';
		resettingMemberID = member.userId;
		try {
			const response = await companyFetch(
				`/companies/${encodeURIComponent(selectedCompanyID)}/members/${encodeURIComponent(member.userId)}/password`,
				{
					method: 'PUT',
					body: JSON.stringify({ password, passwordChangeRequired })
				}
			);
			if (response.status === 401) {
				location.replace('/login');
				return false;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			members = members.map((item) =>
				item.userId === member.userId ? { ...item, passwordChangeRequired } : item
			);
			memberNotice = `${member.fullName}'s password was reset. Active sessions were signed out.`;
			return true;
		} catch (error) {
			membersError = errorMessage(error, 'The member password could not be reset.');
			return false;
		} finally {
			resettingMemberID = '';
		}
	}

	async function createInvitation(replacement?: CompanyInvitation) {
		if (!replacement && inviting) return;
		if (replacement && resendingInvitationID) return;
		invitationsError = '';
		inviteNotice = '';
		if (replacement) resendingInvitationID = replacement.id;
		else inviting = true;
		try {
			const body: { email: string; role: string; replacesInvitationId?: string } = {
				email: replacement?.email ?? inviteEmail.trim(),
				role: replacement?.role ?? inviteRole
			};
			if (replacement) body.replacesInvitationId = replacement.id;
			const response = await companyFetch(
				`/companies/${encodeURIComponent(selectedCompanyID)}/invitations`,
				{
					method: 'POST',
					body: JSON.stringify(body)
				}
			);
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			const result: unknown = await response.json();
			if (!isCreatedInvitation(result)) throw new Error('The invitation response was invalid.');
			if (!replacement) inviteEmail = '';
			inviteNotice = replacement
				? `A fresh invitation was created for ${result.email}. The previous link is no longer valid.`
				: `The invitation was created for ${result.email}. Check its email status below.`;
			invitationCursor = null;
			await loadInvitations(true);
		} catch (error) {
			invitationsError = errorMessage(error, 'The invitation could not be sent.');
		} finally {
			inviting = false;
			resendingInvitationID = '';
		}
	}

	async function resendInvitation(invitation: CompanyInvitation) {
		if (!confirm(`Send a fresh invitation to ${invitation.email}? The current invitation link will stop working.`)) {
			return;
		}
		await createInvitation(invitation);
	}

	async function revokeInvitation(invitation: CompanyInvitation) {
		if (!confirm(`Revoke the invitation for ${invitation.email}?`)) return;
		invitationsError = '';
		inviteNotice = '';
		revokingInvitationID = invitation.id;
		try {
			const response = await companyFetch(
				`/companies/${encodeURIComponent(selectedCompanyID)}/invitations/${encodeURIComponent(invitation.id)}`,
				{ method: 'DELETE' }
			);
			if (response.status === 401) {
				location.replace('/login');
				return;
			}
			if (!response.ok) throw new Error(await problemDetail(response));
			invitations = invitations.filter((item) => item.id !== invitation.id);
			inviteNotice = `The invitation for ${invitation.email} was revoked.`;
		} catch (error) {
			invitationsError = errorMessage(error, 'The invitation could not be revoked.');
		} finally {
			revokingInvitationID = '';
		}
	}

	function isTeamSessionResponse(value: unknown): value is { session: TeamSession } {
		if (!isRecord(value) || !isRecord(value.session)) return false;
		const candidate = value.session;
		return (
			typeof candidate.userId === 'string' &&
			typeof candidate.fullName === 'string' &&
			typeof candidate.email === 'string' &&
			(candidate.platformRole === undefined || typeof candidate.platformRole === 'string') &&
			Array.isArray(candidate.memberships) &&
			candidate.memberships.every(
				(membership) =>
					isRecord(membership) &&
					typeof membership.companyId === 'string' &&
					typeof membership.name === 'string' &&
					typeof membership.role === 'string'
			)
		);
	}

	function isRecord(value: unknown): value is Record<string, unknown> {
		return typeof value === 'object' && value !== null;
	}

	function isCreatedInvitation(
		value: unknown
	): value is { id: string; email: string; role: string } {
		return (
			isRecord(value) &&
			typeof value.id === 'string' &&
			typeof value.email === 'string' &&
			typeof value.role === 'string'
		);
	}

	function errorMessage(error: unknown, fallback: string): string {
		return error instanceof Error ? error.message : fallback;
	}
</script>

<svelte:head>
	<title>Team administration | Sweet Life</title>
	<meta name="robots" content="noindex,nofollow" />
</svelte:head>

{#if checkingSession}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<p class="text-sm text-text-muted" role="status">Checking your secure session…</p>
	</main>
{:else if sessionError}
	<main class="grid min-h-screen place-items-center bg-bg px-5 font-sans text-text">
		<section class="max-w-md rounded-xl border border-border bg-surface p-6 text-center">
			<h1 class="mb-2 text-xl font-bold">Team administration unavailable</h1>
			<p class="mb-5 text-sm text-text-muted" role="alert">{sessionError}</p>
			<button
				class="rounded-lg bg-primary px-4 py-2 font-semibold text-on-primary"
				onclick={() => void loadSession()}>Try again</button
			>
		</section>
	</main>
{:else if session}
	<div class="min-h-screen bg-bg font-sans text-text md:grid md:grid-cols-[17rem_minmax(0,1fr)]">
		<WorkspaceSidebar {session} active="team" />
		<main class="min-w-0">
			<header class="flex h-16 items-center justify-between border-b border-border bg-surface px-10 max-md:h-14 max-md:px-4">
				<div class="flex items-center gap-3 text-xs text-text-muted">
					<a href="/dashboard" class="font-semibold text-primary hover:underline">Workspace</a>
					<span aria-hidden="true">/</span>
					<strong class="font-semibold text-text">Team administration</strong>
				</div>
				<a href="/dashboard" class="text-sm font-semibold text-primary underline underline-offset-4">
					Back to overview
				</a>
			</header>
			<div class="mx-auto max-w-7xl px-5 py-8 max-sm:px-4">
				<section class="mb-7 flex flex-wrap items-end justify-between gap-4">
					<div>
						<p class="mb-1 text-xs font-bold tracking-widest text-sl-leaf-deep">
							{isSuperAdmin ? 'SYSTEM ADMINISTRATION' : 'COMPANY ACCESS'}
						</p>
						<h1 class="mb-1 text-3xl font-bold tracking-tight max-sm:text-2xl">Manage your team</h1>
						<p class="mb-0 max-w-2xl text-sm text-text-muted">
							{isSuperAdmin
								? 'Manage memberships across companies. Super Admin status does not grant access to company business data.'
								: 'Invite staff, set company roles, and control access to this workspace.'}
						</p>
					</div>
					{#if isSuperAdmin}
						<form
							class="flex flex-wrap items-end gap-2"
							onsubmit={(event) => {
								event.preventDefault();
								void loadAdminCompanies(true);
							}}
						>
							<label class="grid gap-1 text-xs font-semibold text-text-muted">
								Search companies
								<input
									class="min-h-10 min-w-48 rounded-lg border border-border-input bg-surface px-3 text-sm text-text"
									bind:value={adminCompanySearch}
									maxlength="100"
									placeholder="Company name"
								/>
							</label>
							<label class="grid gap-1 text-xs font-semibold text-text-muted">
								Company
								<select
									class="min-h-10 min-w-56 rounded-lg border border-border-input bg-surface px-3 text-sm text-text"
									value={selectedCompanyID}
									disabled={adminCompaniesLoading || membersLoading || invitationsLoading}
									onchange={(event) => void selectCompany(event.currentTarget.value)}
								>
									{#each adminCompanies as company (company.companyId)}
										<option value={company.companyId}>{company.name}</option>
									{/each}
								</select>
							</label>
							<button
								class="min-h-10 rounded-lg border border-border-input bg-surface px-3 text-sm font-semibold"
								type="submit"
								disabled={adminCompaniesLoading}
							>
								Search
							</button>
						</form>
					{:else if ownerMemberships.length > 1}
						<label class="grid gap-1 text-xs font-semibold text-text-muted">
							Company
							<select
								class="min-h-10 min-w-56 rounded-lg border border-border-input bg-surface px-3 text-sm text-text"
								value={selectedCompanyID}
								disabled={membersLoading || invitationsLoading}
								onchange={(event) => void selectCompany(event.currentTarget.value)}
							>
								{#each ownerMemberships as company}
									<option value={company.companyId}>{company.name}</option>
								{/each}
							</select>
						</label>
					{:else if selectedCompanyName}
						<span class="rounded-full border border-border bg-surface px-3 py-2 text-sm font-semibold">
							{selectedCompanyName} · Owner
						</span>
					{/if}
				</section>

				{#if isSuperAdmin && adminCompaniesError}
					<section class="mb-5 rounded-xl border border-danger/30 bg-danger-bg p-4 text-sm text-danger" role="alert">
						{adminCompaniesError}
					</section>
				{/if}
				{#if isSuperAdmin && adminCompanyCursor}
					<div class="mb-5">
						<button
							class="rounded-lg border border-border-input bg-surface px-3 py-2 text-sm font-semibold"
							disabled={adminCompaniesLoading}
							onclick={() => void loadAdminCompanies(false)}
						>
							{adminCompaniesLoading ? 'Loading companies…' : 'Load more companies'}
						</button>
					</div>
				{/if}
				{#if ownerMemberships.length === 0 && !isSuperAdmin}
					<section class="rounded-xl border border-warning/40 bg-warning-bg p-5">
						<h2 class="mb-1 text-base font-bold">Owner access is required</h2>
						<p class="mb-0 text-sm text-warning">
							Only an active company owner can manage members and invitations. Contact a company owner
							if you need access.
						</p>
					</section>
				{:else if selectedCompanyID}
					<div class="grid gap-6">
						<MemberCreateSection
							{roles}
							creating={creatingMember}
							error={createMemberError}
							notice={createMemberNotice}
							onCreate={createMember}
						/>
						<MemberSection
							{members}
							{memberCursor}
							{memberStatus}
							{memberRole}
							{memberSearch}
							{membersLoading}
							{membersError}
							{memberNotice}
							{draftRoles}
							{draftStatuses}
							{draftNames}
							{savingMemberID}
							{resettingMemberID}
							currentUserID={session?.userId ?? ''}
							{roles}
							onStatusChange={(value) => (memberStatus = value)}
							onRoleFilterChange={(value) => (memberRole = value)}
							onSearchChange={(value) => (memberSearch = value)}
							onApplyFilters={() => void loadMembers(true)}
							onNameChange={(userID, value) => (draftNames[userID] = value)}
							onRoleChange={(userID, value) => (draftRoles[userID] = value)}
							onMemberStatusChange={(userID, value) => (draftStatuses[userID] = value)}
							onSaveMember={(member) => void saveMember(member)}
							onResetPassword={resetMemberPassword}
							onLoadMore={() => void loadMembers(false)}
						/>
						<InvitationSection
							{invitations}
							{invitationCursor}
							{invitationsLoading}
							{invitationsError}
							{inviteEmail}
							{inviteRole}
							{inviting}
							{inviteNotice}
							{revokingInvitationID}
							{resendingInvitationID}
							{roles}
							onEmailChange={(value) => (inviteEmail = value)}
							onRoleChange={(value) => (inviteRole = value)}
							onCreateInvitation={() => void createInvitation()}
							onRevokeInvitation={(invitation) => void revokeInvitation(invitation)}
							onResendInvitation={(invitation) => void resendInvitation(invitation)}
							onLoadMore={() => void loadInvitations(false)}
						/>
					</div>
				{:else if isSuperAdmin && !adminCompaniesLoading}
					<section class="rounded-xl border border-border bg-surface p-5">
						<h2 class="mb-1 text-base font-bold">No active companies found</h2>
						<p class="mb-0 text-sm text-text-muted">
							Change the company search or create a company before managing its team.
						</p>
					</section>
				{/if}
			</div>
		</main>
	</div>
{/if}
