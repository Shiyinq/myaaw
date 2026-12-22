<script lang="ts">
	import EmptyMascot from '$lib/components/common/EmptyMascot.svelte';
	import Switch from '$lib/components/common/Switch.svelte';
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import {
		ArrowRight,
		ExternalLink,
		FileText,
		Link2,
		MessageSquare,
		Minus,
		Plus,
		ShieldAlert,
		ShieldCheck,
		Sparkles,
		Trash2,
		Wrench,
		X
	} from 'lucide-svelte';
	import TeamsAgentInfo from './TeamsAgentInfo.svelte';
	import TeamsAvatar from './TeamsAvatar.svelte';
	import { resolveAgentActivity } from './activity';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { kanbanStore } from '$lib/stores/kanban.svelte';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';
	import {
		MAX_CONCURRENT_CARDS,
		MAX_DESCRIPTION_CHARS,
		MAX_DISPLAY_NAME_CHARS,
		MAX_HINT_CHARS,
		MAX_INSTRUCTIONS_CHARS,
		MAX_LABEL_CHARS,
		MIN_CONCURRENT_CARDS,
		teamsStore
	} from '$lib/stores/teams.svelte';

	type InspectorTab = 'relations' | 'context' | 'tools' | 'skills';

	const { t } = useTranslation();

	let activeTab = $state<InspectorTab>('relations');
	let targetId = $state('');
	let relationLabel = $state('');
	let relationHint = $state('');
	let formError = $state('');

	const selectedNode = $derived(teamsStore.selectedNode);
	const selectedEdge = $derived(teamsStore.selectedEdge);
	const selectedAgentName = $derived(selectedNode ? teamsStore.agentNameOf(selectedNode.id) : null);
	const selectedAgentInfo = $derived(
		selectedAgentName
			? agentSelection.agents.find((entry) => entry.name === selectedAgentName)
			: undefined
	);
	const selectedSummary = $derived(
		selectedAgentName ? teamsStore.getAgentCapabilities(selectedAgentName) : undefined
	);
	const selectedActivity = $derived(
		selectedAgentName ? resolveAgentActivity(selectedAgentName) : null
	);
	const isSelectedRootDirect = $derived(
		Boolean(selectedNode && selectedAgentName && teamsStore.isRootDirect(selectedNode.id))
	);

	const inbound = $derived(
		selectedNode ? teamsStore.edges.filter((edge) => edge.child === selectedNode.id) : []
	);
	const outbound = $derived(
		selectedNode ? teamsStore.edges.filter((edge) => edge.parent === selectedNode.id) : []
	);
	const targets = $derived(
		selectedNode
			? teamsStore.nodes.filter((entry) => teamsStore.canConnect(selectedNode.id, entry.id).ok)
			: []
	);

	const edgeParentNode = $derived(selectedEdge ? teamsStore.node(selectedEdge.parent) : undefined);
	const edgeChildNode = $derived(selectedEdge ? teamsStore.node(selectedEdge.child) : undefined);

	const tabs: { id: InspectorTab; labelKey: string; icon: typeof Link2 }[] = [
		{ id: 'relations', labelKey: 'myaaw.teams.relations_tab', icon: Link2 },
		{ id: 'context', labelKey: 'myaaw.nav.context', icon: FileText },
		{ id: 'tools', labelKey: 'myaaw.nav.tools', icon: Wrench },
		{ id: 'skills', labelKey: 'myaaw.teams.skills_tab', icon: Sparkles }
	];

	const activeTabIndex = $derived(
		Math.max(
			0,
			tabs.findIndex((entry) => entry.id === activeTab)
		)
	);

	// Reset local form inputs and return to Links when switching selected node.
	$effect(() => {
		const id = teamsStore.selectedNodeId;
		void id;
		untrack(() => {
			activeTab = 'relations';
			targetId = '';
			relationLabel = '';
			relationHint = '';
			formError = '';
		});
	});

	function nodeDisplayName(id: string): string {
		const entry = teamsStore.node(id);
		if (!entry) return id;
		return entry.kind === 'user'
			? entry.displayName?.trim() || t('myaaw.teams.root_you')
			: entry.name;
	}

	function charCount(value: string | undefined): number {
		return value ? Array.from(value).length : 0;
	}

	function counterClass(count: number, max: number): string {
		if (count >= max) return 'font-medium text-destructive';
		if (count >= Math.floor(max * 0.9)) return 'font-medium text-amber-600 dark:text-amber-400';
		return 'text-muted-foreground';
	}

	function openAgentChat(agentName: string, conversationId?: string) {
		agentSelection.select(agentName);
		if (conversationId) {
			void goto(`/app/cockpit/chat/${encodeURIComponent(conversationId)}`);
		} else {
			void goto('/app/cockpit/chat');
		}
	}

	function openActiveKanbanCard(projectId: string | undefined, cardId: string | undefined) {
		if (!cardId) return;
		const targetProject =
			projectId || kanbanStore.byId(cardId)?.projectId || kanbanStore.projects[0]?.id;
		kanbanStore.selectCard(cardId);
		if (targetProject) {
			void goto(`/app/cockpit/kanban/${encodeURIComponent(targetProject)}`);
		} else {
			void goto('/app/cockpit/kanban');
		}
	}

	function commitName(id: string, value: string) {
		const result = teamsStore.renameNode(id, value);
		if (!result.ok && result.errorKey) formError = t(result.errorKey);
		else formError = '';
	}

	function addRelation() {
		if (!selectedNode) return;
		const target = targetId || targets[0]?.id;
		if (!target) {
			formError = t('myaaw.teams.no_available_targets');
			return;
		}
		const result = teamsStore.addEdge(selectedNode.id, target, relationLabel, relationHint);
		if (!result.ok && result.errorKey) {
			formError = t(result.errorKey);
			return;
		}
		formError = '';
		targetId = '';
		relationLabel = '';
		relationHint = '';
	}
