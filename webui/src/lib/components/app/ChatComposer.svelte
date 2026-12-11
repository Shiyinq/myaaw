<script lang="ts">
	import type { Snippet } from 'svelte';
	import {
		Check,
		FolderGit2,
		FolderOpen,
		GitBranch,
		Loader2,
		Maximize2,
		Mic,
		Minimize2,
		Paperclip,
		Plus,
		Send,
		Square,
		SquareTerminal
	} from 'lucide-svelte';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { formatShortcut } from '$lib/utils/keys';
	import { cn } from '$lib/utils';

	interface Props {
		value?: string;
		textarea?: HTMLTextAreaElement | null;
		fileInput?: HTMLInputElement | null;
		maximized?: boolean;
		dragOver?: boolean;
		placeholder: string;
		accept?: string;
		attachDisabled?: boolean;
		canSend: boolean;
		streaming?: boolean;
		sending?: boolean;
		listening?: boolean;
		showProject?: boolean;
		workingDir?: string;
		workingDirName?: string;
		hasGit?: boolean;
		gitBranch?: string;
		terminalOpen?: boolean;
		showTray?: boolean;
		trayFullWidth?: boolean;
		onProjectClick?: () => void;
		onToggleTerminal?: () => void;
		onFilesDrop?: (files: FileList | null | undefined) => void;
		onFileInput?: (event: Event) => void;
		onInput?: (event: Event) => void;
		onKeydown?: (event: KeyboardEvent) => void;
		onPaste?: (event: ClipboardEvent) => void;
		onClick?: (event: MouseEvent) => void;
		onSend: () => void;
		onStop?: () => void;
		onToggleSpeech?: () => void;
		tray?: Snippet;
		controls?: Snippet;
		footer?: Snippet;
	}

	const DEFAULT_ACCEPT =
		'image/*,.txt,.md,.markdown,.csv,.tsv,.json,.xml,.yaml,.yml,.log,.rtf,.pdf,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.odt,.ods,.odp';

	let {
		value = $bindable(''),
		textarea = $bindable<HTMLTextAreaElement | null>(null),
		fileInput = $bindable<HTMLInputElement | null>(null),
		maximized = $bindable(false),
		dragOver = $bindable(false),
		placeholder,
		accept = DEFAULT_ACCEPT,
		attachDisabled = false,
		canSend,
		streaming = false,
		sending = false,
		listening = false,
		showProject = false,
		workingDir = '',
		workingDirName = '',
		hasGit = false,
		gitBranch = '',
		terminalOpen = false,
		showTray = true,
		trayFullWidth = false,
		onProjectClick,
		onToggleTerminal,
		onFilesDrop,
		onFileInput,
		onInput,
		onKeydown,
		onPaste,
		onClick,
		onSend,
		onStop,
		onToggleSpeech,
		tray,
		controls,
		footer
	}: Props = $props();

	const { t } = useTranslation();

	let expanded = $state(false);
	let tall = $state(false);
	let attachMenuOpen = $state(false);

	function autosize(node: HTMLTextAreaElement) {
		const resize = () => {
			if (maximized) {
				node.style.height = '';
				if (!node.value) {
					expanded = false;
					tall = false;
					maximized = false;
				}
				return;
			}
			node.style.height = 'auto';
			const sh = node.scrollHeight;
			node.style.height = `${Math.min(sh, 160)}px`;
			const val = node.value;
			if (!val) {
				tall = false;
				if (expanded) {
					expanded = false;
					requestAnimationFrame(resize);
				}
			} else if (!expanded && (val.includes('\n') || sh > 44)) {
				expanded = true;
				requestAnimationFrame(resize);
			} else if (expanded && !val.includes('\n') && val.length <= 20 && sh <= 44) {
				expanded = false;
				tall = false;
				requestAnimationFrame(resize);
			} else {
				tall = expanded && sh >= 88;
			}
		};
		resize();
		node.addEventListener('input', resize);
		return {
			destroy: () => node.removeEventListener('input', resize)
		};
	}

	$effect(() => {
		const val = value;
		const node = textarea;
		const isMax = maximized;
		const wasExpanded = expanded;
		if (!node) return;
		if (!val) {
			expanded = false;
			tall = false;
			maximized = false;
			node.style.height = 'auto';
			return;
		}
		if (isMax) {
			node.style.height = '';
			return;
		}
		requestAnimationFrame(() => {
			if (!textarea || maximized) return;
			textarea.style.height = 'auto';
			const sh = textarea.scrollHeight;
			textarea.style.height = `${Math.min(sh, 160)}px`;
			const shouldExpand = wasExpanded || val.includes('\n') || sh > 44;
			if (shouldExpand && !expanded) {
				expanded = true;
				requestAnimationFrame(() => {
					if (!textarea || maximized) return;
					textarea.style.height = 'auto';
					const expandedSh = textarea.scrollHeight;
					textarea.style.height = `${Math.min(expandedSh, 160)}px`;
					tall = expandedSh >= 88;
				});
			} else {
				tall = shouldExpand && sh >= 88;
			}
		});
	});

	function hasFiles(event: DragEvent) {
		return Array.from(event.dataTransfer?.types ?? []).includes('Files');
	}

	// The desktop WebView's runtime listens on <html> and forces dropEffect to
	// "none" for file drags; claim the drag here so the composer stays a drop zone.
	function acceptFileDrag(event: DragEvent) {
		event.preventDefault();
		event.stopPropagation();
		if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
	}

	function toggleMaximized() {
		maximized = !maximized;
		if (!maximized && textarea) {
			requestAnimationFrame(() => {
				if (!textarea) return;
				textarea.style.height = 'auto';
				textarea.style.height = `${Math.min(textarea.scrollHeight, 160)}px`;
			});
		} else if (maximized && textarea) {
			textarea.style.height = '';
		}
		textarea?.focus();
	}
