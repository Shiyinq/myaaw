<script lang="ts">
	import { tick } from 'svelte';
	import {
		Download,
		FileCode2,
		FileText,
		Image as ImageIcon,
		Loader2,
		Pencil,
		Save,
		Search,
		X
	} from 'lucide-svelte';
	import { Button } from '$lib/components/ui/button';
	import { Badge } from '$lib/components/ui/badge';
	import Markdown from '$lib/components/common/Markdown.svelte';
	import FileFindBar from './FileFindBar.svelte';
	import FileSelectionAsk, {
		type FileAskQuotePayload
	} from '$lib/components/workspace/FileSelectionAsk.svelte';
	import { filesStore } from '$lib/stores/files.svelte';
	import { ensureSigned } from '$lib/stores/mediaSign.svelte';
	import { toastStore } from '$lib/stores';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { detectPreview } from '$lib/utils/filePreview';
	import { highlightCode } from '$lib/utils/highlight';
	import { isOverlayOpen } from '$lib/utils/keys';
	import { videoPreviewSrc } from '$lib/utils/media';
	import { getErrorMessage } from '$lib/utils/api';

	interface Props {
		agent: string;
		/** Virtual path such as `/project/src/main.ts`. */
		path: string;
		/** Conversation ID that owns the `/project` root. */
		conversationId?: string;
		/** When hosted inside ProjectWorkspacePane, the tab bar owns the top header & close control. */
		embedded?: boolean;
		onClose: () => void;
		onSaved?: () => void;
		onAskQuote?: (quote: FileAskQuotePayload) => void;
	}

	interface CodeToken {
		text: string;
		cls: string;
	}

	interface LineMatch {
		start: number;
		end: number;
		index: number;
	}

	interface RenderSegment {
		text: string;
		cls: string;
		matchIndex: number;
		isMatchStart: boolean;
	}

	interface EditMatch {
		start: number;
		end: number;
		line: number;
		col: number;
	}

	const MAX_FIND_MATCHES = 10_000;
	const SAFE_CLASS_RE = /^[a-zA-Z0-9_\-\s]+$/;
	const BASE_MARK_CLASS = 'rounded-[2px] bg-yellow-300/45 text-inherit dark:bg-yellow-500/35';
	const ACTIVE_MARK_CLASS =
		'rounded-[2px] bg-amber-400 text-zinc-950 ring-1 ring-amber-500/80 dark:bg-amber-400 dark:text-zinc-950';

	let {
		agent,
		path,
		conversationId = '',
		embedded = false,
		onClose,
		onSaved,
		onAskQuote
	}: Props = $props();

	const { t } = useTranslation();

	let content = $state('');
	let draft = $state('');
	let size = $state(0);
	let loading = $state(false);
	let saving = $state(false);
	let editing = $state(false);
	let error = $state('');
	let loadKey = '';
	let gutter = $state(12);
	let root = $state<HTMLElement | null>(null);
	let viewerHost = $state<HTMLElement | null>(null);
	let markdownHost = $state<HTMLElement | null>(null);
	let editGutter = $state<HTMLElement | null>(null);
	let editArea = $state<HTMLTextAreaElement | null>(null);
	let findBar = $state<FileFindBar | null>(null);

	// In-file find state.
	let findOpen = $state(false);
	let findQuery = $state('');
	let findCaseSensitive = $state(false);
	let activeMatchIndex = $state(0);
	let findJumpSeq = $state(0);
	let markdownMatchCount = $state(0);

	const preview = $derived(detectPreview(path));
	const fileName = $derived(path.split('/').pop() || path);
	const displayPath = $derived(path.replace(/^\/project\/?/, '') || '/');
	const mediaUrl = $derived(filesStore.rawUrl(agent, path, { conversationId }));
	const searchable = $derived(!loading && !error && preview.editable);
	const draftLineCount = $derived(draft.length === 0 ? 1 : draft.split('\n').length);

	const normalizedContent = $derived(content.replace(/\r\n?/g, '\n'));
	const plainLines = $derived(normalizedContent.split('\n'));
	const lineNumberWidthCh = $derived(Math.max(2, String(plainLines.length).length));

	function decodeHtmlEntities(str: string): string {
		if (!str.includes('&')) return str;
		return str.replace(/&(?:#x([0-9a-fA-F]+)|#([0-9]+)|([a-zA-Z]+));/g, (full, hex, dec, named) => {
			if (hex) return String.fromCodePoint(Number.parseInt(hex, 16));
			if (dec) return String.fromCodePoint(Number.parseInt(dec, 10));
			switch (named) {
				case 'amp':
					return '&';
				case 'lt':
					return '<';
				case 'gt':
					return '>';
				case 'quot':
					return '"';
				case 'apos':
					return "'";
				default:
					return full;
			}
		});
	}

	/**
	 * Converts highlight.js output into per-line structured `{ text, cls }` tokens
	 * so Svelte renders everything as safe text nodes without `{@html}`.
	 */
	function parseHighlightedLines(code: string, language: string): CodeToken[][] {
		const html = highlightCode(code, language);
		const lines: CodeToken[][] = [[]];
		const classStack: string[] = [];

		function pushText(raw: string) {
			if (!raw) return;
			const decoded = decodeHtmlEntities(raw);
			const cls = classStack.length > 0 ? classStack[classStack.length - 1] : '';
			const parts = decoded.split('\n');
			for (let i = 0; i < parts.length; i += 1) {
				if (i > 0) lines.push([]);
				if (parts[i].length > 0) {
					lines[lines.length - 1].push({ text: parts[i], cls });
				}
			}
		}

		const tagRe = /<\/?span(?:\s+class="([^"]*)")?\s*>/g;
		let lastIndex = 0;
		for (const match of html.matchAll(tagRe)) {
			const idx = match.index ?? 0;
			if (idx > lastIndex) {
				pushText(html.slice(lastIndex, idx));
			}
			const full = match[0];
			if (full.startsWith('</')) {
				classStack.pop();
			} else {
				const rawCls = (match[1] ?? '').trim();
				classStack.push(SAFE_CLASS_RE.test(rawCls) ? rawCls : '');
			}
			lastIndex = idx + full.length;
		}
		if (lastIndex < html.length) {
			pushText(html.slice(lastIndex));
		}
		return lines;
	}

	const highlightedLines = $derived.by(() => {
		if (editing || !preview.editable || preview.kind === 'markdown') return [] as CodeToken[][];
		return parseHighlightedLines(normalizedContent, preview.language);
	});

	const codeMatches = $derived.by(() => {
		const byLine = new Map<number, LineMatch[]>();
		if (!findOpen || !findQuery || editing || !preview.editable || preview.kind === 'markdown') {
			return { byLine, total: 0 };
		}
		const needle = findCaseSensitive ? findQuery : findQuery.toLowerCase();
		const needleLen = needle.length;
		let total = 0;
		for (let lineIdx = 0; lineIdx < plainLines.length && total < MAX_FIND_MATCHES; lineIdx += 1) {
			const line = plainLines[lineIdx];
			const haystack = findCaseSensitive ? line : line.toLowerCase();
			let from = 0;
			let lineMatches: LineMatch[] | undefined;
			while (total < MAX_FIND_MATCHES) {
				const pos = haystack.indexOf(needle, from);
				if (pos === -1) break;
				if (!lineMatches) {
					lineMatches = [];
					byLine.set(lineIdx, lineMatches);
				}
				lineMatches.push({ start: pos, end: pos + needleLen, index: total });
				total += 1;
				from = pos + needleLen;
			}
		}
		return { byLine, total };
	});

	const editMatches = $derived.by(() => {
		if (!findOpen || !findQuery || !editing) return [] as EditMatch[];
		const needle = findCaseSensitive ? findQuery : findQuery.toLowerCase();
		const haystack = findCaseSensitive ? draft : draft.toLowerCase();
		const needleLen = needle.length;
		const results: EditMatch[] = [];
		let line = 0;
		let lineStart = 0;
		let scanPos = 0;
		let from = 0;

		while (results.length < MAX_FIND_MATCHES) {
			const pos = haystack.indexOf(needle, from);
			if (pos === -1) break;
			while (scanPos < pos) {
				const nl = haystack.indexOf('\n', scanPos);
				if (nl === -1 || nl >= pos) break;
				line += 1;
				lineStart = nl + 1;
				scanPos = nl + 1;
			}
			results.push({ start: pos, end: pos + needleLen, line, col: pos - lineStart });
			from = pos + needleLen;
		}
		return results;
	});

	const matchCount = $derived.by(() => {
		if (!findOpen || !findQuery) return 0;
		if (editing) return editMatches.length;
		if (preview.kind === 'markdown') return markdownMatchCount;
		return codeMatches.total;
	});

	const activeEditLine = $derived(
		editing && findOpen && editMatches[activeMatchIndex] ? editMatches[activeMatchIndex].line : -1
	);

	function sliceLineTokens(tokens: CodeToken[], matches: LineMatch[] | undefined): RenderSegment[] {
		if (!matches || matches.length === 0) {
			return tokens.map((token) => ({
				text: token.text,
				cls: token.cls,
				matchIndex: -1,
				isMatchStart: false
			}));
		}
		const segments: RenderSegment[] = [];
		let offset = 0;
		let mi = 0;
		for (const token of tokens) {
			const tokenStart = offset;
			const tokenEnd = offset + token.text.length;
			let cursor = tokenStart;
			while (cursor < tokenEnd) {
				while (mi < matches.length && matches[mi].end <= cursor) {
					mi += 1;
				}
				if (mi >= matches.length || matches[mi].start >= tokenEnd) {
					segments.push({
						text: token.text.slice(cursor - tokenStart),
						cls: token.cls,
						matchIndex: -1,
						isMatchStart: false
					});
					cursor = tokenEnd;
				} else if (cursor < matches[mi].start) {
					const segEnd = Math.min(tokenEnd, matches[mi].start);
					segments.push({
						text: token.text.slice(cursor - tokenStart, segEnd - tokenStart),
						cls: token.cls,
						matchIndex: -1,
						isMatchStart: false
					});
					cursor = segEnd;
				} else {
					const segEnd = Math.min(tokenEnd, matches[mi].end);
					segments.push({
						text: token.text.slice(cursor - tokenStart, segEnd - tokenStart),
						cls: token.cls,
						matchIndex: matches[mi].index,
						isMatchStart: cursor === matches[mi].start
					});
					cursor = segEnd;
				}
			}
			offset = tokenEnd;
		}
		return segments;
	}

	function clearMarkdownMarks(host: HTMLElement) {
		const marks = host.querySelectorAll<HTMLElement>('mark[data-find-md-mark]');
		if (marks.length === 0) return;
		const parents = new Set<Node>();
		for (const mark of marks) {
			const parent = mark.parentNode;
			if (!parent) continue;
			parent.replaceChild(document.createTextNode(mark.textContent ?? ''), mark);
			parents.add(parent);
		}
		for (const parent of parents) {
			parent.normalize();
		}
	}

	function applyMarkdownMarks(host: HTMLElement, query: string, caseSensitive: boolean): number {
		clearMarkdownMarks(host);
		if (!query) return 0;

		const needle = caseSensitive ? query : query.toLowerCase();
		const needleLen = needle.length;
		const walker = document.createTreeWalker(host, NodeFilter.SHOW_TEXT);
		const textNodes: Text[] = [];
		let node = walker.nextNode();
		while (node) {
			const parentTag = node.parentElement?.tagName;
			if (node.nodeValue && parentTag !== 'SCRIPT' && parentTag !== 'STYLE') {
				textNodes.push(node as Text);
			}
			node = walker.nextNode();
		}

		let count = 0;
		for (const textNode of textNodes) {
			if (count >= MAX_FIND_MATCHES) break;
			const raw = textNode.nodeValue ?? '';
			const hay = caseSensitive ? raw : raw.toLowerCase();
			let pos = hay.indexOf(needle, 0);
			if (pos === -1) continue;

			const frag = document.createDocumentFragment();
			let last = 0;
			while (pos !== -1 && count < MAX_FIND_MATCHES) {
				if (pos > last) {
					frag.appendChild(document.createTextNode(raw.slice(last, pos)));
				}
				const mark = document.createElement('mark');
				mark.dataset.findMdMark = 'true';
				mark.dataset.findMatch = String(count);
				mark.dataset.findMatchStart = String(count);
				mark.className = BASE_MARK_CLASS;
				mark.textContent = raw.slice(pos, pos + needleLen);
				frag.appendChild(mark);
				count += 1;
				last = pos + needleLen;
				pos = hay.indexOf(needle, last);
			}
			if (last < raw.length) {
				frag.appendChild(document.createTextNode(raw.slice(last)));
			}
			textNode.parentNode?.replaceChild(frag, textNode);
		}
		return count;
	}

	// Safely highlight markdown text nodes without touching innerHTML.
	$effect(() => {
		const host = markdownHost;
		const isMarkdown = !editing && preview.kind === 'markdown' && !loading && !error;
		const activeQuery = findOpen ? findQuery : '';
		const sensitive = findCaseSensitive;
		// Track content so highlights re-apply if the file is saved and re-rendered.
		void content;

		if (!host || !isMarkdown) {
			markdownMatchCount = 0;
			return;
		}
		let cancelled = false;
		void tick().then(() => {
			if (cancelled || !host.isConnected) return;
			markdownMatchCount = applyMarkdownMarks(host, activeQuery, sensitive);
		});
		return () => {
			cancelled = true;
			clearMarkdownMarks(host);
		};
	});

	// Keep active markdown mark styled distinctly when navigating matches.
	$effect(() => {
		const host = markdownHost;
		const idx = activeMatchIndex;
		const total = markdownMatchCount;
		if (!host || total === 0 || editing || preview.kind !== 'markdown') return;
		const marks = host.querySelectorAll<HTMLElement>('mark[data-find-md-mark]');
		for (const mark of marks) {
			mark.className = Number(mark.dataset.findMatch) === idx ? ACTIVE_MARK_CLASS : BASE_MARK_CLASS;
		}
	});

	// Keep activeMatchIndex in bounds whenever match count shrinks.
	$effect(() => {
		if (matchCount === 0) {
			if (activeMatchIndex !== 0) activeMatchIndex = 0;
		} else if (activeMatchIndex >= matchCount) {
			activeMatchIndex = 0;
		}
	});

	function jumpToEditMatch(index: number, focusTextarea: boolean) {
		const match = editMatches[index];
		const area = editArea;
		if (!match || !area) return;
		const lineHeight = 24;
		const paddingTop = 12;
		const targetTop = Math.max(
			0,
			paddingTop + match.line * lineHeight - area.clientHeight / 2 + lineHeight / 2
		);
		area.scrollTop = targetTop;
		syncEditScroll();
		const approxCharWidth = 7.2;
		const targetColPx = match.col * approxCharWidth;
		if (targetColPx > area.clientWidth - 48) {
			area.scrollLeft = Math.max(0, targetColPx - area.clientWidth / 2);
		} else if (area.scrollLeft > targetColPx) {
			area.scrollLeft = 0;
		}
		if (focusTextarea) {
			area.focus({ preventScroll: true });
		}
		area.setSelectionRange(match.start, match.end);
	}

	// Scroll active match into view in code / markdown mode, or sync selection in edit mode.
	$effect(() => {
		if (!findOpen || !findQuery || matchCount === 0) return;
		const idx = activeMatchIndex;
		const isEdit = editing;
		const isMarkdown = preview.kind === 'markdown';
		void findJumpSeq;

		if (isEdit) {
			void tick().then(() => jumpToEditMatch(idx, false));
			return;
		}
		void tick().then(() => {
			const scope = isMarkdown ? markdownHost : viewerHost;
			const target = scope?.querySelector<HTMLElement>(`[data-find-match-start="${idx}"]`);
			target?.scrollIntoView({ block: 'center', behavior: 'smooth' });
		});
	});

	function syncEditScroll() {
		if (editGutter && editArea) {
			editGutter.scrollTop = editArea.scrollTop;
		}
	}

	function readSelectedSearchSeed(): string {
		if (editing && editArea) {
			const start = editArea.selectionStart ?? 0;
			const end = editArea.selectionEnd ?? 0;
			if (end > start) {
				const selected = editArea.value.slice(start, end).trim();
				if (selected && !selected.includes('\n') && selected.length <= 200) {
					return selected;
				}
			}
			return '';
		}
		if (!root) return '';
		const selection = window.getSelection();
		if (!selection || selection.isCollapsed || selection.rangeCount === 0) return '';
		const range = selection.getRangeAt(0);
		if (!root.contains(range.startContainer) || !root.contains(range.endContainer)) return '';
		const startEl =
			range.startContainer instanceof Element
				? range.startContainer
				: range.startContainer.parentElement;
		if (startEl?.closest('[data-find-bar]')) return '';
		const selected = selection.toString().trim();
		if (selected && !selected.includes('\n') && selected.length <= 200) {
			return selected;
		}
		return '';
	}

	function openFindBar(prefillFromSelection: boolean) {
		if (!searchable) return;
		if (prefillFromSelection) {
			const seed = readSelectedSearchSeed();
			if (seed) {
				findQuery = seed;
				activeMatchIndex = 0;
			}
		}
		findOpen = true;
		void tick().then(() => findBar?.focusAndSelect());
	}

	function toggleFindBar() {
		if (findOpen) {
			closeFindBar();
		} else {
			openFindBar(true);
		}
	}

	function closeFindBar() {
		const resumeEditMatch = editing && editMatches[activeMatchIndex] ? activeMatchIndex : -1;
		findOpen = false;
		if (resumeEditMatch >= 0) {
			void tick().then(() => jumpToEditMatch(resumeEditMatch, true));
		}
	}

	function handleQueryChange(value: string) {
		findQuery = value;
		activeMatchIndex = 0;
		findJumpSeq += 1;
	}

	function handleToggleCase() {
		findCaseSensitive = !findCaseSensitive;
		activeMatchIndex = 0;
		findJumpSeq += 1;
	}

	function goNextMatch(focusEditOnButton = false) {
		if (matchCount === 0) return;
		activeMatchIndex = (activeMatchIndex + 1) % matchCount;
		findJumpSeq += 1;
		if (editing && focusEditOnButton) {
			void tick().then(() => jumpToEditMatch(activeMatchIndex, true));
		}
	}

	function goPrevMatch(focusEditOnButton = false) {
		if (matchCount === 0) return;
		activeMatchIndex = (activeMatchIndex - 1 + matchCount) % matchCount;
		findJumpSeq += 1;
		if (editing && focusEditOnButton) {
			void tick().then(() => jumpToEditMatch(activeMatchIndex, true));
		}
	}

	function measureGutter() {
		if (embedded || !root) {
			gutter = 12;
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
		const el = root;
		if (!el || embedded) {
			gutter = 12;
			return;
		}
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
		const key = `${agent}:${conversationId}:${path}`;
		if (!agent || !path || key === loadKey) return;
		loadKey = key;
		void load();
	});

	async function load() {
		loading = true;
		error = '';
		editing = false;
		findOpen = false;
		findQuery = '';
		activeMatchIndex = 0;
		content = '';
		draft = '';
		size = 0;

		const kind = detectPreview(path).kind;
		if (
			kind === 'image' ||
			kind === 'video' ||
			kind === 'audio' ||
			kind === 'pdf' ||
			kind === 'binary'
		) {
			await ensureSigned(agent, [path], conversationId);
			loading = false;
			return;
		}

		try {
			const file = await filesStore.readFile(agent, path, conversationId);
			content = file.content ?? '';
			draft = content;
			size = file.size ?? 0;
		} catch (err) {
			error = getErrorMessage(err);
		} finally {
			loading = false;
		}
	}

	async function save() {
		saving = true;
		try {
			await filesStore.write(agent, path, draft, undefined, conversationId);
			content = draft;
			editing = false;
			toastStore.success(t('myaaw.workspace.file_saved'));
			onSaved?.();
		} catch (err) {
			toastStore.error(getErrorMessage(err));
		} finally {
			saving = false;
		}
	}

	function handleKeydown(event: KeyboardEvent) {
		const visible = Boolean(root && root.offsetParent !== null);
		if (!visible) return;

		if (
			(event.metaKey || event.ctrlKey) &&
			!event.altKey &&
			event.key.toLowerCase() === 'f' &&
			searchable &&
			!isOverlayOpen()
		) {
			event.preventDefault();
			openFindBar(true);
			return;
		}

		if (
			findOpen &&
			searchable &&
			(event.key === 'F3' ||
				((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === 'g'))
		) {
			event.preventDefault();
			if (event.shiftKey) {
				goPrevMatch(false);
			} else {
				goNextMatch(false);
			}
			return;
		}

		if (event.key === 'Escape' && !event.defaultPrevented) {
			if (findOpen) {
				event.preventDefault();
				closeFindBar();
			} else if (editing) {
				event.preventDefault();
				editing = false;
				draft = content;
			} else if (!embedded) {
				event.preventDefault();
				onClose();
			}
		} else if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's' && editing) {
			event.preventDefault();
			void save();
		}
	}

	function formatSize(bytes: number): string {
		if (!bytes) return '';
		if (bytes < 1024) return `${bytes} B`;
		if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
		return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
	}
