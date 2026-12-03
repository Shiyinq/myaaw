import type { KanbanPriority } from '$lib/stores/kanban.svelte';

export const PRIORITY_ORDER: Record<KanbanPriority, number> = {
	urgent: 0,
	high: 1,
	medium: 2,
	low: 3
};

export function priorityBadgeClass(priority: KanbanPriority): string {
	switch (priority) {
		case 'urgent':
			return 'border-red-500/30 bg-red-500/12 text-red-700 dark:text-red-300';
		case 'high':
			return 'border-orange-500/30 bg-orange-500/12 text-orange-700 dark:text-orange-300';
		case 'medium':
			return 'border-sky-500/25 bg-sky-500/10 text-sky-700 dark:text-sky-300';
		case 'low':
			return 'border-border/70 bg-muted/70 text-muted-foreground';
	}
}

export function priorityIconClass(priority: KanbanPriority): string {
	switch (priority) {
		case 'urgent':
			return 'text-red-600 dark:text-red-400';
		case 'high':
			return 'text-orange-600 dark:text-orange-400';
		case 'medium':
			return 'text-sky-600 dark:text-sky-400';
		case 'low':
			return 'text-muted-foreground';
	}
}
