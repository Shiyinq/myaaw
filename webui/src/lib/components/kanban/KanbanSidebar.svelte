<script lang="ts">
	import { FolderKanban, ShieldAlert } from 'lucide-svelte';
	import TeamsAvatar from '$lib/components/teams/TeamsAvatar.svelte';
	import { listActors, resolveActor } from './actors';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { kanbanStore } from '$lib/stores/kanban.svelte';

	let { onClose }: { onClose: () => void } = $props();
	const { t } = useTranslation();

	const colorDots: Record<string, string> = {
		violet: 'bg-violet-500',
		bleu: 'bg-blue-500',
		vert: 'bg-emerald-500',
		ambre: 'bg-amber-500',
		rose: 'bg-rose-500',
		turquoise: 'bg-teal-500'
	};

	const scopedCards = $derived(kanbanStore.activeCards);

	const statusCounts = $derived({
		backlog: scopedCards.filter((card) => card.status === 'backlog').length,
		todo: scopedCards.filter((card) => card.status === 'todo').length,
		in_progress: scopedCards.filter((card) => card.status === 'in_progress').length,
		blocked: scopedCards.filter((card) => card.status === 'blocked').length,
		review: scopedCards.filter((card) => card.status === 'review').length,
		done: scopedCards.filter((card) => card.status === 'done').length
	});

	const assignees = $derived.by(() => {
		const countById = new Map<string, number>();
		for (const card of scopedCards) {
			if (!card.assignee) continue;
			countById.set(card.assignee, (countById.get(card.assignee) ?? 0) + 1);
		}
		const all = listActors(false);
		const seen = new Set(all.map((actor) => actor.id));
		const extras = [...countById.keys()]
			.filter((id) => !seen.has(id))
			.map((id) => resolveActor(id));
		return [...all, ...extras]
			.map((actor) => ({ actor, count: countById.get(actor.id) ?? 0 }))
			.sort((a, b) => b.count - a.count || a.actor.name.localeCompare(b.actor.name));
	});
</script>

