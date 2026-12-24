/**
 * Brings a detail pane into view after the reader picks something from a list.
 *
 * Below `lg` the list and the pane share one scrolling page, so the pane can sit
 * under the fold; from `lg` up both panes are on screen and scrolling would only
 * move the page for no reason.
 */
export function revealPane(node: HTMLElement | null | undefined, breakpoint = 1023) {
	if (!node || typeof window === 'undefined') return;
	if (!window.matchMedia(`(max-width: ${breakpoint}px)`).matches) return;
	node.scrollIntoView({
		block: 'start',
		behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'
	});
}

/**
 * Follows transcript growth from late layout (images, video, diagrams) while
 * ignoring shrink, so collapsing a tall user bubble never triggers the
 * auto-scroll to bottom. Returns a cleanup function for `$effect`.
 */
export function observeTranscriptGrowth(
	node: HTMLElement | null,
	shouldFollow: () => boolean,
	onGrow: () => void
): () => void {
	if (!node || typeof ResizeObserver === 'undefined') return () => {};
	let lastHeight = node.scrollHeight;
	const observer = new ResizeObserver(() => {
		const height = node.scrollHeight;
		const grew = height > lastHeight;
		lastHeight = height;
		if (grew && shouldFollow()) onGrow();
	});
	observer.observe(node);
	return () => observer.disconnect();
}