</script>

<div
	role="group"
	class={cn('mx-auto flex w-full max-w-4xl flex-col', maximized && 'min-h-0 flex-1')}
	ondragenter={(event) => {
		if (!hasFiles(event)) return;
		acceptFileDrag(event);
	}}
	ondragover={(event) => {
		if (!hasFiles(event)) return;
		acceptFileDrag(event);
		dragOver = true;
	}}
	ondragleave={(event) => {
		event.preventDefault();
		const next = event.relatedTarget as Node | null;
		if (next && event.currentTarget.contains(next)) return;
		dragOver = false;
	}}
	ondrop={(event) => {
		event.preventDefault();
		event.stopPropagation();
		dragOver = false;
		onFilesDrop?.(event.dataTransfer?.files);
	}}
>
	{#if listening}
		<div class="order-1 mb-1.5 flex justify-center">
			<span
				class="inline-flex items-center gap-1.5 rounded-full border border-destructive/30 bg-destructive/10 px-2.5 py-1 text-[11px] font-medium text-destructive"
			>
				<span class="size-1.5 animate-pulse rounded-full bg-destructive"></span>
				{t('myaaw.chat.speech_listening')}
			</span>
		</div>
	{/if}

	{#if tray && showTray}
		<div
			class={cn(
				// Inset by the attach/send button (size-11|12) plus the row gap so the
				// tray lines up with the composer box instead of the + button.
				'order-2 mb-2 ml-[3.125rem] rounded-2xl border bg-card shadow-sm terminal:rounded-none sm:ml-[3.5rem] frost-card',
				trayFullWidth
					? 'mr-[3.125rem] sm:mr-[3.5rem]'
					: 'w-fit max-w-[calc(100%-6.25rem)] sm:max-w-[calc(100%-7rem)]'
			)}
		>
			{@render tray()}
		</div>
	{/if}

	<div class={cn('order-3 flex items-end gap-1.5 sm:gap-2', maximized && 'min-h-0 flex-1')}>
		<input
			bind:this={fileInput}
			type="file"
			{accept}
			multiple
			class="hidden"
			onchange={onFileInput}
		/>
		<DropdownMenu.Root bind:open={attachMenuOpen}>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<button
						{...props}
						type="button"
						class={cn(
							'grid size-11 shrink-0 place-items-center rounded-full border bg-card text-muted-foreground shadow-sm transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none sm:size-12 frost-card',
							attachMenuOpen && 'bg-muted text-foreground',
							dragOver && 'border-ring ring-2 ring-ring/30'
						)}
						aria-label={t('myaaw.chat.attach')}
						title={t('myaaw.chat.attach')}
					>
						<Plus
							class={cn('h-5 w-5 transition-transform duration-150', attachMenuOpen && 'rotate-45')}
						/>
					</button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="start" side="top" class="w-60">
				<DropdownMenu.Item
					class="gap-2.5 py-2"
					disabled={attachDisabled}
					onclick={() => fileInput?.click()}
				>
					<Paperclip class="h-4 w-4 shrink-0 text-muted-foreground" />
					<span class="min-w-0 flex-1 truncate">{t('myaaw.chat.attach')}</span>
					<DropdownMenu.Shortcut>
						{formatShortcut('mod+shift+f')}
					</DropdownMenu.Shortcut>
				</DropdownMenu.Item>
				{#if showProject}
					<DropdownMenu.Separator />
					<DropdownMenu.Item class="gap-2.5 py-2" onclick={() => onProjectClick?.()}>
						{#if hasGit}
							<FolderGit2
								class={cn(
									'h-4 w-4 shrink-0',
									workingDir ? 'text-primary' : 'text-muted-foreground'
								)}
							/>
						{:else}
							<FolderOpen
								class={cn(
									'h-4 w-4 shrink-0',
									workingDir ? 'text-primary' : 'text-muted-foreground'
								)}
							/>
						{/if}
						<span class="min-w-0 flex-1 truncate">
							{workingDir ? workingDirName : t('myaaw.workspace.attach_button')}
						</span>
						{#if workingDir && gitBranch}
							<span
								class="inline-flex max-w-20 shrink-0 items-center gap-0.5 rounded-full bg-primary/10 px-1.5 py-0.5 font-mono text-[10px] leading-none text-primary/90"
							>
								<GitBranch class="h-2.5 w-2.5 shrink-0" />
								<span class="min-w-0 truncate">{gitBranch}</span>
							</span>
						{/if}
					</DropdownMenu.Item>
					{#if workingDir}
						<DropdownMenu.Item class="gap-2.5 py-2" onclick={() => onToggleTerminal?.()}>
							<SquareTerminal
								class={cn(
									'h-4 w-4 shrink-0',
									terminalOpen ? 'text-primary' : 'text-muted-foreground'
								)}
							/>
							<span class="min-w-0 flex-1 truncate">
								{t('myaaw.workspace.open_terminal')}
							</span>
							{#if terminalOpen}
								<Check class="h-3.5 w-3.5 shrink-0 text-primary" />
							{/if}
						</DropdownMenu.Item>
					{/if}
				{/if}
			</DropdownMenu.Content>
		</DropdownMenu.Root>

		<div
			class={cn(
				'@container relative flex min-h-11 min-w-0 flex-1 border bg-card shadow-sm transition-colors terminal:rounded-none sm:min-h-12 frost-card',
				maximized
					? 'min-h-0 flex-col items-stretch self-stretch rounded-2xl px-3 pt-1.5 pb-2'
					: expanded
						? 'flex-col items-stretch rounded-[1.75rem] px-3 pt-1 pb-1.5'
						: 'items-center gap-1 rounded-[1.75rem] pr-1.5 pl-2.5',
				dragOver && 'border-ring ring-2 ring-ring/30'
			)}
		>
			{#if tall || maximized}
				<button
					type="button"
					class="absolute top-2.5 right-2.5 z-10 grid size-7 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
					onclick={toggleMaximized}
					aria-label={maximized
						? t('myaaw.chat.composer_collapse')
						: t('myaaw.chat.composer_expand')}
					title={maximized ? t('myaaw.chat.composer_collapse') : t('myaaw.chat.composer_expand')}
					aria-pressed={maximized}
				>
					{#if maximized}
						<Minimize2 class="h-3.5 w-3.5" />
					{:else}
						<Maximize2 class="h-3.5 w-3.5" />
					{/if}
				</button>
			{/if}
			<textarea
				bind:this={textarea}
				bind:value
				use:autosize
				oninput={onInput}
				onkeydown={onKeydown}
				onpaste={onPaste}
				onclick={onClick}
				rows={1}
				{placeholder}
				class={cn(
					'block w-full resize-none overflow-y-auto bg-transparent px-1 py-2.5 text-sm leading-5 outline-none [scrollbar-width:none] placeholder:text-muted-foreground [-ms-overflow-style:none] [&::-webkit-scrollbar]:hidden',
					maximized
						? 'min-h-0 flex-1'
						: expanded
							? 'max-h-40 min-h-9 flex-none sm:min-h-10'
							: 'max-h-40 min-h-9 flex-1 sm:min-h-10',
					expanded && 'pb-1.5',
					(tall || maximized) && 'pr-9'
				)}
			></textarea>
			{#if controls}
				<div
					class={cn(
						'flex shrink-0 items-center gap-0.5 sm:gap-1',
						expanded || maximized ? 'justify-end pt-1' : 'mb-[7px] self-end'
					)}
				>
					{@render controls()}
				</div>
			{/if}
		</div>

		{#if streaming && onStop}
			<Button
				size="icon"
				variant="destructive"
				class="size-11 shrink-0 rounded-full sm:size-12"
				onclick={onStop}
				aria-label={t('myaaw.chat.stop')}
				title={t('myaaw.chat.stop')}
			>
				<Square class="h-4 w-4" />
			</Button>
		{:else if canSend || sending}
			<Button
				size="icon"
				class="size-11 shrink-0 rounded-full shadow-md sm:size-12"
				disabled={!canSend || sending}
				onclick={onSend}
				aria-label={t('myaaw.chat.send')}
				title={t('myaaw.chat.send')}
			>
				{#if sending}
					<Loader2 class="size-5 animate-spin" />
				{:else}
					<Send class="size-5 -rotate-45" />
				{/if}
			</Button>
		{:else if onToggleSpeech}
			<button
				type="button"
				class={cn(
					'grid size-11 shrink-0 place-items-center rounded-full border bg-card text-muted-foreground shadow-sm transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none sm:size-12 frost-card',
					listening && 'text-destructive'
				)}
				onclick={onToggleSpeech}
				aria-pressed={listening}
				aria-label={listening ? t('myaaw.chat.speech_stop') : t('myaaw.chat.speech_start')}
				aria-keyshortcuts="Control+Shift+Space Meta+Shift+Space"
				title={`${listening ? t('myaaw.chat.speech_stop') : t('myaaw.chat.speech_start')} (${formatShortcut('mod+shift+space')})`}
			>
				<Mic class={cn('h-5 w-5', listening && 'animate-pulse')} />
			</button>
		{:else}
			<Button
				size="icon"
				class="size-11 shrink-0 rounded-full shadow-md sm:size-12"
				disabled
				onclick={onSend}
				aria-label={t('myaaw.chat.send')}
				title={t('myaaw.chat.send')}
			>
				<Send class="size-5 -rotate-45" />
			</Button>
		{/if}
	</div>

	{#if footer}
		{@render footer()}
	{/if}
</div>
