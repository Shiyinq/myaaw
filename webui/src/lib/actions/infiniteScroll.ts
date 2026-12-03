export interface InfiniteScrollOptions extends IntersectionObserverInit {
	onIntersect?: () => void;
	/** When true and `root` is omitted, binds the observer to the nearest vertically scrollable ancestor. */
	useScrollParent?: boolean;
}

function findScrollParent(el: HTMLElement): HTMLElement | null {
	let cur = el.parentElement;
	while (cur) {
		const style = getComputedStyle(cur);
		if (/(auto|scroll|overlay)/.test(style.overflowY)) {
			return cur;
		}
		cur = cur.parentElement;
	}
	return null;
}

/**
 * Action to handle infinite scrolling using IntersectionObserver
 * @param node - The HTML element to observe
 * @param options - IntersectionObserver options + optional callback
 */
export function infiniteScroll(
	node: HTMLElement,
	options: InfiniteScrollOptions = { rootMargin: '200px' }
) {
	let currentOptions = options;
	let observer: IntersectionObserver | null = null;
	let activeRoot: Element | Document | null | undefined;
	let activeRootMargin: string | undefined;
	let activeThreshold: number | number[] | undefined;

	const handleIntersect = (entries: IntersectionObserverEntry[]) => {
		if (entries[0]?.isIntersecting) {
			currentOptions.onIntersect?.();
			node.dispatchEvent(new CustomEvent('intersect'));
		}
	};

	const resolveRoot = (opts: InfiniteScrollOptions): Element | Document | null | undefined => {
		if (opts.root !== undefined) return opts.root;
		if (opts.useScrollParent) return findScrollParent(node);
		return null;
	};

	const bindObserver = () => {
		if (observer) {
			observer.disconnect();
			observer = null;
		}
		activeRoot = resolveRoot(currentOptions);
		activeRootMargin = currentOptions.rootMargin ?? '200px';
		activeThreshold = currentOptions.threshold;
		observer = new IntersectionObserver(handleIntersect, {
			root: activeRoot,
			rootMargin: activeRootMargin,
			threshold: activeThreshold
		});
		observer.observe(node);
	};

	bindObserver();

	return {
		update(nextOptions: InfiniteScrollOptions) {
			currentOptions = nextOptions;
			const nextRoot = resolveRoot(nextOptions);
			const nextMargin = nextOptions.rootMargin ?? '200px';
			const nextThreshold = nextOptions.threshold;
			if (
				nextRoot !== activeRoot ||
				nextMargin !== activeRootMargin ||
				nextThreshold !== activeThreshold
			) {
				bindObserver();
			}
		},
		destroy() {
			if (observer) {
				observer.disconnect();
				observer = null;
			}
		}
	};
}
