import {
	Activity,
	Archive,
	Brain,
	Clock,
	ContactRound,
	Cpu,
	FolderOpen,
	Layers,
	LayoutDashboard,
	Puzzle,
	Radio,
	ScrollText,
	Server,
	Settings,
	ShieldCheck,
	SquareTerminal,
	Wrench
} from 'lucide-svelte';
import { isActiveHref } from './nav';

export const agentWorkspaceLinks = [
	{ href: '/app/dashboard', label: 'myaaw.nav.dashboard', icon: LayoutDashboard },
	// `botMenu`: workspace page that the per-agent bot menus and the expanded
	// mini rail still list (right under Dashboard), unlike other workspace pages.
	{
		href: '/app/context',
		label: 'myaaw.nav.context',
		icon: Brain,
		extra: 'workspace',
		botMenu: true
	},
	{ href: '/app/artifacts', label: 'myaaw.nav.artifacts', icon: Layers, extra: 'utility' },
	{ href: '/app/schedule', label: 'myaaw.nav.schedule', icon: Clock, extra: 'utility' },
	{ href: '/app/plugins', label: 'myaaw.plugins.title', icon: Puzzle, extra: 'utility' },
	{ href: '/app/files', label: 'myaaw.nav.files', icon: FolderOpen, extra: 'workspace' },
	{ href: '/app/contacts', label: 'myaaw.nav.contacts', icon: ContactRound },
	{ href: '/app/terminal', label: 'myaaw.nav.terminal', icon: SquareTerminal }
];

export const agentConfigureMenu = {
	label: 'myaaw.nav.group_configure',
	icon: Settings,
	items: [
		{ href: '/app/providers', label: 'myaaw.nav.providers', icon: Cpu },
		{ href: '/app/channels', label: 'myaaw.nav.channels', icon: Radio },
		{ href: '/app/config', label: 'myaaw.nav.config', icon: Settings }
	]
};

export const agentOperationsMenu = {
	label: 'myaaw.nav.group_operations',
	icon: Wrench,
	items: [
		{ href: '/app/server', label: 'myaaw.nav.server', icon: Server },
		{ href: '/app/logs', label: 'myaaw.nav.logs', icon: ScrollText },
		{ href: '/app/backups', label: 'myaaw.nav.backups', icon: Archive },
		{ href: '/app/approvals', label: 'myaaw.nav.approvals', icon: ShieldCheck },
		{ href: '/app/observability', label: 'myaaw.nav.observability', icon: Activity }
	]
};

export const agentMenuGroups = [agentConfigureMenu, agentOperationsMenu];

export function isAgentMoreRoute(pathname: string): boolean {
	return (
		agentWorkspaceLinks.some((link) => !link.extra && isActiveHref(pathname, link.href)) ||
		agentMenuGroups.some((group) => group.items.some((link) => isActiveHref(pathname, link.href)))
	);
}

export function agentPageHref(href: string, agent: string): string {
	return agent ? href + '?agent=' + encodeURIComponent(agent) : href;
}
