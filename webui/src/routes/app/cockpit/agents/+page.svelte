<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import {
		ChevronRight,
		MessageSquarePlus,
		Network,
		RefreshCw,
		Search,
		ShieldAlert,
		X
	} from 'lucide-svelte';
	import EmptyMascot from '$lib/components/common/EmptyMascot.svelte';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import RuntimeBadge from '$lib/components/common/RuntimeBadge.svelte';
	import TopBarActions from '$lib/components/app/TopBarActions.svelte';
	import TopBarButton from '$lib/components/app/TopBarButton.svelte';
	import { resolveAgentActivity } from '$lib/components/teams/activity';
	import { Button } from '$lib/components/ui/button';
	import { colorOf, type BloubCycle, type BloubMood } from '$lib/bloub';
	import { agentSelection } from '$lib/stores';
	import { approvalQueue } from '$lib/stores/approvalQueue.svelte';
	import { botPreviews, streamingReplyFromItems } from '$lib/stores/botPreviews.svelte';
	import { chatRuns } from '$lib/stores/chatRuns.svelte';
	import { conversationsStore } from '$lib/stores/conversations.svelte';
	import { teamsStore } from '$lib/stores/teams.svelte';
	import { unreadChats } from '$lib/stores/unreadChats.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { formatChatTimestamp } from '$lib/utils/time';

	const { t, locale } = useTranslation();

	let query = $state('');
	let refreshing = $state(false);
	const observedAgents = new Set<string>();

	function agentMotion(name: string, running: boolean): { mood: BloubMood; cycle?: BloubCycle } {
		if (!running) return { mood: 'attentif', cycle: 'sleep' };
		const activity = resolveAgentActivity(name);
		if (activity.status === 'approval') return { mood: 'attentif', cycle: 'notification' };
		if (activity.status === 'working') return { mood: 'typing' };
		return { mood: 'attentif', cycle: 'idle' };
	}

	function activeStream(name: string) {
		return chatRuns.all().find((run) => run.agent === name && run.streaming);
	}

	function previewLine(name: string, running: boolean): string {
		const stream = activeStream(name);
		if (stream) {
			const live = streamingReplyFromItems(stream.items);
			return live || t('myaaw.bots.thinking');
		}
		const preview = botPreviews.get(name);
		if (preview?.text) return preview.text;
		if (preview?.title) return preview.title;
		return running ? t('myaaw.bots.ready') : t('myaaw.bots.stopped');
	}

	function previewTime(name: string): string {
		const updated = botPreviews.get(name)?.updatedAt;
		if (!updated) return '';
		return formatChatTimestamp(updated, locale.value, t('myaaw.chat.yesterday'));
	}

	function readLastConversation(name: string): string {
		if (typeof localStorage === 'undefined') return '';
		try {
			const raw = localStorage.getItem('myaaw_last_conversation');
			if (!raw) return '';
			const parsed: unknown = JSON.parse(raw);
			if (parsed && typeof parsed === 'object') {
				return (parsed as Record<string, string>)[name] ?? '';
			}
		} catch {
			// Ignore malformed storage entries.
		}
		return '';
	}

	function clearLastConversation(name: string) {
		if (typeof localStorage === 'undefined') return;
		try {
			const raw = localStorage.getItem('myaaw_last_conversation');
			if (!raw) return;
			const parsed: unknown = JSON.parse(raw);
			if (parsed && typeof parsed === 'object' && name in parsed) {
				delete (parsed as Record<string, string>)[name];
				localStorage.setItem('myaaw_last_conversation', JSON.stringify(parsed));
			}
		} catch {
			// Ignore malformed storage entries.
		}
	}

	const rootAgents = $derived.by(() => {
		const seen = new Set<string>();
		const list: Array<{
			name: string;
			label: string;
			color: ReturnType<typeof colorOf>;
			running: boolean;
			runtimeType?: string;
			runtimePreset?: string;
			directReports: number;
		}> = [];

		for (const edge of teamsStore.edges) {
			if (edge.parent !== 'user') continue;
			const name = edge.child.startsWith('agent:') ? edge.child.slice('agent:'.length) : edge.child;
			if (!name || seen.has(name)) continue;
			seen.add(name);
			const reg = agentSelection.agents.find((a) => a.name === name);
			const directReports = teamsStore.edges.filter((e) => e.parent === edge.child).length;
			list.push({
				name,
				label: edge.label?.trim() || '',
				color: colorOf(reg?.agent_color),
				running: Boolean(reg?.running),
				runtimeType: reg?.runtime_type,
				runtimePreset: reg?.runtime_preset,
				directReports
			});
		}

		return list;
	});

	const searchTerm = $derived(query.trim().toLowerCase());
	const filteredAgents = $derived.by(() => {
		if (!searchTerm) return rootAgents;
		return rootAgents.filter(
			(agent) =>
				agent.name.toLowerCase().includes(searchTerm) ||
				agent.label.toLowerCase().includes(searchTerm)
		);
	});

	const runningCount = $derived(rootAgents.filter((a) => a.running).length);

	$effect(() => {
		for (const agent of rootAgents) {
			if (observedAgents.has(agent.name)) continue;
			observedAgents.add(agent.name);
			void (async () => {
				try {
					const res = await conversationsStore.fetchList(agent.name, { limit: 10 });
					const rows = res.conversations ?? [];
					if (rows.length > 0) {
						unreadChats.observe(agent.name, rows, unreadChats.revision());
						const top = rows[0];
						if (top && !botPreviews.get(agent.name)?.conversationId) {
							botPreviews.seed(agent.name, {
								conversationId: top.id,
								text: '',
								title: top.title ?? '',
								updatedAt: top.updated_at ?? ''
							});
						}
					}
				} catch {
					// Ignore offline or stopped agents.
				}
			})();
		}
	});

	onMount(() => {
		if (!teamsStore.loaded && !teamsStore.loading) {
			void teamsStore.hydrate();
		}
	});

	function openMainAgentChat(name: string) {
		agentSelection.select(name);
		const targetId = readLastConversation(name) || botPreviews.get(name)?.conversationId || '';
		const targetHref = targetId
			? `/app/cockpit/chat/${encodeURIComponent(targetId)}`
			: '/app/cockpit/chat';
		void goto(targetHref);
	}

	function startNewMainAgentChat(name: string, event: MouseEvent) {
		event.stopPropagation();
		clearLastConversation(name);
		agentSelection.select(name);
		void goto('/app/cockpit/chat?new=1');
	}

	async function refresh() {
		if (refreshing) return;
		refreshing = true;
		try {
			await Promise.all([agentSelection.load(true), teamsStore.hydrate()]);
		} finally {
			refreshing = false;
		}
	}
