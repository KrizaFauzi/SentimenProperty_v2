<script lang="ts">
	import { onMount } from 'svelte';
	import { applyTheme, currentTheme, type Theme } from '#lib/theme.js';
	import Icon from './Icon.svelte';

	let theme = $state<Theme>('light');
	onMount(() => (theme = currentTheme()));

	function toggle() {
		theme = theme === 'dark' ? 'light' : 'dark';
		applyTheme(theme);
	}
</script>

<button
	type="button"
	onclick={toggle}
	aria-label={theme === 'dark' ? 'Ganti ke tema terang' : 'Ganti ke tema gelap'}
	class="inline-flex size-10 items-center justify-center rounded-full bg-surface text-ink shadow-neumorph transition-colors hover:bg-bg dark:bg-bg dark:hover:bg-surface"
>
	<Icon name={theme === 'dark' ? 'sun' : 'moon'} />
</button>
