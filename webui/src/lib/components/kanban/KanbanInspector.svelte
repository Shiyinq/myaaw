<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import {
		AlertTriangle,
		Check,
		CheckCircle2,
		ChevronDown,
		ChevronUp,
		ChevronsUp,
		Clock,
		CornerDownRight,
		ExternalLink,
		Eye,
		GitBranch,
		History,
		Loader2,
		MessageSquare,
		Minus,
		Paperclip,
		Pencil,
		Play,
		Plus,
		RotateCcw,
		ShieldAlert,
		ShieldCheck,
		Square,
		Trash2,
		WifiOff,
		X
	} from 'lucide-svelte';
	import * as Dialog from '$lib/components/ui/dialog';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import PendingApprovalCard from '$lib/components/app/PendingApprovalCard.svelte';
	import Markdown from '$lib/components/common/Markdown.svelte';
	import TeamsAvatar from '$lib/components/teams/TeamsAvatar.svelte';
	import { listActors, resolveActor } from './actors';
	import { priorityBadgeClass, priorityIconClass } from './priority';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { askConfirm } from '$lib/stores/confirm.svelte';
	import {
		ALL_KANBAN_PRIORITIES,
		CORE_KANBAN_STATUSES,
		OUTCOME_KANBAN_STATUSES,
		kanbanStore,
		type KanbanCardPendingApproval,
		type KanbanPriority,
		type KanbanStatus
	} from '$lib/stores/kanban.svelte';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';
	import { formatFullDateTime, formatShortDateTime } from '$lib/utils/format';
	import type { ApprovalDecision } from '$lib/types';

	const { t } = useTranslation();

	let editingDescription = $state(false);
	let editingResult = $state(false);
	let subtaskTitle = $state('');
	let subtaskAssignee = $state('');
	let showSubtaskForm = $state(false);
	let blockerPick = $state('');
	let artifactInput = $state('');
	let reviewFeedback = $state('');
	let commentBody = $state('');
	let startingAgent = $state(false);
	let showStatusHistory = $state(false);

	const open = $derived(Boolean(kanbanStore.selectedCard));
	const card = $derived(kanbanStore.selectedCard);
	const cardProjectName = $derived(
		card ? (kanbanStore.projectById(card.projectId)?.name ?? card.projectRef) : ''
	);
	const parentCard = $derived(card?.parentId ? kanbanStore.byId(card.parentId) : undefined);
	const subtasks = $derived(card ? kanbanStore.subtasksOf(card.id) : []);
	const comments = $derived(card ? kanbanStore.commentsOf(card.id) : []);
	const statusHistory = $derived(card ? kanbanStore.statusHistoryOf(card.id) : []);
	const runState = $derived(card ? kanbanStore.runStateOf(card.id) : undefined);
	const pendingApprovals = $derived(runState?.pending_approvals ?? []);
	const isReviewRun = $derived(
		Boolean(
			runState?.running &&
			(runState.trigger_type === 'origin_report' ||
				runState.trigger_type === 'card_ready_for_review')
		)
	);
	const assigneeAgentName = $derived.by(() => {
		const raw = card?.assignee ?? '';
		if (!raw || raw === 'user') return '';
		return raw.startsWith('agent:') ? raw.slice('agent:'.length) : raw;
	});
	// Keep (agent, conversationId) paired atomically so a reviewer's live runState
	// is never combined with the assignee's stored executionConvId.
	const sessionTarget = $derived.by(() => {
		if (runState?.running && runState.agent && runState.conversation_id) {
			return {
				agent: runState.agent,
				convId: runState.conversation_id,
				live: true
			};
		}
		const pendingWithConv = pendingApprovals.find((item) => item.agent && item.conversation_id);
		if (pendingWithConv?.conversation_id) {
			return {
				agent: pendingWithConv.agent,
				convId: pendingWithConv.conversation_id,
				live: true
			};
		}
		const execAgent = card?.executionAgent || assigneeAgentName;
		if (card?.executionConvId && execAgent) {
			return {
				agent: execAgent,
				convId: card.executionConvId,
				live: Boolean(runState?.running && runState.agent === execAgent)
			};
		}
		return null;
	});
	const sessionAgent = $derived(sessionTarget?.agent || runState?.agent || assigneeAgentName);

	function openExecutionSession() {
		const target = sessionTarget;
		if (!target) return;
		agentSelection.select(target.agent);
		kanbanStore.clearSelection();
		void goto(`/app/cockpit/chat/${encodeURIComponent(target.convId)}`);
	}
	const assignees = $derived.by(() => {
		const list = listActors(false);
		if (card?.assignee && !list.some((actor) => actor.id === card.assignee)) {
			return [resolveActor(card.assignee), ...list];
		}
		return list;
	});
	const delegationValid = $derived(
		card ? kanbanStore.isDelegationValid(card.creator, card.assignee) : true
	);
	const availableBlockers = $derived(
		card
			? kanbanStore
					.cardsForProject(card.projectId)
					.filter((entry) => entry.id !== card.id && !card.blockedBy.includes(entry.id))
			: []
	);

	$effect(() => {
		const id = kanbanStore.selectedCardId;
		void id;
		untrack(() => {
			editingDescription = false;
			editingResult = false;
			subtaskTitle = '';
			subtaskAssignee = '';
			showSubtaskForm = false;
			blockerPick = '';
			artifactInput = '';
			reviewFeedback = '';
			commentBody = '';
			showStatusHistory = false;
		});
	});

	function statusLabel(status: KanbanStatus): string {
		return t(`myaaw.kanban.status_${status}`);
	}

	function priorityLabel(priority: KanbanPriority): string {
		return t(`myaaw.kanban.priority_${priority}`);
	}

	function historyActorLabel(actor: string): string {
		const clean = (actor ?? '').trim();
		if (!clean || clean === 'system') return t('myaaw.kanban.history_actor_system');
		if (clean === 'dispatcher') return t('myaaw.kanban.history_actor_dispatcher');
		return actorLabel(clean);
	}

	function historyNoteLabel(note?: string): string {
		const clean = (note ?? '').trim();
		if (!clean || clean === 'created') return '';
		if (clean.startsWith('unblocked_by:')) {
			return t('myaaw.kanban.history_note_unblocked_by', {
				id: clean.slice('unblocked_by:'.length)
			});
		}
		switch (clean) {
			case 'reopened':
				return t('myaaw.kanban.history_note_reopened');
			case 'submitted':
				return t('myaaw.kanban.history_note_submitted');
			case 'approved':
				return t('myaaw.kanban.history_note_approved');
			case 'changes_requested':
				return t('myaaw.kanban.history_note_changes_requested');
			case 'max_review_rounds':
				return t('myaaw.kanban.history_note_max_review_rounds');
			case 'execution_started':
				return t('myaaw.kanban.history_note_execution_started');
			case 'needs_attention':
				return t('myaaw.kanban.history_note_needs_attention');
			case 'manual_dispatch':
				return t('myaaw.kanban.history_note_manual_dispatch');
			default:
				return clean;
		}
	}

	function statusDotClass(status: KanbanStatus): string {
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

	function actorLabel(id: string): string {
		if (!id) return t('myaaw.kanban.unassigned');
		const actor = resolveActor(id);
		return actor.kind === 'user'
			? actor.displayName?.trim() || t('myaaw.teams.root_you')
			: actor.name;
	}

	async function createSubtask() {
		if (!card || !subtaskTitle.trim()) return;
		const assignee =
			subtaskAssignee || assignees.find((a) => a.id !== card.assignee)?.id || card.assignee;
		await kanbanStore.addCard({
			projectId: card.projectId,
			title: subtaskTitle,
			assignee,
			parentId: card.id
		});
		subtaskTitle = '';
		subtaskAssignee = '';
		showSubtaskForm = false;
	}

	function commitArtifact() {
		if (!card || !artifactInput.trim()) return;
		kanbanStore.addArtifact(card.id, artifactInput);
		artifactInput = '';
	}

	async function commitComment() {
		if (!card || !commentBody.trim()) return;
		await kanbanStore.addComment(card.id, commentBody, 'note');
		commentBody = '';
	}

	async function handleReview(decision: 'approve' | 'request_changes') {
		if (!card) return;
		await kanbanStore.reviewCard(card.id, decision, reviewFeedback.trim());
		reviewFeedback = '';
	}

	async function handleStartOfflineAgent() {
		if (!card || !runState?.agent) return;
		startingAgent = true;
		try {
			await kanbanStore.startOfflineAgent(card.id, runState.agent);
		} finally {
			startingAgent = false;
		}
	}

	async function handleToolApproval(
		approval: KanbanCardPendingApproval,
		decision: ApprovalDecision
	) {
		if (!card) return;
		await kanbanStore.decideApproval(card.id, approval.agent, approval.approval_id, decision);
	}

	async function handleDelete() {
		if (!card) return;
		const confirmed = await askConfirm({
			title: t('myaaw.kanban.delete_title'),
			message: t('myaaw.kanban.delete_confirm', { id: card.id, title: card.title }),
			confirmText: t('myaaw.kanban.delete_action'),
			variant: 'destructive'
		});
		if (confirmed) await kanbanStore.removeCard(card.id);
	}
</script>

<Dialog.Root
	{open}
	onOpenChange={(next) => {
		if (!next) kanbanStore.clearSelection();
	}}
>
	<Dialog.Content
		data-kanban-detail-modal
		class="inset-0 top-0 left-0 flex h-dvh max-h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-none bg-background p-0 ring-0 sm:inset-auto sm:top-1/2 sm:left-1/2 sm:h-[86vh] sm:max-h-[86vh] sm:w-[calc(100vw-2rem)] sm:max-w-4xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl sm:bg-popover sm:ring-1"
	>
		{#if card}
			<Dialog.Header class="shrink-0 px-4 pt-4 pr-12 pb-2 text-left sm:px-6 sm:pt-5 sm:pb-3">
				<div class="flex flex-wrap items-center gap-2">
					<span class="font-mono text-xs font-semibold text-muted-foreground">{card.id}</span>
					<span
						class="inline-flex items-center gap-1.5 rounded-full bg-muted px-2.5 py-0.5 text-[11px] font-medium text-muted-foreground"
					>
						<span class={['size-1.5 rounded-full', statusDotClass(card.status)]}></span>
						{statusLabel(card.status)}
					</span>
					<span
						data-kanban-detail-priority={card.priority}
						class={[
							'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium',
							priorityBadgeClass(card.priority)
						]}
					>
						{#if card.priority === 'urgent'}
							<ChevronsUp class="size-3 shrink-0" />
						{:else if card.priority === 'high'}
							<ChevronUp class="size-3 shrink-0" />
						{:else if card.priority === 'low'}
							<ChevronDown class="size-3 shrink-0" />
						{:else}
							<Minus class="size-3 shrink-0" />
						{/if}
						{priorityLabel(card.priority)}
					</span>
					{#if pendingApprovals.length > 0}
						<span
							class="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-amber-700 dark:text-amber-300"
						>
							<ShieldAlert class="size-3" />
							{t('myaaw.kanban.needs_approval')}
						</span>
					{:else if runState?.running}
						<span
							class="inline-flex items-center gap-1 rounded-full bg-blue-500/12 px-2.5 py-0.5 text-[11px] font-medium text-blue-600 dark:text-blue-400"
						>
							<Loader2 class="size-3 animate-spin" />
							{runState.agent} · {isReviewRun
								? t('myaaw.kanban.agent_reviewing')
								: t('myaaw.kanban.agent_running')}
						</span>
					{:else if runState?.queued}
						<span
							class="inline-flex items-center gap-1 rounded-full bg-indigo-500/12 px-2.5 py-0.5 text-[11px] font-medium text-indigo-700 dark:text-indigo-300"
						>
							<Clock class="size-3" />
							{t('myaaw.kanban.queued_badge')}
						</span>
					{/if}
					{#if sessionTarget}
						<button
							type="button"
							class="inline-flex items-center gap-1 rounded-full border border-primary/30 bg-primary/8 px-2.5 py-0.5 text-[11px] font-medium text-primary transition-colors hover:bg-primary/15"
							onclick={openExecutionSession}
						>
							<ExternalLink class="size-3 shrink-0" />
							<span>
								{sessionTarget.live
									? t('myaaw.kanban.live_session')
									: t('myaaw.kanban.open_session')}
							</span>
						</button>
					{/if}
					{#if parentCard}
						<button
							type="button"
							class="inline-flex max-w-64 items-center gap-1 rounded-full border bg-muted/40 px-2.5 py-0.5 text-[11px] text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
							onclick={() => kanbanStore.selectCard(parentCard.id)}
						>
							<CornerDownRight class="size-3 shrink-0" />
							<span class="font-mono font-medium">{parentCard.id}</span>
							<span class="truncate">{parentCard.title}</span>
						</button>
					{/if}
				</div>
				<Dialog.Title class="mt-2">
					<input
						aria-label={t('myaaw.kanban.field_title')}
						class="-mx-1.5 w-full rounded-md border-0 bg-transparent px-1.5 py-1 text-lg font-semibold tracking-tight text-foreground transition-colors outline-none hover:bg-muted/50 focus:bg-muted/40 sm:text-xl"
						value={card.title}
						oninput={(event) =>
							kanbanStore.updateCard(card.id, { title: event.currentTarget.value }, false)}
						onchange={() => kanbanStore.save()}
					/>
				</Dialog.Title>
				<Dialog.Description class="sr-only">
					{t('myaaw.kanban.card_details')}
				</Dialog.Description>
			</Dialog.Header>

			<div class="min-h-0 flex-1 overflow-y-auto overscroll-contain md:flex md:overflow-hidden">
				<div class="space-y-6 px-4 pt-2 pb-6 sm:px-6 md:min-h-0 md:flex-1 md:overflow-y-auto">
					<!-- Pending tool approvals -->
					{#if pendingApprovals.length > 0}
						<div class="space-y-2.5">
							{#each pendingApprovals as approval, index (approval.approval_id)}
								<PendingApprovalCard
									approval={{
										approval_id: approval.approval_id,
										tool_name: approval.tool_name,
										action: approval.action,
										args_summary: approval.args_summary,
										args: approval.args,
										subagent: approval.subagent
									}}
									agentName={approval.agent}
									queuePosition={index + 1}
									queueTotal={pendingApprovals.length}
									onDecide={(decision) => void handleToolApproval(approval, decision)}
								/>
							{/each}
						</div>
					{/if}

					<!-- Queued parallel-cap notice -->
					{#if runState?.queued && runState.agent}
						<div
							class="flex flex-wrap items-center gap-2 rounded-xl border border-indigo-500/30 bg-indigo-500/10 px-3.5 py-2.5 text-xs text-indigo-800 dark:text-indigo-300"
						>
							<Clock class="size-4 shrink-0" />
							<span>{t('myaaw.kanban.queued_banner', { name: runState.agent })}</span>
						</div>
					{/if}

					<!-- Execution error / retry notice -->
					{#if !runState?.running && !runState?.waiting_offline && runState?.last_error}
						<div
							class="flex flex-wrap items-start justify-between gap-2.5 rounded-xl border border-destructive/30 bg-destructive/8 px-3.5 py-2.5 text-xs"
						>
							<div class="min-w-0 flex-1 space-y-0.5">
								<div class="flex flex-wrap items-center gap-1.5 font-semibold text-destructive">
									<AlertTriangle class="size-3.5 shrink-0" />
									<span>
										{t('myaaw.kanban.run_error_banner', {
											name: runState.agent || sessionAgent || t('myaaw.agent.label')
										})}
									</span>
									{#if runState.retry_count && runState.max_retries}
										<span
											class="rounded-full bg-destructive/15 px-1.5 py-0.5 text-[10px] font-medium tabular-nums"
										>
											{t('myaaw.kanban.retry_attempt_meta', {
												attempt: runState.retry_count,
												max: runState.max_retries
											})}
										</span>
									{/if}
								</div>
								<p class="break-words text-muted-foreground">{runState.last_error}</p>
							</div>
							<button
								type="button"
								class="inline-flex h-7 shrink-0 items-center gap-1 rounded-md border border-destructive/40 bg-background px-2.5 text-xs font-medium text-destructive hover:bg-destructive/10"
								onclick={() => void kanbanStore.dispatchCard(card.id)}
							>
								<RotateCcw class="size-3" />
								{t('myaaw.kanban.retry_now_action')}
							</button>
						</div>
					{/if}

					<!-- Offline notice -->
					{#if runState?.waiting_offline && runState.agent}
						<div
							class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3.5 py-2.5 text-xs text-amber-800 dark:text-amber-300"
						>
							<span class="inline-flex items-center gap-2">
								<WifiOff class="size-4 shrink-0" />
								<span>{t('myaaw.kanban.agent_offline_waiting', { name: runState.agent })}</span>
							</span>
							<button
								type="button"
								disabled={startingAgent}
								class="inline-flex h-7 items-center gap-1 rounded-md bg-amber-600 px-2.5 text-xs font-medium text-white hover:bg-amber-700 disabled:opacity-50"
								onclick={() => void handleStartOfflineAgent()}
							>
								<Play class="size-3" />
								{t('myaaw.kanban.start_agent_action')}
							</button>
						</div>
					{/if}

					<!-- Review decision banner -->
					{#if card.status === 'review'}
						<section class="space-y-2.5 rounded-xl border border-purple-500/30 bg-purple-500/8 p-4">
							<div>
								<h3 class="text-xs font-semibold text-purple-700 dark:text-purple-300">
									{t('myaaw.kanban.review_banner_title')}
								</h3>
								<p class="mt-0.5 text-xs text-muted-foreground">
									{t('myaaw.kanban.review_banner_subtitle')}
								</p>
							</div>
							<textarea
								rows={2}
								class="w-full resize-y rounded-lg border bg-background px-3 py-2 text-xs outline-none focus:ring-2 focus:ring-purple-500/30"
								placeholder={t('myaaw.kanban.review_feedback_placeholder')}
								bind:value={reviewFeedback}
							></textarea>
							<div class="flex flex-wrap items-center gap-2">
								<button
									type="button"
									class="inline-flex h-8 items-center gap-1.5 rounded-md bg-emerald-600 px-3 text-xs font-medium text-white hover:bg-emerald-700"
									onclick={() => void handleReview('approve')}
								>
									<Check class="size-3.5" />
									{t('myaaw.kanban.approve_action')}
								</button>
								<button
									type="button"
									class="inline-flex h-8 items-center gap-1.5 rounded-md border border-amber-500/40 bg-background px-3 text-xs font-medium text-amber-700 hover:bg-amber-500/10 dark:text-amber-300"
									onclick={() => void handleReview('request_changes')}
								>
									<RotateCcw class="size-3.5" />
									{t('myaaw.kanban.request_changes_action')}
								</button>
							</div>
						</section>
					{:else if card.reviewFeedback}
						<div class="rounded-xl border border-amber-500/30 bg-amber-500/8 px-3.5 py-2.5 text-xs">
							<p class="font-semibold text-amber-700 dark:text-amber-300">
								{t('myaaw.kanban.review_feedback_label')}
							</p>
							<p class="mt-1 whitespace-pre-wrap text-foreground">{card.reviewFeedback}</p>
						</div>
					{/if}

					<!-- Description hero -->
					<section class="space-y-2">
						<div class="flex items-center justify-between gap-2">
							<h3 class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
								{t('myaaw.kanban.field_description')}
							</h3>
							<button
								type="button"
								class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
								onclick={() => (editingDescription = !editingDescription)}
							>
								{#if editingDescription}
									<Eye class="size-3.5" />
									{t('myaaw.kanban.preview_action')}
								{:else}
									<Pencil class="size-3.5" />
									{t('myaaw.kanban.edit_action')}
								{/if}
							</button>
						</div>

						{#if editingDescription || !card.description.trim()}
							<textarea
								rows={8}
								aria-label={t('myaaw.kanban.field_description')}
								class="min-h-48 w-full resize-y rounded-xl border border-input bg-background px-4 py-3 text-sm leading-relaxed outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
								value={card.description}
								placeholder={t('myaaw.kanban.description_placeholder')}
								oninput={(event) =>
									kanbanStore.updateCard(
										card.id,
										{ description: event.currentTarget.value },
										false
									)}
								onchange={() => kanbanStore.save()}
							></textarea>
						{:else}
							<div
								class="min-h-36 rounded-xl border bg-card/60 px-4 py-3.5 text-sm leading-relaxed wrap-anywhere"
							>
								<Markdown content={card.description} />
							</div>
						{/if}
					</section>

					<!-- Acceptance / Result criteria -->
					<section class="space-y-1.5">
						<h3 class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
							{t('myaaw.kanban.field_criteria')}
						</h3>
						<textarea
							rows={3}
							aria-label={t('myaaw.kanban.field_criteria')}
							class="w-full resize-y rounded-xl border border-input bg-background px-3.5 py-2.5 text-sm leading-relaxed outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
							value={card.criteria}
							placeholder={t('myaaw.kanban.criteria_placeholder')}
							oninput={(event) =>
								kanbanStore.updateCard(card.id, { criteria: event.currentTarget.value }, false)}
							onchange={() => kanbanStore.save()}
						></textarea>
					</section>

					<!-- Subtasks -->
					<section class="space-y-2.5">
						<div class="flex items-center justify-between gap-2">
							<h3
								class="flex items-center gap-1.5 text-xs font-semibold tracking-wide text-muted-foreground uppercase"
							>
								<GitBranch class="size-3.5" />
								{t('myaaw.kanban.subtasks_count', { count: subtasks.length })}
							</h3>
							<button
								type="button"
								class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-primary hover:bg-primary/10"
								onclick={() => (showSubtaskForm = !showSubtaskForm)}
							>
								<Plus class="size-3.5" />
								{t('myaaw.kanban.add_subtask')}
							</button>
						</div>

						{#if showSubtaskForm}
							<div class="space-y-2 rounded-xl border bg-muted/25 p-3">
								<input
									class="w-full rounded-md border bg-background px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary/30"
									placeholder={t('myaaw.kanban.subtask_placeholder')}
									bind:value={subtaskTitle}
									onkeydown={(event) => {
										if (event.key === 'Enter') void createSubtask();
									}}
								/>
								<div class="flex items-center gap-2">
									<select
										aria-label={t('myaaw.kanban.field_assignee')}
										class="min-w-0 flex-1 rounded-md border bg-background px-2.5 py-1.5 text-xs outline-none"
										bind:value={subtaskAssignee}
									>
										<option value="">{t('myaaw.kanban.select_assignee')}</option>
										{#each assignees as actor (actor.id)}
											<option value={actor.id}>{actorLabel(actor.id)}</option>
										{/each}
									</select>
									<button
										type="button"
										class="rounded-md bg-primary px-3 py-1.5 text-xs font-medium text-primary-foreground hover:opacity-90"
										onclick={() => void createSubtask()}
									>
										{t('myaaw.kanban.create_action')}
									</button>
								</div>
							</div>
						{/if}

						{#if subtasks.length > 0}
							<ul class="divide-y divide-border/60 rounded-xl border bg-card/50">
								{#each subtasks as sub (sub.id)}
									<li>
										<button
											type="button"
											class="flex w-full items-center gap-2.5 px-3 py-2.5 text-left text-sm transition-colors hover:bg-muted/60"
											onclick={() => kanbanStore.selectCard(sub.id)}
										>
											<span class={['size-2 shrink-0 rounded-full', statusDotClass(sub.status)]}
											></span>
											<span class="font-mono text-xs text-muted-foreground">{sub.id}</span>
											<span class="min-w-0 flex-1 truncate font-medium text-foreground">
												{sub.title}
											</span>
											<span class="hidden text-xs text-muted-foreground sm:inline">
												{statusLabel(sub.status)}
											</span>
											{#if sub.assignee}
												<TeamsAvatar node={resolveActor(sub.assignee)} size={22} />
											{/if}
										</button>
									</li>
								{/each}
							</ul>
						{/if}
					</section>

					<!-- Result summary & artifacts -->
					<section class="space-y-3 rounded-xl border bg-muted/20 p-4">
						<div class="flex items-center justify-between gap-2">
							<h3 class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
								{t('myaaw.kanban.field_result')}
							</h3>
							{#if card.resultSummary.trim()}
								<button
									type="button"
									class="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium text-muted-foreground hover:bg-muted hover:text-foreground"
									onclick={() => (editingResult = !editingResult)}
								>
									{#if editingResult}
										<Eye class="size-3.5" />
										{t('myaaw.kanban.preview_action')}
									{:else}
										<Pencil class="size-3.5" />
										{t('myaaw.kanban.edit_action')}
									{/if}
								</button>
							{/if}
						</div>

						{#if editingResult || !card.resultSummary.trim()}
							<textarea
								rows={3}
								aria-label={t('myaaw.kanban.field_result')}
								class="w-full resize-y rounded-lg border bg-background px-3 py-2 text-sm leading-relaxed outline-none focus:ring-2 focus:ring-primary/30"
								value={card.resultSummary}
								placeholder={t('myaaw.kanban.result_placeholder')}
								oninput={(event) =>
									kanbanStore.updateCard(
										card.id,
										{ resultSummary: event.currentTarget.value },
										false
									)}
								onchange={() => kanbanStore.save()}
							></textarea>
						{:else}
							<div class="rounded-lg border bg-background px-3.5 py-2.5 text-sm wrap-anywhere">
								<Markdown content={card.resultSummary} />
							</div>
						{/if}

						<div class="space-y-2">
							<p class="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
								<Paperclip class="size-3.5" />
								{t('myaaw.kanban.field_artifacts')}
							</p>
							{#if card.artifacts.length > 0}
								<ul class="space-y-1">
									{#each card.artifacts as path (path)}
										<li
											class="flex items-center justify-between gap-2 rounded-md border bg-background px-2.5 py-1.5 text-xs"
										>
											<span class="min-w-0 flex-1 truncate font-mono">{path}</span>
											<button
												type="button"
												aria-label={t('common.close')}
												class="shrink-0 text-muted-foreground hover:text-destructive"
												onclick={() => kanbanStore.removeArtifact(card.id, path)}
											>
												<X class="size-3.5" />
											</button>
										</li>
									{/each}
								</ul>
							{/if}
							<div class="flex items-center gap-1.5">
								<input
									class="min-w-0 flex-1 rounded-md border bg-background px-2.5 py-1.5 font-mono text-xs outline-none focus:ring-2 focus:ring-primary/30"
									placeholder={t('myaaw.kanban.artifact_placeholder')}
									bind:value={artifactInput}
									onkeydown={(event) => {
										if (event.key === 'Enter') {
											event.preventDefault();
											commitArtifact();
										}
									}}
								/>
								<button
									type="button"
									disabled={!artifactInput.trim()}
									class="inline-flex items-center gap-1 rounded-md border bg-background px-2.5 py-1.5 text-xs font-medium hover:bg-muted disabled:opacity-40"
									onclick={commitArtifact}
								>
									<Plus class="size-3.5" />
								</button>
							</div>
						</div>
					</section>

					<!-- Discussion / comments -->
					<section class="space-y-2.5">
						<h3
							class="flex items-center gap-1.5 text-xs font-semibold tracking-wide text-muted-foreground uppercase"
						>
							<MessageSquare class="size-3.5" />
							{t('myaaw.kanban.comments_title', { count: comments.length })}
						</h3>
						{#if comments.length > 0}
							<ul class="space-y-2">
								{#each comments as cm (cm.id)}
									<li class="rounded-xl border bg-card/50 px-3.5 py-2.5 text-xs">
										<div
											class="flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted-foreground"
										>
											<div class="flex items-center gap-1.5">
												<span class="font-medium text-foreground">{actorLabel(cm.author)}</span>
												{#if cm.target_actor}
													<span>→ {actorLabel(cm.target_actor)}</span>
												{/if}
											</div>
											{#if cm.created_at}
												<span
													class="text-[10px] text-muted-foreground/80 tabular-nums"
													title={formatFullDateTime(cm.created_at)}
												>
													{formatShortDateTime(cm.created_at)}
												</span>
											{/if}
										</div>
										<p class="mt-1 whitespace-pre-wrap text-foreground">{cm.body}</p>
									</li>
								{/each}
							</ul>
						{/if}
						<div class="flex items-center gap-1.5">
							<input
								class="min-w-0 flex-1 rounded-lg border bg-background px-3 py-2 text-xs outline-none focus:ring-2 focus:ring-primary/30"
								placeholder={t('myaaw.kanban.comment_placeholder')}
								bind:value={commentBody}
								onkeydown={(event) => {
									if (event.key === 'Enter') {
										event.preventDefault();
										void commitComment();
									}
								}}
							/>
							<button
								type="button"
								disabled={!commentBody.trim()}
								class="inline-flex h-8 items-center rounded-lg border bg-background px-3 text-xs font-medium hover:bg-muted disabled:opacity-40"
								onclick={() => void commitComment()}
							>
								{t('myaaw.kanban.post_comment_action')}
							</button>
						</div>
					</section>
				</div>

				<!-- Metadata side column -->
				<div
					class="space-y-4 border-t bg-muted/15 px-4 py-4 sm:px-5 md:w-76 md:shrink-0 md:overflow-y-auto md:border-t-0 md:border-l"
				>
					<!-- Status selector dropdown + live run action -->
					<div class="space-y-2 rounded-xl border bg-background p-3">
						<p class="text-[11px] font-medium text-muted-foreground">
							{t('myaaw.kanban.field_status')}
						</p>
						<DropdownMenu.Root>
							<DropdownMenu.Trigger
								class="flex h-9 w-full items-center justify-between gap-2 rounded-lg border bg-background px-3 text-xs font-medium text-foreground shadow-xs transition-colors hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-primary/30 focus-visible:outline-none"
							>
								<span class="flex min-w-0 items-center gap-2">
									<span class={['size-2 shrink-0 rounded-full', statusDotClass(card.status)]}
									></span>
									<span class="truncate">{statusLabel(card.status)}</span>
								</span>
								<ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
							</DropdownMenu.Trigger>
							<DropdownMenu.Content align="start" class="w-60">
								{#each CORE_KANBAN_STATUSES as status (status)}
									{@const active = card.status === status}
									<DropdownMenu.Item
										class="flex items-center justify-between gap-2 text-xs"
										onclick={() => kanbanStore.moveCard(card.id, status)}
									>
										<span class="flex items-center gap-2">
											<span class={['size-2 shrink-0 rounded-full', statusDotClass(status)]}></span>
											<span>{statusLabel(status)}</span>
										</span>
										{#if active}
											<Check class="size-3.5 text-primary" />
										{/if}
									</DropdownMenu.Item>
								{/each}
								<DropdownMenu.Separator />
								{#each OUTCOME_KANBAN_STATUSES as status (status)}
									{@const active = card.status === status}
									<DropdownMenu.Item
										class="flex items-center justify-between gap-2 text-xs"
										onclick={() => kanbanStore.moveCard(card.id, status)}
									>
										<span class="flex items-center gap-2">
											<span class={['size-2 shrink-0 rounded-full', statusDotClass(status)]}></span>
											<span>{statusLabel(status)}</span>
										</span>
										{#if active}
											<Check class="size-3.5 text-primary" />
										{/if}
									</DropdownMenu.Item>
								{/each}
							</DropdownMenu.Content>
						</DropdownMenu.Root>

						<div class="space-y-1.5 border-t border-border/60 pt-2.5">
							<p class="text-[11px] font-medium text-muted-foreground">
								{t('myaaw.kanban.field_priority')}
							</p>
							<DropdownMenu.Root>
								<DropdownMenu.Trigger
									data-kanban-priority-trigger
									class="flex h-9 w-full items-center justify-between gap-2 rounded-lg border bg-background px-3 text-xs font-medium text-foreground shadow-xs transition-colors hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-primary/30 focus-visible:outline-none"
								>
									<span class="flex min-w-0 items-center gap-2">
										{#if card.priority === 'urgent'}
											<ChevronsUp class={`size-3.5 shrink-0 ${priorityIconClass('urgent')}`} />
										{:else if card.priority === 'high'}
											<ChevronUp class={`size-3.5 shrink-0 ${priorityIconClass('high')}`} />
										{:else if card.priority === 'low'}
											<ChevronDown class={`size-3.5 shrink-0 ${priorityIconClass('low')}`} />
										{:else}
											<Minus class={`size-3.5 shrink-0 ${priorityIconClass('medium')}`} />
										{/if}
										<span class="truncate">{priorityLabel(card.priority)}</span>
									</span>
									<ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
								</DropdownMenu.Trigger>
								<DropdownMenu.Content align="start" class="w-60">
									{#each ALL_KANBAN_PRIORITIES as p (p)}
										{@const active = card.priority === p}
										<DropdownMenu.Item
											class="flex items-center justify-between gap-2 text-xs"
											onclick={() => kanbanStore.updateCard(card.id, { priority: p })}
										>
											<span class="flex items-center gap-2">
												{#if p === 'urgent'}
													<ChevronsUp class={`size-3.5 shrink-0 ${priorityIconClass('urgent')}`} />
												{:else if p === 'high'}
													<ChevronUp class={`size-3.5 shrink-0 ${priorityIconClass('high')}`} />
												{:else if p === 'low'}
													<ChevronDown class={`size-3.5 shrink-0 ${priorityIconClass('low')}`} />
												{:else}
													<Minus class={`size-3.5 shrink-0 ${priorityIconClass('medium')}`} />
												{/if}
												<span>{priorityLabel(p)}</span>
											</span>
											{#if active}
												<Check class="size-3.5 text-primary" />
											{/if}
										</DropdownMenu.Item>
									{/each}
								</DropdownMenu.Content>
							</DropdownMenu.Root>
						</div>

						{#if runState?.running}
							<button
								type="button"
								class="inline-flex h-8 w-full items-center justify-center gap-1.5 rounded-md border border-destructive/30 bg-destructive/10 text-xs font-medium text-destructive hover:bg-destructive/15"
								onclick={() => void kanbanStore.stopCard(card.id)}
							>
								<Square class="size-3 fill-current" />
								{t('myaaw.kanban.stop_run_action')}
							</button>
						{:else if card.assignee && (card.status === 'todo' || card.status === 'blocked' || card.status === 'failed')}
							<button
								type="button"
								class="inline-flex h-8 w-full items-center justify-center gap-1.5 rounded-md border bg-muted/40 text-xs font-medium text-foreground hover:bg-muted"
								onclick={() => void kanbanStore.dispatchCard(card.id)}
							>
								<Play class="size-3" />
								{t('myaaw.kanban.dispatch_action')}
							</button>
						{/if}
					</div>

					<!-- Assignee + Creator + Delegation check -->
					<div class="space-y-2.5 rounded-xl border bg-background p-3">
						<label class="block space-y-1">
							<span class="text-[11px] font-medium text-muted-foreground">
								{t('myaaw.kanban.field_assignee')}
							</span>
							<select
								class="h-8 w-full rounded-md border bg-background px-2 text-xs outline-none focus:ring-2 focus:ring-primary/30"
								value={card.assignee}
								onchange={(event) =>
									kanbanStore.updateCard(card.id, { assignee: event.currentTarget.value })}
							>
								<option value="">{t('myaaw.kanban.unassigned')}</option>
								{#each assignees as actor (actor.id)}
									<option value={actor.id}>{actorLabel(actor.id)}</option>
								{/each}
							</select>
						</label>

						<div class="space-y-1">
							<span class="text-[11px] font-medium text-muted-foreground">
								{t('myaaw.kanban.field_creator')}
							</span>
							<div
								class="flex h-8 items-center gap-2 rounded-md border bg-muted/40 px-2.5 text-xs text-muted-foreground"
							>
								<TeamsAvatar node={resolveActor(card.creator || 'user')} size={18} />
								<span class="truncate">{actorLabel(card.creator || 'user')}</span>
							</div>
						</div>

						{#if card.assignee}
							<div
								class={[
									'flex items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-[11px]',
									delegationValid
										? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400'
										: 'bg-amber-500/10 text-amber-700 dark:text-amber-400'
								]}
							>
								<span class="inline-flex min-w-0 items-center gap-1.5">
									{#if delegationValid}
										<ShieldCheck class="size-3.5 shrink-0" />
										<span class="truncate">{t('myaaw.kanban.delegation_valid')}</span>
									{:else}
										<ShieldAlert class="size-3.5 shrink-0" />
										<span class="truncate">{t('myaaw.kanban.delegation_outside')}</span>
									{/if}
								</span>
								<a href="/app/cockpit/teams" class="shrink-0 font-medium underline">
									{t('myaaw.nav.teams')}
								</a>
							</div>
						{/if}
					</div>

					<!-- Context refs -->
					<div class="space-y-2.5 rounded-xl border bg-background p-3">
						<label class="block space-y-1">
							<span class="text-[11px] font-medium text-muted-foreground">
								{t('myaaw.kanban.field_project')}
							</span>
							<input
								disabled
								readonly
								class="h-8 w-full cursor-not-allowed rounded-md border bg-muted/50 px-2.5 text-xs text-muted-foreground outline-none"
								value={cardProjectName}
							/>
						</label>
						{#if card.workingDir}
							<div class="space-y-1">
								<span class="text-[11px] font-medium text-muted-foreground">
									{t('myaaw.kanban.working_dir_label')}
								</span>
								<p
									class="truncate rounded-md border bg-muted/40 px-2.5 py-1.5 font-mono text-[11px] text-muted-foreground"
									title={card.workingDir}
								>
									{card.workingDir}
								</p>
							</div>
						{/if}
						{#if card.originChatRef}
							<div class="space-y-1">
								<span class="text-[11px] font-medium text-muted-foreground">
									{t('myaaw.kanban.field_origin_chat')}
								</span>
								<p
									class="truncate rounded-md border bg-muted/40 px-2.5 py-1.5 font-mono text-[11px] text-muted-foreground"
								>
									{card.originChatRef}
								</p>
							</div>
						{/if}
					</div>

					<!-- Dependencies (blockedBy) -->
					<div class="space-y-2 rounded-xl border bg-background p-3">
						<p class="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
							<AlertTriangle class="size-3.5" />
							{t('myaaw.kanban.blocked_by')}
						</p>
						{#if card.blockedBy.length > 0}
							<div class="flex flex-wrap gap-1.5">
								{#each card.blockedBy as blockerId (blockerId)}
									{@const blocker = kanbanStore.byId(blockerId)}
									<span
										class="inline-flex items-center gap-1 rounded-full border bg-muted/40 px-2 py-0.5 text-[11px]"
									>
										<button
											type="button"
											class="inline-flex items-center gap-1 font-medium hover:text-primary"
											onclick={() => kanbanStore.selectCard(blockerId)}
										>
											{#if blocker?.status === 'done'}
												<CheckCircle2 class="size-3 text-emerald-500" />
											{/if}
											<span class="font-mono">{blockerId}</span>
										</button>
										<button
											type="button"
											aria-label={t('common.close')}
											class="text-muted-foreground hover:text-destructive"
											onclick={() => kanbanStore.toggleBlocker(card.id, blockerId)}
										>
											<X class="size-3" />
										</button>
									</span>
								{/each}
							</div>
						{/if}
						{#if availableBlockers.length > 0}
							<div class="flex items-center gap-1.5">
								<select
									aria-label={t('myaaw.kanban.add_blocker')}
									class="h-8 min-w-0 flex-1 rounded-md border bg-background px-2 text-xs outline-none"
									bind:value={blockerPick}
								>
									<option value="">{t('myaaw.kanban.add_blocker')}</option>
									{#each availableBlockers as option (option.id)}
										<option value={option.id}>{option.id} · {option.title}</option>
									{/each}
								</select>
								<button
									type="button"
									disabled={!blockerPick}
									class="grid size-8 shrink-0 place-items-center rounded-md border text-foreground hover:bg-muted disabled:opacity-40"
									onclick={() => {
										if (!blockerPick) return;
										kanbanStore.toggleBlocker(card.id, blockerPick);
										blockerPick = '';
									}}
								>
									<Plus class="size-3.5" />
								</button>
							</div>
						{/if}
					</div>

					<!-- Timestamps & collapsible status history (kept out of main content) -->
					<div data-kanban-timeline-section class="space-y-2.5 rounded-xl border bg-background p-3">
						<div class="space-y-1.5 text-[11px]">
							{#if card.createdAt}
								<div class="flex items-center justify-between gap-2">
									<span class="text-muted-foreground">{t('myaaw.kanban.created_at')}</span>
									<span
										data-kanban-detail-created
										class="font-medium text-foreground tabular-nums"
										title={formatFullDateTime(card.createdAt)}
									>
										{formatShortDateTime(card.createdAt)}
									</span>
								</div>
							{/if}
							{#if card.updatedAt}
								<div class="flex items-center justify-between gap-2">
									<span class="text-muted-foreground">{t('myaaw.kanban.updated_at')}</span>
									<span
										class="font-medium text-foreground tabular-nums"
										title={formatFullDateTime(card.updatedAt)}
									>
										{formatShortDateTime(card.updatedAt)}
									</span>
								</div>
							{/if}
						</div>

						<div class="border-t border-border/60 pt-2">
							<button
								type="button"
								data-kanban-status-history-toggle
								aria-expanded={showStatusHistory}
								class="flex w-full items-center justify-between gap-2 rounded-md py-1 text-left text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
								onclick={() => (showStatusHistory = !showStatusHistory)}
							>
								<span class="flex items-center gap-1.5">
									<History class="size-3.5 shrink-0" />
									<span>{t('myaaw.kanban.status_history_title')}</span>
									<span
										class="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-semibold tabular-nums"
									>
										{statusHistory.length}
									</span>
								</span>
								<ChevronDown
									class={`size-3.5 shrink-0 transition-transform duration-150 ${showStatusHistory ? 'rotate-180' : ''}`}
								/>
							</button>

							{#if showStatusHistory}
								<div
									data-kanban-status-history-list
									class="mt-2 max-h-60 overflow-y-auto py-0.5 pr-1 pl-2"
								>
									{#if statusHistory.length === 0}
										<p class="py-1.5 text-[11px] text-muted-foreground">
											{t('myaaw.kanban.status_history_empty')}
										</p>
									{:else}
										<ol class="relative space-y-2.5 border-l border-border/70 pl-3.5">
											{#each statusHistory as entry (entry.id)}
												{@const noteText = historyNoteLabel(entry.note)}
												<li class="relative text-[11px] leading-snug">
													<span
														class={[
															'absolute top-1 -left-[18.5px] size-2 rounded-full ring-2 ring-background',
															statusDotClass(entry.to_status)
														]}
													></span>
													<div
														class="flex flex-wrap items-center gap-1 font-medium text-foreground"
													>
														{#if entry.from_status}
															<span class="text-muted-foreground">
																{statusLabel(entry.from_status)}
															</span>
															<span class="text-muted-foreground/70">→</span>
															<span>{statusLabel(entry.to_status)}</span>
														{:else}
															<span class="text-muted-foreground">
																{t('myaaw.kanban.history_created_in')}
															</span>
															<span>{statusLabel(entry.to_status)}</span>
														{/if}
														{#if noteText}
															<span
																class={[
																	'rounded-full px-1.5 py-0.25 text-[9px] font-semibold',
																	entry.note === 'reopened'
																		? 'bg-amber-500/15 text-amber-700 dark:text-amber-300'
																		: 'bg-muted text-muted-foreground'
																]}
															>
																{noteText}
															</span>
														{/if}
													</div>
													<div
														class="mt-0.5 flex flex-wrap items-center gap-x-1.5 text-[10px] text-muted-foreground tabular-nums"
													>
														<span>{formatFullDateTime(entry.created_at)}</span>
														<span>·</span>
														<span class="truncate">{historyActorLabel(entry.actor)}</span>
													</div>
												</li>
											{/each}
										</ol>
									{/if}
								</div>
							{/if}
						</div>
					</div>

					<!-- Delete card -->
					<button
						type="button"
						class="inline-flex w-full items-center justify-center gap-1.5 rounded-md border border-destructive/30 px-3 py-2 text-xs font-medium text-destructive transition-colors hover:bg-destructive/10"
						onclick={() => void handleDelete()}
					>
						<Trash2 class="size-3.5" />
						{t('myaaw.kanban.delete_action')}
					</button>
				</div>
			</div>
		{/if}
	</Dialog.Content>
</Dialog.Root>
