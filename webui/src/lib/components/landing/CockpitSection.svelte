<script lang="ts">
	import { currentMascotColor } from '$lib/theme';
	import { onMount } from 'svelte';
	import {
		Brain,
		Check,
		CheckCircle2,
		ChevronDown,
		Clock,
		FolderKanban,
		LayoutGrid,
		MessageSquare,
		Plus,
		Send,
		UserRound,
		Users,
		Wrench
	} from 'lucide-svelte';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import ChatStep from '$lib/components/common/ChatStep.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { isReducedMotion, loadGsap, motionPop } from '$lib/landing/motion';
	import {
		COCKPIT_COLUMNS,
		COCKPIT_FEATURES,
		COCKPIT_TEAM_LEAD,
		COCKPIT_TEAM_SPECIALISTS,
		COCKPIT_VIEWS,
		type CockpitAgent,
		type CockpitColumnId,
		type CockpitFeatureId,
		type CockpitViewId
	} from '$lib/landing/sections';

	const { t } = useTranslation();

	let sectionEl: HTMLElement | null = $state(null);
	let activeView = $state<CockpitViewId>('teams');
	let expandedStep = $state<'think' | 'kanban' | null>(null);
	let activityOpen = $state(true);
	let phaseOpen = $state(true);

	const BRANCH_X = [12, 37.5, 62.5, 88] as const;

	function branchLabelX(cx: number) {
		const sx = 50 + (cx - 50) * 0.28;
		let low = 0;
		let high = 1;
		for (let i = 0; i < 18; i += 1) {
			const t = (low + high) / 2;
			const mt = 1 - t;
			const y = 3 * mt * mt * t * 55 + 3 * mt * t * t * 45 + t * t * t * 100;
			if (y < 56) low = t;
			else high = t;
		}
		const t = (low + high) / 2;
		const mt = 1 - t;
		return (mt * mt * mt + 3 * mt * mt * t) * sx + (3 * mt * t * t + t * t * t) * cx;
	}

	function featureIcon(id: CockpitFeatureId) {
		switch (id) {
			case 'teams':
				return Users;
			case 'kanban':
				return LayoutGrid;
			default:
				return MessageSquare;
		}
	}

	function viewIcon(view: CockpitViewId) {
		switch (view) {
			case 'teams':
				return Users;
			case 'kanban':
				return FolderKanban;
			default:
				return MessageSquare;
		}
	}

	function columnDot(id: CockpitColumnId) {
		switch (id) {
			case 'todo':
				return 'bg-blue-500';
			case 'progress':
				return 'bg-emerald-500';
			case 'blocked':
				return 'bg-orange-500';
			case 'review':
				return 'bg-violet-500';
			case 'done':
				return 'bg-emerald-600';
			default:
				return 'bg-muted-foreground/45';
		}
	}

	function statusDot(status: CockpitAgent['status']) {
		switch (status) {
			case 'running':
				return 'bg-emerald-500';
			case 'idle':
				return 'bg-amber-500';
			default:
				return 'bg-muted-foreground/40';
		}
	}

	function priorityClass(priority: 'high' | 'medium' | 'low') {
		switch (priority) {
			case 'high':
				return 'bg-rose-500/10 text-rose-600 dark:text-rose-400';
			case 'medium':
				return 'bg-amber-500/10 text-amber-600 dark:text-amber-400';
			default:
				return 'bg-muted text-muted-foreground';
		}
	}

	onMount(() => {
		if (!sectionEl || isReducedMotion()) return;

		let cancelled = false;
		let ctx: { revert: () => void } | null = null;

		void loadGsap().then((bundle) => {
			if (cancelled || !bundle || !sectionEl || isReducedMotion()) return;
			const { gsap } = bundle;

			ctx = gsap.context(() => {
				gsap.from('[data-cockpit-hairline]', {
					scaleX: 0,
					transformOrigin: 'left center',
					duration: 0.8,
					ease: 'power3.out',
					scrollTrigger: {
						trigger: sectionEl,
						start: 'top 84%',
						once: true
					}
				});

				gsap.from('[data-cockpit-intro]', {
					y: 18,
					opacity: 0,
					duration: 0.65,
					stagger: 0.08,
					ease: 'power3.out',
					clearProps: 'transform,opacity',
					scrollTrigger: {
						trigger: sectionEl,
						start: 'top 82%',
						once: true
					}
				});

				gsap.from('[data-cockpit-feature]', {
					y: 16,
					opacity: 0,
					duration: 0.5,
					stagger: 0.06,
					ease: 'power3.out',
					clearProps: 'transform,opacity',
					scrollTrigger: {
						trigger: '[data-cockpit-features]',
						start: 'top 86%',
						once: true
					}
				});

				gsap.from('[data-cockpit-stage]', {
					y: 20,
					opacity: 0,
					duration: 0.7,
					ease: 'power3.out',
					clearProps: 'transform,opacity',
					scrollTrigger: {
						trigger: '[data-cockpit-stage]',
						start: 'top 86%',
						once: true
					}
				});
			}, sectionEl);
		});

		return () => {
			cancelled = true;
			ctx?.revert();
		};
	});
