<script lang="ts">
	import { GripVertical, MoreHorizontal } from 'lucide-svelte';
	import AgentMoreMenuItems from '$lib/components/app/AgentMoreMenuItems.svelte';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import RuntimeBadge from '$lib/components/common/RuntimeBadge.svelte';
	import { resolveAgentActivity } from './activity';
	import { colorOf } from '$lib/bloub';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { toastStore } from '$lib/stores';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';
	import { preferences } from '$lib/stores/preferences.svelte';
	import { TEAM_AGENT_DRAG_TYPE, teamsStore } from '$lib/stores/teams.svelte';

	let { onClose }: { onClose: () => void } = $props();
	const { t } = useTranslation();
	// Same rule as the app layout: focus mode never shows the left app rail.
	// When the rail is visible it already covers the agent pages, so the menu
	// drops them like the bots list does.
	const appRailVisible = $derived(
		preferences.value.shellMode !== 'focus' && preferences.value.showAppNavRail
	);
</script>

<div class="flex min-h-0 flex-1 flex-col">
	<div class="space-y-1.5 border-b p-4">
		<h2 class="text-sm font-semibold">{t('myaaw.teams.available_agents')}</h2>
		<p class="text-xs leading-relaxed text-muted-foreground">{t('myaaw.teams.agent_hint')}</p>
	</div>
	<ul class="min-h-0 flex-1 space-y-1 overflow-y-auto p-2">
		{#each agentSelection.agents as agent (agent.name)}
			{@const added = teamsStore.hasAgent(agent.name)}
			{@const activity = resolveAgentActivity(agent.name)}
			<li class="flex items-center gap-1">
				<button
					type="button"
					draggable={!added}
					class={[
						'flex min-w-0 flex-1 items-center gap-2 rounded-lg px-2 py-1.5 text-left text-sm transition-colors hover:bg-muted',
						added ? 'text-muted-foreground' : 'cursor-grab'
					]}
					title={added ? t('myaaw.teams.focus_on_canvas') : t('myaaw.teams.agent_hint')}
					ondragstart={(event) => {
						if (!event.dataTransfer || added) return;
						event.dataTransfer.effectAllowed = 'copy';
						event.dataTransfer.setData(TEAM_AGENT_DRAG_TYPE, agent.name);
					}}
					onclick={() => {
						if (added) {
							teamsStore.focusNode(`agent:${agent.name}`);
							onClose();
							return;
						}
						const result = teamsStore.addNode(agent.name, colorOf(agent.agent_color));
						if (result.ok) onClose();
						else if (result.errorKey) toastStore.error(t(result.errorKey));
					}}
				>
					<span class="relative shrink-0">
						<Myaaw mood="attentif" size={28} color={colorOf(agent.agent_color)} />
						<RuntimeBadge
							runtimeType={agent.runtime_type}
							runtimePreset={agent.runtime_preset}
							class="-top-1.5 -left-1.5"
						/>
						{#if activity.status === 'working'}
							<span aria-hidden="true" class="absolute right-0 bottom-0 flex size-2.5">
								<span
									class="absolute inline-flex size-full animate-ping rounded-full bg-blue-500 opacity-75"
								></span>
								<span
									class="relative inline-flex size-2.5 rounded-full bg-blue-500 ring-2 ring-card"
								></span>
							</span>
						{:else if activity.status === 'approval'}
							<span
								aria-hidden="true"
								class="absolute right-0 bottom-0 size-2.5 rounded-full bg-amber-500 ring-2 ring-card"
							></span>
						{:else}
							<span
								aria-hidden="true"
								class={[
									'absolute right-0 bottom-0 size-2.5 rounded-full ring-2 ring-card',
									agent.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
								]}
							></span>
						{/if}
						<span class="sr-only">
							{t(
								activity.status === 'working'
									? 'myaaw.teams.status_working'
									: activity.status === 'approval'
										? 'myaaw.teams.status_approval'
										: agent.running
											? 'myaaw.agent.running'
											: 'myaaw.agent.stopped'
							)}
						</span>
					</span>
					<span class="min-w-0 flex-1 truncate">{agent.name}</span>
					{#if added}
						<span
							class="shrink-0 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
						>
							{t('myaaw.teams.on_canvas')}
						</span>
					{:else}
						<GripVertical class="size-4 shrink-0 text-muted-foreground" />
					{/if}
				</button>
				<DropdownMenu.Root>
					<DropdownMenu.Trigger
						aria-label={`${t('myaaw.bots.actions')}: ${agent.name}`}
						class="grid size-8 shrink-0 place-items-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
					>
						<MoreHorizontal class="size-4" />
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="end" class="w-48">
						<AgentMoreMenuItems
							agent={agent.name}
							running={agent.running}
							includeChatActions
							includeServerControls
							includeNavigation={!appRailVisible}
							includeUtilityLinks
							passAgentParam
							onNavigate={onClose}
						/>
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			</li>
		{:else}
			<li class="p-2 text-xs text-muted-foreground">
				{agentSelection.error ||
					t(agentSelection.loading ? 'myaaw.teams.loading_agents' : 'myaaw.agent.none')}
			</li>
		{/each}
	</ul>
</div>
