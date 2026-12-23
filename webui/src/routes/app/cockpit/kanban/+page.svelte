<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import {
		ArrowUpRight,
		FolderKanban,
		FolderOpen,
		Loader2,
		Plus,
		Search,
		Trash2
	} from 'lucide-svelte';
	import KanbanProjectDialog from '$lib/components/kanban/KanbanProjectDialog.svelte';
	import { resolveActor } from '$lib/components/kanban/actors';
	import TeamsAvatar from '$lib/components/teams/TeamsAvatar.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { askConfirm } from '$lib/stores/confirm.svelte';
	import { kanbanStore, type KanbanProject } from '$lib/stores/kanban.svelte';

	const { t } = useTranslation();

	let createProjectOpen = $state(false);
	let projectQuery = $state('');
	let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null;

	onDestroy(() => {
		if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
	});

	function handleProjectQueryInput(value: string) {
		projectQuery = value;
		if (
			!kanbanStore.projectsHasMore &&
			!kanbanStore.projectsSearch &&
			kanbanStore.projectsTotal <= kanbanStore.projects.length
		) {
			return;
		}
		if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
		if (value.trim() === '') {
			kanbanStore.setProjectsSearch('');
			void kanbanStore.fetchProjects({ q: '', offset: 0 });
			return;
		}
		searchDebounceTimer = setTimeout(() => {
			searchDebounceTimer = null;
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

	const filteredProjects = $derived.by(() => {
		const q = projectQuery.trim().toLowerCase();
		if (!q) return kanbanStore.projects;
		return kanbanStore.projects.filter(
			(project) =>
				project.name.toLowerCase().includes(q) ||
				project.description.toLowerCase().includes(q) ||
				project.workingDir.toLowerCase().includes(q)
		);
	});

	const totalProjectsBadge = $derived(
		kanbanStore.projectsHasMore || kanbanStore.projectsSearch
			? kanbanStore.projectsTotal
			: filteredProjects.length
	);
	const remainingProjects = $derived(
		Math.max(0, kanbanStore.projectsTotal - kanbanStore.projects.length)
	);

	function projectStats(project: KanbanProject) {
		const counts = project.cardCounts ?? {};
		const hasServerCounts = (project.totalCards ?? 0) > 0 || Object.keys(counts).length > 0;
		if (hasServerCounts) {
			return {
				total: project.totalCards ?? 0,
				backlog: counts.backlog ?? 0,
				todo: counts.todo ?? 0,
				in_progress: counts.in_progress ?? 0,
				blocked: counts.blocked ?? 0,
				review: counts.review ?? 0,
				done: counts.done ?? 0,
				assignees: (project.assignees ?? []).slice(0, 4)
			};
		}
		const loadedCards = kanbanStore.cardsForProject(project.id);
		const assignees = [...new Set(loadedCards.map((card) => card.assignee).filter(Boolean))].slice(
			0,
			4
		);
		return {
			total: loadedCards.length,
			backlog: loadedCards.filter((c) => c.status === 'backlog').length,
			todo: loadedCards.filter((c) => c.status === 'todo').length,
			in_progress: loadedCards.filter((c) => c.status === 'in_progress').length,
			blocked: loadedCards.filter((c) => c.status === 'blocked').length,
			review: loadedCards.filter((c) => c.status === 'review').length,
			done: loadedCards.filter((c) => c.status === 'done').length,
			assignees
		};
	}

	function openProject(projectId: string) {
		void goto(`/app/cockpit/kanban/${encodeURIComponent(projectId)}`);
	}

	async function handleDeleteProject(event: MouseEvent, project: KanbanProject) {
		event.stopPropagation();
		if (project.isDefault) return;
		const confirmed = await askConfirm({
			title: t('myaaw.kanban.delete_project_title'),
			message: t('myaaw.kanban.delete_project_confirm', { name: project.name }),
			confirmText: t('myaaw.kanban.delete_project_action'),
			variant: 'destructive'
		});
		if (confirmed) await kanbanStore.removeProject(project.id);
	}

	onMount(() => {
		kanbanStore.exitProject();
		kanbanStore.setProjectsSearch('');
		void kanbanStore.fetchOverview();
	});
</script>

<div class="relative flex h-full min-h-0 flex-col overflow-hidden">
	<!-- Project picker toolbar: matches unified iOS 26 Liquid Glass header on mobile, frosted pill bar on desktop -->
	<div
		class="mobile-top-chrome relative z-30 flex shrink-0 flex-wrap items-center gap-2 px-3 pt-[calc(var(--safe-top)+(var(--mobile-header-h)-2.5rem)/2)] pb-2 sm:px-4 md:min-h-16 md:py-2.5 lg:px-6"
	>
		<!-- Reserves symmetric space for the floating left mascot Liquid Glass circle on mobile -->
		<span class="size-10 shrink-0 md:hidden" aria-hidden="true"></span>
		<div class="flex min-w-0 flex-1 justify-center md:flex-none md:justify-start">
			<div
				class="inline-flex max-w-[min(100%,14rem)] items-center gap-2 md:h-11 md:max-w-full md:rounded-full md:border md:border-border/75 md:bg-card/85 md:px-4 md:shadow-sm md:backdrop-blur-md terminal:rounded-none md:frost-card"
			>
				<h1
					class="truncate text-[length:var(--mobile-nav-title)] font-semibold tracking-[-0.015em] text-foreground md:text-sm md:tracking-tight"
				>
					{t('myaaw.cockpit.kanban')}
				</h1>
				<span
					class="hidden rounded-full bg-muted/80 px-2 py-0.5 text-[11px] font-medium text-muted-foreground tabular-nums md:inline"
				>
					{totalProjectsBadge}
				</span>
			</div>
		</div>

		<div class="relative order-last mt-1 w-full sm:order-none sm:mt-0 sm:ml-auto sm:w-64">
			<Search
				class="pointer-events-none absolute top-1/2 left-3.5 z-10 size-3.5 -translate-y-1/2 text-muted-foreground"
			/>
			<input
				type="search"
				class="h-10 w-full rounded-full border border-border/75 bg-card/85 pr-4 pl-9 text-base shadow-sm backdrop-blur-md outline-none transition-colors focus:border-ring focus:ring-2 focus:ring-ring/30 terminal:rounded-none md:h-11 md:text-[13px] frost-card"
				placeholder={t('myaaw.kanban.search_projects')}
				value={projectQuery}
				oninput={(event) => handleProjectQueryInput(event.currentTarget.value)}
			/>
		</div>

		<div class="flex shrink-0 items-center justify-end gap-1.5 sm:gap-2 md:ml-0">
			<button
				type="button"
				class="mobile-press inline-flex size-10 shrink-0 items-center justify-center gap-2 rounded-full bg-primary text-[13px] font-medium text-primary-foreground shadow-sm transition-opacity hover:opacity-90 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none terminal:rounded-none sm:w-auto sm:px-4 md:h-11"
				onclick={() => (createProjectOpen = true)}
				aria-label={t('myaaw.kanban.new_project')}
				title={t('myaaw.kanban.new_project')}
			>
				<Plus class="size-[18px] shrink-0 sm:size-3.5" />
				<span class="hidden sm:inline">{t('myaaw.kanban.new_project')}</span>
			</button>
		</div>
	</div>

	<div class="min-h-0 flex-1 overflow-y-auto p-4 md:p-6">
		<div class="mx-auto w-full max-w-5xl space-y-5">
			<div>
				<h2 class="text-lg font-semibold tracking-tight text-foreground">
					{t('myaaw.kanban.choose_project_title')}
				</h2>
				<p class="mt-0.5 text-sm text-muted-foreground">
					{t('myaaw.kanban.choose_project_subtitle')}
				</p>
			</div>

			{#if !kanbanStore.loaded && kanbanStore.projects.length === 0}
				<div
					role="status"
					aria-label={t('common.loading')}
					class="skeleton-group-delayed grid gap-4 sm:grid-cols-2 xl:grid-cols-3"
				>
					{#each [0, 1, 2] as idx (idx)}
						<div
							class="flex min-h-44 flex-col justify-between rounded-xl border bg-card p-4 shadow-xs"
						>
							<div class="space-y-3">
								<div class="flex items-center gap-2.5">
									<Skeleton class="size-9 shrink-0 rounded-lg" />
									<div class="min-w-0 flex-1 space-y-1.5">
										<Skeleton class="h-4 w-28 rounded" />
										<Skeleton class="h-3 w-40 rounded" />
									</div>
								</div>
								<div class="flex flex-wrap gap-1.5">
									<Skeleton class="h-5 w-16 rounded-full" />
									<Skeleton class="h-5 w-20 rounded-full" />
									<Skeleton class="h-5 w-16 rounded-full" />
								</div>
							</div>
							<div class="flex items-center justify-between border-t border-border/50 pt-3">
								<Skeleton class="h-5 w-20 rounded-full" />
								<Skeleton class="h-4 w-20 rounded" />
							</div>
						</div>
					{/each}
				</div>
			{:else}
				<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
					{#each filteredProjects as project (project.id)}
						{@const stats = projectStats(project)}
						<div
							role="button"
							tabindex="0"
							data-kanban-project={project.id}
							class="group relative flex cursor-pointer flex-col justify-between rounded-xl border bg-card p-4 text-left shadow-xs transition-all hover:border-primary/50 hover:shadow-sm focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
							onclick={() => openProject(project.id)}
							onkeydown={(event) => {
								if (event.key === 'Enter' || event.key === ' ') {
									event.preventDefault();
									openProject(project.id);
								}
							}}
						>
							<div>
								<div class="flex items-start justify-between gap-2">
									<div class="flex min-w-0 items-center gap-2.5">
										<span
											class="grid size-9 shrink-0 place-items-center rounded-lg bg-muted/70 text-foreground"
										>
											<FolderKanban class="size-4" />
										</span>
										<div class="min-w-0">
											<div class="flex items-center gap-1.5">
												<span
													class={[
														'size-2 shrink-0 rounded-full',
														colorDots[project.color] ?? 'bg-primary'
													]}
												></span>
												<h3 class="truncate text-sm font-semibold text-foreground">
													{project.name}
												</h3>
												{#if project.isDefault}
													<span
														class="shrink-0 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
													>
														{t('myaaw.kanban.default_badge')}
													</span>
												{/if}
											</div>
											{#if project.workingDir}
												<p
													class="mt-0.5 inline-flex max-w-full items-center gap-1 font-mono text-[11px] text-muted-foreground"
													title={project.workingDir}
												>
													<FolderOpen class="size-3 shrink-0" />
													<span class="truncate">{project.workingDir}</span>
												</p>
											{/if}
										</div>
									</div>

									{#if !project.isDefault}
										<button
											type="button"
											aria-label={t('myaaw.kanban.delete_project_action')}
											title={t('myaaw.kanban.delete_project_action')}
											class="grid size-7 shrink-0 place-items-center rounded-md text-muted-foreground opacity-70 transition-colors hover:bg-destructive/10 hover:text-destructive group-hover:opacity-100"
											onclick={(event) => void handleDeleteProject(event, project)}
										>
											<Trash2 class="size-3.5" />
										</button>
									{/if}
								</div>

								{#if project.description}
									<p class="mt-3 line-clamp-2 text-xs leading-relaxed text-muted-foreground">
										{project.description}
									</p>
								{/if}

								<!-- Mini status counts -->
								<div class="mt-3.5 flex flex-wrap items-center gap-1.5 text-[11px]">
									{#if stats.backlog > 0}
										<span
											class="inline-flex items-center gap-1 rounded-full bg-muted/60 px-2 py-0.5 text-muted-foreground tabular-nums"
										>
											<span class="size-1.5 rounded-full bg-stone-400"></span>
											{stats.backlog}
											{t('myaaw.kanban.status_backlog')}
										</span>
									{/if}
									<span
										class="inline-flex items-center gap-1 rounded-full bg-muted/60 px-2 py-0.5 text-muted-foreground tabular-nums"
									>
										<span class="size-1.5 rounded-full bg-slate-400"></span>
										{stats.todo}
										{t('myaaw.kanban.status_todo')}
									</span>
									<span
										class="inline-flex items-center gap-1 rounded-full bg-muted/60 px-2 py-0.5 text-muted-foreground tabular-nums"
									>
										<span class="size-1.5 rounded-full bg-blue-500"></span>
										{stats.in_progress}
										{t('myaaw.kanban.status_in_progress')}
									</span>
									{#if stats.blocked > 0}
										<span
											class="inline-flex items-center gap-1 rounded-full bg-amber-500/10 px-2 py-0.5 text-amber-700 tabular-nums dark:text-amber-400"
										>
											<span class="size-1.5 rounded-full bg-amber-500"></span>
											{stats.blocked}
											{t('myaaw.kanban.status_blocked')}
										</span>
									{/if}
									{#if stats.review > 0}
										<span
											class="inline-flex items-center gap-1 rounded-full bg-purple-500/10 px-2 py-0.5 text-purple-700 tabular-nums dark:text-purple-400"
										>
											<span class="size-1.5 rounded-full bg-purple-500"></span>
											{stats.review}
											{t('myaaw.kanban.status_review')}
										</span>
									{/if}
									<span
										class="inline-flex items-center gap-1 rounded-full bg-muted/60 px-2 py-0.5 text-muted-foreground tabular-nums"
									>
										<span class="size-1.5 rounded-full bg-emerald-500"></span>
										{stats.done}
										{t('myaaw.kanban.status_done')}
									</span>
								</div>
							</div>

							<div
								class="mt-4 flex items-center justify-between gap-2 border-t border-border/50 pt-3"
							>
								<div class="flex items-center -space-x-1.5">
									{#each stats.assignees as actorId (actorId)}
										<span class="rounded-full ring-2 ring-card">
											<TeamsAvatar node={resolveActor(actorId)} size={22} />
										</span>
									{:else}
										<span class="text-[11px] text-muted-foreground">
											{t('myaaw.kanban.cards_count', { count: stats.total })}
										</span>
									{/each}
								</div>
								<span
									class="inline-flex items-center gap-1 text-xs font-medium text-primary transition-transform group-hover:translate-x-0.5"
								>
									{t('myaaw.kanban.open_board')}
									<ArrowUpRight class="size-3.5" />
								</span>
							</div>
						</div>
					{/each}

					<!-- Add new project card -->
					<button
						type="button"
						class="flex min-h-44 flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border bg-card/40 p-6 text-center text-muted-foreground transition-colors hover:border-primary/50 hover:bg-card hover:text-foreground"
						onclick={() => (createProjectOpen = true)}
					>
						<span class="grid size-10 place-items-center rounded-full bg-muted">
							<Plus class="size-5" />
						</span>
						<span class="text-sm font-medium">{t('myaaw.kanban.new_project')}</span>
						<span class="max-w-52 text-xs text-muted-foreground">
							{t('myaaw.kanban.new_project_card_hint')}
						</span>
					</button>
				</div>

				{#if kanbanStore.projectsHasMore}
					<div class="flex justify-center pt-2">
						<button
							type="button"
							data-kanban-load-more-projects
							disabled={kanbanStore.loadingMoreProjects}
							class="inline-flex h-9 items-center gap-2 rounded-lg border border-border/80 bg-card px-4 text-xs font-medium text-foreground shadow-xs transition-colors hover:bg-muted disabled:opacity-60"
							onclick={() => void kanbanStore.loadMoreProjects()}
						>
							{#if kanbanStore.loadingMoreProjects}
								<Loader2 class="size-3.5 animate-spin" />
							{/if}
							<span>{t('myaaw.kanban.load_more_projects', { count: remainingProjects })}</span>
						</button>
					</div>
				{/if}
			{/if}
		</div>
	</div>
</div>

<KanbanProjectDialog
	bind:open={createProjectOpen}
	onCreated={(project) => openProject(project.id)}
	onClose={() => (createProjectOpen = false)}
/>
