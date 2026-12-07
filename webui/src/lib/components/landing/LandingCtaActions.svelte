<script lang="ts">
	import DesktopDownloadButton from '$lib/components/landing/DesktopDownloadButton.svelte';
	import { Button } from '$lib/components/ui/button';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { motionButton } from '$lib/landing/motion';
	import { REPO_URL } from '$lib/landing/sections';

	interface Props {
		align?: 'left' | 'right';
	}

	let { align = 'left' }: Props = $props();

	const { t } = useTranslation();
</script>

<DesktopDownloadButton variant="primary" {align} />

<span class="inline-flex" use:motionButton={{ scale: 0.97, hoverScale: 1.02 }}>
	<Button
		href={REPO_URL}
		target="_blank"
		rel="noreferrer"
		variant="outline"
		size="lg"
		class="gap-2"
	>
		<svg viewBox="0 0 24 24" class="size-4 fill-current" aria-hidden="true">
			<path
				d="M12 .5a11.5 11.5 0 0 0-3.64 22.41c.58.1.79-.25.79-.55v-2.17c-3.2.7-3.88-1.36-3.88-1.36-.52-1.34-1.28-1.7-1.28-1.7-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.69 0-1.26.45-2.29 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11 11 0 0 1 5.79 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.12 3.05.74.8 1.18 1.83 1.18 3.09 0 4.42-2.69 5.39-5.26 5.68.41.36.78 1.06.78 2.14v3.17c0 .31.21.66.8.55A11.5 11.5 0 0 0 12 .5Z"
			/>
		</svg>
		{t('landing.hero.secondary')}
	</Button>
</span>
