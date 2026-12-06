<script lang="ts">
	import { untrack } from 'svelte';
	import { ChevronDown, ChevronRight, ExternalLink } from 'lucide-svelte';
	import { contextStore } from '$lib/stores/context.svelte';
	import { preferences } from '$lib/stores/preferences.svelte';
	import { teamsStore } from '$lib/stores/teams.svelte';
	import Markdown from '$lib/components/common/Markdown.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import type { ContextFile } from '$lib/types';

	let { agent, view }: { agent: string; view: 'context' | 'tools' | 'skills' } = $props();
	const { t } = useTranslation();

	let selectedPath = $state('');
	let contextLoading = $state(false);
	let contextError = $state(false);
	let contextFiles = $state<ContextFile[]>([]);
	let contextLoadedFor = $state('');

	const summary = $derived(teamsStore.getAgentCapabilities(agent));

	/** Bots mode has no standalone Tools/Skills pages; both live under Plugins. */
	const botsMode = $derived(preferences.value.shellMode === 'bots');
	function manageHref(kind: 'tools' | 'skills'): string {
		const query = `?agent=${encodeURIComponent(agent)}`;
		return botsMode ? `/app/plugins${query}#${kind}` : `/app/${kind}${query}`;
	}

	const enabledTools = $derived.by(() => {
		const data = summary?.tools;
		if (!data) return [];
		return [
			...(data.builtin ?? [])
				.filter((item) => item.enabled)
				.map((item) => ({
					key: `builtin:${item.name}`,
					name: item.name,
					kind: 'builtin' as const
				})),
			...(data.custom ?? [])
				.filter((item) => item.enabled)
				.map((item) => ({ key: `custom:${item.name}`, name: item.name, kind: 'custom' as const })),
			...(data.mcp_servers ?? [])
				.filter((item) => item.enabled)
				.map((item) => ({ key: `mcp:${item.name}`, name: item.name, kind: 'mcp' as const }))
		];
	});

	const enabledSkills = $derived((summary?.skills?.skills ?? []).filter((skill) => skill.enabled));

	function formatSize(bytes: number): string {
		if (bytes < 1024) return `${bytes} B`;
		if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
		return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
	}

	function toolKindLabel(kind: 'builtin' | 'custom' | 'mcp'): string {
		if (kind === 'builtin') return t('myaaw.teams.tool_builtin');
		if (kind === 'custom') return t('myaaw.teams.tool_custom');
		return 'MCP';
	}

	$effect(() => {
		const currentAgent = agent;
		const currentView = view;
		if (!currentAgent) return;
		untrack(() => {
			if (currentView === 'tools' || currentView === 'skills') {
				void teamsStore.ensureAgentCapabilities(currentAgent);
				return;
			}
			if (currentView === 'context' && contextLoadedFor !== currentAgent) {
				selectedPath = '';
				contextLoading = true;
				contextError = false;
				void contextStore
					.fetchList(currentAgent)
					.then((result) => {
						if (agent !== currentAgent) return;
						contextFiles = result.files ?? [];
						contextLoadedFor = currentAgent;
					})
					.catch(() => {
						if (agent !== currentAgent) return;
						contextError = true;
					})
					.finally(() => {
						if (agent === currentAgent) contextLoading = false;
					});
			}
		});
	});
</script>

