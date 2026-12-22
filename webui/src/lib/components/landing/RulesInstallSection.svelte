<script lang="ts">
	import { onMount } from 'svelte';
	import { ArrowUpRight, Download, Monitor, Terminal } from 'lucide-svelte';
	import { currentMascotColor } from '$lib/theme';
	import Myaaw from '$lib/components/common/Myaaw.svelte';
	import CopyButton from '$lib/components/common/CopyButton.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import {
		isReducedMotion,
		loadGsap,
		motionButton,
		motionCard,
		motionPop,
		motionPulse
	} from '$lib/landing/motion';
	import {
		DESKTOP_DOWNLOADS,
		INSTALL_METHODS,
		RELEASES_URL,
		REPO_URL,
		RULE_ITEMS,
		SETUP_STEPS,
		resolveLatestDesktopDownloads,
		type DesktopDownload,
		type InstallMethodId
	} from '$lib/landing/sections';

	const { t } = useTranslation();

	let rootEl: HTMLDivElement | null = $state(null);
	let bloubWrapEl: HTMLButtonElement | null = $state(null);
	let copyWrapEl: HTMLDivElement | null = $state(null);
	let activeMethod = $state<InstallMethodId>('cli');
	let desktopDownloads = $state<readonly DesktopDownload[]>(DESKTOP_DOWNLOADS);

	const currentMethod = $derived(
		INSTALL_METHODS.find((m) => m.id === activeMethod) ?? INSTALL_METHODS[0]
	);

	function pulseBloub() {
		motionPulse(bloubWrapEl, { scale: 1.1, duration: 0.3 });
	}

	function pulseCopy() {
		motionPulse(copyWrapEl, { scale: 1.12, duration: 0.25 });
	}

	onMount(() => {
		let cancelled = false;
		void resolveLatestDesktopDownloads().then((resolved) => {
			if (!cancelled) desktopDownloads = resolved;
		});

		if (!rootEl || isReducedMotion()) {
			return () => {
				cancelled = true;
			};
		}

		let ctx: { revert: () => void } | null = null;

		void loadGsap().then((bundle) => {
			if (cancelled || !bundle || !rootEl || isReducedMotion()) return;
			const { gsap } = bundle;

			ctx = gsap.context(() => {
				gsap.from('[data-rules-hairline]', {
					scaleX: 0,
					transformOrigin: 'left center',
					duration: 0.8,
					ease: 'power3.out',
					scrollTrigger: {
						trigger: '#rules',
						start: 'top 84%',
						once: true
					}
				});

				gsap.from('[data-rule-row]', {
					y: 16,
					opacity: 0,
					duration: 0.55,
					stagger: 0.06,
					ease: 'power3.out',
					clearProps: 'transform,opacity',
					scrollTrigger: {
						trigger: '[data-rules-list]',
						start: 'top 84%',
						once: true
					}
				});

				gsap.from('[data-closing-hairline]', {
					scaleX: 0,
					transformOrigin: 'left center',
					duration: 0.8,
					ease: 'power3.out',
					scrollTrigger: {
						trigger: '#closing',
						start: 'top 84%',
						once: true
					}
				});

				gsap.from('[data-closing-intro]', {
					y: 20,
					opacity: 0,
					duration: 0.65,
					stagger: 0.08,
					ease: 'power3.out',
					clearProps: 'transform,opacity',
					scrollTrigger: {
						trigger: '#closing',
						start: 'top 82%',
						once: true
					}
				});

				gsap.from('[data-step-card]', {
					y: 18,
					opacity: 0,
					duration: 0.55,
					stagger: 0.07,
					ease: 'power3.out',
					clearProps: 'transform,opacity',
					scrollTrigger: {
						trigger: '[data-steps-grid]',
						start: 'top 85%',
						once: true
					}
				});
			}, rootEl);
		});

		return () => {
			cancelled = true;
			ctx?.revert();
		};
	});
</script>