</script>

<svelte:window onkeydown={handleKeydown} />

<div bind:this={root} class="flex h-full min-h-0 flex-col bg-background">
	<div
		class="flex min-h-14 shrink-0 items-center gap-2 border-b py-2 pl-3"
		style:padding-right="{gutter}px"
	>
		<span
			class="grid h-8 w-8 shrink-0 place-items-center rounded-md bg-muted text-muted-foreground"
		>
			{#if preview.kind === 'image'}
				<ImageIcon class="h-4 w-4" />
			{:else if preview.kind === 'code'}
				<FileCode2 class="h-4 w-4" />
			{:else}
				<FileText class="h-4 w-4" />
			{/if}
		</span>
		<div class="min-w-0 flex-1">
			<div class="flex items-center gap-1.5">
				<p class="truncate text-sm font-medium">{fileName}</p>
				<Badge variant="outline" class="shrink-0 text-[10px]">{preview.label}</Badge>
			</div>
			<p class="truncate font-mono text-[11px] text-muted-foreground" title={displayPath}>
				{displayPath}{#if size}
					· {formatSize(size)}{/if}
			</p>
		</div>

		{#if searchable}
			<Button
				variant={findOpen ? 'secondary' : 'outline'}
				size="icon-sm"
				onclick={toggleFindBar}
				title={t('myaaw.files.find_in_file')}
				aria-label={t('myaaw.files.find_in_file')}
				aria-pressed={findOpen}
			>
				<Search class="h-4 w-4" />
			</Button>
		{/if}

		{#if preview.editable && !error && !loading}
			{#if editing}
				<Button
					variant="ghost"
					size="sm"
					disabled={saving}
					onclick={() => {
						editing = false;
						draft = content;
					}}
				>
					{t('common.cancel')}
				</Button>
				<Button size="sm" disabled={saving} onclick={() => void save()}>
					{#if saving}
						<Loader2 class="h-3.5 w-3.5 animate-spin" />
					{:else}
						<Save class="h-3.5 w-3.5" />
					{/if}
					{t('common.save')}
				</Button>
			{:else}
				<Button variant="outline" size="sm" onclick={() => (editing = true)}>
					<Pencil class="h-3.5 w-3.5" />
					{t('common.edit')}
				</Button>
			{/if}
		{/if}

		<Button
			variant="outline"
			size="icon-sm"
			onclick={() => void filesStore.download(agent, path, conversationId)}
			title={t('myaaw.chat.download_file')}
			aria-label={t('myaaw.chat.download_file')}
		>
			<Download class="h-4 w-4" />
		</Button>
		{#if !embedded}
			<Button
				variant="ghost"
				size="icon-sm"
				onclick={onClose}
				title={t('common.close')}
				aria-label={t('common.close')}
			>
				<X class="h-4 w-4" />
			</Button>
		{/if}
	</div>

	{#if findOpen && searchable}
		<FileFindBar
			bind:this={findBar}
			query={findQuery}
			caseSensitive={findCaseSensitive}
			{matchCount}
			activeIndex={activeMatchIndex}
			onQueryChange={handleQueryChange}
			onToggleCase={handleToggleCase}
			onPrev={(focusTarget = false) => goPrevMatch(focusTarget)}
			onNext={(focusTarget = false) => goNextMatch(focusTarget)}
			onClose={closeFindBar}
		/>
	{/if}

	<div bind:this={viewerHost} class="min-h-0 flex-1 overflow-auto">
		{#if loading}
			<div class="flex items-center gap-2 p-6 text-sm text-muted-foreground">
				<Loader2 class="h-4 w-4 animate-spin" />
				{t('common.loading')}
			</div>
		{:else if error}
			<div class="p-6 text-sm text-destructive">{error}</div>
		{:else if preview.kind === 'image'}
			<div class="flex h-full min-h-48 items-center justify-center bg-muted/20 p-4">
				<img
					src={mediaUrl}
					alt={fileName}
					class="max-h-full max-w-full rounded-lg border object-contain"
				/>
			</div>
		{:else if preview.kind === 'pdf'}
			<iframe src={mediaUrl} title={fileName} class="h-full w-full border-0"></iframe>
		{:else if preview.kind === 'video'}
			<div class="flex h-full items-center justify-center bg-muted/20 p-4">
				<!-- svelte-ignore a11y_media_has_caption -->
				<video
					src={videoPreviewSrc(mediaUrl)}
					controls
					playsinline
					preload="metadata"
					class="max-h-full max-w-full rounded-lg bg-black"
				></video>
			</div>
		{:else if preview.kind === 'audio'}
			<div class="flex h-full items-center justify-center p-6">
				<audio src={mediaUrl} controls class="w-full max-w-md"></audio>
			</div>
		{:else if preview.kind === 'binary'}
			<div
				class="flex h-full flex-col items-center justify-center gap-3 p-6 text-center text-sm text-muted-foreground"
			>
				<p>{t('myaaw.workspace.binary_preview_unavailable')}</p>
				<Button
					variant="outline"
					size="sm"
					onclick={() => void filesStore.download(agent, path, conversationId)}
				>
					<Download class="h-4 w-4" />
					{t('myaaw.chat.download_file')}
				</Button>
			</div>
		{:else if editing}
			<div class="flex h-full min-h-0 bg-background font-mono text-xs leading-6">
				<div
					bind:this={editGutter}
					aria-hidden="true"
					class="flex shrink-0 flex-col overflow-hidden border-r border-border/50 bg-muted/30 py-3 pr-2.5 pl-3 text-right text-[11px] text-muted-foreground/70 select-none tabular-nums"
				>
					{#each { length: draftLineCount } as _, idx (idx)}
						<span
							class={[
								'leading-6',
								idx === activeEditLine && 'font-semibold text-amber-600 dark:text-amber-400'
							]}
						>
							{idx + 1}
						</span>
					{/each}
				</div>
				<textarea
					bind:this={editArea}
					bind:value={draft}
					onscroll={syncEditScroll}
					spellcheck="false"
					wrap="off"
					class="h-full min-w-0 flex-1 resize-none overflow-auto bg-background py-3 pr-4 pl-3 font-mono text-xs leading-6 whitespace-pre outline-none"
				></textarea>
			</div>
		{:else if preview.kind === 'markdown'}
			<div bind:this={markdownHost} class="mx-auto max-w-3xl p-6">
				<Markdown {content} />
			</div>
		{:else}
			<div class="h-full p-2">
				<div
					class="hljs h-full min-h-0 overflow-auto rounded-md border border-input bg-muted/20 font-mono text-xs leading-6"
				>
					<div class="inline-block min-w-full py-3">
						{#each highlightedLines as lineTokens, lineIdx (lineIdx)}
							{@const segments = sliceLineTokens(lineTokens, codeMatches.byLine.get(lineIdx))}
							<div class="flex min-h-6">
								<span
									aria-hidden="true"
									class="sticky left-0 z-10 box-content shrink-0 border-r border-border/50 bg-background pr-2.5 pl-3 text-right text-[11px] leading-6 text-muted-foreground/70 select-none tabular-nums"
									style:width="{lineNumberWidthCh}ch"
								>
									{lineIdx + 1}
								</span>
								<span data-file-line={lineIdx + 1} class="flex-1 pr-4 pl-3 leading-6 whitespace-pre"
									>{#each segments as seg, segIdx (segIdx)}{#if seg.matchIndex >= 0}<mark
												data-find-match={seg.matchIndex}
												data-find-match-start={seg.isMatchStart ? seg.matchIndex : undefined}
												class={seg.matchIndex === activeMatchIndex
													? ACTIVE_MARK_CLASS
													: BASE_MARK_CLASS}
												>{#if seg.cls}<span class={seg.cls}>{seg.text}</span
													>{:else}{seg.text}{/if}</mark
											>{:else if seg.cls}<span class={seg.cls}>{seg.text}</span
											>{:else}{seg.text}{/if}{/each}</span
								>
							</div>
						{/each}
					</div>
				</div>
			</div>
		{/if}
	</div>

	<FileSelectionAsk
		container={viewerHost}
		filePath={displayPath}
		disabled={editing || !searchable}
		onAsk={onAskQuote}
	/>
</div>