<div class="space-y-3 text-xs">
	{#if view === 'context'}
		<div class="flex items-center justify-between gap-2">
			<span class="text-[11px] font-medium text-muted-foreground">
				{t('myaaw.teams.readonly_hint')}
			</span>
			<a
				href={`/app/context?agent=${encodeURIComponent(agent)}`}
				class="inline-flex shrink-0 items-center gap-1 text-[11px] font-medium text-primary hover:underline"
			>
				{t('myaaw.teams.manage_link')}
				<ExternalLink class="size-3" />
			</a>
		</div>
		{#if contextLoading}
			<p class="rounded-lg border border-dashed px-3 py-3 text-muted-foreground">
				{t('common.loading')}
			</p>
		{:else if contextError}
			<p class="rounded-lg border border-destructive/30 px-3 py-3 text-destructive">
				{t('common.error')}
			</p>
		{:else}
			<ul class="divide-y divide-border/60 rounded-lg border bg-background/40">
				{#each contextFiles as file (file.path)}
					{@const expanded = selectedPath === file.path}
					<li>
						<button
							type="button"
							class="flex w-full items-center gap-2 px-3 py-2 text-left transition-colors hover:bg-muted/60"
							aria-expanded={expanded}
							onclick={() => (selectedPath = expanded ? '' : file.path)}
						>
							{#if expanded}
								<ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
							{:else}
								<ChevronRight class="size-3.5 shrink-0 text-muted-foreground" />
							{/if}
							<span class="min-w-0 flex-1 truncate font-medium text-foreground">
								{file.path}
							</span>
							<span class="shrink-0 text-[10px] text-muted-foreground tabular-nums">
								{formatSize(file.size)}
							</span>
						</button>
						{#if expanded}
							<div
								class="mx-2.5 mb-2.5 max-h-64 overflow-auto rounded-md border bg-card p-2.5 wrap-anywhere"
							>
								{#await contextStore.fetchFile(agent, file.path)}
									<p class="text-muted-foreground">{t('common.loading')}</p>
								{:then document}
									<Markdown content={document.content} />
								{:catch}
									<p class="text-destructive">{t('common.error')}</p>
								{/await}
							</div>
						{/if}
					</li>
				{:else}
					<li class="px-3 py-3 text-muted-foreground">{t('myaaw.context.empty')}</li>
				{/each}
			</ul>
		{/if}
	{:else if view === 'tools'}
		<div class="flex items-center justify-between gap-2">
			<span class="text-[11px] font-medium text-muted-foreground">
				{summary?.loaded
					? t('myaaw.teams.tools_active_header', { count: enabledTools.length })
					: t('myaaw.teams.readonly_hint')}
			</span>
			<a
				href={manageHref('tools')}
				class="inline-flex shrink-0 items-center gap-1 text-[11px] font-medium text-primary hover:underline"
			>
				{t('myaaw.teams.manage_link')}
				<ExternalLink class="size-3" />
			</a>
		</div>
		{#if !summary || summary.loading}
			<p class="rounded-lg border border-dashed px-3 py-3 text-muted-foreground">
				{t('common.loading')}
			</p>
		{:else if summary.error && enabledTools.length === 0}
			<p class="rounded-lg border border-destructive/30 px-3 py-3 text-destructive">
				{t('common.error')}
			</p>
		{:else}
			<ul class="divide-y divide-border/60 rounded-lg border bg-background/40">
				{#each enabledTools as tool (tool.key)}
					<li class="flex items-center justify-between gap-2 px-3 py-2">
						<span class="min-w-0 flex-1 font-medium text-foreground wrap-anywhere">
							{tool.name}
						</span>
						<span
							class="shrink-0 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
						>
							{toolKindLabel(tool.kind)}
						</span>
					</li>
				{:else}
					<li class="px-3 py-3 text-muted-foreground">{t('myaaw.teams.no_tools')}</li>
				{/each}
			</ul>
		{/if}
	{:else if view === 'skills'}
		<div class="flex items-center justify-between gap-2">
			<span class="text-[11px] font-medium text-muted-foreground">
				{summary?.loaded
					? t('myaaw.teams.skills_active_header', { count: enabledSkills.length })
					: t('myaaw.teams.readonly_hint')}
			</span>
			<a
				href={manageHref('skills')}
				class="inline-flex shrink-0 items-center gap-1 text-[11px] font-medium text-primary hover:underline"
			>
				{t('myaaw.teams.manage_link')}
				<ExternalLink class="size-3" />
			</a>
		</div>
		{#if !summary || summary.loading}
			<p class="rounded-lg border border-dashed px-3 py-3 text-muted-foreground">
				{t('common.loading')}
			</p>
		{:else if summary.error && enabledSkills.length === 0}
			<p class="rounded-lg border border-destructive/30 px-3 py-3 text-destructive">
				{t('common.error')}
			</p>
		{:else}
			<ul class="divide-y divide-border/60 rounded-lg border bg-background/40">
				{#each enabledSkills as skill (skill.name)}
					<li class="px-3 py-2 wrap-anywhere">
						<p class="font-medium text-foreground">{skill.display_name || skill.name}</p>
						{#if skill.description}
							<p class="mt-0.5 leading-relaxed text-muted-foreground">{skill.description}</p>
						{/if}
					</li>
				{:else}
					<li class="px-3 py-3 text-muted-foreground">{t('myaaw.teams.no_skills')}</li>
				{/each}
			</ul>
		{/if}
	{/if}
</div>
