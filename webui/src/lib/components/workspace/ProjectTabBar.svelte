<script lang="ts">
	import { flushSync, onDestroy } from 'svelte';
	import { browser } from '$app/environment';
	import {
		ChevronDown,
		Columns2,
		FileCode2,
		FileDiff,
		FileText,
		FolderGit2,
		GitCompare,
		Image as ImageIcon,
		ListX,
		MessageSquare,
		Music,
		Paperclip,
		SquareTerminal,
		Video,
		X
	} from 'lucide-svelte';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { isMacDesktopApp } from '$lib/constants/api';
	import { titlebarSlot } from '$lib/stores';
	import { macWindowControlsStyle } from '$lib/stores/preferences.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import type { ProjectWorkspaceTab } from '$lib/types';

	interface Props {
		tabs: ProjectWorkspaceTab[];
		terminalOpen: boolean;
		activeTabId: string;
		onSelectChat: () => void;
		onSelectTerminal: () => void;
		onCloseTerminal: () => void;
		onSelectTab: (id: string) => void;
		onCloseTab: (id: string) => void;
		onReorderTab?: (fromIndex: number, toIndex: number) => void;
		onCloseAllTabs?: () => void;
		onCloseOtherTabs?: (keepId: string) => void;
		splitMode?: boolean;
		onToggleSplit?: () => void;
	}

	let {
		tabs,
		terminalOpen,
		activeTabId,
		onSelectChat,
		onSelectTerminal,
		onCloseTerminal,
		onSelectTab,
		onCloseTab,
		onReorderTab,
		onCloseAllTabs,
		onCloseOtherTabs,
		splitMode = false,
		onToggleSplit
	}: Props = $props();

	const { t } = useTranslation();

	const WIDE_MEDIA_QUERY = '(min-width: 768px)';
	let wide = $state(
		browser && typeof window.matchMedia === 'function'
			? window.matchMedia(WIDE_MEDIA_QUERY).matches
			: false
	);
	const isMacDesktop = $derived(
		isMacDesktopApp() || (browser && document.documentElement.dataset.desktopMacos === '1')
	);
	const dockInTitlebar = $derived(
		isMacDesktop && wide && macWindowControlsStyle.value === 'titlebar'
	);
	const uid = $props.id();
	const titlebarSlotId = `project-tab-bar-${uid}`;

	$effect(() => {
		if (!browser || typeof window.matchMedia !== 'function') return;
		const query = window.matchMedia(WIDE_MEDIA_QUERY);
		const sync = () => {
			wide = query.matches;
		};
		sync();
		query.addEventListener('change', sync);
		return () => query.removeEventListener('change', sync);
	});

	$effect(() => {
		if (!dockInTitlebar) {
			titlebarSlot.clear(titlebarSlotId);
			return;
		}
		titlebarSlot.set({ id: titlebarSlotId, content: titlebarTabBar });
		return () => titlebarSlot.clear(titlebarSlotId);
	});

	let root = $state<HTMLElement | null>(null);
	let tabStrip = $state<HTMLElement | null>(null);
	let contextMenuEl = $state<HTMLElement | null>(null);
	let gutter = $state(12);
	let contextMenu = $state<{ tabId: string; x: number; y: number } | null>(null);
	let draggingTabId = $state('');
	let dragTranslateX = $state(0);

	const DRAG_THRESHOLD_PX = 4;
	const TOUCH_HOLD_MS = 260;
	const TOUCH_SLOP_PX = 8;
	const AUTOSCROLL_EDGE_PX = 36;
	const AUTOSCROLL_MAX_SPEED = 10;

	let suppressNextClick = false;
	let suppressClickTimer: ReturnType<typeof setTimeout> | null = null;
	let activeDragCleanup: (() => void) | null = null;

	const activeFileTabId = $derived(tabs.some((tab) => tab.id === activeTabId) ? activeTabId : '');
	const canReorder = $derived(Boolean(onReorderTab) && tabs.length > 1);

	function prefersReducedMotion(): boolean {
		return (
			typeof window !== 'undefined' &&
			typeof window.matchMedia === 'function' &&
			window.matchMedia('(prefers-reduced-motion: reduce)').matches
		);
	}

	function getTabEl(id: string): HTMLElement | null {
		if (!tabStrip) return null;
		return tabStrip.querySelector<HTMLElement>(`[data-tab-id="${CSS.escape(id)}"]`);
	}

	function armSuppressNextClick() {
		suppressNextClick = true;
		if (suppressClickTimer) clearTimeout(suppressClickTimer);
		suppressClickTimer = setTimeout(() => {
			suppressNextClick = false;
			suppressClickTimer = null;
		}, 0);
	}

	function consumeSuppressedClick(): boolean {
		if (!suppressNextClick) return false;
		suppressNextClick = false;
		if (suppressClickTimer) {
			clearTimeout(suppressClickTimer);
			suppressClickTimer = null;
		}
		return true;
	}

	function onTabPointerDown(event: PointerEvent, tabId: string) {
		if (!onReorderTab || tabs.length <= 1) return;
		if (event.button !== 0) return;
		const target = event.target as HTMLElement | null;
		if (target?.closest('[data-tab-close]')) return;
		const strip = tabStrip;
		if (!strip) return;
		const initialIndex = tabs.findIndex((item) => item.id === tabId);
		if (initialIndex < 0) return;

		activeDragCleanup?.();

		const pointerId = event.pointerId;
		const isTouch = event.pointerType === 'touch';
		const startClientX = event.clientX;
		const startClientY = event.clientY;

		let active = false;
		let cleaned = false;
		let grabOffsetX = 0;
		let draggedWidth = 0;
		let lastClientX = startClientX;
		let prevBodyCursor = '';
		let prevBodyUserSelect = '';
		let holdTimer: ReturnType<typeof setTimeout> | null = null;
		let scrollRaf: number | null = null;

		const stopAutoScroll = () => {
			if (scrollRaf !== null) {
				cancelAnimationFrame(scrollRaf);
				scrollRaf = null;
			}
		};

		const performSwap = (fromIdx: number, toIdx: number) => {
			const currentStrip = tabStrip;
			const beforeLefts = new Map<string, number>();
			if (currentStrip) {
				for (const item of tabs) {
					if (item.id === tabId) continue;
					const itemEl = getTabEl(item.id);
					if (itemEl) beforeLefts.set(item.id, itemEl.offsetLeft);
				}
			}
			flushSync(() => {
				onReorderTab?.(fromIdx, toIdx);
			});
			if (currentStrip && !prefersReducedMotion()) {
				for (const [id, oldLeft] of beforeLefts) {
					const itemEl = getTabEl(id);
					if (!itemEl) continue;
					const delta = oldLeft - itemEl.offsetLeft;
					if (delta !== 0 && typeof itemEl.animate === 'function') {
						itemEl.animate(
							[{ transform: `translateX(${delta}px)` }, { transform: 'translateX(0)' }],
							{ duration: 150, easing: 'cubic-bezier(0.2, 0, 0, 1)' }
						);
					}
				}
			}
		};

		const updatePosition = (clientX: number) => {
			const currentStrip = tabStrip;
			if (!currentStrip || !active) return;
			const currentIdx = tabs.findIndex((item) => item.id === tabId);
			if (currentIdx < 0) {
				finish(false);
				return;
			}
			const stripRect = currentStrip.getBoundingClientRect();
			const pointerContentX = clientX - stripRect.left + currentStrip.scrollLeft;
			const maxContentLeft = Math.max(0, currentStrip.scrollWidth - draggedWidth);
			const desiredContentLeft = Math.max(
				0,
				Math.min(maxContentLeft, pointerContentX - grabOffsetX)
			);

			let idx = currentIdx;
			let guard = 0;
			let swapped = true;
			while (swapped && guard < tabs.length) {
				swapped = false;
				guard += 1;
				if (idx > 0) {
					const prevTab = tabs[idx - 1];
					const prevEl = prevTab ? getTabEl(prevTab.id) : null;
					if (prevEl && desiredContentLeft < prevEl.offsetLeft + prevEl.offsetWidth / 2) {
						performSwap(idx, idx - 1);
						idx -= 1;
						swapped = true;
						continue;
					}
				}
				if (idx < tabs.length - 1) {
					const nextTab = tabs[idx + 1];
					const nextEl = nextTab ? getTabEl(nextTab.id) : null;
					if (
						nextEl &&
						desiredContentLeft + draggedWidth > nextEl.offsetLeft + nextEl.offsetWidth / 2
					) {
						performSwap(idx, idx + 1);
						idx += 1;
						swapped = true;
					}
				}
			}

			const updatedEl = getTabEl(tabId);
			dragTranslateX = updatedEl ? desiredContentLeft - updatedEl.offsetLeft : 0;

			// Auto-scroll the horizontal tab strip when dragging near its edges.
			const canScroll = currentStrip.scrollWidth > currentStrip.clientWidth;
			const nearLeft =
				canScroll && clientX < stripRect.left + AUTOSCROLL_EDGE_PX && currentStrip.scrollLeft > 0;
			const nearRight =
				canScroll &&
				clientX > stripRect.right - AUTOSCROLL_EDGE_PX &&
				currentStrip.scrollLeft < currentStrip.scrollWidth - currentStrip.clientWidth - 1;
			if (nearLeft || nearRight) {
				if (scrollRaf === null) {
					const step = () => {
						scrollRaf = null;
						const s = tabStrip;
						if (!s || !active) return;
						const r = s.getBoundingClientRect();
						let dx = 0;
						if (lastClientX < r.left + AUTOSCROLL_EDGE_PX && s.scrollLeft > 0) {
							const ratio = Math.min(
								1,
								(r.left + AUTOSCROLL_EDGE_PX - lastClientX) / AUTOSCROLL_EDGE_PX
							);
							dx = -Math.max(1, Math.round(ratio * AUTOSCROLL_MAX_SPEED));
						} else if (
							lastClientX > r.right - AUTOSCROLL_EDGE_PX &&
							s.scrollLeft < s.scrollWidth - s.clientWidth - 1
						) {
							const ratio = Math.min(
								1,
								(lastClientX - (r.right - AUTOSCROLL_EDGE_PX)) / AUTOSCROLL_EDGE_PX
							);
							dx = Math.max(1, Math.round(ratio * AUTOSCROLL_MAX_SPEED));
						}
						if (dx !== 0) {
							s.scrollLeft += dx;
							updatePosition(lastClientX);
							scrollRaf = requestAnimationFrame(step);
						}
					};
					scrollRaf = requestAnimationFrame(step);
				}
			} else {
				stopAutoScroll();
			}
		};

		const activate = (clientX: number) => {
			if (cleaned || active) return;
			const el = getTabEl(tabId);
			if (!el || tabs.length <= 1) {
				finish(false);
				return;
			}
			contextMenu = null;
			active = true;
			const rect = el.getBoundingClientRect();
			grabOffsetX = clientX - rect.left;
			draggedWidth = rect.width;
			draggingTabId = tabId;
			dragTranslateX = 0;
			lastClientX = clientX;
			prevBodyCursor = document.body.style.cursor;
			prevBodyUserSelect = document.body.style.userSelect;
			document.body.style.cursor = 'grabbing';
			document.body.style.userSelect = 'none';
			updatePosition(clientX);
		};

		const onPointerMove = (ev: PointerEvent) => {
			if (ev.pointerId !== pointerId) return;
			lastClientX = ev.clientX;
			if (!active) {
				const dx = ev.clientX - startClientX;
				const dy = ev.clientY - startClientY;
				if (isTouch) {
					if (Math.hypot(dx, dy) > TOUCH_SLOP_PX) {
						finish(false);
					}
					return;
				}
				if (Math.abs(dx) < DRAG_THRESHOLD_PX) return;
				activate(startClientX);
			}
			ev.preventDefault();
			updatePosition(ev.clientX);
		};

		const onTouchMove = (ev: TouchEvent) => {
			if (active) ev.preventDefault();
		};

		const onPointerUp = (ev: PointerEvent) => {
			if (ev.pointerId !== pointerId) return;
			finish(false);
		};

		const onPointerCancel = (ev: PointerEvent) => {
			if (ev.pointerId !== pointerId) return;
			finish(true);
		};

		const onKeyDown = (ev: KeyboardEvent) => {
			if (active && ev.key === 'Escape') {
				ev.preventDefault();
				finish(true);
			}
		};

		const finish = (cancelled: boolean) => {
			if (cleaned) return;
			cleaned = true;
			if (holdTimer) {
				clearTimeout(holdTimer);
				holdTimer = null;
			}
			stopAutoScroll();
			window.removeEventListener('pointermove', onPointerMove);
			window.removeEventListener('pointerup', onPointerUp);
			window.removeEventListener('pointercancel', onPointerCancel);
			window.removeEventListener('keydown', onKeyDown);
			window.removeEventListener('touchmove', onTouchMove);
			if (activeDragCleanup === cleanup) {
				activeDragCleanup = null;
			}

			if (!active) return;

			document.body.style.cursor = prevBodyCursor;
			document.body.style.userSelect = prevBodyUserSelect;

			if (cancelled) {
				const currentIdx = tabs.findIndex((item) => item.id === tabId);
				draggingTabId = '';
				dragTranslateX = 0;
				if (currentIdx >= 0 && currentIdx !== initialIndex) {
					onReorderTab?.(currentIdx, initialIndex);
				}
				armSuppressNextClick();
				return;
			}

			const settleFrom = dragTranslateX;
			const el = getTabEl(tabId);
			draggingTabId = '';
			dragTranslateX = 0;
			armSuppressNextClick();
			if (
				el &&
				Math.abs(settleFrom) > 1 &&
				!prefersReducedMotion() &&
				typeof el.animate === 'function'
			) {
				el.animate([{ transform: `translateX(${settleFrom}px)` }, { transform: 'translateX(0)' }], {
					duration: 130,
					easing: 'cubic-bezier(0.2, 0, 0, 1)'
				});
			}
		};

		const cleanup = () => finish(true);
		activeDragCleanup = cleanup;

		window.addEventListener('pointermove', onPointerMove);
		window.addEventListener('pointerup', onPointerUp);
		window.addEventListener('pointercancel', onPointerCancel);
		window.addEventListener('keydown', onKeyDown);
		if (isTouch) {
			window.addEventListener('touchmove', onTouchMove, { passive: false });
			holdTimer = setTimeout(() => {
				holdTimer = null;
				activate(lastClientX);
			}, TOUCH_HOLD_MS);
		}
	}

	function onTabKeyDown(event: KeyboardEvent, tabId: string) {
		if (!onReorderTab || tabs.length <= 1) return;
		if (!(event.shiftKey && (event.altKey || event.ctrlKey || event.metaKey))) return;
		if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
		const idx = tabs.findIndex((item) => item.id === tabId);
		if (idx < 0) return;
		const nextIdx = event.key === 'ArrowLeft' ? idx - 1 : idx + 1;
		if (nextIdx < 0 || nextIdx >= tabs.length) return;
		event.preventDefault();
		flushSync(() => {
			onReorderTab(idx, nextIdx);
		});
		getTabEl(tabId)?.focus();
	}

	onDestroy(() => {
		activeDragCleanup?.();
		if (suppressClickTimer) {
			clearTimeout(suppressClickTimer);
			suppressClickTimer = null;
		}
	});

	function attachmentIcon(kind: string) {
		switch (kind) {
			case 'image':
				return ImageIcon;
			case 'video':
				return Video;
			case 'audio':
				return Music;
			case 'pdf':
			case 'file':
				return FileText;
			case 'project':
				return FolderGit2;
			default:
				return Paperclip;
		}
	}

	function handleCloseAllTabs() {
		contextMenu = null;
		if (onCloseAllTabs) {
			onCloseAllTabs();
			return;
		}
		for (const tab of [...tabs]) {
			onCloseTab(tab.id);
		}
	}

	function handleCloseOtherTabs(keepId: string) {
		contextMenu = null;
		if (!keepId) return;
		if (onCloseOtherTabs) {
			onCloseOtherTabs(keepId);
			return;
		}
		for (const tab of [...tabs]) {
			if (tab.id !== keepId) onCloseTab(tab.id);
		}
	}

	function openContextMenu(event: MouseEvent, tabId: string) {
		event.preventDefault();
		const menuWidth = 176;
		const menuHeight = 112;
		const x = Math.max(8, Math.min(event.clientX, window.innerWidth - menuWidth - 8));
		const y = Math.max(8, Math.min(event.clientY, window.innerHeight - menuHeight - 8));
		contextMenu = { tabId, x, y };
	}

	$effect(() => {
		if (!contextMenu) return;
		const close = () => {
			contextMenu = null;
		};
		const onPointerDown = (event: PointerEvent) => {
			const target = event.target as Node | null;
			if (target && contextMenuEl?.contains(target)) return;
			close();
		};
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') {
				event.preventDefault();
				close();
			}
		};
		window.addEventListener('pointerdown', onPointerDown, true);
		window.addEventListener('keydown', onKeyDown);
		window.addEventListener('resize', close);
		window.addEventListener('blur', close);
		return () => {
			window.removeEventListener('pointerdown', onPointerDown, true);
			window.removeEventListener('keydown', onKeyDown);
			window.removeEventListener('resize', close);
			window.removeEventListener('blur', close);
		};
	});

	function measureGutter() {
		if (!root || dockInTitlebar) {
			gutter = 0;
			return;
		}
		const bar = document.querySelector('header');
		const rootRect = root.getBoundingClientRect();
		if (!bar) {
			gutter = 12;
			return;
		}
		const barRect = bar.getBoundingClientRect();
		if (barRect.bottom <= rootRect.top + 1) {
			gutter = 12;
			return;
		}
		const edges = [...bar.querySelectorAll('button, a')]
			.map((el) => el.getBoundingClientRect())
			.filter((rect) => rect.width > 0 && rect.left > window.innerWidth / 2)
			.map((rect) => rect.left);
		const actionLeft = edges.length > 0 ? Math.min(...edges) : window.innerWidth;
		gutter = Math.max(12, Math.round(rootRect.right - actionLeft + 8));
	}

	$effect(() => {
		if (dockInTitlebar) {
			gutter = 0;
			return;
		}
		const el = root;
		if (!el) return;
		measureGutter();
		const observer = new ResizeObserver(() => measureGutter());
		observer.observe(el);
		const bar = document.querySelector('header');
		if (bar) observer.observe(bar);
		window.addEventListener('resize', measureGutter);
		return () => {
			observer.disconnect();
			window.removeEventListener('resize', measureGutter);
		};
	});

	$effect(() => {
		const currentId = activeTabId;
		const strip = tabStrip;
		if (!currentId || !strip) return;
		const activeEl = strip.querySelector<HTMLElement>(`[data-tab-id="${CSS.escape(currentId)}"]`);
		activeEl?.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'smooth' });
	});

	function onTabStripWheel(event: WheelEvent) {
		const strip = tabStrip;
		if (!strip) return;
		if (Math.abs(event.deltaY) > Math.abs(event.deltaX) && strip.scrollWidth > strip.clientWidth) {
			event.preventDefault();
			strip.scrollLeft += event.deltaY;
		}
	}
