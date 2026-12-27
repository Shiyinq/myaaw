<script lang="ts">
	import {
		AlertTriangle,
		CheckCircle2,
		ChevronDown,
		ChevronUp,
		ChevronsUp,
		Clock,
		CornerDownRight,
		GitBranch,
		Loader2,
		Minus,
		Paperclip,
		ShieldAlert,
		WifiOff
	} from 'lucide-svelte';
	import TeamsAvatar from '$lib/components/teams/TeamsAvatar.svelte';
	import { resolveActor } from './actors';
	import { priorityBadgeClass } from './priority';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { KANBAN_CARD_DRAG_TYPE, kanbanStore, type KanbanCard } from '$lib/stores/kanban.svelte';
	import { formatFullDateTime, formatShortDateTime } from '$lib/utils/format';

	let { card }: { card: KanbanCard } = $props();
	const { t } = useTranslation();

	const selected = $derived(kanbanStore.selectedCardId === card.id);
	const assignee = $derived(card.assignee ? resolveActor(card.assignee) : null);
	const creator = $derived(resolveActor(card.creator || 'user'));
	const subtasks = $derived(kanbanStore.subtasksOf(card.id));
	const totalSubtasks = $derived(Math.max(card.subtaskCount, subtasks.length));
	const doneSubtasks = $derived(
		card.subtaskCount > subtasks.length
			? card.doneSubtaskCount
			: subtasks.filter((entry) => entry.status === 'done').length
	);
	const artifactCount = $derived(Math.max(card.artifactCount, card.artifacts.length));
	const runState = $derived(kanbanStore.runStateOf(card.id));
	const pendingApprovals = $derived(runState?.pending_approvals ?? []);
	const runningBadgeLabel = $derived.by(() => {
		if (!runState?.running) return '';
		const isReview =
			runState.trigger_type === 'origin_report' ||
			runState.trigger_type === 'card_ready_for_review';
		if (isReview) {
			return runState.agent
				? `${runState.agent} · ${t('myaaw.kanban.agent_reviewing')}`
				: t('myaaw.kanban.agent_reviewing');
		}
		const assigneeAgent = card.assignee.startsWith('agent:')
			? card.assignee.slice('agent:'.length)
			: card.assignee;
		if (runState.agent && assigneeAgent && runState.agent !== assigneeAgent) {
			return `${runState.agent} · ${t('myaaw.kanban.agent_running')}`;
		}
		return t('myaaw.kanban.agent_running');
	});
	const openBlockers = $derived.by(() => {
		if (card.openBlockedBy !== undefined) return card.openBlockedBy;
		return card.blockedBy.filter((blockerId) => {
			const blocker = kanbanStore.byId(blockerId);
			return blocker && blocker.status !== 'done';
		});
	});

	function actorLabel(actor: ReturnType<typeof resolveActor>): string {
		return actor.kind === 'user'
			? actor.displayName?.trim() || t('myaaw.teams.root_you')
			: actor.name;
	}
</script>

<button
	type="button"
	draggable="true"
	data-kanban-card={card.id}
	class={[
		'group block w-full cursor-grab rounded-xl border bg-card p-3 text-left shadow-xs transition-all [content-visibility:auto] [contain-intrinsic-size:auto_124px] active:cursor-grabbing',
		selected
			? 'border-primary ring-2 ring-primary/30 shadow-sm'
			: pendingApprovals.length > 0
				? 'border-amber-500/60 ring-1 ring-amber-500/30 hover:border-amber-500'
				: 'border-border hover:border-border/80 hover:shadow-sm'
	]}
	ondragstart={(event) => {
		if (!event.dataTransfer) return;
		event.dataTransfer.effectAllowed = 'move';
		event.dataTransfer.setData(KANBAN_CARD_DRAG_TYPE, card.id);
	}}
	onclick={() => kanbanStore.selectCard(card.id)}