</script>

<section
	id="cockpit"
	data-landing-section
	bind:this={sectionEl}
	class="relative mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-28"
>
	<div class="mb-12">
		<div class="mb-5 flex flex-wrap items-center justify-between gap-3">
			<div class="flex items-center gap-3">
				<span class="landing-label text-primary">04</span>
				<span class="landing-label text-muted-foreground">{t('landing.cockpit.eyebrow')}</span>
			</div>
			<span
				class="landing-mono inline-flex items-center gap-1.5 rounded-full border border-border/60 bg-muted/40 px-2.5 py-0.5 text-[11px] text-muted-foreground"
			>
				{t('landing.cockpit.sample_badge')}
			</span>
		</div>
		<div data-cockpit-hairline class="mb-8 h-px w-full bg-border/60"></div>

		<div class="grid gap-6 lg:grid-cols-12 lg:items-end">
			<h2
				data-cockpit-intro
				class="min-w-0 text-3xl font-semibold tracking-tight text-foreground sm:text-4xl lg:col-span-7"
			>
				{t('landing.cockpit.title')}
			</h2>
			<p
				data-cockpit-intro
				class="min-w-0 text-sm leading-relaxed text-muted-foreground sm:text-base lg:col-span-5"
			>
				{t('landing.cockpit.lead')}
			</p>
		</div>
	</div>

	<div class="grid gap-6 lg:grid-cols-[0.74fr_1.26fr] lg:items-start">
		<div class="min-w-0 space-y-4">
			<div data-cockpit-features class="space-y-2.5">
				{#each COCKPIT_FEATURES as feature (feature.id)}
					{@const Icon = featureIcon(feature.id)}
					<div
						data-cockpit-feature
						class="flex gap-3 rounded-xl border border-border/60 bg-card/70 p-3.5"
					>
						<span
							class="grid size-8 shrink-0 place-items-center rounded-lg border border-border/60 bg-muted/40 text-primary"
						>
							<Icon class="size-4" />
						</span>
						<div class="min-w-0">
							<h3 class="text-sm font-semibold text-foreground">{t(feature.titleKey)}</h3>
							<p class="mt-1 text-xs leading-relaxed text-muted-foreground">
								{t(feature.bodyKey)}
							</p>
						</div>
					</div>
				{/each}
			</div>
		</div>

		<div
			data-cockpit-stage
			class="frost-card min-w-0 overflow-hidden rounded-2xl border border-border/80 bg-card text-card-foreground"
		>
			<div
				class="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 bg-muted/20 px-3.5 py-2.5"
			>
				<div class="flex min-w-0 items-center gap-2">
					<LayoutGrid class="size-3.5 shrink-0 text-primary" />
					<span class="landing-mono truncate text-[11px] font-semibold text-foreground">
						{t('landing.cockpit.panel_title')}
					</span>
					<span class="landing-mono truncate text-[10px] text-muted-foreground">
						{t('landing.cockpit.panel_subtitle')}
					</span>
				</div>

				<div
					class="flex items-center gap-0.5 rounded-full border border-border/60 bg-background/70 p-0.5"
					role="tablist"
					aria-label={t('landing.cockpit.panel_title')}
				>
					{#each COCKPIT_VIEWS as view (view)}
						{@const Icon = viewIcon(view)}
						<button
							type="button"
							role="tab"
							aria-selected={activeView === view}
							onclick={() => (activeView = view)}
							class="landing-mono inline-flex items-center gap-1 rounded-full px-2 py-1 text-[10px] transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/60 {activeView ===
							view
								? 'bg-primary text-primary-foreground'
								: 'text-muted-foreground hover:text-foreground'}"
						>
							<Icon class="size-3" />
							{t(`landing.cockpit.view_${view}`)}
						</button>
					{/each}
				</div>
			</div>

			{#key activeView}
				<div use:motionPop={{ y: 6, duration: 0.24 }}>
					{#if activeView === 'teams'}
						<div class="canvas-dots border-b border-border/60 p-4 sm:p-5">
							<div class="overflow-x-auto" data-lenis-prevent>
								<div class="mx-auto min-w-[30rem] max-w-xl">
									<div
										class="mx-auto flex w-40 items-center gap-2 rounded-xl border border-border/70 bg-card px-2.5 py-2 shadow-xs"
									>
										<span
											class="grid size-6 shrink-0 place-items-center rounded-full bg-muted text-muted-foreground"
										>
											<UserRound class="size-3.5" />
										</span>
										<div class="min-w-0">
											<p class="truncate text-[11px] font-semibold text-foreground">
												{t('landing.cockpit.team_you')}
											</p>
											<p class="landing-mono truncate text-[9px] text-muted-foreground">
												{t('landing.cockpit.team_root_role')}
											</p>
										</div>
									</div>

									<div class="relative mx-auto flex h-8 w-full items-center justify-center">
										<span class="absolute inset-y-0 left-1/2 w-px -translate-x-1/2 bg-border"
										></span>
										<span
											class="landing-mono relative inline-flex items-center gap-1 rounded-full border border-border/70 bg-card px-2 py-0.5 text-[9px] text-muted-foreground"
										>
											{t(COCKPIT_TEAM_LEAD.roleKey)}
											<span class="size-1 rounded-full bg-foreground/70"></span>
										</span>
									</div>

									<div
										class="mx-auto min-w-0 rounded-lg border border-border/70 bg-card p-1.5 shadow-xs"
										style:width="calc((100% - 1.125rem) / 4)"
									>
										<div class="flex min-w-0 items-center gap-1">
											<Myaaw size={16} mood={COCKPIT_TEAM_LEAD.mood} color={currentMascotColor()} />
											<p class="truncate text-[10px] font-semibold text-foreground">
												{COCKPIT_TEAM_LEAD.name}
											</p>
										</div>
										<div class="mt-1 flex min-w-0 items-center gap-1">
											<span
												class={[
													'size-1.5 shrink-0 rounded-full',
													statusDot(COCKPIT_TEAM_LEAD.status)
												]}
											></span>
											<span class="landing-mono truncate text-[8px] text-muted-foreground">
												{t(`landing.cockpit.team_status_${COCKPIT_TEAM_LEAD.status}`)}
											</span>
										</div>
										<p class="landing-mono mt-0.5 truncate text-[8px] text-muted-foreground">
											{t('landing.cockpit.team_meta', {
												tools: COCKPIT_TEAM_LEAD.tools,
												skills: COCKPIT_TEAM_LEAD.skills
											})}
										</p>
									</div>

									<div class="relative h-24">
										<svg
											class="pointer-events-none absolute inset-0 h-full w-full"
											viewBox="0 0 100 100"
											preserveAspectRatio="none"
											aria-hidden="true"
										>
											{#each COCKPIT_TEAM_SPECIALISTS as agent, index (agent.name)}
												{@const cx = BRANCH_X[index] ?? 50}
												{@const sx = 50 + (cx - 50) * 0.28}
												<path
													d={`M ${sx} 0 C ${sx} 55, ${cx} 45, ${cx} 100`}
													fill="none"
													stroke="var(--border)"
													stroke-width="1"
													stroke-linecap="round"
													vector-effect="non-scaling-stroke"
												/>
											{/each}
										</svg>

										{#each COCKPIT_TEAM_SPECIALISTS as agent, index (agent.name)}
											{@const cx = BRANCH_X[index] ?? 50}
											<span
												class="landing-mono absolute top-[56%] z-10 inline-flex -translate-x-1/2 -translate-y-1/2 items-center gap-1 rounded-full border border-border/70 bg-card px-2 py-0.5 text-[8px] whitespace-nowrap text-muted-foreground shadow-xs"
												style:left={`${branchLabelX(cx)}%`}
											>
												{t(agent.roleKey)}
												<span class="size-1 rounded-full bg-foreground/70"></span>
											</span>
											<span
												class="absolute bottom-0 z-10 size-0 border-x-[4px] border-t-[6px] border-x-transparent"
												style:left={`${cx}%`}
												style:border-top-color="var(--border)"
											></span>
										{/each}
									</div>

									<div class="grid grid-cols-4 gap-1.5">
										{#each COCKPIT_TEAM_SPECIALISTS as agent (agent.name)}
											<div
												class="min-w-0 rounded-lg border border-border/70 bg-card p-1.5 shadow-xs"
											>
												<div class="flex min-w-0 items-center gap-1">
													<Myaaw size={16} mood={agent.mood} color={agent.color} />
													<p class="truncate text-[10px] font-semibold text-foreground">
														{agent.name}
													</p>
												</div>
												<div class="mt-1 flex min-w-0 items-center gap-1">
													<span class={['size-1.5 shrink-0 rounded-full', statusDot(agent.status)]}
													></span>
													<span class="landing-mono truncate text-[8px] text-muted-foreground">
														{t(`landing.cockpit.team_status_${agent.status}`)}
													</span>
												</div>
												<p class="landing-mono mt-0.5 truncate text-[8px] text-muted-foreground">
													{t('landing.cockpit.team_meta', {
														tools: agent.tools,
														skills: agent.skills
													})}
												</p>
											</div>
										{/each}
									</div>
								</div>
							</div>
						</div>
					{:else if activeView === 'kanban'}
						<div class="border-b border-border/60 px-3 py-2">
							<div class="flex flex-wrap items-center justify-between gap-2">
								<div class="flex min-w-0 items-center gap-1.5">
									<span class="size-1.5 shrink-0 rounded-full bg-violet-500"></span>
									<span class="landing-mono truncate text-[10px] font-semibold text-foreground">
										{t('landing.cockpit.kanban_project')}
									</span>
									<span
										class="landing-mono rounded-full border border-border/60 bg-muted/50 px-1.5 py-0.5 text-[9px] text-muted-foreground"
									>
										{t('landing.cockpit.kanban_project_count')}
									</span>
								</div>
								<div class="flex items-center gap-1">
									<span
										class="landing-mono rounded-md border border-border/60 bg-background px-1.5 py-0.5 text-[9px] text-foreground"
									>
										{t('landing.cockpit.kanban_view_board')}
									</span>
									<span
										class="landing-mono rounded-md px-1.5 py-0.5 text-[9px] text-muted-foreground"
									>
										{t('landing.cockpit.kanban_view_table')}
									</span>
								</div>
							</div>
						</div>

						<div data-cockpit-board data-lenis-prevent class="overflow-x-auto p-3">
							<div class="grid min-w-[46rem] grid-cols-6 gap-2">
								{#each COCKPIT_COLUMNS as column (column.id)}
									<div
										class="flex min-w-0 flex-col rounded-xl border border-border/50 bg-muted/20 p-1.5"
									>
										<div class="mb-1.5 flex items-center justify-between gap-1 px-0.5">
											<span class="flex min-w-0 items-center gap-1">
												<span class={['size-1.5 shrink-0 rounded-full', columnDot(column.id)]}
												></span>
												<span
													class="landing-mono truncate text-[8px] font-semibold tracking-wider text-muted-foreground uppercase"
												>
													{t(column.titleKey)}
												</span>
											</span>
											<span
												class="landing-mono shrink-0 text-[8px] text-muted-foreground tabular-nums"
											>
												{column.cards.length}
											</span>
										</div>

										<div class="space-y-1.5">
											{#each column.cards as card (card.ref)}
												<article
													data-cockpit-card
													class="rounded-lg border border-border/60 bg-background/80 p-1.5"
												>
													<div class="flex items-center justify-between gap-1">
														<span class="landing-mono text-[8px] text-muted-foreground">
															{card.ref}
														</span>
														<span
															class="landing-mono rounded px-1 py-0.5 text-[7px] font-semibold tracking-wider uppercase {priorityClass(
																card.priority
															)}"
														>
															{t(`landing.cockpit.kanban_priority_${card.priority}`)}
														</span>
													</div>
													<p
														class="mt-1 line-clamp-2 text-[10px] leading-snug font-medium text-foreground"
													>
														{t(card.titleKey)}
													</p>
													<span
														class="landing-mono mt-1 inline-flex rounded bg-muted/70 px-1 py-0.5 text-[7px] text-muted-foreground"
													>
														{t('landing.cockpit.kanban_project')}
													</span>
													<div class="mt-1.5 flex min-w-0 items-center gap-1">
														<Myaaw
															size={13}
															mood={card.mood}
															color={card.agent === COCKPIT_TEAM_LEAD.name
																? currentMascotColor()
																: card.color}
														/>
														<span class="landing-mono truncate text-[8px] text-muted-foreground">
															{card.agent}
														</span>
													</div>
													<div class="mt-0.5 flex items-center gap-1">
														{#if column.id === 'done'}
															<CheckCircle2 class="size-2 shrink-0 text-primary" />
														{:else}
															<span class={['size-1 shrink-0 rounded-full', columnDot(column.id)]}
															></span>
														{/if}
														<span class="landing-mono truncate text-[8px] text-muted-foreground">
															{t(card.metaKey)}
														</span>
													</div>
												</article>
											{/each}
										</div>

										<div class="mt-1.5 flex justify-center text-muted-foreground/50">
											<Plus class="size-3" />
										</div>
									</div>
								{/each}
							</div>
						</div>
					{:else}
						<div class="space-y-3 p-3.5 sm:p-5">
							<div class="flex items-center gap-2 border-b border-border/60 pb-2.5">
								<Myaaw size={26} mood={COCKPIT_TEAM_LEAD.mood} color={currentMascotColor()} />
								<div class="min-w-0">
									<p class="truncate text-xs font-semibold text-foreground">
										{COCKPIT_TEAM_LEAD.name}
									</p>
									<p class="landing-mono truncate text-[10px] text-muted-foreground">
										{t('landing.cockpit.chat_agent')}
									</p>
								</div>
								<span
									class="landing-mono ml-auto inline-flex shrink-0 items-center gap-1 rounded-full border border-border/60 bg-muted/40 px-2 py-0.5 text-[9px] text-muted-foreground"
								>
									<span class="size-1.5 rounded-full bg-emerald-500"></span>
									{t('landing.cockpit.team_status_running')}
								</span>
							</div>

							<div
								class="ml-auto max-w-[85%] rounded-xl rounded-tr-sm bg-primary px-3 py-2 text-xs leading-relaxed text-primary-foreground"
							>
								{t('landing.cockpit.chat_user_message')}
							</div>

							<div class="min-w-0 space-y-0.5 pl-6">
								<button
									type="button"
									onclick={() => (activityOpen = !activityOpen)}
									aria-expanded={activityOpen}
									class="flex max-w-full flex-wrap items-center gap-2 rounded-md px-1 py-1 text-left text-xs text-muted-foreground transition-colors hover:bg-muted/60"
								>
									<Clock class="h-3.5 w-3.5 shrink-0" />
									<span class="font-medium">
										{t('landing.cockpit.chat_run_status')}
									</span>
									<span class="tabular-nums">
										· {t('landing.cockpit.chat_run_duration')}
									</span>
									<ChevronDown
										class="h-3.5 w-3.5 shrink-0 transition-transform {activityOpen
											? 'rotate-180'
											: ''}"
									/>
								</button>

								{#if activityOpen}
									<div class="min-w-0 space-y-1 pl-2">
										<button
											type="button"
											onclick={() => (phaseOpen = !phaseOpen)}
											aria-expanded={phaseOpen}
											class="inline-flex items-center gap-2 rounded-md px-1 py-1 text-left text-xs text-muted-foreground transition-colors hover:bg-muted/60"
										>
											<span class="font-medium">
												{t('landing.cockpit.chat_tools_header')}
											</span>
											<ChevronDown
												class="h-3.5 w-3.5 shrink-0 transition-transform {phaseOpen
													? 'rotate-180'
													: ''}"
											/>
										</button>

										{#if phaseOpen}
											<div class="min-w-0 space-y-0.5 pl-2">
												<ChatStep
													title={t('landing.cockpit.chat_think_label')}
													summary={t('landing.cockpit.chat_think_summary')}
													icon={Brain}
													expanded={expandedStep === 'think'}
													ontoggle={() =>
														(expandedStep = expandedStep === 'think' ? null : 'think')}
												>
													<p class="whitespace-pre-wrap text-muted-foreground">
														{t('landing.cockpit.chat_think_detail')}
													</p>
												</ChatStep>

												<div class="min-w-0 space-y-0.5">
													<ChatStep
														title={t('landing.cockpit.chat_tool_name')}
														summary={t('landing.cockpit.chat_tool_call')}
														icon={Wrench}
														expanded={expandedStep === 'kanban'}
														ontoggle={() =>
															(expandedStep = expandedStep === 'kanban' ? null : 'kanban')}
													>
														<div
															class="max-h-72 overflow-auto overscroll-contain rounded-lg bg-muted/65 text-foreground ring-1 ring-border ring-inset"
														>
															<pre
																class="p-3 font-mono text-[11px] leading-relaxed whitespace-pre-wrap wrap-anywhere"><span
																	class="text-muted-foreground/75 select-none"
																	>$ </span>create_card</pre>
															<div class="border-t border-border/80 p-3">
																<p class="text-[10px] font-medium text-muted-foreground">
																	{t('landing.cockpit.chat_tool_project')}
																</p>
															</div>
														</div>
													</ChatStep>

													<p
														class="flex items-start gap-1.5 pl-6 text-[11px] leading-relaxed text-muted-foreground"
													>
														<Check class="mt-0.5 h-3 w-3 shrink-0" />
														<span class="min-w-0 wrap-anywhere">
															{t('landing.cockpit.chat_tool_output')}
														</span>
													</p>
												</div>
											</div>
										{/if}
									</div>
								{/if}
							</div>

							<div class="flex items-end gap-2">
								<Myaaw size={20} mood={COCKPIT_TEAM_LEAD.mood} color={currentMascotColor()} />
								<div
									class="max-w-[85%] rounded-xl rounded-tl-sm border border-border/60 bg-muted/40 px-3 py-2 text-xs leading-relaxed text-foreground"
								>
									{t('landing.cockpit.chat_lead_message')}
								</div>
							</div>

							<div
								class="flex items-center gap-2 rounded-full border border-border/60 bg-background px-3 py-2"
							>
								<span class="landing-mono truncate text-[10px] text-muted-foreground">
									{t('landing.cockpit.chat_input')}
								</span>
								<Send class="ml-auto size-3 shrink-0 text-primary" />
							</div>
						</div>
					{/if}
				</div>
			{/key}

			<div
				class="flex flex-wrap items-center justify-between gap-2 border-t border-border/60 bg-muted/20 px-3.5 py-2.5"
			>
				<span class="landing-mono truncate text-[10px] text-muted-foreground">
					{t('landing.cockpit.footer_left')}
				</span>
				<span class="landing-mono truncate text-[10px] text-primary">
					{t(`landing.cockpit.footer_${activeView}`)}
				</span>
			</div>
		</div>
	</div>
</section>

<style>
	.landing-mono {
		font-family: var(--font-ui-mono);
		font-variant-ligatures: none;
	}

	.landing-label {
		font-family: var(--font-ui-mono);
		font-size: 0.6875rem;
		line-height: 1.45;
		letter-spacing: 0.16em;
		text-transform: uppercase;
	}

	.canvas-dots {
		background-image: radial-gradient(
			color-mix(in oklab, var(--border) 65%, transparent) 1px,
			transparent 1px
		);
		background-size: 16px 16px;
	}
</style>