<div class="flex min-h-0 flex-1 flex-col overflow-hidden">
	<!-- Projects switcher -->
	<div class="shrink-0 space-y-1.5 border-b p-3">
		<div class="flex items-center justify-between px-1">
			<p class="text-xs font-semibold text-foreground">{t('myaaw.kanban.projects_heading')}</p>
			{#if kanbanStore.activeProjectId}
				<a
					href="/app/cockpit/kanban"
					class="text-[11px] font-medium text-primary hover:underline"
					onclick={onClose}
				>
					{t('myaaw.kanban.all_projects')}
				</a>
			{/if}
		</div>
		<ul class="max-h-40 space-y-0.5 overflow-y-auto">
			{#each kanbanStore.projects as project (project.id)}
				{@const active = kanbanStore.activeProjectId === project.id}
				{@const count = kanbanStore.cardsForProject(project.id).length || project.totalCards}
				{@const pendingCount = kanbanStore.pendingApprovalsForProject(project.id).length}
				<li>
					<a
						href={`/app/cockpit/kanban/${encodeURIComponent(project.id)}`}
						class={[
							'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors',
							active
								? 'bg-accent font-medium text-accent-foreground'
								: 'text-muted-foreground hover:bg-muted hover:text-foreground'
						]}
						onclick={onClose}
					>
						<span class={['size-2 shrink-0 rounded-full', colorDots[project.color] ?? 'bg-primary']}
						></span>
						<span class="min-w-0 flex-1 truncate">{project.name}</span>
						{#if pendingCount > 0}
							<span
								class="inline-flex shrink-0 items-center gap-0.5 rounded-full bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-amber-700 tabular-nums dark:text-amber-300"
							>
								<ShieldAlert class="size-2.5" />
								{pendingCount}
							</span>
						{/if}
						<span
							class="shrink-0 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
						>
							{count}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	</div>

	{#if kanbanStore.activeProject}
		<!-- Active project board status -->
		<div class="shrink-0 space-y-2 border-b p-3">
			<p class="px-1 text-xs font-semibold text-foreground">{t('myaaw.kanban.board_summary')}</p>
			<div class="grid grid-cols-2 gap-1.5 text-[11px]">
				<div class="flex items-center justify-between rounded-md bg-muted/40 px-2 py-1">
					<span class="inline-flex items-center gap-1.5 text-muted-foreground">
						<span class="size-2 rounded-full bg-stone-400"></span>
						{t('myaaw.kanban.status_backlog')}
					</span>
					<span class="font-semibold tabular-nums">{statusCounts.backlog}</span>
				</div>
				<div class="flex items-center justify-between rounded-md bg-muted/40 px-2 py-1">
					<span class="inline-flex items-center gap-1.5 text-muted-foreground">
						<span class="size-2 rounded-full bg-slate-400"></span>
						{t('myaaw.kanban.status_todo')}
					</span>
					<span class="font-semibold tabular-nums">{statusCounts.todo}</span>
				</div>
				<div class="flex items-center justify-between rounded-md bg-muted/40 px-2 py-1">
					<span class="inline-flex items-center gap-1.5 text-muted-foreground">
						<span class="size-2 rounded-full bg-blue-500"></span>
						{t('myaaw.kanban.status_in_progress')}
					</span>
					<span class="font-semibold tabular-nums">{statusCounts.in_progress}</span>
				</div>
				<div class="flex items-center justify-between rounded-md bg-muted/40 px-2 py-1">
					<span class="inline-flex items-center gap-1.5 text-muted-foreground">
						<span class="size-2 rounded-full bg-amber-500"></span>
						{t('myaaw.kanban.status_blocked')}
					</span>
					<span class="font-semibold tabular-nums">{statusCounts.blocked}</span>
				</div>
				<div class="flex items-center justify-between rounded-md bg-muted/40 px-2 py-1">
					<span class="inline-flex items-center gap-1.5 text-muted-foreground">
						<span class="size-2 rounded-full bg-purple-500"></span>
						{t('myaaw.kanban.status_review')}
					</span>
					<span class="font-semibold tabular-nums">{statusCounts.review}</span>
				</div>
				<div class="flex items-center justify-between rounded-md bg-muted/40 px-2 py-1">
					<span class="inline-flex items-center gap-1.5 text-muted-foreground">
						<span class="size-2 rounded-full bg-emerald-500"></span>
						{t('myaaw.kanban.status_done')}
					</span>
					<span class="font-semibold tabular-nums">{statusCounts.done}</span>
				</div>
			</div>
		</div>

		<!-- Assignee filter -->
		<div class="flex shrink-0 items-center justify-between px-4 pt-3 pb-1.5">
			<h2 class="text-xs font-semibold text-foreground">{t('myaaw.kanban.filter_assignee')}</h2>
			{#if kanbanStore.assigneeFilter}
				<button
					type="button"
					class="text-[11px] font-medium text-primary hover:underline"
					onclick={() => kanbanStore.clearAssigneeFilter()}
				>
					{t('myaaw.kanban.clear_filter')}
				</button>
			{/if}
		</div>

		<ul class="min-h-0 flex-1 space-y-0.5 overflow-y-auto px-2 pb-3">
			{#each assignees as item (item.actor.id)}
				{@const active = kanbanStore.assigneeFilter === item.actor.id}
				<li>
					<button
						type="button"
						class={[
							'flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition-colors',
							active
								? 'bg-accent font-medium text-accent-foreground'
								: 'text-muted-foreground hover:bg-muted hover:text-foreground'
						]}
						onclick={() => {
							kanbanStore.setAssigneeFilter(item.actor.id);
							onClose();
						}}
					>
						<TeamsAvatar node={item.actor} size={24} />
						<span class="min-w-0 flex-1 truncate">{item.actor.name}</span>
						{#if item.count > 0}
							<span
								class="shrink-0 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
							>
								{item.count}
							</span>
						{/if}
					</button>
				</li>
			{/each}
		</ul>
	{:else}
		<div class="p-4 text-xs leading-relaxed text-muted-foreground">
			<div class="flex items-start gap-2 rounded-lg border border-dashed p-3">
				<FolderKanban class="mt-0.5 size-4 shrink-0" />
				<p>{t('myaaw.kanban.pick_project_hint')}</p>
			</div>
		</div>
	{/if}
</div>