</script>

<TopBarActions id="cockpit-main-agents-actions">
	{#snippet children()}
		<TopBarButton
			label={t('common.refresh')}
			icon={RefreshCw}
			onclick={refresh}
			loading={refreshing}
		/>
	{/snippet}
</TopBarActions>

<div class="mx-auto flex w-full max-w-4xl flex-col gap-4 pb-6">
	<!-- Summary header -->
	<div class="flex flex-wrap items-center justify-between gap-3 px-0.5">
		<div class="min-w-0 space-y-0.5">
			<div class="flex items-center gap-2 text-[13px] text-muted-foreground">
				<span class="inline-flex items-center gap-1.5 font-medium text-foreground">
					<span class="size-2 rounded-full bg-emerald-500"></span>
					<span class="tabular-nums">{runningCount}</span>
					{t('myaaw.bots.filter_running')}
				</span>
				<span>·</span>
				<span class="tabular-nums">{rootAgents.length} {t('myaaw.cockpit.main_agents')}</span>
			</div>
			<p class="text-[length:var(--mobile-subhead)] text-muted-foreground">
				{t('myaaw.cockpit.main_agents_subtitle')}
			</p>
		</div>
		<Button
			size="sm"
			variant="outline"
			href="/app/cockpit/teams"
			class="mobile-press h-9 shrink-0 gap-1.5 rounded-xl bg-card/80 text-[13px]"
		>
			<Network class="size-3.5" />
			{t('myaaw.cockpit.open_map')}
		</Button>
	</div>

	{#if rootAgents.length > 3}
		<div class="relative">
			<Search
				class="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-muted-foreground"
			/>
			<input
				type="search"
				bind:value={query}
				placeholder={t('common.search')}
				aria-label={t('common.search')}
				class="h-10.5 w-full rounded-xl border border-input bg-card/80 pr-9 pl-10 text-base text-foreground outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-1 focus-visible:ring-ring/50 md:h-9 md:text-sm"
			/>
			{#if query}
				<button
					type="button"
					onclick={() => (query = '')}
					aria-label={t('common.clear')}
					class="absolute top-1/2 right-2.5 grid size-6 -translate-y-1/2 place-items-center rounded-full text-muted-foreground hover:bg-muted hover:text-foreground"
				>
					<X class="size-3.5" />
				</button>
			{/if}
		</div>
	{/if}

	{#if !teamsStore.loaded && teamsStore.loading}
		<div class="mobile-grouped-list divide-y divide-border/65">
			{#each [0, 1, 2] as idx (idx)}
				<div class="flex items-center gap-3 px-4 py-3.5">
					<div class="skeleton-delayed size-11 shrink-0 rounded-2xl bg-muted"></div>
					<div class="min-w-0 flex-1 space-y-2">
						<div class="skeleton-delayed h-4 w-32 rounded bg-muted"></div>
						<div class="skeleton-delayed h-3 w-48 rounded bg-muted/75"></div>
					</div>
				</div>
			{/each}
		</div>
	{:else if rootAgents.length === 0}
		<div class="flex flex-col items-center rounded-3xl border bg-card/80 px-6 py-10 text-center">
			<EmptyMascot mood="curieux" size={88} />
			<h2 class="mt-3 text-base font-semibold text-foreground">
				{t('myaaw.cockpit.main_agents')}
			</h2>
			<p class="mt-1 max-w-sm text-sm text-muted-foreground">
				{t('myaaw.cockpit.no_root_leads')}
			</p>
			<Button href="/app/cockpit/teams" size="sm" class="mobile-press mt-4 gap-1.5 rounded-xl">
				<Network class="size-4" />
				{t('myaaw.cockpit.open_teams')}
			</Button>
		</div>
	{:else if filteredAgents.length === 0}
		<div class="rounded-2xl border bg-card/80 px-4 py-8 text-center text-sm text-muted-foreground">
			{t('myaaw.command.empty')}
		</div>
	{:else}
		<div class="mobile-grouped-list divide-y divide-border/65">
			{#each filteredAgents as agent (agent.name)}
				{@const pendingApprovals = approvalQueue.list(agent.name).length}
				{@const unread = unreadChats.count(agent.name)}
				{@const motion = agentMotion(agent.name, agent.running)}
				{@const time = previewTime(agent.name)}
				<div
					role="button"
					tabindex="0"
					onclick={() => openMainAgentChat(agent.name)}
					onkeydown={(event) => {
						if (event.key === 'Enter' || event.key === ' ') {
							event.preventDefault();
							openMainAgentChat(agent.name);
						}
					}}
					class="mobile-press flex min-h-18 w-full cursor-pointer items-center gap-2.5 px-3.5 py-3 text-left transition-colors hover:bg-muted/45 active:bg-muted/65 focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:outline-none sm:gap-3 sm:px-4"
				>
					<span
						class="relative grid size-11 shrink-0 place-items-center rounded-2xl bg-muted/55 ring-1 ring-border/50"
					>
						<Myaaw mood={motion.mood} cycle={motion.cycle} size={34} tight color={agent.color} />
						<RuntimeBadge
							runtimeType={agent.runtimeType}
							runtimePreset={agent.runtimePreset}
							class="-top-1.5 -left-1.5"
						/>
						<span
							aria-hidden="true"
							class={[
								'absolute -right-0.5 -bottom-0.5 z-10 size-2.5 rounded-full ring-2 ring-card',
								agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
							]}
						></span>
					</span>

					<div class="min-w-0 flex-1 overflow-hidden">
						<div class="flex min-w-0 items-center gap-1.5">
							<span class="min-w-0 truncate text-[15px] font-semibold text-foreground">
								{agent.name}
							</span>
							{#if agent.label}
								<span
									class="max-w-36 min-w-0 truncate rounded-full bg-muted px-2 py-0.5 text-[11px] font-medium text-muted-foreground"
								>
									{agent.label}
								</span>
							{/if}
							{#if time}
								<span
									class="ml-auto hidden shrink-0 text-[11px] text-muted-foreground tabular-nums sm:inline"
								>
									{time}
								</span>
							{/if}
						</div>
						<p class="mt-0.5 truncate text-[13px] text-muted-foreground">
							{previewLine(agent.name, agent.running)}
						</p>
						{#if time}
							<p class="mt-1 truncate text-[11px] text-muted-foreground/75 tabular-nums sm:hidden">
								{time}
							</p>
						{/if}
					</div>

					<div class="flex shrink-0 items-center gap-1 sm:gap-1.5">
						{#if pendingApprovals > 0}
							<span
								title={t('myaaw.chat.need_approval')}
								class="inline-flex h-5 min-w-5 items-center justify-center gap-0.5 rounded-full bg-amber-500 px-1.5 text-[11px] leading-none font-semibold text-white tabular-nums"
							>
								<ShieldAlert class="size-3 shrink-0" />
								{pendingApprovals > 9 ? '9+' : pendingApprovals}
							</span>
						{/if}
						{#if unread > 0}
							<span
								aria-label={t('myaaw.chat.unread')}
								class="grid h-5 min-w-5 place-items-center rounded-full bg-primary px-1.5 text-[11px] leading-none font-semibold text-primary-foreground tabular-nums"
							>
								{unread > 99 ? '99+' : unread}
							</span>
						{/if}
						<button
							type="button"
							onclick={(e) => startNewMainAgentChat(agent.name, e)}
							title={t('myaaw.chat.new')}
							aria-label={`${t('myaaw.chat.new')} · ${agent.name}`}
							class="mobile-press grid size-9 shrink-0 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
						>
							<MessageSquarePlus class="size-4" />
						</button>
						<ChevronRight class="size-4 shrink-0 text-muted-foreground/60" />
					</div>
				</div>
			{/each}
		</div>
	{/if}
</div>
