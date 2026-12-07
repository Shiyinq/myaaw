<script lang="ts">
	import EmptyMascot from '$lib/components/common/EmptyMascot.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import {
		AlertTriangle,
		ArrowRight,
		ArrowUpRight,
		Bot,
		CheckCircle2,
		FolderKanban,
		GitBranch,
		Network,
		PanelsTopLeft,
		ShieldAlert
	} from 'lucide-svelte';
	import PendingApprovalCard from '$lib/components/app/PendingApprovalCard.svelte';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import RuntimeBadge from '$lib/components/common/RuntimeBadge.svelte';
	import { resolveActor } from '$lib/components/kanban/actors';
	import { priorityBadgeClass } from '$lib/components/kanban/priority';
	import TeamsAvatar from '$lib/components/teams/TeamsAvatar.svelte';
	import { colorOf } from '$lib/bloub';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { agentSelection } from '$lib/stores';
	import { kanbanStore, type KanbanCard, type KanbanProject } from '$lib/stores/kanban.svelte';
	import { teamsStore } from '$lib/stores/teams.svelte';
	import { formatShortDateTime } from '$lib/utils/format';
	import type { ApprovalDecision } from '$lib/types';

	const { t } = useTranslation();

	const colorDots: Record<string, string> = {
		violet: 'bg-violet-500',
		bleu: 'bg-blue-500',
		vert: 'bg-emerald-500',
		ambre: 'bg-amber-500',
		rose: 'bg-rose-500',
		turquoise: 'bg-teal-500'
	};

	const runningAgents = $derived(agentSelection.agents.filter((agent) => agent.running).length);
	const totalAgents = $derived(agentSelection.agents.length);

	const activeTasksCount = $derived.by(() => {
		if (kanbanStore.overviewCounts) {
			return kanbanStore.overviewCounts.active_cards;
		}
		return kanbanStore.cards.filter(
			(card) =>
				card.status === 'backlog' ||
				card.status === 'todo' ||
				card.status === 'in_progress' ||
				card.status === 'review'
		).length;
	});
	const pendingApprovals = $derived(kanbanStore.pendingApprovals);
	const attentionTasksCount = $derived.by(() => {
		if (kanbanStore.overviewCounts) {
			return kanbanStore.overviewCounts.attention_cards + pendingApprovals.length;
		}
		return (
			kanbanStore.cards.filter((card) => card.status === 'blocked' || card.status === 'failed')
				.length + pendingApprovals.length
		);
	});
	const totalProjectsCount = $derived(
		kanbanStore.overviewCounts?.total_projects ??
			(kanbanStore.projectsTotal || kanbanStore.projects.length)
	);

	const rootRelations = $derived(
		teamsStore.edges
			.filter((edge) => edge.parent === 'user')
			.map((edge) => ({
				edge,
				child: teamsStore.node(edge.child)
			}))
			.filter(
				(entry): entry is { edge: typeof entry.edge; child: NonNullable<typeof entry.child> } =>
					Boolean(entry.child)
			)
	);

	const spotlightCards = $derived.by(() => {
		if (kanbanStore.overviewCounts) {
			return kanbanStore.overviewSpotlight.slice(0, 4);
		}
		return kanbanStore.cards
			.filter(
				(card) =>
					card.status === 'in_progress' ||
					card.status === 'review' ||
					card.status === 'blocked' ||
					card.status === 'failed'
			)
			.slice(0, 4);
	});

	function projectProgress(project: KanbanProject) {
		const counts = project.cardCounts ?? {};
		const hasServerCounts = (project.totalCards ?? 0) > 0 || Object.keys(counts).length > 0;
		if (hasServerCounts) {
			const total = project.totalCards ?? 0;
			const done = counts.done ?? 0;
			const inProgress = counts.in_progress ?? 0;
			const blocked = counts.blocked ?? 0;
			const pct = total > 0 ? Math.round((done / total) * 100) : 0;
			return {
				total,
				done,
				inProgress,
				blocked,
				pct,
				assignees: (project.assignees ?? []).slice(0, 4)
			};
		}
		const list = kanbanStore.cardsForProject(project.id);
		const done = list.filter((c) => c.status === 'done').length;
		const inProgress = list.filter((c) => c.status === 'in_progress').length;
		const blocked = list.filter((c) => c.status === 'blocked').length;
		const pct = list.length > 0 ? Math.round((done / list.length) * 100) : 0;
		const assignees = [...new Set(list.map((card) => card.assignee).filter(Boolean))].slice(0, 4);
		return { total: list.length, done, inProgress, blocked, pct, assignees };
	}

	function openCard(card: KanbanCard) {
		kanbanStore.selectCard(card.id);
		void goto(`/app/cockpit/kanban/${encodeURIComponent(card.projectId)}`);
	}

	function openCardByRef(projectId: string, cardId: string) {
		kanbanStore.selectCard(cardId);
		if (projectId) {
			void goto(`/app/cockpit/kanban/${encodeURIComponent(projectId)}`);
		} else {
			void goto('/app/cockpit/kanban');
		}
	}

	async function handleApprovalDecision(
		cardId: string,
		agentName: string,
		approvalId: string,
		decision: ApprovalDecision
	) {
		await kanbanStore.decideApproval(cardId, agentName, approvalId, decision);
	}

	function statusDotClass(status: KanbanCard['status']): string {
		switch (status) {
			case 'backlog':
				return 'bg-stone-400';
			case 'todo':
				return 'bg-slate-400';
			case 'in_progress':
				return 'bg-blue-500';
			case 'blocked':
				return 'bg-amber-500';
			case 'review':
				return 'bg-purple-500';
			case 'done':
				return 'bg-emerald-500';
			case 'failed':
				return 'bg-red-500';
			case 'cancelled':
				return 'bg-zinc-400';
		}
	}

	onMount(() => {
		teamsStore.hydrate();
		void kanbanStore.fetchOverview();
	});
