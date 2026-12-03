<script lang="ts">
	import { FolderKanban, FolderOpen, X } from 'lucide-svelte';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import AttachWorkingDirDialog from '$lib/components/workspace/AttachWorkingDirDialog.svelte';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { agentSelection } from '$lib/stores';
	import { PROJECT_COLORS, kanbanStore, type KanbanProject } from '$lib/stores/kanban.svelte';

	interface Props {
		open: boolean;
		onCreated?: (project: KanbanProject) => void;
		onClose: () => void;
	}

	let { open = $bindable(false), onCreated, onClose }: Props = $props();
	const { t } = useTranslation();

	let name = $state('');
	let description = $state('');
	let workingDir = $state('');
	let color = $state<string>(PROJECT_COLORS[0]);
	let submitting = $state(false);
	let folderPickerOpen = $state(false);

	const canSubmit = $derived(name.trim().length > 0 && !submitting);
	const pickerAgent = $derived(
		agentSelection.selected || agentSelection.agents[0]?.name || 'default'
	);

	const colorDots: Record<string, string> = {
		violet: 'bg-violet-500',
		bleu: 'bg-blue-500',
		vert: 'bg-emerald-500',
		ambre: 'bg-amber-500',
		rose: 'bg-rose-500',
		turquoise: 'bg-teal-500'
	};

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!canSubmit) return;
		submitting = true;
		try {
			const created = await kanbanStore.addProject({ name, description, workingDir, color });
			if (!created) return;
			name = '';
			description = '';
			workingDir = '';
			open = false;
			onCreated?.(created);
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
		class="inset-0 top-0 left-0 flex h-dvh max-h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-none bg-background p-0 ring-0 sm:inset-auto sm:top-1/2 sm:left-1/2 sm:h-auto sm:max-h-[90vh] sm:w-full sm:max-w-lg sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl sm:bg-popover sm:ring-1"
	>
		<Dialog.Header
			class="shrink-0 border-b px-4 py-3.5 pr-12 text-left sm:border-b-0 sm:px-5 sm:pt-5 sm:pb-2"
		>
			<Dialog.Title class="flex items-center gap-2">
				<FolderKanban class="h-4 w-4 text-primary" />
				{t('myaaw.kanban.new_project_title')}
			</Dialog.Title>
			<Dialog.Description>{t('myaaw.kanban.new_project_subtitle')}</Dialog.Description>
		</Dialog.Header>

		<form onsubmit={submit} autocomplete="off" class="flex min-h-0 flex-1 flex-col overflow-hidden">
			<div
				class="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain px-4 py-4 sm:px-5 sm:py-2"
			>
				<div class="space-y-1.5">
					<Label for="kanban-project-name">{t('myaaw.kanban.project_name_label')}</Label>
					<Input
						id="kanban-project-name"
						required
						autocomplete="off"
						placeholder={t('myaaw.kanban.project_name_placeholder')}
						bind:value={name}
					/>
				</div>

				<div class="space-y-1.5">
					<Label for="kanban-project-desc">{t('myaaw.kanban.field_description')}</Label>
					<textarea
						id="kanban-project-desc"
						rows={3}
						autocomplete="off"
						placeholder={t('myaaw.kanban.project_desc_placeholder')}
						bind:value={description}
						class="max-h-48 min-h-20 w-full resize-y rounded-md border border-input bg-transparent px-3 py-2 text-sm shadow-xs outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
					></textarea>
				</div>

				<div class="space-y-1.5">
					<Label for="kanban-project-workdir">{t('myaaw.kanban.working_dir_label')}</Label>
					<div class="flex items-center gap-1.5">
						<Input
							id="kanban-project-workdir"
							autocomplete="off"
							placeholder={t('myaaw.kanban.working_dir_placeholder')}
							bind:value={workingDir}
							class="font-mono text-xs"
						/>
						{#if workingDir}
							<Button
								type="button"
								variant="ghost"
								size="icon"
								aria-label={t('common.close')}
								onclick={() => (workingDir = '')}
							>
								<X class="size-4" />
							</Button>
						{/if}
						<Button
							type="button"
							variant="outline"
							class="shrink-0 gap-1.5 text-xs"
							onclick={() => (folderPickerOpen = true)}
						>
							<FolderOpen class="size-3.5" />
							{t('myaaw.kanban.browse_folder')}
						</Button>
					</div>
				</div>

				<div class="space-y-1.5">
					<Label>{t('myaaw.kanban.project_color_label')}</Label>
					<div class="flex h-9 items-center gap-2">
						{#each PROJECT_COLORS as key (key)}
							<button
								type="button"
								aria-label={key}
								aria-pressed={color === key}
								class={[
									'grid size-7 place-items-center rounded-full border transition-transform',
									color === key
										? 'scale-110 border-foreground ring-2 ring-primary/30'
										: 'border-transparent hover:scale-105'
								]}
								onclick={() => (color = key)}
							>
								<span class={['size-5 rounded-full', colorDots[key] ?? 'bg-primary']}></span>
							</button>
						{/each}
					</div>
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
					{t('myaaw.kanban.create_project_action')}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<AttachWorkingDirDialog
	bind:open={folderPickerOpen}
	agent={pickerAgent}
	currentPath={workingDir}
	onSelect={(dir) => {
		workingDir = dir;
		folderPickerOpen = false;
	}}
/>
