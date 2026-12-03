<script lang="ts">
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { ChevronDown, ChevronRight, Loader2, Search, ShieldAlert } from 'lucide-svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { kanbanStore } from '$lib/stores/kanban.svelte';

	let {
		bounded = false,
		showAllLink = true,
		onClose
	}: {
		/** When true (inside KanbanSidebar), caps height so board status & assignees stay visible. */
		bounded?: boolean;
		showAllLink?: boolean;
		onClose: () => void;
	} = $props();

	const { t } = useTranslation();

	let collapsed = $state(false);
	let query = $state(kanbanStore.projectsSearch);
	let searchTimer: ReturnType<typeof setTimeout> | null = null;

	onDestroy(() => {
		if (searchTimer) clearTimeout(searchTimer);
	});

	function handleQueryInput(value: string) {
		query = value;
		if (
			!kanbanStore.projectsHasMore &&
			!kanbanStore.projectsSearch &&
			kanbanStore.projectsTotal <= kanbanStore.projects.length
		) {
			return;
		}
		if (searchTimer) clearTimeout(searchTimer);
		if (value.trim() === '') {
			kanbanStore.setProjectsSearch('');
			void kanbanStore.fetchProjects({ q: '', offset: 0 });
			return;
		}
		searchTimer = setTimeout(() => {
			searchTimer = null;
			kanbanStore.setProjectsSearch(value);
			void kanbanStore.fetchProjects({ q: value, offset: 0 });
		}, 220);
	}

	const colorDots: Record<string, string> = {
		violet: 'bg-violet-500',
		bleu: 'bg-blue-500',
		vert: 'bg-emerald-500',
		ambre: 'bg-amber-500',
		rose: 'bg-rose-500',
		turquoise: 'bg-teal-500'
	};

	const onKanbanBoard = $derived(page.url.pathname.startsWith('/app/cockpit/kanban/'));
	const showSearch = $derived(
		kanbanStore.projectsTotal > 6 || kanbanStore.projects.length > 6 || Boolean(query.trim())
	);
	const remainingProjects = $derived(
		Math.max(0, kanbanStore.projectsTotal - kanbanStore.projects.length)
	);

	const visibleProjects = $derived.by(() => {
		const q = query.trim().toLowerCase();
		const list = kanbanStore.projects
			.map((project) => ({
				project,
				active: onKanbanBoard && kanbanStore.activeProjectId === project.id,
				count: project.totalCards || kanbanStore.cardsForProject(project.id).length,
				pendingCount: kanbanStore.pendingApprovalsForProject(project.id).length
			}))
			.filter(
				(entry) =>
					!q ||
					entry.project.name.toLowerCase().includes(q) ||
					entry.project.description.toLowerCase().includes(q) ||
					entry.project.workingDir.toLowerCase().includes(q)
			);

		list.sort((a, b) => {
			if (b.pendingCount !== a.pendingCount) return b.pendingCount - a.pendingCount;
			if (a.active !== b.active) return a.active ? -1 : 1;
			if (a.project.isDefault !== b.project.isDefault) return a.project.isDefault ? -1 : 1;
			return a.project.name.localeCompare(b.project.name);
		});
		return list;
	});
</script>

<div
	class={[
		'flex flex-col p-3',
		bounded ? 'shrink-0 border-b' : 'min-h-0 flex-1 overflow-hidden',
		collapsed ? 'pb-2' : 'space-y-1.5'
	]}
