<script lang="ts">
	import { PanelsTopLeft } from 'lucide-svelte';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { listActors, resolveActor } from './actors';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import {
		ALL_KANBAN_PRIORITIES,
		ALL_KANBAN_STATUSES,
		kanbanStore,
		type KanbanPriority,
		type KanbanStatus
	} from '$lib/stores/kanban.svelte';

	interface Props {
		open: boolean;
		defaultStatus?: KanbanStatus;
		onClose: () => void;
	}

	let { open = $bindable(false), defaultStatus = 'todo', onClose }: Props = $props();
	const { t } = useTranslation();

	let title = $state('');
	let description = $state('');
	let criteria = $state('');
	let assignee = $state('');
	let status = $state<KanbanStatus>('todo');
	let priority = $state<KanbanPriority>('medium');
	let parentId = $state('');
	let submitting = $state(false);

	const assignees = $derived(listActors(false));
	const activeProjectName = $derived(kanbanStore.activeProject?.name ?? '');
	const canSubmit = $derived(title.trim().length > 0 && !submitting);

	$effect(() => {
		if (open) {
			status = defaultStatus;
			if (!assignee && assignees.length > 0 && defaultStatus !== 'backlog') {
				assignee = assignees[0].id;
			}
		}
	});

	function actorLabel(id: string): string {
		const actor = resolveActor(id);
		return actor.kind === 'user'
			? actor.displayName?.trim() || t('myaaw.teams.root_you')
			: actor.name;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!canSubmit) return;
		submitting = true;
		try {
			const created = await kanbanStore.addCard({
				projectId: kanbanStore.activeProjectId ?? undefined,
				title,
				description,
				criteria,
				assignee: assignee || undefined,
				status,
				priority,
				parentId: parentId || null
			});
			if (!created) return;
			title = '';
			description = '';
			criteria = '';
			priority = 'medium';
			parentId = '';
			open = false;
			onClose();
		} finally {
			submitting = false;
		}
	}
</script>

<Dialog.Root
	bind:open
	onOpenChange={(next) => {
		if (!next) onClose();
	}}
>
	<Dialog.Content
		class="inset-0 top-0 left-0 flex h-dvh max-h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-none bg-background p-0 ring-0 sm:inset-auto sm:top-1/2 sm:left-1/2 sm:h-auto sm:max-h-[90vh] sm:w-full sm:max-w-xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl sm:bg-popover sm:ring-1"
	>
		<Dialog.Header
			class="shrink-0 border-b px-4 py-3.5 pr-12 text-left sm:border-b-0 sm:px-5 sm:pt-5 sm:pb-2"
		>
			<Dialog.Title class="flex items-center gap-2">
				<PanelsTopLeft class="h-4 w-4 text-primary" />
				{t('myaaw.kanban.new_card_title')}
			</Dialog.Title>
			<Dialog.Description>{t('myaaw.kanban.new_card_subtitle')}</Dialog.Description>
		</Dialog.Header>

		<form onsubmit={submit} autocomplete="off" class="flex min-h-0 flex-1 flex-col overflow-hidden">
			<div
				class="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain px-4 py-4 sm:px-5 sm:py-2"
			>
				<div class="space-y-1.5">
					<Label for="kanban-card-title">{t('myaaw.kanban.field_title')}</Label>
					<Input
						id="kanban-card-title"
						required
						autocomplete="off"
						placeholder={t('myaaw.kanban.title_placeholder')}
						bind:value={title}
					/>
				</div>

				<div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
					<div class="space-y-1.5">
						<Label for="kanban-card-assignee">{t('myaaw.kanban.field_assignee')}</Label>
						<select
							id="kanban-card-assignee"
							class="h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
							bind:value={assignee}
						>
							<option value="">{t('myaaw.kanban.unassigned')}</option>
							{#each assignees as actor (actor.id)}
								<option value={actor.id}>{actorLabel(actor.id)}</option>
							{/each}
						</select>
					</div>

					<div class="space-y-1.5">
						<Label for="kanban-card-status">{t('myaaw.kanban.field_status')}</Label>
						<select
							id="kanban-card-status"
							class="h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
							bind:value={status}
						>
							{#each ALL_KANBAN_STATUSES as st (st)}
								<option value={st}>{t(`myaaw.kanban.status_${st}`)}</option>
							{/each}
						</select>
					</div>

					<div class="space-y-1.5">
						<Label for="kanban-card-priority">{t('myaaw.kanban.field_priority')}</Label>
						<select
							id="kanban-card-priority"
							class="h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
							bind:value={priority}
						>
							{#each ALL_KANBAN_PRIORITIES as p (p)}
								<option value={p}>{t(`myaaw.kanban.priority_${p}`)}</option>
							{/each}
						</select>
					</div>
				</div>

				<div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
					<div class="space-y-1.5">
						<Label for="kanban-card-project">{t('myaaw.kanban.field_project')}</Label>
						<Input
							id="kanban-card-project"
							value={activeProjectName}
							disabled
							readonly
							class="cursor-not-allowed bg-muted/50 text-muted-foreground"
						/>
					</div>

					<div class="space-y-1.5">
						<Label for="kanban-card-parent">{t('myaaw.kanban.field_parent')}</Label>
						<select
							id="kanban-card-parent"
							class="h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
							bind:value={parentId}
						>
							<option value="">{t('myaaw.kanban.no_parent')}</option>
							{#each kanbanStore.activeCards as existing (existing.id)}
								<option value={existing.id}>{existing.id} · {existing.title}</option>
							{/each}
						</select>
					</div>
				</div>

				<div class="space-y-1.5">
					<Label for="kanban-card-description">{t('myaaw.kanban.field_description')}</Label>
					<textarea
						id="kanban-card-description"
						rows={3}
						autocomplete="off"
						placeholder={t('myaaw.kanban.description_placeholder')}
						bind:value={description}
						class="max-h-56 min-h-20 w-full resize-y rounded-md border border-input bg-transparent px-3 py-2 text-sm shadow-xs outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
					></textarea>
				</div>

				<div class="space-y-1.5">
					<Label for="kanban-card-criteria">{t('myaaw.kanban.field_criteria')}</Label>
					<textarea
						id="kanban-card-criteria"
						rows={2}
						autocomplete="off"
						placeholder={t('myaaw.kanban.criteria_placeholder')}
						bind:value={criteria}
						class="max-h-48 min-h-16 w-full resize-y rounded-md border border-input bg-transparent px-3 py-2 text-sm shadow-xs outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
					></textarea>
				</div>
			</div>

			<Dialog.Footer
				class="mx-0 mb-0 shrink-0 flex-row justify-end gap-2 rounded-none border-t bg-muted/40 px-4 py-3.5 sm:rounded-b-xl sm:px-5 sm:py-3.5"
			>
				<Button
					type="button"
					variant="outline"
					onclick={() => {
						open = false;
						onClose();
					}}
				>
					{t('common.cancel')}
				</Button>
				<Button type="submit" disabled={!canSubmit}>
					{t('myaaw.kanban.create_action')}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
