<script lang="ts">
	import { Check } from 'lucide-svelte';
	import type { Snippet } from 'svelte';
	import type { AgentInfo } from '$lib/types';
	import MascotProfile from '$lib/components/common/MascotProfile.svelte';
	import RuntimeBadge from '$lib/components/common/RuntimeBadge.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { agentSelection } from '$lib/stores';

	const { t } = useTranslation();
	interface Props {
		compact: boolean;
		onSelect: (name: string) => void;
		onClose: () => void;
		actions?: Snippet<[AgentInfo]>;
	}
	let { compact, onSelect, onClose, actions }: Props = $props();
</script>

<section
	aria-label={t('myaaw.bots.select_agent')}
	class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto p-2"
>
	{#if !compact}
		<h2
			class="truncate px-2 pt-2 pb-3 text-xs font-semibold whitespace-nowrap text-muted-foreground"
		>
			{t('myaaw.bots.select_agent')}
		</h2>
	{/if}
	<div class="space-y-1">
		{#each agentSelection.agents as bot (bot.name)}
			{@const active = agentSelection.selected === bot.name}
			<div
				class={[
					'flex items-center overflow-hidden rounded-xl',
					compact ? (actions ? 'flex-col gap-0.5 pb-1' : 'flex-col') : actions ? 'gap-1 pr-2' : '',
					active ? 'bg-accent text-accent-foreground' : 'hover:bg-muted/70'
				]}
			>
				<button
					type="button"
					aria-label={bot.name}
					aria-pressed={active}
					title={compact ? bot.name : undefined}
					class={[
						'flex min-h-10 min-w-0 items-center rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring',
						compact ? 'w-full justify-center' : 'flex-1 gap-2.5 px-2 py-1.5 text-left'
					]}
					onclick={() => {
						onSelect(bot.name);
						onClose();
					}}
				>
					<span class="relative grid size-8 shrink-0 place-items-center rounded-lg bg-muted/60">
						<MascotProfile size={26} color={bot.agent_color} />
						<RuntimeBadge runtimeType={bot.runtime_type} runtimePreset={bot.runtime_preset} />
						<span
							aria-hidden="true"
							class={[
								'absolute -right-0.5 -bottom-0.5 size-2 rounded-full ring-2 ring-card',
								bot.running ? 'bg-emerald-500' : 'bg-muted-foreground/40'
							]}
						></span>
					</span>
					{#if !compact}
						<span class="min-w-0 flex-1 truncate text-sm font-medium">{bot.name}</span>
						{#if bot.default}
							<span class="shrink-0 text-xs text-muted-foreground">{t('myaaw.agent.default')}</span>
						{/if}
						{#if active}<Check class="size-4 shrink-0" />{/if}
					{/if}
				</button>
				{@render actions?.(bot)}
			</div>
		{/each}
	</div>
	{#if agentSelection.error}
		<p role="alert" class="p-2 text-xs wrap-break-word text-destructive" class:sr-only={compact}>
			{agentSelection.error}
		</p>
	{:else if !agentSelection.agents.length}
		<p class="p-2 text-xs text-muted-foreground" class:sr-only={compact}>
			{t(agentSelection.loaded ? 'myaaw.agent.none' : 'common.loading')}
		</p>
	{/if}
</section>