>
	<div class="flex shrink-0 items-center justify-between gap-2 px-1">
		<button
			type="button"
			class="inline-flex min-w-0 items-center gap-1 text-xs font-semibold text-foreground transition-colors hover:text-primary"
			aria-expanded={!collapsed}
			onclick={() => (collapsed = !collapsed)}
		>
			{#if collapsed}
				<ChevronRight class="size-3.5 shrink-0" />
			{:else}
				<ChevronDown class="size-3.5 shrink-0" />
			{/if}
			<span class="truncate">{t('myaaw.kanban.projects_heading')}</span>
			{#if collapsed && kanbanStore.projectsTotal > 0}
				<span
					class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
				>
					{kanbanStore.projectsTotal}
				</span>
			{/if}
		</button>
		{#if showAllLink}
			<a
				href="/app/cockpit/kanban"
				class="shrink-0 text-[11px] font-medium text-primary hover:underline"
				onclick={onClose}
			>
				{t('myaaw.kanban.all_projects')}
			</a>
		{/if}
	</div>

	{#if !collapsed}
		{#if showSearch}
			<div class="relative shrink-0 px-0.5">
				<Search
					class="pointer-events-none absolute top-1/2 left-2.5 size-3 -translate-y-1/2 text-muted-foreground"
				/>
				<input
					type="search"
					value={query}
					oninput={(event) => handleQueryInput(event.currentTarget.value)}
					placeholder={t('myaaw.kanban.projects_heading') + '…'}
					class="h-7 w-full rounded-md border bg-background pr-2 pl-7 text-[11px] outline-none focus:ring-2 focus:ring-primary/30"
				/>
			</div>
		{/if}

		{#if !kanbanStore.loaded && kanbanStore.projects.length === 0}
			<div
				role="status"
				aria-label={t('common.loading')}
				class="skeleton-group-delayed space-y-1.5 px-1 py-0.5"
			>
				<div class="flex items-center gap-2 py-1">
					<Skeleton class="size-2 shrink-0 rounded-full" />
					<Skeleton class="h-3.5 flex-1 rounded" />
					<Skeleton class="h-4 w-6 rounded-full" />
				</div>
				<div class="flex items-center gap-2 py-1">
					<Skeleton class="size-2 shrink-0 rounded-full" />
					<Skeleton class="h-3.5 w-2/3 rounded" />
					<Skeleton class="ml-auto h-4 w-6 rounded-full" />
				</div>
			</div>
		{:else}
			<ul class={['space-y-0.5 overflow-y-auto', bounded ? 'max-h-40' : 'min-h-0 flex-1']}>
				{#each visibleProjects as entry (entry.project.id)}
					<li>
						<a
							href={`/app/cockpit/kanban/${encodeURIComponent(entry.project.id)}`}
							class={[
								'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors',
								entry.active
									? 'bg-accent font-medium text-accent-foreground'
									: 'text-muted-foreground hover:bg-muted hover:text-foreground'
							]}
							onclick={onClose}
						>
							<span
								class={[
									'size-2 shrink-0 rounded-full',
									colorDots[entry.project.color] ?? 'bg-primary'
								]}
							></span>
							<span class="min-w-0 flex-1 truncate">{entry.project.name}</span>
							{#if entry.pendingCount > 0}
								<span
									class="inline-flex shrink-0 items-center gap-0.5 rounded-full bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-amber-700 tabular-nums dark:text-amber-300"
								>
									<ShieldAlert class="size-2.5" />
									{entry.pendingCount}
								</span>
							{/if}
							<span
								class="shrink-0 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
							>
								{entry.count}
							</span>
						</a>
					</li>
				{/each}
				{#if kanbanStore.projectsHasMore}
					<li class="pt-1">
						<button
							type="button"
							data-kanban-sidebar-load-more-projects
							disabled={kanbanStore.loadingMoreProjects}
							class="flex w-full items-center justify-center gap-1 rounded-md border border-dashed px-2 py-1 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-60"
							onclick={() => void kanbanStore.loadMoreProjects()}
						>
							{#if kanbanStore.loadingMoreProjects}
								<Loader2 class="size-3 animate-spin" />
							{/if}
							<span>{t('myaaw.kanban.load_more_projects', { count: remainingProjects })}</span>
						</button>
					</li>
				{/if}
			</ul>
		{/if}
	{/if}
</div>
