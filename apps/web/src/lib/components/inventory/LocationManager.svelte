<script lang="ts">
	import type { InventoryLocation } from '../../inventory-api';

	interface Props {
		locations: InventoryLocation[];
		selectedLocationId: string;
		hasMore: boolean;
		loading: boolean;
		saving: boolean;
		canCreate: boolean;
		onSelect: (id: string) => void;
		onCreate: (name: string) => Promise<void>;
		onLoadMore: () => void;
	}

	let {
		locations,
		selectedLocationId,
		hasMore,
		loading,
		saving,
		canCreate,
		onSelect,
		onCreate,
		onLoadMore
	}: Props = $props();
	let name = $state('');
	let error = $state('');

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		error = '';
		try {
			await onCreate(name.trim());
			name = '';
		} catch (cause) {
			error = cause instanceof Error ? cause.message : 'The location could not be saved.';
		}
	}
</script>

<section class="rounded-xl border border-border bg-surface p-5 shadow-sm max-sm:p-4" aria-labelledby="location-title">
	<div class="mb-4">
		<h2 id="location-title" class="mb-1 text-lg font-bold">Warehouse locations</h2>
		<p class="mb-0 text-sm text-text-muted">
			Production approvals add finished stock to the selected location.
		</p>
	</div>

	<div class="grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_auto]">
		<label class="grid gap-1 text-xs font-semibold" for="inventory-location">
			Selected location
			<select
				id="inventory-location"
				value={selectedLocationId}
				disabled={loading || locations.length === 0}
				onchange={(event) => onSelect(event.currentTarget.value)}
				class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
			>
				{#if locations.length === 0}
					<option value="">No active location</option>
				{:else}
					{#each locations as location (location.id)}
						<option value={location.id}>{location.name}</option>
					{/each}
				{/if}
			</select>
		</label>
		{#if hasMore}
			<button
				type="button"
				disabled={loading}
				onclick={onLoadMore}
				class="min-h-10 self-end rounded-lg border border-border px-3 text-sm font-semibold text-primary disabled:opacity-50"
			>
				Load more locations
			</button>
		{/if}
	</div>

	{#if canCreate}
		<form class="mt-4 grid gap-2 sm:grid-cols-[minmax(12rem,1fr)_auto]" onsubmit={submit}>
			<label class="grid gap-1 text-xs font-semibold" for="new-inventory-location">
				Add a location
				<input
					id="new-inventory-location"
					bind:value={name}
					required
					minlength="1"
					maxlength="120"
					autocomplete="off"
					placeholder="For example, Main warehouse"
					class="min-h-10 rounded-lg border border-border-input bg-bg px-3 text-sm font-normal"
				/>
			</label>
			<button
				type="submit"
				disabled={saving || loading}
				class="min-h-10 self-end rounded-lg bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-50"
			>
				{saving ? 'Saving…' : 'Add location'}
			</button>
		</form>
	{/if}
	{#if error}
		<p class="mt-3 mb-0 text-sm text-danger" role="alert">{error}</p>
	{/if}
</section>