</script>

<!-- Unified workspace tab bar: pinned [Chat | Terminal] on the left + scrollable open files/diffs -->
{#snippet barContent(inTitlebar: boolean)}
	<div
		bind:this={root}
		data-project-tab-bar
		data-in-titlebar={inTitlebar ? 'true' : undefined}
		class={inTitlebar
			? 'flex h-full w-full min-w-0 items-center gap-1.5'
			: 'col-span-full flex h-10 shrink-0 items-center gap-1.5 pl-2'}
		style:padding-right={inTitlebar ? undefined : `${gutter}px`}
	>
		<!-- Pinned left group: Chat and Terminal always stay visible regardless of file tab scroll -->
		<div
			class={[
				'flex shrink-0 items-center gap-1',
				tabs.length > 0 && 'border-r border-border/50 pr-1.5'
			]}
		>
			<button
				type="button"
				data-tab-id="chat"
				data-no-drag
				class={[
					'flex shrink-0 items-center gap-1.5 rounded-md border px-2 text-xs font-medium transition-colors',
					inTitlebar ? 'h-6 py-0' : 'py-1',
					activeTabId === 'chat' || splitMode
						? inTitlebar
							? 'border-border/80 bg-background/85 text-foreground shadow-2xs'
							: 'border-border/80 bg-muted/70 text-foreground'
						: 'border-transparent bg-transparent text-muted-foreground hover:bg-muted/60 hover:text-foreground'
				]}
				onclick={onSelectChat}
				title={t('myaaw.nav.chat')}
			>
				<MessageSquare class="h-3.5 w-3.5 shrink-0" />
				<span>{t('myaaw.nav.chat')}</span>
			</button>

			{#if terminalOpen}
				{@const termSelected = activeTabId === 'terminal'}
				<div
					data-tab-id="terminal"
					data-no-drag
					class={[
						'flex shrink-0 items-center gap-0.5 rounded-md border text-xs transition-colors',
						inTitlebar && 'h-6',
						termSelected
							? inTitlebar
								? 'border-border/80 bg-background/85 text-foreground shadow-2xs'
								: 'border-border/80 bg-muted/70 text-foreground'
							: 'border-transparent bg-transparent text-muted-foreground hover:bg-muted/60 hover:text-foreground'
					]}
				>
					<button
						type="button"
						class={[
							'flex items-center gap-1.5 pr-1 pl-2 text-left font-medium',
							inTitlebar ? 'h-full py-0' : 'py-1'
						]}
						onclick={onSelectTerminal}
						title={t('myaaw.nav.terminal')}
					>
						<SquareTerminal class="h-3.5 w-3.5 shrink-0 text-primary" />
						<span>{t('myaaw.nav.terminal')}</span>
					</button>
					<button
						type="button"
						class={[
							'mr-0.5 grid shrink-0 place-items-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground',
							inTitlebar ? 'h-4.5 w-4.5' : 'h-5 w-5'
						]}
						onclick={onCloseTerminal}
						aria-label={t('common.close')}
						title={t('common.close')}
					>
						<X class="h-3 w-3" />
					</button>
				</div>
			{/if}
		</div>

		<!-- Scrollable / swipeable strip for open files, single diffs, and multi-diffs -->
		<div
			bind:this={tabStrip}
			role="tablist"
			onwheel={onTabStripWheel}
			class={[
				'relative flex min-w-0 flex-1 touch-pan-x items-center gap-1 overflow-x-auto [scrollbar-width:none] [-ms-overflow-style:none] [&::-webkit-scrollbar]:hidden',
				inTitlebar ? 'h-full py-0' : 'py-1'
			]}
		>
			{#each tabs as tab (tab.id)}
				{@const selected = tab.id === activeTabId}
				{@const dragging = draggingTabId === tab.id}
				<div
					role="tab"
					aria-selected={selected}
					tabindex={selected ? 0 : -1}
					data-tab-id={tab.id}
					data-no-drag
					data-dragging={dragging ? 'true' : undefined}
					draggable="false"
					onpointerdown={(event) => onTabPointerDown(event, tab.id)}
					onkeydown={(event) => onTabKeyDown(event, tab.id)}
					oncontextmenu={(event) => openContextMenu(event, tab.id)}
					style:transform={dragging ? `translateX(${dragTranslateX}px)` : undefined}
					class={[
						'group/tab flex max-w-52 shrink-0 items-center gap-0.5 rounded-md border text-xs select-none',
						inTitlebar && 'h-6',
						dragging
							? 'relative z-20 cursor-grabbing border-primary/50 bg-background text-foreground shadow-sm ring-1 ring-primary/30'
							: [
									'transition-colors',
									selected
										? inTitlebar
											? 'border-border/80 bg-background/85 text-foreground shadow-2xs'
											: 'border-border/80 bg-muted/70 text-foreground'
										: 'border-transparent bg-transparent text-muted-foreground hover:bg-muted/60 hover:text-foreground'
								]
					]}
				>
					<button
						type="button"
						draggable="false"
						class={[
							'flex min-w-0 flex-1 items-center gap-1.5 pr-1 pl-2 text-left',
							inTitlebar ? 'h-full py-0' : 'py-1',
							dragging ? 'cursor-grabbing' : canReorder && 'cursor-pointer'
						]}
						onclick={() => {
							if (consumeSuppressedClick()) return;
							onSelectTab(tab.id);
						}}
						title={tab.kind === 'multi-diff'
							? tab.label
							: tab.path.replace(/^\/project\/?/, '') || tab.label}
					>
						{#if tab.kind === 'multi-diff'}
							<FileDiff class="h-3.5 w-3.5 shrink-0 text-primary" />
						{:else if tab.kind === 'diff'}
							<GitCompare class="h-3.5 w-3.5 shrink-0 text-amber-600 dark:text-amber-400" />
						{:else if tab.kind === 'attachment'}
							{@const AttachmentIcon = attachmentIcon(tab.attachment.kind)}
							<AttachmentIcon class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
						{:else}
							<FileCode2 class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
						{/if}
						<span class="truncate font-medium">{tab.label}</span>
						{#if tab.kind === 'diff' && tab.commit}
							<span class="shrink-0 font-mono text-[10px] text-muted-foreground">
								@{tab.commit.slice(0, 6)}
							</span>
						{:else if tab.kind === 'diff' && tab.staged}
							<span class="shrink-0 text-[10px] text-emerald-600 dark:text-emerald-400">S</span>
						{/if}
					</button>
					<button
						type="button"
						data-tab-close
						draggable="false"
						class={[
							'mr-0.5 grid shrink-0 place-items-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground',
							inTitlebar ? 'h-4.5 w-4.5' : 'h-5 w-5'
						]}
						onclick={() => onCloseTab(tab.id)}
						aria-label={t('common.close')}
						title={t('common.close')}
					>
						<X class="h-3 w-3" />
					</button>
				</div>
			{/each}
		</div>

		<!-- Pinned right action control: always reachable regardless of horizontal tab scroll -->
		{#if tabs.length > 0 || onToggleSplit}
			<div
				data-no-drag
				class={[
					'shrink-0 items-center gap-0.5 border-l border-border/50 pl-1.5',
					tabs.length > 0 ? 'flex' : 'hidden md:flex'
				]}
			>
				{#if onToggleSplit}
					<button
						type="button"
						data-testid="toggle-split-view"
						class={[
							'hidden shrink-0 place-items-center rounded-md transition-colors md:grid',
							inTitlebar ? 'h-6 w-6' : 'h-7 w-7',
							splitMode
								? 'bg-primary/15 text-primary hover:bg-primary/20'
								: 'text-muted-foreground hover:bg-muted hover:text-foreground'
						]}
						onclick={onToggleSplit}
						aria-label={splitMode
							? t('myaaw.workspace.split_view_off')
							: t('myaaw.workspace.split_view')}
						title={splitMode
							? t('myaaw.workspace.split_view_off')
							: t('myaaw.workspace.split_view')}
						aria-pressed={splitMode}
					>
						<Columns2 class="h-3.5 w-3.5" />
					</button>
				{/if}

				{#if tabs.length > 0}
					<button
						type="button"
						data-testid="close-all-tabs"
						class={[
							'grid shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground',
							inTitlebar ? 'h-6 w-6' : 'h-7 w-7'
						]}
						onclick={handleCloseAllTabs}
						aria-label={t('myaaw.workspace.close_all_tabs')}
						title={t('myaaw.workspace.close_all_tabs')}
					>
						<ListX class="h-3.5 w-3.5" />
					</button>

					{#if tabs.length >= 2}
						<DropdownMenu.Root>
							<DropdownMenu.Trigger>
								{#snippet child({ props })}
									<button
										{...props}
										type="button"
										data-testid="tab-actions-menu"
										class={[
											'grid shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground',
											inTitlebar ? 'h-6 w-5' : 'h-7 w-5'
										]}
										aria-label={t('myaaw.workspace.tab_actions')}
										title={t('myaaw.workspace.tab_actions')}
									>
										<ChevronDown class="h-3.5 w-3.5" />
									</button>
								{/snippet}
							</DropdownMenu.Trigger>
							<DropdownMenu.Content align="end" class="w-44">
								<DropdownMenu.Item
									disabled={!activeFileTabId}
									onclick={() => handleCloseOtherTabs(activeFileTabId)}
								>
									{t('myaaw.workspace.close_other_tabs')}
								</DropdownMenu.Item>
								<DropdownMenu.Item onclick={handleCloseAllTabs}>
									{t('myaaw.workspace.close_all_tabs')}
								</DropdownMenu.Item>
							</DropdownMenu.Content>
						</DropdownMenu.Root>
					{/if}
				{/if}
			</div>
		{/if}
	</div>
{/snippet}

{#snippet titlebarTabBar()}
	{@render barContent(true)}
{/snippet}

{#if !dockInTitlebar}
	{@render barContent(false)}
{/if}

{#if contextMenu}
	{@const menuTabId = contextMenu.tabId}
	<div
		bind:this={contextMenuEl}
		role="menu"
		class="fixed z-50 min-w-40 rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
		style:left="{contextMenu.x}px"
		style:top="{contextMenu.y}px"
	>
		<button
			type="button"
			role="menuitem"
			class="flex w-full items-center rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground"
			onclick={() => {
				contextMenu = null;
				onCloseTab(menuTabId);
			}}
		>
			{t('common.close')}
		</button>
		<button
			type="button"
			role="menuitem"
			disabled={tabs.length <= 1}
			class="flex w-full items-center rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground disabled:pointer-events-none disabled:opacity-50"
			onclick={() => handleCloseOtherTabs(menuTabId)}
		>
			{t('myaaw.workspace.close_other_tabs')}
		</button>
		<div class="my-1 h-px bg-border"></div>
		<button
			type="button"
			role="menuitem"
			class="flex w-full items-center rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground"
			onclick={handleCloseAllTabs}
		>
			{t('myaaw.workspace.close_all_tabs')}
		</button>
	</div>
{/if}
