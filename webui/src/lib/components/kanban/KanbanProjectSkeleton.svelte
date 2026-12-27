<script lang="ts">
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { useTranslation } from '$lib/i18n/useTranslation';

	interface Props {
		mode: 'board' | 'table';
		/** Show toolbar placeholders when project metadata itself is still loading. */
		withToolbar?: boolean;
	}

	let { mode, withToolbar = true }: Props = $props();
	const { t } = useTranslation();

	const tableRows = [0, 1, 2, 3, 4, 5, 6];
	const mobileRows = [0, 1, 2, 3, 4];
	const boardColumns = [
		{ id: 'c1', cards: 3 },
		{ id: 'c2', cards: 2 },
		{ id: 'c3', cards: 3 },
		{ id: 'c4', cards: 2 }
	];
</script>

<div
	role="status"
	aria-label={t('common.loading')}
	data-kanban-skeleton={mode}
	class="skeleton-group-delayed flex min-h-0 flex-1 flex-col overflow-hidden"
>
	{#if withToolbar}
		<div
			class="flex min-h-14 shrink-0 flex-wrap items-center gap-x-1.5 gap-y-2 px-3 pt-[calc(var(--safe-top)+(var(--mobile-header-h)-2.5rem)/2)] pb-2 min-[390px]:gap-2 sm:px-4 md:min-h-16 md:py-2.5 lg:px-6"
		>
			<div class="flex min-w-0 flex-1 items-center pl-11.5 min-[390px]:pl-12 sm:flex-none md:pl-0">
				<Skeleton class="h-10 w-32 max-w-full rounded-full sm:w-56 md:h-11" />
			</div>

			<div class="order-2 w-full sm:order-none sm:ml-auto sm:w-56">
				<Skeleton class="h-10 w-full rounded-full md:h-11" />
			</div>

			<div class="flex shrink-0 items-center gap-1 min-[390px]:gap-1.5 sm:gap-2">
				<Skeleton class="h-10 w-16 rounded-full min-[390px]:w-18 md:h-11 lg:w-32" />
				<Skeleton class="h-10 w-12 rounded-full min-[390px]:w-14 md:h-11 xl:w-28" />
				<Skeleton class="size-10 rounded-full sm:w-24 md:h-11" />
			</div>
		</div>
	{/if}

	{#if mode === 'table'}
		<div class="flex min-h-0 flex-1 flex-col overflow-hidden px-3 pt-1 pb-3 sm:px-4 lg:px-6">
			<!-- Table controls bar placeholder -->
			<div class="mb-2.5 flex shrink-0 flex-wrap items-center gap-2">
				<div class="flex items-center gap-1.5">
					<Skeleton class="h-4 w-20 rounded" />
					<Skeleton class="h-7 w-56 rounded-lg" />
				</div>
				<span class="hidden h-4 w-px bg-border sm:block" aria-hidden="true"></span>
				<div class="flex flex-wrap items-center gap-1.5">
					<Skeleton class="h-7 w-28 rounded-md" />
					<Skeleton class="h-7 w-28 rounded-md" />
					<Skeleton class="h-7 w-24 rounded-md lg:hidden" />
					<Skeleton class="size-7 rounded-md lg:hidden" />
				</div>
			</div>

			<!-- Desktop table skeleton -->
			<div
				class="hidden min-h-0 flex-1 overflow-hidden rounded-xl border bg-card shadow-xs lg:block"
			>
				<div class="flex items-center gap-3 border-b bg-muted/20 px-3 py-2.5">
					<Skeleton class="h-3.5 w-10 rounded" />
					<Skeleton class="h-3.5 w-24 flex-1 rounded" />
					<Skeleton class="h-3.5 w-20 rounded" />
					<Skeleton class="h-3.5 w-18 rounded" />
					<Skeleton class="h-3.5 w-24 rounded" />
					<Skeleton class="h-3.5 w-20 rounded" />
					<Skeleton class="h-3.5 w-20 rounded" />
					<Skeleton class="h-3.5 w-22 rounded" />
				</div>
				<div class="divide-y divide-border/60">
					{#each tableRows as row (row)}
						<div class="flex items-center gap-3 px-3 py-3">
							<Skeleton class="h-4 w-10 shrink-0 rounded" />
							<div class="min-w-0 flex-1 space-y-1.5">
								<Skeleton
									class={`h-4 rounded ${row % 3 === 0 ? 'w-3/4' : row % 3 === 1 ? 'w-3/5' : 'w-2/3'}`}
								/>
								<Skeleton class="h-3 w-12 rounded" />
							</div>
							<Skeleton class="h-6 w-20 shrink-0 rounded-full" />
							<Skeleton class="h-6 w-18 shrink-0 rounded-full" />
							<div class="flex w-28 shrink-0 items-center gap-1.5">
								<Skeleton class="size-5 shrink-0 rounded-full" />
								<Skeleton class="h-3.5 w-16 rounded" />
							</div>
							<div class="flex w-24 shrink-0 items-center gap-1.5">
								<Skeleton class="size-5 shrink-0 rounded-full" />
								<Skeleton class="h-3.5 w-14 rounded" />
							</div>
							<Skeleton class="h-3.5 w-20 shrink-0 rounded" />
							<Skeleton class="h-3.5 w-20 shrink-0 rounded" />
						</div>
					{/each}
				</div>
			</div>

			<!-- Mobile / tablet stacked rows skeleton -->
			<div
				class="min-h-0 flex-1 divide-y divide-border/60 overflow-hidden rounded-xl border bg-card shadow-xs lg:hidden"
			>
				{#each mobileRows as row (row)}
					<div class="space-y-2.5 p-3">
						<div class="flex items-center gap-2">
							<Skeleton class="h-3.5 w-8 shrink-0 rounded" />
							<Skeleton class={`h-4 rounded ${row % 2 === 0 ? 'w-3/4' : 'w-2/3'}`} />
						</div>
						<div class="flex items-center gap-2">
							<Skeleton class="h-6 w-20 rounded-full" />
							<Skeleton class="h-6 w-18 rounded-full" />
						</div>
						<div class="flex items-center justify-between gap-2">
							<div class="flex items-center gap-1.5">
								<Skeleton class="size-5 rounded-full" />
								<Skeleton class="h-3.5 w-16 rounded" />
							</div>
							<Skeleton class="h-3.5 w-20 rounded" />
						</div>
					</div>
				{/each}
			</div>
		</div>
	{:else}
		<!-- Board columns skeleton -->
		<div class="min-h-0 flex-1 overflow-x-auto overflow-y-hidden p-3 md:p-4">
			<div class="flex h-full min-h-0 items-stretch gap-3">
				{#each boardColumns as col (col.id)}
					<div
						class="flex h-full w-72 shrink-0 flex-col rounded-xl border border-border/70 bg-muted/30 sm:w-80"
					>
						<div class="flex items-center justify-between gap-2 px-3 py-2.5">
							<div class="flex items-center gap-2">
								<Skeleton class="size-2 rounded-full" />
								<Skeleton class="h-4 w-20 rounded" />
								<Skeleton class="h-4 w-6 rounded-full" />
							</div>
							<div class="flex items-center gap-1">
								<Skeleton class="size-6 rounded-md" />
								<Skeleton class="size-6 rounded-md" />
							</div>
						</div>
						<div class="flex-1 space-y-2 overflow-hidden px-2.5 pb-3">
							{#each Array.from({ length: col.cards }) as _, idx (idx)}
								<div class="space-y-2.5 rounded-xl border bg-card p-3 shadow-xs">
									<div class="flex items-center justify-between gap-2">
										<Skeleton class="h-3.5 w-9 rounded" />
										<Skeleton class="h-4 w-14 rounded-full" />
									</div>
									<Skeleton class={`h-4 rounded ${idx % 2 === 0 ? 'w-11/12' : 'w-4/5'}`} />
									<Skeleton class="h-3 w-3/5 rounded" />
									<div class="flex items-center justify-between pt-1">
										<div class="flex items-center gap-1.5">
											<Skeleton class="size-5 rounded-full" />
											<Skeleton class="h-3 w-14 rounded" />
										</div>
										<Skeleton class="h-3 w-16 rounded" />
									</div>
								</div>
							{/each}
						</div>
					</div>
				{/each}
				<!-- Collapsed empty column rail placeholders -->
				<div
					class="hidden h-full w-12 shrink-0 flex-col items-center gap-2 rounded-xl border border-border/70 bg-muted/30 py-3 sm:flex"
				>
					<Skeleton class="size-2 rounded-full" />
					<Skeleton class="h-4 w-5 rounded-full" />
					<Skeleton class="mt-2 h-16 w-3 rounded" />
				</div>
				<div
					class="hidden h-full w-12 shrink-0 flex-col items-center gap-2 rounded-xl border border-border/70 bg-muted/30 py-3 md:flex"
				>
					<Skeleton class="size-2 rounded-full" />
					<Skeleton class="h-4 w-5 rounded-full" />
					<Skeleton class="mt-2 h-16 w-3 rounded" />
				</div>
			</div>
		</div>
	{/if}
</div>