>
	<!-- Top row: ID + priority + parent + live status pill -->
	<div class="flex flex-wrap items-center gap-1.5 text-[11px]">
		<span class="font-mono font-semibold text-muted-foreground">{card.id}</span>
		<span
			data-kanban-priority={card.priority}
			class={[
				'inline-flex items-center gap-0.5 rounded-full border px-1.5 py-0.5 text-[10px] font-medium',
				priorityBadgeClass(card.priority)
			]}
		>
			{#if card.priority === 'urgent'}
				<ChevronsUp class="size-2.5 shrink-0" />
			{:else if card.priority === 'high'}
				<ChevronUp class="size-2.5 shrink-0" />
			{:else if card.priority === 'low'}
				<ChevronDown class="size-2.5 shrink-0" />
			{:else}
				<Minus class="size-2.5 shrink-0" />
			{/if}
			<span>{t(`myaaw.kanban.priority_${card.priority}`)}</span>
		</span>
		{#if card.parentId}
			<span
				class="inline-flex items-center gap-0.5 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
			>
				<CornerDownRight class="size-2.5" />
				{card.parentId}
			</span>
		{/if}
		{#if pendingApprovals.length > 0}
			<span
				class="ml-auto inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-700 dark:text-amber-300"
			>
				<ShieldAlert class="size-2.5" />
				{t('myaaw.kanban.needs_approval')}
			</span>
		{:else if runState?.running}
			<span
				class="ml-auto inline-flex items-center gap-1 rounded-full bg-blue-500/12 px-2 py-0.5 text-[10px] font-medium text-blue-600 dark:text-blue-400"
			>
				<Loader2 class="size-2.5 animate-spin" />
				{runningBadgeLabel}
			</span>
		{:else if runState?.queued}
			<span
				class="ml-auto inline-flex items-center gap-1 rounded-full bg-indigo-500/12 px-2 py-0.5 text-[10px] font-medium text-indigo-700 dark:text-indigo-300"
			>
				<Clock class="size-2.5" />
				{t('myaaw.kanban.queued_badge')}
			</span>
		{:else if runState?.waiting_offline}
			<span
				class="ml-auto inline-flex items-center gap-1 rounded-full bg-amber-500/12 px-2 py-0.5 text-[10px] font-medium text-amber-700 dark:text-amber-400"
			>
				<WifiOff class="size-2.5" />
				{t('myaaw.kanban.agent_offline_badge')}
			</span>
		{:else if runState?.last_error}
			<span
				title={runState.last_error}
				class="ml-auto inline-flex items-center gap-1 rounded-full bg-destructive/12 px-2 py-0.5 text-[10px] font-medium text-destructive"
			>
				<AlertTriangle class="size-2.5" />
				{runState.next_retry_at
					? t('myaaw.kanban.retrying_badge')
					: t('myaaw.kanban.run_error_badge')}
			</span>
		{:else if card.projectRef}
			<span
				class="ml-auto max-w-28 truncate rounded-full bg-muted/70 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
			>
				{card.projectRef}
			</span>
		{/if}
	</div>

	<!-- Title -->
	<p
		class="mt-1.5 line-clamp-2 text-sm leading-snug font-medium text-foreground [overflow-wrap:anywhere]"
	>
		{card.title}
	</p>

	<!-- Blocker or outcome alert pill -->
	{#if openBlockers.length > 0}
		<div
			class="mt-2 inline-flex max-w-full items-center gap-1 rounded-md bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-400"
		>
			<AlertTriangle class="size-3 shrink-0" />
			<span class="truncate">
				{t('myaaw.kanban.blocked_by_inline', { ids: openBlockers.join(', ') })}
			</span>
		</div>
	{:else if card.status === 'blocked' && card.blockedBy.length > 0}
		<div
			class="mt-2 inline-flex max-w-full items-center gap-1 rounded-md bg-emerald-500/10 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:text-emerald-400"
		>
			<CheckCircle2 class="size-3 shrink-0" />
			<span class="truncate">{t('myaaw.kanban.blockers_resolved')}</span>
		</div>
	{/if}

	<!-- Subtasks / artifacts counters -->
	{#if totalSubtasks > 0 || artifactCount > 0}
		<div class="mt-2 flex items-center gap-2.5 text-[11px] text-muted-foreground">
			{#if totalSubtasks > 0}
				<span class="inline-flex items-center gap-1 tabular-nums">
					<GitBranch class="size-3 shrink-0" />
					{doneSubtasks}/{totalSubtasks}
				</span>
			{/if}
			{#if artifactCount > 0}
				<span class="inline-flex items-center gap-1 tabular-nums">
					<Paperclip class="size-3 shrink-0" />
					{artifactCount}
				</span>
			{/if}
		</div>
	{/if}

	<!-- Footer: assignee + creator + created timestamp -->
	<div class="mt-2.5 space-y-1 border-t border-border/50 pt-2">
		<div class="flex items-center justify-between gap-2">
			<div class="flex min-w-0 items-center gap-1.5">
				{#if assignee}
					<TeamsAvatar node={assignee} size={22} />
					<span class="min-w-0 truncate text-xs font-medium text-foreground">
						{actorLabel(assignee)}
					</span>
				{:else}
					<span class="truncate text-xs text-muted-foreground">
						{t('myaaw.kanban.unassigned')}
					</span>
				{/if}
			</div>
			<span class="shrink-0 truncate text-[10px] text-muted-foreground">
				{t('myaaw.kanban.from_creator', { name: actorLabel(creator) })}
			</span>
		</div>
		{#if card.createdAt}
			<div
				data-kanban-card-created
				class="flex items-center gap-1 text-[10px] text-muted-foreground/80 tabular-nums"
				title={`${t('myaaw.kanban.created_at')}: ${formatFullDateTime(card.createdAt)}`}
			>
				<Clock class="size-2.5 shrink-0 opacity-75" />
				<span class="truncate">{formatShortDateTime(card.createdAt)}</span>
			</div>
		{/if}
	</div>
</button>
