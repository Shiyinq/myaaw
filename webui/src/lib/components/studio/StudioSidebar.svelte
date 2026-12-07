<script lang="ts">
	import { untrack } from 'svelte';
	import SidebarAgent from '$lib/components/app/SidebarAgent.svelte';
	import SidebarBrand from '$lib/components/app/SidebarBrand.svelte';
	import SidebarFleet from '$lib/components/app/SidebarFleet.svelte';
	import SidebarNav from '$lib/components/app/SidebarNav.svelte';
	import type { NavGroup, NavItem } from '$lib/utils/nav';

	interface Props {
		/** Icon-only rail: labels collapse and only the icons stay. */
		compact?: boolean;
		/** Fleet overview, which sits above the agent picker and outside its scope. */
		fleet: NavItem;
		groups: NavGroup[];
		/** Dismisses the phone drawer; desktop never shows the close button. */
		onClose: () => void;
	}

	let { compact = false, fleet, groups, onClose }: Props = $props();

	// Match Bots/Classic/Cockpit sidebars: delay switching to centered compact
	// rail content until the 200ms width transition finishes so icons never jump
	// to the middle of the still-wide sidebar while collapsing.
	let contentCompact = $state(untrack(() => compact));
	$effect(() => {
		const target = compact;
		if (target === contentCompact) return;
		if (!target) {
			contentCompact = false;
			return;
		}
		const timer = setTimeout(() => (contentCompact = target), 200);
		return () => clearTimeout(timer);
	});
</script>

<!--
	Studio mode is the full navigator: every page of the agent, grouped by
	what it configures. Expanded, the fleet overview rides in the picker's row as a
	bare icon; collapsed, its own row folds open above the agent. The row is
	always mounted so the picker glides instead of jumping.
-->
<SidebarBrand {compact} {onClose} />
<SidebarFleet compact={contentCompact} {fleet} />
<SidebarAgent compact={contentCompact} fleet={contentCompact ? undefined : fleet} />
<SidebarNav compact={contentCompact} {groups} />