<div bind:this={rootEl}>
	<!-- Section 06: Principles & Boundaries -->
	<section
		id="rules"
		data-landing-section
		class="relative mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-28"
	>
		<div class="mb-12">
			<div class="mb-5 flex items-center gap-3">
				<span class="landing-label text-primary">06</span>
				<span class="landing-label text-muted-foreground">{t('landing.rules.eyebrow')}</span>
			</div>
			<div data-rules-hairline class="mb-8 h-px w-full bg-border/60"></div>

			<div class="grid gap-6 lg:grid-cols-12 lg:items-end">
				<h2
					class="min-w-0 text-3xl font-semibold tracking-tight text-foreground sm:text-4xl lg:col-span-7"
				>
					{t('landing.rules.title')}
				</h2>
				<p class="min-w-0 text-sm leading-relaxed text-muted-foreground sm:text-base lg:col-span-5">
					{t('landing.rules.lead')}
				</p>
			</div>
		</div>

		<ol data-rules-list class="divide-y divide-border/60 border-y border-border/60">
			{#each RULE_ITEMS as item, index (item)}
				<li
					data-rule-row
					class="rule-row grid gap-3 py-6 sm:grid-cols-12 sm:items-baseline sm:gap-6"
				>
					<span class="landing-mono text-xs text-primary sm:col-span-1">
						{String(index + 1).padStart(2, '0')}
					</span>
					<h3 class="min-w-0 text-base font-semibold text-foreground sm:col-span-5">
						{t(`landing.rules.${item}_title`)}
					</h3>
					<p class="min-w-0 text-sm leading-relaxed text-muted-foreground sm:col-span-6">
						{t(`landing.rules.${item}_body`)}
					</p>
				</li>
			{/each}
		</ol>
	</section>

	<!-- Section 07: Closing & Install -->
	<section
		id="closing"
		data-landing-section
		class="relative mx-auto max-w-6xl px-4 py-20 sm:px-6 sm:py-28"
	>
		<div class="mb-12">
			<div class="mb-5 flex items-center gap-3">
				<span class="landing-label text-primary">07</span>
				<span class="landing-label text-muted-foreground">{t('landing.closing.eyebrow')}</span>
			</div>
			<div data-closing-hairline class="mb-10 h-px w-full bg-border/60"></div>

			<div class="max-w-3xl">
				<button
					type="button"
					bind:this={bloubWrapEl}
					onclick={pulseBloub}
					onmouseenter={pulseBloub}
					aria-label="Myaaw"
					class="mb-4 inline-flex cursor-pointer items-center justify-center rounded-2xl border border-border/60 bg-muted/40 p-2 outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
				>
					<Myaaw cycle="wink" color={currentMascotColor()} size={68} />
				</button>

				<h2
					data-closing-intro
					class="text-3xl font-semibold tracking-tight text-foreground sm:text-5xl"
				>
					<span class="block">{t('landing.closing.title_1')}</span>
					<span class="block text-muted-foreground">{t('landing.closing.title_2')}</span>
				</h2>
				<p
					data-closing-intro
					class="mt-4 max-w-2xl text-sm leading-relaxed text-muted-foreground sm:text-base"
				>
					{t('landing.closing.lead')}
				</p>
			</div>
		</div>

		<!-- Two clear parts: 1) Core CLI (macOS & Linux), 2) Optional Desktop Client (macOS, Windows & Linux) -->
		<div class="space-y-4">
			<!-- Part 1: Core CLI & WebUI Install Bar -->
			<div
				data-slot="card"
				class="frost-card rounded-xl bg-card text-card-foreground ring-1 ring-(--surface-ring)"
			>
				<div
					class="flex flex-wrap items-center justify-between gap-3 border-b border-border/60 px-4 py-3"
				>
					<div class="flex flex-wrap items-center gap-2.5">
						<span class="landing-label text-primary">
							{t('landing.closing.core_badge')}
						</span>
						<span class="hidden text-border sm:inline" aria-hidden="true">·</span>
						<div class="flex flex-wrap items-center gap-1.5">
							<span
								class="landing-mono rounded-full border border-border/60 bg-muted/40 px-2 py-0.5 text-[10px] text-foreground/85"
							>
								macOS
							</span>
							<span
								class="landing-mono rounded-full border border-border/60 bg-muted/40 px-2 py-0.5 text-[10px] text-foreground/85"
							>
								Linux
							</span>
						</div>
					</div>

					<div
						class="flex flex-wrap items-center gap-1.5"
						role="tablist"
						aria-label={t('landing.closing.eyebrow')}
					>
						{#each INSTALL_METHODS as method (method.id)}
							{@const active = activeMethod === method.id}
							<button
								type="button"
								role="tab"
								aria-selected={active}
								use:motionButton
								onclick={() => (activeMethod = method.id)}
								class="rounded-md border px-2.5 py-1 text-xs font-medium transition-colors {active
									? 'border-primary bg-primary text-primary-foreground'
									: 'border-border/60 bg-muted/40 text-muted-foreground hover:text-foreground'}"
							>
								{t(method.labelKey)}
							</button>
						{/each}
					</div>
				</div>

				{#key activeMethod}
					<div use:motionPop={{ y: 6, duration: 0.24 }}>
						<div class="flex items-center gap-3 px-4 py-4">
							<pre class="min-w-0 flex-1 overflow-x-auto"><code
									class="landing-mono text-xs text-foreground sm:text-sm"
									><span class="text-muted-foreground select-none"
										>$ </span>{currentMethod.command}</code
								></pre>
							<div
								bind:this={copyWrapEl}
								role="presentation"
								onclick={pulseCopy}
								class="shrink-0 rounded-md border border-border/60 bg-muted/40 px-2 py-1"
							>
								<CopyButton text={currentMethod.command} label />
							</div>
						</div>

						<div
							class="flex flex-col gap-2 border-t border-border/60 px-4 py-3 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between"
						>
							<p class="min-w-0 leading-relaxed">{t(currentMethod.descKey)}</p>
							<span
								class="landing-mono inline-flex shrink-0 items-center gap-1.5 text-[11px] text-muted-foreground"
							>
								<Terminal class="size-3.5" />
								{t('landing.closing.core_os_note')}
							</span>
						</div>
					</div>
				{/key}
			</div>

			<!-- Part 2: Optional Desktop Client (macOS, Windows, Linux) -->
			<div
				data-slot="card"
				class="frost-card flex flex-col gap-4 rounded-xl bg-card px-4 py-4 text-card-foreground ring-1 ring-(--surface-ring) lg:flex-row lg:items-center lg:justify-between"
			>
				<div class="min-w-0 space-y-1.5">
					<div class="flex flex-wrap items-center gap-2">
						<span class="inline-flex items-center gap-1.5 landing-label text-primary">
							<Monitor class="size-3.5" />
							{t('landing.closing.client_badge')}
						</span>
						<span class="hidden text-border sm:inline" aria-hidden="true">·</span>
						<div class="flex flex-wrap items-center gap-1.5">
							<span
								class="landing-mono rounded-full border border-border/60 bg-muted/40 px-2 py-0.5 text-[10px] text-foreground/85"
							>
								macOS
							</span>
							<span
								class="landing-mono rounded-full border border-border/60 bg-muted/40 px-2 py-0.5 text-[10px] text-foreground/85"
							>
								Windows
							</span>
							<span
								class="landing-mono rounded-full border border-border/60 bg-muted/40 px-2 py-0.5 text-[10px] text-foreground/85"
							>
								Linux
							</span>
						</div>
					</div>
					<p class="text-sm font-medium text-foreground">
						{t('landing.closing.client_title')}
					</p>
					<p class="max-w-2xl text-xs leading-relaxed text-muted-foreground">
						{t('landing.closing.client_body')}
					</p>
				</div>

				<div class="flex shrink-0 flex-wrap items-center gap-2">
					{#each desktopDownloads.filter((d) => d.primary) as item (item.id)}
						<a
							href={item.url}
							target="_blank"
							rel="noreferrer"
							class="landing-mono inline-flex items-center gap-1.5 rounded-md border border-border/60 bg-muted/40 px-2.5 py-1.5 text-[11px] text-foreground transition-colors hover:border-primary/60 hover:bg-muted/70"
						>
							<Download class="size-3 text-muted-foreground" />
							<span
								>{item.platform === 'macos'
									? 'macOS'
									: item.platform === 'windows'
										? 'Windows'
										: 'Linux'}</span
							>
							<span class="text-muted-foreground">{item.ext}</span>
						</a>
					{/each}
					<a
						href={`${RELEASES_URL}/latest`}
						target="_blank"
						rel="noreferrer"
						class="inline-flex items-center gap-1 px-1.5 text-xs font-medium text-muted-foreground underline underline-offset-4 transition-colors hover:text-foreground"
					>
						{t('landing.closing.releases')}
						<ArrowUpRight class="size-3.5" />
					</a>
				</div>
			</div>
		</div>

		<!-- Updated 4 Quickstart Steps -->
		<ol data-steps-grid class="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
			{#each SETUP_STEPS as step, index (step)}
				<li
					data-step-card
					data-slot="card"
					use:motionCard
					class="frost-card min-w-0 rounded-xl bg-card p-5 text-card-foreground ring-1 ring-(--surface-ring)"
				>
					<p class="landing-label text-primary">{String(index + 1).padStart(2, '0')}</p>
					<h3 class="mt-2.5 text-sm font-semibold text-foreground">
						{t(`landing.closing.steps.${step}_title`)}
					</h3>
					<p class="mt-2 text-xs leading-relaxed text-muted-foreground">
						{t(`landing.closing.steps.${step}_body`)}
					</p>
				</li>
			{/each}
		</ol>

		<div class="mt-8 flex flex-wrap items-center justify-between gap-4">
			<div class="flex flex-wrap items-center gap-5">
				<a
					class="inline-flex items-center gap-1.5 text-sm font-medium text-foreground underline underline-offset-4 hover:opacity-80"
					href={`${REPO_URL}/blob/main/docs/ui/desktop.md`}
					target="_blank"
					rel="noreferrer"
				>
					{t('landing.closing.desktop_guide')}
					<ArrowUpRight class="size-3.5" />
				</a>
				<a
					class="inline-flex items-center gap-1.5 text-sm font-medium text-foreground underline underline-offset-4 hover:opacity-80"
					href={`${REPO_URL}/blob/main/webui/README.md`}
					target="_blank"
					rel="noreferrer"
				>
					{t('landing.closing.guide')}
					<ArrowUpRight class="size-3.5" />
				</a>
			</div>
			<p class="landing-mono text-xs text-muted-foreground">{t('landing.closing.signature')}</p>
		</div>
	</section>
</div>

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

	.rule-row {
		transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1);
	}

	.rule-row:hover {
		transform: translateX(4px);
	}

	@media (prefers-reduced-motion: reduce) {
		.rule-row {
			transition: none;
		}
		.rule-row:hover {
			transform: none;
		}
	}

	:global(html[data-reduce-motion='true']) .rule-row {
		transition: none;
	}

	:global(html[data-reduce-motion='true']) .rule-row:hover {
		transform: none;
	}
</style>