</script>

<div class="@container mx-auto w-full max-w-6xl space-y-6 pb-8">
	<!-- Hero banner -->
	<section class="relative overflow-hidden rounded-2xl border bg-card p-5 shadow-xs @lg:p-6">
		<div class="flex flex-col gap-5 @2xl:flex-row @2xl:items-center @2xl:justify-between">
			<div class="flex min-w-0 items-center gap-4">
				<span
					class="grid size-14 shrink-0 place-items-center rounded-2xl bg-muted/60 ring-1 ring-border/50"
				>
					<Myaaw mood="attentif" size={44} color={agentSelection.color} />
				</span>
				<div class="min-w-0">
					<h2 class="text-xl font-semibold tracking-tight text-foreground @lg:text-2xl">
						{t('myaaw.cockpit.hero_title')}
					</h2>
					<p class="mt-1 text-sm text-muted-foreground">
						{t('myaaw.cockpit.subtitle')}
					</p>
				</div>
			</div>

			<div class="flex flex-wrap items-center gap-2 @2xl:shrink-0">
				<a
					href="/app/cockpit/teams"
					class="inline-flex h-9 items-center gap-1.5 rounded-lg border bg-background px-3.5 text-xs font-medium text-foreground shadow-xs transition-colors hover:bg-muted"
				>
					<Network class="size-3.5 text-muted-foreground" />
					{t('myaaw.cockpit.open_teams')}
				</a>
				<a
					href="/app/cockpit/kanban"
					class="inline-flex h-9 items-center gap-1.5 rounded-lg bg-primary px-3.5 text-xs font-medium text-primary-foreground shadow-xs transition-opacity hover:opacity-90"
				>
					<PanelsTopLeft class="size-3.5" />
					{t('myaaw.cockpit.open_kanban')}
				</a>
			</div>
		</div>

		<!-- Live KPI metrics -->
		<div class="mt-5 grid gap-2.5 @xs:grid-cols-2 @2xl:grid-cols-4">
			<div class="rounded-xl border bg-muted/25 px-3.5 py-3">
				<p class="text-[11px] font-medium text-muted-foreground">
					{t('myaaw.cockpit.stat_agents')}
				</p>
				<div class="mt-1 flex items-baseline gap-1.5">
					<span class="size-2 rounded-full bg-emerald-500"></span>
					<span class="text-lg font-semibold text-foreground tabular-nums">{runningAgents}</span>
					<span class="text-xs text-muted-foreground tabular-nums">/ {totalAgents}</span>
				</div>
			</div>

			<a
				href="/app/cockpit/teams"
				class="rounded-xl border bg-muted/25 px-3.5 py-3 transition-colors hover:border-primary/40 hover:bg-muted/40"
			>
				<p class="text-[11px] font-medium text-muted-foreground">
					{t('myaaw.cockpit.stat_relations')}
				</p>
				<div class="mt-1 flex items-baseline gap-1.5">
					<span class="text-lg font-semibold text-foreground tabular-nums">
						{teamsStore.edges.length}
					</span>
					<span class="text-xs text-muted-foreground">
						{t('myaaw.cockpit.stat_nodes_meta', { count: teamsStore.nodes.length })}
					</span>
				</div>
			</a>

			<a
				href="/app/cockpit/kanban"
				class="rounded-xl border bg-muted/25 px-3.5 py-3 transition-colors hover:border-primary/40 hover:bg-muted/40"
			>
				<p class="text-[11px] font-medium text-muted-foreground">
					{t('myaaw.cockpit.stat_active_cards')}
				</p>
				<div class="mt-1 flex items-baseline gap-1.5">
					<span class="text-lg font-semibold text-foreground tabular-nums">{activeTasksCount}</span>
					<span class="text-xs text-muted-foreground">
						{t('myaaw.cockpit.stat_projects_meta', { count: totalProjectsCount })}
					</span>
				</div>
			</a>

			<a
				href="/app/cockpit/kanban"
				class={[
					'rounded-xl border px-3.5 py-3 transition-colors',
					attentionTasksCount > 0
						? 'border-amber-500/30 bg-amber-500/8 hover:border-amber-500/50'
						: 'bg-muted/25 hover:border-primary/40 hover:bg-muted/40'
				]}
			>
				<p class="text-[11px] font-medium text-muted-foreground">
					{t('myaaw.cockpit.stat_attention')}
				</p>
				<div class="mt-1 flex items-center gap-1.5">
					{#if attentionTasksCount > 0}
						<AlertTriangle class="size-4 text-amber-600 dark:text-amber-400" />
						<span class="text-lg font-semibold text-amber-700 tabular-nums dark:text-amber-400">
							{attentionTasksCount}
						</span>
					{:else}
						<CheckCircle2 class="size-4 text-emerald-500" />
						<span class="text-sm font-semibold text-emerald-600 dark:text-emerald-400">
							{t('myaaw.cockpit.stat_all_clear')}
						</span>
					{/if}
				</div>
			</a>
		</div>
	</section>

	<!-- Pending tool approvals across all Kanban cards -->
	{#if pendingApprovals.length > 0}
		<section class="rounded-2xl border border-amber-500/40 bg-card p-5 shadow-xs">
			<div class="flex items-center justify-between gap-2">
				<div class="flex items-center gap-2">
					<ShieldAlert class="size-4 text-amber-600 dark:text-amber-400" />
					<h3 class="text-sm font-semibold text-foreground">
						{t('myaaw.cockpit.approvals_section')}
					</h3>
					<span
						class="inline-flex items-center rounded-full bg-amber-500/20 px-2 py-0.5 text-[11px] font-semibold text-amber-700 tabular-nums dark:text-amber-300"
					>
						{pendingApprovals.length}
					</span>
				</div>
				<a
					href="/app/cockpit/kanban"
					class="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
				>
					{t('myaaw.cockpit.open_kanban')}
					<ArrowRight class="size-3.5" />
				</a>
			</div>

			<div class="mt-3.5 space-y-3">
				{#each pendingApprovals as item, index (item.approval.approval_id)}
					<div class="space-y-2 rounded-xl border border-border/70 bg-background/60 p-3">
						<div class="flex flex-wrap items-center justify-between gap-2">
							<button
								type="button"
								class="flex min-w-0 items-center gap-2 text-left transition-colors hover:text-primary"
								onclick={() => openCardByRef(item.projectId, item.cardId)}
							>
								<span
									class="shrink-0 font-mono text-xs font-semibold text-amber-700 dark:text-amber-300"
								>
									{item.cardId}
								</span>
								<span class="min-w-0 truncate text-xs font-semibold text-foreground">
									{item.card?.title ?? item.cardId}
								</span>
								{#if item.projectName}
									<span
										class="shrink-0 rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground"
									>
										{item.projectName}
									</span>
								{/if}
							</button>
							<button
								type="button"
								class="inline-flex shrink-0 items-center gap-1 rounded-md border bg-background px-2.5 py-1 text-[11px] font-medium text-foreground transition-colors hover:bg-muted"
								onclick={() => openCardByRef(item.projectId, item.cardId)}
							>
								<span>{t('myaaw.cockpit.open_card')}</span>
								<ArrowUpRight class="size-3" />
							</button>
						</div>
						<PendingApprovalCard
							approval={{
								approval_id: item.approval.approval_id,
								tool_name: item.approval.tool_name,
								action: item.approval.action,
								args_summary: item.approval.args_summary,
								args: item.approval.args,
								subagent: item.approval.subagent
							}}
							agentName={item.approval.agent}
							queuePosition={index + 1}
							queueTotal={pendingApprovals.length}
							onDecide={(decision) =>
								void handleApprovalDecision(
									item.cardId,
									item.approval.agent,
									item.approval.approval_id,
									decision
								)}
						/>
					</div>
				{/each}
			</div>
		</section>
	{/if}

	<!-- Main 2-column grid -->
	<div class="grid gap-5 @4xl:grid-cols-12">
		<!-- Left column: Kanban projects & active work -->
		<div class="min-w-0 space-y-5 @4xl:col-span-7">
			<!-- Kanban projects -->
			<section class="rounded-2xl border bg-card p-5 shadow-xs">
				<div class="flex items-center justify-between gap-2">
					<div class="flex items-center gap-2">
						<FolderKanban class="size-4 text-muted-foreground" />
						<h3 class="text-sm font-semibold text-foreground">
							{t('myaaw.cockpit.projects_section')}
						</h3>
					</div>
					<a
						href="/app/cockpit/kanban"
						class="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
					>
						{t('myaaw.cockpit.view_all')}
						<ArrowRight class="size-3.5" />
					</a>
				</div>

				<div class="mt-3.5 space-y-2.5">
					{#each kanbanStore.projects as project (project.id)}
						{@const progress = projectProgress(project)}
						<a
							href={`/app/cockpit/kanban/${encodeURIComponent(project.id)}`}
							class="group block rounded-xl border bg-background/60 p-3.5 transition-all hover:border-primary/50 hover:bg-background"
						>
							<div class="flex items-start justify-between gap-3">
								<div class="min-w-0 flex-1">
									<div class="flex items-center gap-2">
										<span
											class={[
												'size-2 shrink-0 rounded-full',
												colorDots[project.color] ?? 'bg-primary'
											]}
										></span>
										<p class="truncate text-sm font-semibold text-foreground">{project.name}</p>
										<span
											class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
										>
											{t('myaaw.kanban.cards_count', { count: progress.total })}
										</span>
									</div>
									{#if project.description}
										<p class="mt-1 line-clamp-1 text-xs text-muted-foreground">
											{project.description}
										</p>
									{/if}
								</div>
								<ArrowUpRight
									class="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-primary"
								/>
							</div>

							<div class="mt-3 flex items-center justify-between gap-3">
								<div class="flex min-w-0 flex-1 items-center gap-2.5">
									<div class="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
										<div
											class="h-full rounded-full bg-emerald-500 transition-all"
											style:width={`${progress.pct}%`}
										></div>
									</div>
									<span class="shrink-0 text-[11px] font-medium text-muted-foreground tabular-nums">
										{progress.done}/{progress.total}
									</span>
								</div>
								<div class="flex shrink-0 items-center -space-x-1.5">
									{#each progress.assignees as actorId (actorId)}
										<span class="rounded-full ring-2 ring-card">
											<TeamsAvatar node={resolveActor(actorId)} size={20} />
										</span>
									{/each}
								</div>
							</div>
						</a>
					{/each}
				</div>
			</section>

			<!-- Active & blocked spotlight -->
			<section class="rounded-2xl border bg-card p-5 shadow-xs">
				<div class="flex items-center justify-between gap-2">
					<div class="flex items-center gap-2">
						<GitBranch class="size-4 text-muted-foreground" />
						<h3 class="text-sm font-semibold text-foreground">
							{t('myaaw.cockpit.active_work_section')}
						</h3>
					</div>
					<span class="text-[11px] text-muted-foreground tabular-nums">
						{spotlightCards.length}
					</span>
				</div>

				{#if spotlightCards.length === 0}
					<p
						class="flex flex-col items-center gap-2 mt-3 rounded-xl border border-dashed px-4 py-5 text-center text-xs text-muted-foreground"
					>
						<EmptyMascot size={64} />
						{t('myaaw.cockpit.no_active_work')}
					</p>
				{:else}
					<ul class="mt-3 divide-y divide-border/60 rounded-xl border bg-background/50">
						{#each spotlightCards as card (card.id)}
							{@const assignee = resolveActor(card.assignee)}
							{@const project = kanbanStore.projectById(card.projectId)}
							{@const cardPendingCount =
								kanbanStore.runStateOf(card.id)?.pending_approvals?.length ?? 0}
							<li>
								<button
									type="button"
									class="flex w-full items-center gap-3 px-3.5 py-2.5 text-left transition-colors hover:bg-muted/50"
									onclick={() => openCard(card)}
								>
									<span class={['size-2 shrink-0 rounded-full', statusDotClass(card.status)]}
									></span>
									<span class="shrink-0 font-mono text-xs text-muted-foreground">{card.id}</span>
									<div class="min-w-0 flex-1">
										<p class="truncate text-xs font-medium text-foreground">{card.title}</p>
										<p class="truncate text-[11px] text-muted-foreground">
											{project?.name ?? card.projectRef} · {t(`myaaw.kanban.status_${card.status}`)}
											{#if card.createdAt}
												· {formatShortDateTime(card.createdAt)}
											{/if}
										</p>
									</div>
									{#if card.priority === 'urgent' || card.priority === 'high'}
										<span
											class={[
												'shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-medium',
												priorityBadgeClass(card.priority)
											]}
										>
											{t(`myaaw.kanban.priority_${card.priority}`)}
										</span>
									{/if}
									{#if cardPendingCount > 0}
										<span
											class="inline-flex shrink-0 items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-700 dark:text-amber-300"
										>
											<ShieldAlert class="size-2.5" />
											{t('myaaw.kanban.needs_approval')}
										</span>
									{/if}
									<TeamsAvatar node={assignee} size={24} />
								</button>
							</li>
						{/each}
					</ul>
				{/if}
			</section>
		</div>

		<!-- Right column: Teams delegation summary + Registered agents -->
		<div class="min-w-0 space-y-5 @4xl:col-span-5">
			<!-- Delegation map preview -->
			<section class="rounded-2xl border bg-card p-5 shadow-xs">
				<div class="flex items-center justify-between gap-2">
					<div class="flex items-center gap-2">
						<Network class="size-4 text-muted-foreground" />
						<h3 class="text-sm font-semibold text-foreground">
							{t('myaaw.cockpit.delegation_section')}
						</h3>
					</div>
					<a
						href="/app/cockpit/teams"
						class="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
					>
						{t('myaaw.cockpit.open_map')}
						<ArrowRight class="size-3.5" />
					</a>
				</div>

				<p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
					{t('myaaw.teams.subtitle')}
				</p>

				{#if rootRelations.length === 0}
					<p
						class="flex flex-col items-center gap-2 mt-3 rounded-xl border border-dashed px-3.5 py-4 text-center text-xs text-muted-foreground"
					>
						<EmptyMascot size={64} />
						{t('myaaw.cockpit.no_root_leads')}
					</p>
				{:else}
					<ul class="mt-3.5 space-y-2">
						{#each rootRelations as item (item.edge.id)}
							{@const subCount = teamsStore.edges.filter((e) => e.parent === item.child.id).length}
							<li>
								<a
									href="/app/cockpit/teams"
									onclick={() => teamsStore.selectNode(item.child.id)}
									class="flex items-center gap-2.5 rounded-xl border bg-background/60 px-3 py-2.5 transition-colors hover:border-primary/40 hover:bg-background"
								>
									<TeamsAvatar node={item.child} size={30} />
									<div class="min-w-0 flex-1">
										<p class="truncate text-xs font-semibold text-foreground">{item.child.name}</p>
										<p class="truncate text-[11px] text-muted-foreground">
											{item.edge.label || t('myaaw.teams.role_agent')}
										</p>
									</div>
									{#if subCount > 0}
										<span
											class="shrink-0 rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground tabular-nums"
										>
											+{subCount}
										</span>
									{/if}
								</a>
							</li>
						{/each}
					</ul>
				{/if}
			</section>

			<!-- Registered agents quick roster -->
			<section class="rounded-2xl border bg-card p-5 shadow-xs">
				<div class="flex items-center justify-between gap-2">
					<div class="flex items-center gap-2">
						<Bot class="size-4 text-muted-foreground" />
						<h3 class="text-sm font-semibold text-foreground">
							{t('myaaw.cockpit.agents_section')}
						</h3>
					</div>
					<span class="text-[11px] text-muted-foreground tabular-nums">
						{runningAgents}/{totalAgents}
					</span>
				</div>

				{#if agentSelection.agents.length === 0}
					<p class="flex flex-col items-center gap-2 mt-3 text-xs text-muted-foreground">
						<EmptyMascot size={64} />
						{t('myaaw.agent.none')}
					</p>
				{:else}
					<ul class="mt-3 max-h-64 space-y-1 overflow-y-auto pr-0.5">
						{#each agentSelection.agents as agent (agent.name)}
							{@const onMap = teamsStore.hasAgent(agent.name)}
							<li
								class="flex items-center gap-2.5 rounded-lg px-2 py-1.5 transition-colors hover:bg-muted/50"
							>
								<span class="relative shrink-0">
									<Myaaw mood="attentif" size={26} color={colorOf(agent.agent_color)} />
									<RuntimeBadge
										runtimeType={agent.runtime_type}
										runtimePreset={agent.runtime_preset}
										class="-top-1.5 -left-1.5"
									/>
									<span
										aria-hidden="true"
										class={[
											'absolute right-0 bottom-0 size-2 rounded-full ring-2 ring-card',
											agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
										]}
									></span>
								</span>
								<span class="min-w-0 flex-1 truncate text-xs font-medium text-foreground">
									{agent.name}
								</span>
								{#if onMap}
									<span
										class="shrink-0 rounded-full bg-primary/10 px-2 py-0.5 text-[10px] font-medium text-primary"
									>
										{t('myaaw.teams.on_canvas')}
									</span>
								{:else}
									<span class="shrink-0 text-[11px] text-muted-foreground">
										{t(agent.running ? 'myaaw.agent.running' : 'myaaw.agent.stopped')}
									</span>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</section>
		</div>
	</div>
</div>
