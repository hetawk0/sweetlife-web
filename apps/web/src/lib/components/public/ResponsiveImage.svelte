<script lang="ts">
	interface Props {
		name: string;
		alt: string;
		sizes: string;
		height: number;
		priority?: boolean;
		class?: string;
	}

	let { name, alt, sizes, height, priority = false, class: className = '' }: Props = $props();
</script>

<!-- 640 and 1280 px WebP copies live in static/images/web (see IMAGE_SOURCES.md). -->
<img
	src={`/images/web/${name}-1280.webp`}
	srcset={`/images/web/${name}-640.webp 640w, /images/web/${name}-1280.webp 1280w`}
	{sizes}
	{alt}
	width="1280"
	{height}
	loading={priority ? 'eager' : 'lazy'}
	fetchpriority={priority ? 'high' : 'auto'}
	decoding="async"
	class={className}
/>