</script>

<div class="flex h-full min-h-0 flex-col">
	<!-- Sticky header -->
	<div class="flex shrink-0 items-center justify-between gap-2 px-4 pt-3 pb-1">
		<h2 class="truncate text-sm font-semibold text-foreground">
			{#if selectedEdge}
				{t('myaaw.teams.edge_details')}
			{:else if selectedNode}
				{t('myaaw.teams.node_details')}
			{:else}
				{t('myaaw.teams.details')}
			{/if}
		</h2>
		<button
			type="button"
			aria-label={t('common.close')}
			title={t('common.close')}
			class="grid size-7 shrink-0 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
			onclick={() => teamsStore.clearSelection()}
		>
			<X class="size-4" />
		</button>
	</div>

	<!-- Scrollable content -->
	<div class="min-h-0 flex-1 overflow-y-auto p-4">
		{#if selectedEdge}
			{@const labelCount = charCount(selectedEdge.label)}
			{@const hintCount = charCount(selectedEdge.hint)}
			<div class="space-y-4">
				<!-- Visual parent -> child path -->
				<div class="flex items-center gap-2 rounded-xl border bg-muted/30 p-3">
					{#if edgeParentNode}
						<button
							type="button"
							class="flex min-w-0 flex-1 items-center gap-2 rounded-lg p-1 text-left transition-colors hover:bg-muted"
							onclick={() => teamsStore.selectNode(edgeParentNode.id)}
						>
							<TeamsAvatar node={edgeParentNode} size={26} />
							<span class="min-w-0 truncate text-xs font-semibold text-foreground">
								{nodeDisplayName(edgeParentNode.id)}
							</span>
						</button>
					{/if}
					<ArrowRight class="size-4 shrink-0 text-muted-foreground" />
					{#if edgeChildNode}
						<button
							type="button"
							class="flex min-w-0 flex-1 items-center gap-2 rounded-lg p-1 text-left transition-colors hover:bg-muted"
							onclick={() => teamsStore.selectNode(edgeChildNode.id)}
						>
							<TeamsAvatar node={edgeChildNode} size={26} />
							<span class="min-w-0 truncate text-xs font-semibold text-foreground">
								{nodeDisplayName(edgeChildNode.id)}
							</span>
						</button>
					{/if}
				</div>

				<label class="block space-y-1.5">
					<span class="flex items-center justify-between gap-2 text-xs font-medium text-foreground">
						<span>{t('myaaw.teams.relation_label')}</span>
						<span class={['text-[10px] tabular-nums', counterClass(labelCount, MAX_LABEL_CHARS)]}>
							{labelCount}/{MAX_LABEL_CHARS}
						</span>
					</span>
					<input
						maxlength={MAX_LABEL_CHARS}
						class="w-full rounded-md border bg-background px-2.5 py-1.5 text-sm outline-none focus:ring-2 focus:ring-primary/30"
						value={selectedEdge.label}
						placeholder={t('myaaw.teams.label_placeholder')}
						oninput={(event) => teamsStore.setEdgeLabel(selectedEdge.id, event.currentTarget.value)}
						onchange={() => teamsStore.save()}
					/>
				</label>

				<label class="block space-y-1.5">
					<span class="flex items-center justify-between gap-2 text-xs font-medium text-foreground">
						<span>{t('myaaw.teams.routing_hint')}</span>
						<span class={['text-[10px] tabular-nums', counterClass(hintCount, MAX_HINT_CHARS)]}>
							{hintCount}/{MAX_HINT_CHARS}
						</span>
					</span>
					<textarea
						rows="3"
						maxlength={MAX_HINT_CHARS}
						class="w-full resize-y rounded-md border bg-background px-2.5 py-1.5 text-xs leading-relaxed outline-none focus:ring-2 focus:ring-primary/30"
						value={selectedEdge.hint ?? ''}
						placeholder={t('myaaw.teams.hint_placeholder')}
						oninput={(event) => teamsStore.setEdgeHint(selectedEdge.id, event.currentTarget.value)}
						onchange={() => teamsStore.save()}
					></textarea>
					<p class="text-[11px] leading-relaxed text-muted-foreground">
						{t('myaaw.teams.hint_help')}
					</p>
				</label>

				<div class="border-t pt-3">
					<button
						type="button"
						class="inline-flex w-full items-center justify-center gap-1.5 rounded-md border border-destructive/30 px-3 py-2 text-xs font-medium text-destructive transition-colors hover:bg-destructive/10"
						onclick={() => teamsStore.removeEdge(selectedEdge.id)}
					>
						<Trash2 class="size-3.5" />
						{t('myaaw.teams.disconnect')}
					</button>
				</div>
			</div>
		{:else if selectedNode}
			<div class="space-y-4">
				<!-- Node hero -->
				<div class="flex flex-col items-center gap-1.5 text-center">
					<TeamsAvatar node={selectedNode} size={56} status={selectedActivity?.status} />
					{#if selectedNode.kind === 'user' || selectedAgentName}
						<p class="max-w-full truncate text-base font-semibold text-foreground">
							{nodeDisplayName(selectedNode.id)}
						</p>
					{:else}
						<input
							aria-label={t('myaaw.agent.label')}
							class="w-full rounded-md bg-transparent px-2 py-0.5 text-center text-base font-semibold outline-none hover:bg-muted focus:ring-2 focus:ring-primary/30"
							value={selectedNode.name}
							onchange={(event) => commitName(selectedNode.id, event.currentTarget.value)}
							onkeydown={(event) => {
								if (event.key === 'Enter') event.currentTarget.blur();
							}}
						/>
					{/if}

					{#if selectedAgentInfo}
						{@const heroModel =
							selectedSummary?.model ||
							(selectedAgentInfo.runtime_type && selectedAgentInfo.runtime_type !== 'myaaw'
								? selectedAgentInfo.runtime_preset || selectedAgentInfo.runtime_type
								: '')}
						{#if heroModel}
							<p
								class="max-w-full truncate rounded-full bg-muted px-2.5 py-0.5 font-mono text-[11px] text-muted-foreground"
								title={heroModel}
							>
								{heroModel}
							</p>
						{/if}
						<div
							class="flex flex-wrap items-center justify-center gap-2 text-[11px] text-muted-foreground"
						>
							{#if selectedActivity?.status === 'working'}
								<span
									class="inline-flex items-center gap-1.5 font-medium text-blue-600 dark:text-blue-400"
								>
									<span class="relative flex size-2">
										<span
											class="absolute inline-flex size-full animate-ping rounded-full bg-blue-500 opacity-75"
										></span>
										<span class="relative inline-flex size-2 rounded-full bg-blue-500"></span>
									</span>
									{t('myaaw.teams.status_working')}
								</span>
							{:else if selectedActivity?.status === 'approval'}
								<span
									class="inline-flex items-center gap-1 font-medium text-amber-700 dark:text-amber-300"
								>
									<ShieldAlert class="size-3" />
									{t('myaaw.teams.status_approval')}
								</span>
							{:else if selectedActivity?.status === 'idle'}
								<span class="inline-flex items-center gap-1.5">
									<span aria-hidden="true" class="size-2 rounded-full bg-emerald-500"></span>
									{t('myaaw.teams.status_idle')}
								</span>
							{:else}
								<span class="inline-flex items-center gap-1.5">
									<span aria-hidden="true" class="size-2 rounded-full bg-muted-foreground/40"
									></span>
									{t('myaaw.teams.status_stopped')}
								</span>
							{/if}
							{#if selectedSummary?.loaded}
								<span aria-hidden="true" class="text-border">·</span>
								<span>{t('myaaw.teams.tools_count', { count: selectedSummary.toolsCount })}</span>
								<span aria-hidden="true" class="text-border">·</span>
								<span>{t('myaaw.teams.skills_count', { count: selectedSummary.skillsCount })}</span>
							{/if}
						</div>
						{#if selectedActivity && selectedActivity.activeCards.length > 0}
							<div class="mt-1 w-full space-y-1 text-left">
								{#each selectedActivity.activeCards as item (item.cardId)}
									{@const label =
										item.cardSeq && item.cardTitle
											? `#${item.cardSeq} · ${item.cardTitle}`
											: item.cardId}
									<div
										class={[
											'flex items-center gap-1 rounded-md border px-2 py-1 text-[11px]',
											item.approvalCount > 0
												? 'border-amber-500/40 bg-amber-500/8 text-amber-800 dark:text-amber-300'
												: 'border-blue-500/30 bg-blue-500/5 text-blue-700 dark:text-blue-300'
										]}
									>
										<button
											type="button"
											class="flex min-w-0 flex-1 items-center gap-1.5 text-left hover:underline"
											title={t('myaaw.teams.open_active_card')}
											onclick={() => openActiveKanbanCard(item.projectId, item.cardId)}
										>
											{#if item.approvalCount > 0}
												<ShieldAlert class="size-3 shrink-0" />
											{:else}
												<span class="size-1.5 shrink-0 rounded-full bg-blue-500"></span>
											{/if}
											<span class="truncate">{label}</span>
										</button>
										{#if item.conversationId && selectedAgentName}
											<button
												type="button"
												class="inline-flex shrink-0 items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-medium transition-colors hover:bg-background/80"
												title={item.running
													? t('myaaw.kanban.live_session')
													: t('myaaw.kanban.open_session')}
												aria-label={item.running
													? t('myaaw.kanban.live_session')
													: t('myaaw.kanban.open_session')}
												onclick={() => openAgentChat(selectedAgentName, item.conversationId)}
											>
												<ExternalLink class="size-3 shrink-0" />
											</button>
										{/if}
									</div>
								{/each}
							</div>
						{/if}
						{#if selectedAgentName}
							<button
								type="button"
								class="mt-1 inline-flex h-7 items-center gap-1.5 rounded-md border bg-background px-2.5 text-xs font-medium text-foreground shadow-2xs transition-colors hover:bg-muted"
								onclick={() => openAgentChat(selectedAgentName)}
							>
								<MessageSquare class="size-3.5 text-muted-foreground" />
								<span>{t('myaaw.teams.open_chat')}</span>
							</button>
						{/if}
					{:else if selectedNode.kind === 'user'}
						<p class="text-[11px] text-muted-foreground">{t('myaaw.teams.role_root')}</p>
					{:else}
						<p class="text-[11px] text-muted-foreground">{t('myaaw.teams.role_sample')}</p>
					{/if}
				</div>

				{#snippet relations()}
					<div class="space-y-4">
						{#if selectedNode.kind === 'user'}
							{@const displayNameCount = charCount(selectedNode.displayName)}
							{@const descriptionCount = charCount(selectedNode.description)}
							<div class="space-y-3 rounded-lg border bg-muted/20 p-3">
								<label class="block space-y-1">
									<span
										class="flex items-center justify-between gap-2 text-xs font-medium text-foreground"
									>
										<span>{t('myaaw.teams.root_name_label')}</span>
										<span
											class={[
												'text-[10px] tabular-nums',
												counterClass(displayNameCount, MAX_DISPLAY_NAME_CHARS)
											]}
										>
											{displayNameCount}/{MAX_DISPLAY_NAME_CHARS}
										</span>
									</span>
									<input
										maxlength={MAX_DISPLAY_NAME_CHARS}
										class="w-full rounded-md border bg-background px-2.5 py-1.5 text-xs outline-none focus:ring-2 focus:ring-primary/30"
										value={selectedNode.displayName ?? ''}
										placeholder={t('myaaw.teams.root_name_placeholder')}
										oninput={(event) =>
											teamsStore.setNodeDisplayName(selectedNode.id, event.currentTarget.value)}
										onchange={() => teamsStore.save()}
										onkeydown={(event) => {
											if (event.key === 'Enter') event.currentTarget.blur();
										}}
									/>
								</label>
								<label class="block space-y-1">
									<span
										class="flex items-center justify-between gap-2 text-xs font-medium text-foreground"
									>
										<span>{t('myaaw.teams.root_description_label')}</span>
										<span
											class={[
												'text-[10px] tabular-nums',
												counterClass(descriptionCount, MAX_DESCRIPTION_CHARS)
											]}
										>
											{descriptionCount}/{MAX_DESCRIPTION_CHARS}
										</span>
									</span>
									<input
										maxlength={MAX_DESCRIPTION_CHARS}
										class="w-full rounded-md border bg-background px-2.5 py-1.5 text-xs outline-none focus:ring-2 focus:ring-primary/30"
										value={selectedNode.description ?? ''}
										placeholder={t('myaaw.teams.root_description_placeholder')}
										oninput={(event) =>
											teamsStore.setNodeDescription(selectedNode.id, event.currentTarget.value)}
										onchange={() => teamsStore.save()}
										onkeydown={(event) => {
											if (event.key === 'Enter') event.currentTarget.blur();
										}}
									/>
								</label>
								<p class="text-[11px] leading-relaxed text-muted-foreground">
									{t('myaaw.teams.root_profile_help')}
								</p>
							</div>
							<div
								data-team-default-concurrency
								class="space-y-2 rounded-lg border bg-muted/20 p-3"
							>
								<div class="flex items-center justify-between gap-2">
									<div class="min-w-0">
										<span class="text-xs font-medium text-foreground">
											{t('myaaw.teams.default_parallel_label')}
										</span>
										<span
											class="ml-1 text-[10px] whitespace-nowrap text-muted-foreground tabular-nums"
										>
											({MIN_CONCURRENT_CARDS}–{MAX_CONCURRENT_CARDS})
										</span>
									</div>
								</div>
								<div class="flex items-center justify-between gap-2">
									<p class="min-w-0 text-[11px] leading-relaxed text-muted-foreground">
										{t('myaaw.teams.default_parallel_help')}
									</p>
									<div class="inline-flex shrink-0 items-center gap-1">
										<button
											type="button"
											aria-label={t('myaaw.teams.decrease_parallel')}
											disabled={teamsStore.defaultMaxConcurrentCards <= MIN_CONCURRENT_CARDS}
											class="grid size-7 place-items-center rounded-md border bg-background text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-40"
											onclick={() =>
												teamsStore.setDefaultMaxConcurrentCards(
													teamsStore.defaultMaxConcurrentCards - 1
												)}
										>
											<Minus class="size-3.5" />
										</button>
										<input
											type="number"
											min={MIN_CONCURRENT_CARDS}
											max={MAX_CONCURRENT_CARDS}
											aria-label={t('myaaw.teams.default_parallel_label')}
											class="h-7 w-12 [appearance:textfield] rounded-md border bg-background px-1.5 text-center text-xs font-semibold tabular-nums outline-none focus:ring-2 focus:ring-primary/30 [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
											value={teamsStore.defaultMaxConcurrentCards}
											onchange={(event) => {
												const parsed = Number.parseInt(event.currentTarget.value, 10);
												if (!Number.isNaN(parsed)) {
													teamsStore.setDefaultMaxConcurrentCards(parsed);
												} else {
													event.currentTarget.value = String(teamsStore.defaultMaxConcurrentCards);
												}
											}}
										/>
										<button
											type="button"
											aria-label={t('myaaw.teams.increase_parallel')}
											disabled={teamsStore.defaultMaxConcurrentCards >= MAX_CONCURRENT_CARDS}
											class="grid size-7 place-items-center rounded-md border bg-background text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-40"
											onclick={() =>
												teamsStore.setDefaultMaxConcurrentCards(
													teamsStore.defaultMaxConcurrentCards + 1
												)}
										>
											<Plus class="size-3.5" />
										</button>
									</div>
								</div>
							</div>
						{:else}
							{@const nodeOverride = selectedNode.maxConcurrentCards ?? 0}
							{@const effectiveParallel =
								nodeOverride > 0 ? nodeOverride : teamsStore.defaultMaxConcurrentCards}
							{@const instructionsCount = charCount(selectedNode.instructions)}
							<label class="block space-y-1.5">
								<span
									class="flex items-center justify-between gap-2 text-xs font-medium text-foreground"
								>
									<span>{t('myaaw.teams.node_instructions')}</span>
									<span
										class={[
											'text-[10px] tabular-nums',
											counterClass(instructionsCount, MAX_INSTRUCTIONS_CHARS)
										]}
									>
										{instructionsCount}/{MAX_INSTRUCTIONS_CHARS}
									</span>
								</span>
								<textarea
									rows="3"
									maxlength={MAX_INSTRUCTIONS_CHARS}
									class="w-full resize-y rounded-md border bg-background px-2.5 py-1.5 text-xs leading-relaxed outline-none focus:ring-2 focus:ring-primary/30"
									value={selectedNode.instructions ?? ''}
									placeholder={t('myaaw.teams.instructions_placeholder')}
									oninput={(event) =>
										teamsStore.setNodeInstructions(selectedNode.id, event.currentTarget.value)}
									onchange={() => teamsStore.save()}
								></textarea>
								<p class="text-[11px] leading-relaxed text-muted-foreground">
									{t('myaaw.teams.instructions_help')}
								</p>
							</label>
							<div data-agent-concurrency class="space-y-2 rounded-lg border bg-muted/20 p-3">
								<div class="flex items-center justify-between gap-2">
									<div class="min-w-0">
										<span class="text-xs font-medium text-foreground">
											{t('myaaw.teams.agent_parallel_label')}
										</span>
										<span
											class="ml-1 text-[10px] whitespace-nowrap text-muted-foreground tabular-nums"
										>
											({MIN_CONCURRENT_CARDS}–{MAX_CONCURRENT_CARDS})
										</span>
									</div>
									{#if nodeOverride > 0}
										<button
											type="button"
											class="shrink-0 text-[11px] font-medium text-primary hover:underline"
											onclick={() => teamsStore.setNodeMaxConcurrentCards(selectedNode.id, 0)}
										>
											{t('myaaw.teams.use_team_default', {
												count: teamsStore.defaultMaxConcurrentCards
											})}
										</button>
									{:else}
										<span
											class="shrink-0 rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground"
										>
											{t('myaaw.teams.following_team_default', {
												count: teamsStore.defaultMaxConcurrentCards
											})}
										</span>
									{/if}
								</div>
								<div class="flex items-center justify-between gap-2">
									<p class="min-w-0 text-[11px] leading-relaxed text-muted-foreground">
										{t('myaaw.teams.agent_parallel_help', {
											count: teamsStore.defaultMaxConcurrentCards
										})}
									</p>
									<div class="inline-flex shrink-0 items-center gap-1">
										<button
											type="button"
											aria-label={t('myaaw.teams.decrease_parallel')}
											disabled={effectiveParallel <= MIN_CONCURRENT_CARDS}
											class="grid size-7 place-items-center rounded-md border bg-background text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-40"
											onclick={() =>
												teamsStore.setNodeMaxConcurrentCards(
													selectedNode.id,
													effectiveParallel - 1
												)}
										>
											<Minus class="size-3.5" />
										</button>
										<input
											type="number"
											min={MIN_CONCURRENT_CARDS}
											max={MAX_CONCURRENT_CARDS}
											aria-label={t('myaaw.teams.agent_parallel_label')}
											class="h-7 w-12 [appearance:textfield] rounded-md border bg-background px-1.5 text-center text-xs font-semibold tabular-nums outline-none focus:ring-2 focus:ring-primary/30 [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
											value={effectiveParallel}
											onchange={(event) => {
												const parsed = Number.parseInt(event.currentTarget.value, 10);
												if (!Number.isNaN(parsed)) {
													teamsStore.setNodeMaxConcurrentCards(selectedNode.id, parsed);
												} else {
													event.currentTarget.value = String(effectiveParallel);
												}
											}}
										/>
										<button
											type="button"
											aria-label={t('myaaw.teams.increase_parallel')}
											disabled={effectiveParallel >= MAX_CONCURRENT_CARDS}
											class="grid size-7 place-items-center rounded-md border bg-background text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-40"
											onclick={() =>
												teamsStore.setNodeMaxConcurrentCards(
													selectedNode.id,
													effectiveParallel + 1
												)}
										>
											<Plus class="size-3.5" />
										</button>
									</div>
								</div>
							</div>
							{#if isSelectedRootDirect}
								<div
									data-root-manager-permissions
									class="space-y-2 rounded-lg border bg-muted/20 p-3"
								>
									<p class="flex items-center gap-1.5 text-xs font-medium text-foreground">
										<ShieldCheck class="size-3.5 shrink-0 text-primary" />
										<span>{t('myaaw.teams.root_manager_title')}</span>
									</p>
									<div class="flex items-center justify-between gap-2.5">
										<span class="min-w-0 text-xs text-foreground">
											{t('myaaw.teams.root_manager_toggle')}
										</span>
										<Switch
											checked={Boolean(selectedNode.canManageTeam)}
											label={t('myaaw.teams.root_manager_toggle')}
											onchange={(checked) =>
												teamsStore.setNodeCanManageTeam(selectedNode.id, checked)}
										/>
									</div>
									<p class="text-[11px] leading-relaxed text-muted-foreground">
										{t('myaaw.teams.root_manager_help')}
									</p>
								</div>
							{/if}
						{/if}

						{#if selectedNode.kind !== 'user'}
							<div class="space-y-1.5">
								<p class="text-xs font-medium text-muted-foreground">
									{t('myaaw.teams.managers_count', { count: inbound.length })}
								</p>
								{#if inbound.length === 0}
									<p
										class="rounded-lg border border-dashed px-3 py-2 text-[11px] text-muted-foreground"
									>
										{t('myaaw.teams.no_managers')}
									</p>
								{:else}
									{#each inbound as edge (edge.id)}
										<div class="space-y-1.5 rounded-lg border bg-background/60 p-2.5">
											<div class="flex items-center justify-between gap-2">
												<button
													type="button"
													class="min-w-0 truncate text-left text-xs font-medium text-foreground hover:text-primary hover:underline"
													onclick={() => teamsStore.selectNode(edge.parent)}
												>
													{nodeDisplayName(edge.parent)}
												</button>
												<button
													type="button"
													class="shrink-0 rounded p-0.5 text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive"
													aria-label={t('myaaw.teams.remove_relation')}
													title={t('myaaw.teams.remove_relation')}
													onclick={() => teamsStore.removeEdge(edge.id)}
												>
													<Trash2 class="size-3.5" />
												</button>
											</div>
											<input
												maxlength={MAX_LABEL_CHARS}
												class="w-full rounded border bg-background px-2 py-1 text-[11px] outline-none focus:ring-1 focus:ring-primary/40"
												value={edge.label}
												placeholder={t('myaaw.teams.relation_label')}
												oninput={(event) =>
													teamsStore.setEdgeLabel(edge.id, event.currentTarget.value)}
												onchange={() => teamsStore.save()}
											/>
											<input
												maxlength={MAX_HINT_CHARS}
												class="w-full rounded border bg-background px-2 py-1 text-[11px] text-muted-foreground outline-none focus:text-foreground focus:ring-1 focus:ring-primary/40"
												value={edge.hint ?? ''}
												placeholder={t('myaaw.teams.hint_short_placeholder')}
												oninput={(event) =>
													teamsStore.setEdgeHint(edge.id, event.currentTarget.value)}
												onchange={() => teamsStore.save()}
											/>
										</div>
									{/each}
								{/if}
							</div>
						{/if}

						<div class="space-y-1.5">
							<p class="text-xs font-medium text-muted-foreground">
								{t('myaaw.teams.reports_count', { count: outbound.length })}
							</p>
							{#if outbound.length === 0}
								<p
									class="rounded-lg border border-dashed px-3 py-2 text-[11px] text-muted-foreground"
								>
									{t('myaaw.teams.no_reports')}
								</p>
							{:else}
								{#each outbound as edge (edge.id)}
									<div class="space-y-1.5 rounded-lg border bg-background/60 p-2.5">
										<div class="flex items-center justify-between gap-2">
											<button
												type="button"
												class="min-w-0 truncate text-left text-xs font-medium text-foreground hover:text-primary hover:underline"
												onclick={() => teamsStore.selectNode(edge.child)}
											>
												{nodeDisplayName(edge.child)}
											</button>
											<button
												type="button"
												class="shrink-0 rounded p-0.5 text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive"
												aria-label={t('myaaw.teams.remove_relation')}
												title={t('myaaw.teams.remove_relation')}
												onclick={() => teamsStore.removeEdge(edge.id)}
											>
												<Trash2 class="size-3.5" />
											</button>
										</div>
										<input
											maxlength={MAX_LABEL_CHARS}
											class="w-full rounded border bg-background px-2 py-1 text-[11px] outline-none focus:ring-1 focus:ring-primary/40"
											value={edge.label}
											placeholder={t('myaaw.teams.relation_label')}
											oninput={(event) =>
												teamsStore.setEdgeLabel(edge.id, event.currentTarget.value)}
											onchange={() => teamsStore.save()}
										/>
										<input
											maxlength={MAX_HINT_CHARS}
											class="w-full rounded border bg-background px-2 py-1 text-[11px] text-muted-foreground outline-none focus:text-foreground focus:ring-1 focus:ring-primary/40"
											value={edge.hint ?? ''}
											placeholder={t('myaaw.teams.hint_short_placeholder')}
											oninput={(event) =>
												teamsStore.setEdgeHint(edge.id, event.currentTarget.value)}
											onchange={() => teamsStore.save()}
										/>
									</div>
								{/each}
							{/if}
						</div>

						<!-- Add direct report form -->
						<div class="space-y-2 rounded-lg border bg-muted/30 p-3">
							<p class="flex items-center gap-1.5 text-xs font-medium text-foreground">
								<Link2 class="size-3.5 text-muted-foreground" />
								{t('myaaw.teams.add_relation')}
							</p>
							{#if targets.length === 0}
								<p class="text-[11px] text-muted-foreground">
									{t('myaaw.teams.no_available_targets')}
								</p>
							{:else}
								<select
									aria-label={t('myaaw.teams.select_report')}
									class="w-full rounded-md border bg-background px-2.5 py-1.5 text-xs outline-none focus:ring-2 focus:ring-primary/30"
									bind:value={targetId}
								>
									<option value="" disabled>{t('myaaw.teams.select_report')}</option>
									{#each targets as target (target.id)}
										<option value={target.id}>{nodeDisplayName(target.id)}</option>
									{/each}
								</select>
								<input
									maxlength={MAX_LABEL_CHARS}
									class="w-full rounded-md border bg-background px-2.5 py-1.5 text-xs outline-none focus:ring-2 focus:ring-primary/30"
									placeholder={t('myaaw.teams.label_optional')}
									bind:value={relationLabel}
								/>
								<input
									maxlength={MAX_HINT_CHARS}
									class="w-full rounded-md border bg-background px-2.5 py-1.5 text-xs outline-none focus:ring-2 focus:ring-primary/30"
									placeholder={t('myaaw.teams.hint_short_placeholder')}
									bind:value={relationHint}
								/>
								{#if formError}
									<p class="text-[11px] text-destructive">{formError}</p>
								{/if}
								<button
									type="button"
									class="inline-flex w-full items-center justify-center gap-1.5 rounded-md bg-primary px-2.5 py-1.5 text-xs font-medium text-primary-foreground transition-opacity hover:opacity-90"
									onclick={addRelation}
								>
									<Plus class="size-3.5" />
									{t('myaaw.teams.connect')}
								</button>
							{/if}
						</div>

						{#if selectedNode.kind !== 'user'}
							<div class="border-t pt-3">
								<button
									type="button"
									class="inline-flex w-full items-center justify-center gap-1.5 rounded-md border border-destructive/30 px-3 py-2 text-xs font-medium text-destructive transition-colors hover:bg-destructive/10"
									onclick={() => teamsStore.removeNode(selectedNode.id)}
								>
									<Trash2 class="size-3.5" />
									{t('myaaw.teams.remove_from_diagram')}
								</button>
							</div>
						{/if}
					</div>
				{/snippet}

				{#if selectedAgentName}
					<div
						role="tablist"
						aria-label={t('myaaw.teams.capabilities')}
						class="relative grid grid-cols-4 rounded-lg border bg-muted/40 p-0.5"
					>
						<span
							aria-hidden="true"
							class="pointer-events-none absolute inset-y-0.5 left-0.5 w-[calc((100%-0.25rem)/4)] rounded-md bg-primary transition-transform duration-200 ease-out will-change-transform"
							style:transform={`translateX(${activeTabIndex * 100}%)`}
						></span>
						{#each tabs as tabItem (tabItem.id)}
							{@const selected = activeTab === tabItem.id}
							<button
								type="button"
								role="tab"
								aria-selected={selected}
								class={[
									'relative z-10 flex min-w-0 items-center justify-center gap-1 rounded-md px-1 py-1.5 text-[11px] font-medium select-none transition-colors duration-150',
									selected
										? 'text-primary-foreground'
										: 'text-muted-foreground hover:text-foreground'
								]}
								onclick={() => (activeTab = tabItem.id)}
							>
								<tabItem.icon class="size-3 shrink-0" />
								<span class="truncate">{t(tabItem.labelKey)}</span>
							</button>
						{/each}
					</div>

					{#if activeTab === 'relations'}
						{@render relations()}
					{:else}
						{#key `${selectedAgentName}:${activeTab}`}
							<TeamsAgentInfo agent={selectedAgentName} view={activeTab} />
						{/key}
					{/if}
				{:else}
					{#if selectedNode.kind === 'agent'}
						<p
							class="rounded-lg border border-dashed bg-muted/20 px-3 py-2 text-xs leading-relaxed text-muted-foreground"
						>
							{t('myaaw.teams.demo_agent')}
						</p>
					{/if}
					{@render relations()}
				{/if}
			</div>
		{:else}
			<p
				class="mt-2 flex flex-col items-center gap-2 text-center text-xs leading-relaxed text-muted-foreground"
			>
				<EmptyMascot size={64} />
				{t('myaaw.teams.empty_selection_hint')}
			</p>
		{/if}
	</div>
</div>
