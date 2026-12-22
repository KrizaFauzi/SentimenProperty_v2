<script lang="ts">
	import { findByName } from '#lib/sentiment.js';
	import FeatureTools from './FeatureTools.svelte';
	import Hero from './Hero.svelte';
	import HowItWorks from './HowItWorks.svelte';
	import QuickSearch, { type Query } from './QuickSearch.svelte';
	import RegionPreview from './RegionPreview.svelte';
	import { regions } from './sample-data';
	import SiteFooter from './SiteFooter.svelte';
	import SiteHeader from './SiteHeader.svelte';

	let index = $state(0);
	let message = $state('');

	function search(q: Query) {
		const i = findByName(regions, q.daerah);
		if (i === -1) {
			const names = regions.map((r) => r.name);
			message = `Belum ada contoh untuk ${q.daerah}. Coba ${names.slice(0, -1).join(', ')}, atau ${names.at(-1)}.`;
			return;
		}
		message = '';
		index = i;
		document.getElementById('preview')?.scrollIntoView();
	}
</script>

<div class="relative overflow-x-clip">
	<SiteHeader />
	<main>
		<Hero />
		<QuickSearch onsearch={search} {message} />
		<RegionPreview bind:index />
		<FeatureTools />
		<HowItWorks />
	</main>
	<SiteFooter />
</div>
