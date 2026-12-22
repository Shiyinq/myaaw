<script lang="ts">
	import { onMount, tick } from 'svelte';
	import {
		Cpu,
		FileText,
		Map as MapIcon,
		Maximize2,
		Minus,
		Plus,
		ShieldAlert,
		ShieldCheck,
		Sparkles,
		Wrench
	} from 'lucide-svelte';
	import TeamsAvatar from './TeamsAvatar.svelte';
	import { resolveAgentActivity, type AgentActivity } from './activity';
	import { useTranslation } from '$lib/i18n/useTranslation';
	import { toastStore } from '$lib/stores';
	import { TEAM_AGENT_DRAG_TYPE, teamsStore, type TeamsNode } from '$lib/stores/teams.svelte';
	import { agentSelection } from '$lib/stores/selectedAgent.svelte';
	import { colorOf } from '$lib/bloub';

	const NODE_W = 228;
	const NODE_H = 94;
	const MIN_SCALE = 0.35;
	const MAX_SCALE = 2.2;
	const MINIMAP_W = 180;
	const MINIMAP_H = 112;
	const MINIMAP_PAD = 8;

	type Point = { x: number; y: number };
	type CurveGeometry = {
		path: string;
		mid: Point;
	};

	const { t } = useTranslation();

	let canvasEl = $state<HTMLDivElement | null>(null);
	let minimapEl = $state<SVGSVGElement | null>(null);
	let viewport = $state({ w: 0, h: 0 });
	let showMinimap = $state(true);
	let pan = $state({ x: 40, y: 40 });
	let scale = $state(1);
	let panning = $state(false);
	let hoveredEdgeId = $state<string | null>(null);
	let connecting = $state<{ fromId: string; x: number; y: number; targetId: string | null } | null>(
		null
	);
	let lastHandledCommandSeq = 0;

	let worldW = $derived(Math.max(2400, ...teamsStore.nodes.map((node) => node.x + NODE_W + 800)));
	let worldH = $derived(Math.max(1600, ...teamsStore.nodes.map((node) => node.y + NODE_H + 600)));

	const minimap = $derived.by(() => {
		const list = teamsStore.nodes;
		const viewX = -pan.x / scale;
		const viewY = -pan.y / scale;
		const viewW = (viewport.w || 960) / scale;
		const viewH = (viewport.h || 600) / scale;

		let minX = viewX;
		let minY = viewY;
		let maxX = viewX + viewW;
		let maxY = viewY + viewH;
		for (const item of list) {
			minX = Math.min(minX, item.x);
			minY = Math.min(minY, item.y);
			maxX = Math.max(maxX, item.x + NODE_W);
			maxY = Math.max(maxY, item.y + NODE_H);
		}
		const margin = 120;
		minX -= margin;
		minY -= margin;
		maxX += margin;
		maxY += margin;

		const bw = Math.max(1, maxX - minX);
		const bh = Math.max(1, maxY - minY);
		const innerW = MINIMAP_W - MINIMAP_PAD * 2;
		const innerH = MINIMAP_H - MINIMAP_PAD * 2;
		const mmScale = Math.min(innerW / bw, innerH / bh);
		const offsetX = MINIMAP_PAD + (innerW - bw * mmScale) / 2 - minX * mmScale;
		const offsetY = MINIMAP_PAD + (innerH - bh * mmScale) / 2 - minY * mmScale;

		return {
			scale: mmScale,
			offsetX,
			offsetY,
			viewRect: {
				x: viewX * mmScale + offsetX,
				y: viewY * mmScale + offsetY,
				w: Math.max(10, viewW * mmScale),
				h: Math.max(8, viewH * mmScale)
			}
		};
	});

	function clamp(value: number, min: number, max: number) {
		return Math.min(max, Math.max(min, value));
	}

	function center(node: TeamsNode): Point {
		return { x: node.x + NODE_W / 2, y: node.y + NODE_H / 2 };
	}

	function cubicPointAtHalf(p0: Point, p1: Point, p2: Point, p3: Point): Point {
		return {
			x: 0.125 * p0.x + 0.375 * p1.x + 0.375 * p2.x + 0.125 * p3.x,
			y: 0.125 * p0.y + 0.375 * p1.y + 0.375 * p2.y + 0.125 * p3.y
		};
	}

	/**
	 * Smooth bezier connector between two node boxes.
	 * Uses top/bottom anchors whenever nodes are separated vertically so arrows
	 * enter perpendicular to the card border instead of sliding sideways.
	 */
	function edgeGeometry(from: TeamsNode, to: TeamsNode): CurveGeometry {
		const fc = center(from);
		const tc = center(to);
		const dx = tc.x - fc.x;
		const dy = tc.y - fc.y;

		if (Math.abs(dy) >= NODE_H * 0.55) {
			const down = dy >= 0;
			const offsetX = clamp(dx * 0.12, -NODE_W * 0.24, NODE_W * 0.24);
			const a: Point = {
				x: fc.x + offsetX,
				y: down ? from.y + NODE_H : from.y
			};
			const b: Point = {
				x: tc.x - offsetX * 0.6,
				y: down ? to.y : to.y + NODE_H
			};
			const span = Math.max(44, Math.abs(b.y - a.y) * 0.52);
			const sign = down ? 1 : -1;
			const c1: Point = { x: a.x, y: a.y + sign * span };
			const c2: Point = { x: b.x, y: b.y - sign * span };
			return {
				path: `M ${a.x} ${a.y} C ${c1.x} ${c1.y}, ${c2.x} ${c2.y}, ${b.x} ${b.y}`,
				mid: cubicPointAtHalf(a, c1, c2, b)
			};
		}

		const right = dx >= 0;
		const a: Point = {
			x: right ? from.x + NODE_W : from.x,
			y: fc.y
		};
		const b: Point = {
			x: right ? to.x : to.x + NODE_W,
			y: tc.y
		};
		const span = Math.max(44, Math.abs(b.x - a.x) * 0.52);
		const sign = right ? 1 : -1;
		const c1: Point = { x: a.x + sign * span, y: a.y };
		const c2: Point = { x: b.x - sign * span, y: b.y };
		return {
			path: `M ${a.x} ${a.y} C ${c1.x} ${c1.y}, ${c2.x} ${c2.y}, ${b.x} ${b.y}`,
			mid: cubicPointAtHalf(a, c1, c2, b)
		};
	}

	/** Live preview path while dragging a new connection from a node's right handle. */
	function previewPath(origin: TeamsNode, target: Point): string {
		const a: Point = { x: origin.x + NODE_W, y: origin.y + NODE_H / 2 };
		const dx = target.x - a.x;
		const dy = target.y - a.y;
		if (Math.abs(dy) > Math.abs(dx) && dy > 24) {
			const start: Point = { x: origin.x + NODE_W / 2, y: origin.y + NODE_H };
			const span = Math.max(40, Math.abs(target.y - start.y) * 0.5);
			return `M ${start.x} ${start.y} C ${start.x} ${start.y + span}, ${target.x} ${target.y - span}, ${target.x} ${target.y}`;
		}
		const span = Math.max(40, Math.abs(dx) * 0.5);
		return `M ${a.x} ${a.y} C ${a.x + span} ${a.y}, ${target.x - span} ${target.y}, ${target.x} ${target.y}`;
	}

	function toWorld(clientX: number, clientY: number): Point {
		const rect = canvasEl?.getBoundingClientRect();
		return {
			x: (clientX - (rect?.left ?? 0) - pan.x) / scale,
			y: (clientY - (rect?.top ?? 0) - pan.y) / scale
		};
	}

	function allowAgentDrop(event: DragEvent) {
		if (!event.dataTransfer?.types.includes(TEAM_AGENT_DRAG_TYPE)) return;
		event.preventDefault();
		event.dataTransfer.dropEffect = 'copy';
	}

	function dropAgent(event: DragEvent) {
		const name = event.dataTransfer?.getData(TEAM_AGENT_DRAG_TYPE);
		if (!name) return;
		event.preventDefault();
		const agent = agentSelection.agents.find((entry) => entry.name === name);
		if (!agent || teamsStore.hasAgent(name)) return;
		const point = toWorld(event.clientX, event.clientY);
		const result = teamsStore.addNode(name, colorOf(agent.agent_color), {
			x: point.x - NODE_W / 2,
			y: point.y - NODE_H / 2
		});
		if (!result.ok && result.errorKey) toastStore.error(t(result.errorKey));
	}

	/** Fits every node comfortably inside the visible canvas area. */
	function fitView() {
		const rect = canvasEl?.getBoundingClientRect();
		const list = teamsStore.nodes;
		if (!rect || rect.width === 0 || rect.height === 0 || list.length === 0) return;

		let minX = Infinity;
		let minY = Infinity;
		let maxX = -Infinity;
		let maxY = -Infinity;
		for (const item of list) {
			minX = Math.min(minX, item.x);
			minY = Math.min(minY, item.y);
			maxX = Math.max(maxX, item.x + NODE_W);
			maxY = Math.max(maxY, item.y + NODE_H);
		}

		const padTop = 72;
		const padBottom = 72;
		const padX = rect.width < 500 ? 24 : 48;
		const availW = Math.max(120, rect.width - padX * 2);
		const availH = Math.max(120, rect.height - padTop - padBottom);
		const graphW = Math.max(NODE_W, maxX - minX);
		const graphH = Math.max(NODE_H, maxY - minY);

		const nextScale = clamp(Math.min(availW / graphW, availH / graphH), MIN_SCALE, 1);
		const contentW = graphW * nextScale;
		const contentH = graphH * nextScale;
		scale = nextScale;
		pan = {
			x: padX + (availW - contentW) / 2 - minX * nextScale,
			y: padTop + Math.min(36, Math.max(0, (availH - contentH) / 2)) - minY * nextScale
		};
	}

	function centerOnNode(nodeId: string) {
		const rect = canvasEl?.getBoundingClientRect();
		const target = teamsStore.node(nodeId);
		if (!rect || !target) return;
		const c = center(target);
		pan = {
			x: rect.width / 2 - c.x * scale,
			y: rect.height / 2 - c.y * scale
		};
	}

	function zoomBy(factor: number) {
		const rect = canvasEl?.getBoundingClientRect();
		if (!rect) return;
		const cx = rect.width / 2;
		const cy = rect.height / 2;
		const next = clamp(scale * factor, MIN_SCALE, MAX_SCALE);
		if (next === scale) return;
		pan = { x: cx - (cx - pan.x) * (next / scale), y: cy - (cy - pan.y) * (next / scale) };
		scale = next;
	}

	function startPan(event: PointerEvent) {
		if (event.button !== 0) return;
		const target = event.target as Element | null;
		if (
			target?.closest('[data-node-id]') ||
			target?.closest('[data-edge-hit]') ||
			target?.closest('[data-no-pan]') ||
			target?.closest('button')
		) {
			return;
		}
		event.preventDefault();
		const startX = event.clientX;
		const startY = event.clientY;
		const origin = { ...pan };
		let moved = false;
		panning = true;

		const onMove = (moveEvent: PointerEvent) => {
			const dx = moveEvent.clientX - startX;
			const dy = moveEvent.clientY - startY;
			if (!moved && Math.abs(dx) < 4 && Math.abs(dy) < 4) return;
			moved = true;
			pan = { x: origin.x + dx, y: origin.y + dy };
		};
		const onUp = () => {
			window.removeEventListener('pointermove', onMove);
			window.removeEventListener('pointerup', onUp);
			panning = false;
			if (!moved) teamsStore.clearSelection();
		};
		window.addEventListener('pointermove', onMove);
		window.addEventListener('pointerup', onUp);
	}

	function startDrag(event: PointerEvent, node: TeamsNode) {
		if (event.button !== 0) return;
		const target = event.target as Element | null;
		if (target?.closest('[data-connect-handle]')) return;
		event.preventDefault();
		event.stopPropagation();
		const startX = event.clientX;
		const startY = event.clientY;
		const originX = node.x;
		const originY = node.y;
		const startScale = scale;
		let moved = false;

		const onMove = (moveEvent: PointerEvent) => {
			const dx = (moveEvent.clientX - startX) / startScale;
			const dy = (moveEvent.clientY - startY) / startScale;
			if (!moved && Math.abs(dx) < 4 && Math.abs(dy) < 4) return;
			moved = true;
			node.x = originX + dx;
			node.y = originY + dy;
		};
		const onUp = () => {
			window.removeEventListener('pointermove', onMove);
			window.removeEventListener('pointerup', onUp);
			if (moved) teamsStore.save();
			else toggleNode(node.id);
		};
		window.addEventListener('pointermove', onMove);
		window.addEventListener('pointerup', onUp);
	}

	function toggleNode(id: string) {
		if (teamsStore.selectedNodeId === id) teamsStore.clearSelection();
		else teamsStore.selectNode(id);
	}

	function hitNodeId(clientX: number, clientY: number): string | null {
		const element = document.elementFromPoint(clientX, clientY);
		return element?.closest<HTMLElement>('[data-node-id]')?.dataset.nodeId ?? null;
	}

	function startConnect(event: PointerEvent, node: TeamsNode) {
		if (event.button !== 0) return;
		event.preventDefault();
		event.stopPropagation();
		const point = toWorld(event.clientX, event.clientY);
		connecting = { fromId: node.id, x: point.x, y: point.y, targetId: null };

		const onMove = (moveEvent: PointerEvent) => {
			const next = toWorld(moveEvent.clientX, moveEvent.clientY);
			const hovered = hitNodeId(moveEvent.clientX, moveEvent.clientY);
			connecting = {
				fromId: node.id,
				x: next.x,
				y: next.y,
				targetId: hovered && hovered !== node.id ? hovered : null
			};
		};
		const onUp = (upEvent: PointerEvent) => {
			window.removeEventListener('pointermove', onMove);
			window.removeEventListener('pointerup', onUp);
			const targetId = hitNodeId(upEvent.clientX, upEvent.clientY);
			connecting = null;
			if (targetId && targetId !== node.id) {
				const result = teamsStore.addEdge(node.id, targetId, '');
				if (!result.ok && result.errorKey) toastStore.error(t(result.errorKey));
			}
		};
		window.addEventListener('pointermove', onMove);
		window.addEventListener('pointerup', onUp);
	}

	function connectTargetState(nodeId: string): 'valid' | 'invalid' | null {
		if (!connecting || connecting.targetId !== nodeId) return null;
		return teamsStore.canConnect(connecting.fromId, nodeId).ok ? 'valid' : 'invalid';
	}

	function displayNameOf(node: TeamsNode): string {
		if (node.kind === 'user') return node.displayName?.trim() || t('myaaw.teams.root_you');
		return node.name;
	}

	/**
	 * True when the child agent on this delegation link is actively working on a
	 * task delegated from `edge.parent` (or in direct chat when parent is root).
	 */
	function edgeActivityState(parentId: string, childId: string): 'working' | 'approval' | null {
		const childAgent = teamsStore.agentNameOf(childId);
		if (!childAgent) return null;
		const act = resolveAgentActivity(childAgent);
		if (act.status !== 'working' && act.status !== 'approval') return null;
		if (act.activeCards.length > 0) {
			const matching = act.activeCards.filter(
				(item) => !item.cardCreator || item.cardCreator === parentId
			);
			if (matching.length === 0) return null;
			return matching.some((item) => item.approvalCount > 0) ? 'approval' : 'working';
		}
		if (act.source === 'kanban') {
			return act.status;
		}
		if (act.source === 'chat') {
			return parentId === 'user' ? act.status : null;
		}
		return null;
	}

	function activityTooltip(act: AgentActivity): string {
		if (act.activeCards.length > 1) {
			return act.activeCards
				.map((item) =>
					item.cardSeq && item.cardTitle ? `#${item.cardSeq} · ${item.cardTitle}` : item.cardId
				)
				.join('\n');
		}
		if (act.cardSeq && act.cardTitle) return `#${act.cardSeq} · ${act.cardTitle}`;
		if (act.status === 'working') return t('myaaw.teams.status_working');
		if (act.status === 'approval') return t('myaaw.teams.status_approval');
		if (act.status === 'stopped') return t('myaaw.teams.status_stopped');
		return t('myaaw.teams.status_idle');
	}

	function panFromMinimap(
		clientX: number,
		clientY: number,
		rect: DOMRect,
		mm: { scale: number; offsetX: number; offsetY: number }
	) {
		const mx = clientX - rect.left;
		const my = clientY - rect.top;
		const worldX = (mx - mm.offsetX) / mm.scale;
		const worldY = (my - mm.offsetY) / mm.scale;
		const vw = viewport.w || canvasEl?.getBoundingClientRect().width || 0;
		const vh = viewport.h || canvasEl?.getBoundingClientRect().height || 0;
		if (!vw || !vh) return;
		pan = {
			x: vw / 2 - worldX * scale,
			y: vh / 2 - worldY * scale
		};
	}

	function startMinimapPan(event: PointerEvent) {
		if (event.button !== 0 || !minimapEl) return;
		event.preventDefault();
		event.stopPropagation();
		const rect = minimapEl.getBoundingClientRect();
		const frozen = { scale: minimap.scale, offsetX: minimap.offsetX, offsetY: minimap.offsetY };
		panFromMinimap(event.clientX, event.clientY, rect, frozen);

		const onMove = (moveEvent: PointerEvent) => {
			panFromMinimap(moveEvent.clientX, moveEvent.clientY, rect, frozen);
		};
		const onUp = () => {
			window.removeEventListener('pointermove', onMove);
			window.removeEventListener('pointerup', onUp);
		};
		window.addEventListener('pointermove', onMove);
		window.addEventListener('pointerup', onUp);
	}

	function onKeydown(event: KeyboardEvent) {
		if (event.key === 'Escape') teamsStore.clearSelection();
	}

	$effect(() => {
		const cmd = teamsStore.viewCommand;
		if (cmd.seq === 0 || cmd.seq === lastHandledCommandSeq) return;
		lastHandledCommandSeq = cmd.seq;
		void tick().then(() => {
			if (cmd.kind === 'fit') fitView();
			else centerOnNode(cmd.nodeId);
		});
	});

	onMount(() => {
		fitView();
		const element = canvasEl;
		if (!element) return;
		const updateViewport = () => {
			const r = element.getBoundingClientRect();
			viewport = { w: r.width, h: r.height };
		};
		updateViewport();
		const ro = new ResizeObserver(updateViewport);
		ro.observe(element);
		// Ctrl/⌘ + wheel zooms around the cursor; plain wheel is left alone.
		const onWheel = (event: WheelEvent) => {
			if (!event.ctrlKey && !event.metaKey) return;
			event.preventDefault();
			const rect = element.getBoundingClientRect();
			const cursorX = event.clientX - rect.left;
			const cursorY = event.clientY - rect.top;
			const next = clamp(scale * (event.deltaY < 0 ? 1.1 : 0.9), MIN_SCALE, MAX_SCALE);
			if (next === scale) return;
			pan = {
				x: cursorX - (cursorX - pan.x) * (next / scale),
				y: cursorY - (cursorY - pan.y) * (next / scale)
			};
			scale = next;
		};
		element.addEventListener('wheel', onWheel, { passive: false });
		return () => {
			ro.disconnect();
			element.removeEventListener('wheel', onWheel);
		};
	});
</script>

<svelte:window onkeydown={onKeydown} />

<div
	bind:this={canvasEl}
	role="group"
	aria-label={t('myaaw.teams.canvas_label')}
	class={[
		'relative h-full w-full touch-none overflow-hidden select-none bg-muted/20',
		panning ? 'cursor-grabbing' : 'cursor-grab'
	]}
	onpointerdown={startPan}
	ondragover={allowAgentDrop}
	ondrop={dropAgent}
>
	<!-- Dot grid -->
	<div
		class="pointer-events-none absolute inset-0"
		style="background-image: radial-gradient(color-mix(in oklab, var(--muted-foreground) 24%, transparent) 1px, transparent 1px); background-size: {22 *
			scale}px {22 * scale}px; background-position: {pan.x}px {pan.y}px;"
	></div>

	<div
		class="absolute"
		style="transform: translate({pan.x}px, {pan.y}px) scale({scale}); transform-origin: 0 0; width: {worldW}px; height: {worldH}px;"
	>
		<!-- Edges -->
		<svg
			class="pointer-events-none absolute inset-0 z-0 overflow-visible"
			width={worldW}
			height={worldH}
			aria-hidden="true"
		>
			<defs>
				<marker
					id="teams-arrow"
					viewBox="0 0 10 10"
					refX="9"
					refY="5"
					markerWidth="7"
					markerHeight="7"
					orient="auto-start-reverse"
				>
					<path d="M 0 1 L 10 5 L 0 9 z" fill="var(--muted-foreground)" opacity="0.7" />
				</marker>
				<marker
					id="teams-arrow-active"
					viewBox="0 0 10 10"
					refX="9"
					refY="5"
					markerWidth="7"
					markerHeight="7"
					orient="auto-start-reverse"
				>
					<path d="M 0 1 L 10 5 L 0 9 z" fill="var(--primary)" />
				</marker>
				<marker
					id="teams-arrow-working"
					viewBox="0 0 10 10"
					refX="9"
					refY="5"
					markerWidth="7"
					markerHeight="7"
					orient="auto-start-reverse"
				>
					<path d="M 0 1 L 10 5 L 0 9 z" fill="#3b82f6" />
				</marker>
				<marker
					id="teams-arrow-approval"
					viewBox="0 0 10 10"
					refX="9"
					refY="5"
					markerWidth="7"
					markerHeight="7"
					orient="auto-start-reverse"
				>
					<path d="M 0 1 L 10 5 L 0 9 z" fill="#f59e0b" />
				</marker>
			</defs>
			{#each teamsStore.edges as edge (edge.id)}
				{@const from = teamsStore.node(edge.parent)}
				{@const to = teamsStore.node(edge.child)}
				{#if from && to}
					{@const geom = edgeGeometry(from, to)}
					{@const active = teamsStore.selectedEdgeId === edge.id}
					{@const hovered = hoveredEdgeId === edge.id}
					{@const flowState = edgeActivityState(edge.parent, edge.child)}
					<!-- Wide transparent hit area so pointer taps on the line select the edge (keyboard users use the label button). -->
					<path
						role="presentation"
						data-edge-hit={edge.id}
						d={geom.path}
						fill="none"
						stroke="transparent"
						stroke-width="16"
						class="pointer-events-auto cursor-pointer"
						onpointerenter={() => (hoveredEdgeId = edge.id)}
						onpointerleave={() => {
							if (hoveredEdgeId === edge.id) hoveredEdgeId = null;
						}}
						onpointerdown={(event) => event.stopPropagation()}
						onpointerup={(event) => {
							event.stopPropagation();
							teamsStore.selectEdge(edge.id);
						}}
					/>
					<path
						d={geom.path}
						fill="none"
						stroke={active || hovered
							? 'var(--primary)'
							: flowState === 'working'
								? '#3b82f6'
								: flowState === 'approval'
									? '#f59e0b'
									: 'var(--muted-foreground)'}
						stroke-opacity={active || flowState ? 0.9 : hovered ? 0.85 : 0.55}
						stroke-width={active ? 2.4 : flowState ? 2.2 : hovered ? 2 : 1.6}
						stroke-linecap="round"
						marker-end={active || hovered
							? 'url(#teams-arrow-active)'
							: flowState === 'working'
								? 'url(#teams-arrow-working)'
								: flowState === 'approval'
									? 'url(#teams-arrow-approval)'
									: 'url(#teams-arrow)'}
					/>
					{#if flowState === 'working'}
						<path
							d={geom.path}
							fill="none"
							stroke="#93c5fd"
							stroke-width="2.2"
							stroke-dasharray="6 10"
							stroke-linecap="round"
							class="teams-edge-flow"
						/>
					{/if}
				{/if}
			{/each}
			{#if connecting}
				{@const origin = teamsStore.node(connecting.fromId)}
				{#if origin}
					{@const valid =
						!connecting.targetId ||
						teamsStore.canConnect(connecting.fromId, connecting.targetId).ok}
					<path
						d={previewPath(origin, { x: connecting.x, y: connecting.y })}
						fill="none"
						stroke={valid ? 'var(--primary)' : 'var(--destructive)'}
						stroke-width="2"
						stroke-dasharray="6 5"
						stroke-linecap="round"
					/>
				{/if}
			{/if}
		</svg>

		<!-- Edge labels -->
		{#each teamsStore.edges as edge (edge.id)}
			{@const from = teamsStore.node(edge.parent)}
			{@const to = teamsStore.node(edge.child)}
			{#if from && to}
				{@const geom = edgeGeometry(from, to)}
				{@const active = teamsStore.selectedEdgeId === edge.id}
				{@const hasHint = Boolean(edge.hint?.trim())}
				<button
					type="button"
					data-edge-id={edge.id}
					title={edge.hint?.trim() || edge.label || t('myaaw.teams.add_label')}
					class={[
						'absolute z-10 inline-flex max-w-44 -translate-x-1/2 -translate-y-1/2 items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium shadow-sm transition-colors',
						active
							? 'border-primary bg-primary text-primary-foreground'
							: 'border-border bg-card/95 text-muted-foreground hover:border-primary/50 hover:text-foreground'
					]}
					style="left: {geom.mid.x}px; top: {geom.mid.y}px;"
					onpointerenter={() => (hoveredEdgeId = edge.id)}
					onpointerleave={() => {
						if (hoveredEdgeId === edge.id) hoveredEdgeId = null;
					}}
					onpointerdown={(event) => event.stopPropagation()}
					onclick={() => teamsStore.selectEdge(edge.id)}
				>
					<span class="truncate">{edge.label || t('myaaw.teams.add_label')}</span>
					{#if hasHint}
						<span
							aria-hidden="true"
							class={[
								'size-1.5 shrink-0 rounded-full',
								active ? 'bg-primary-foreground/80' : 'bg-primary'
							]}
						></span>
					{/if}
				</button>
			{/if}
		{/each}

		<!-- Nodes -->
		{#each teamsStore.nodes as node (node.id)}
			{@const active = teamsStore.selectedNodeId === node.id}
			{@const agentName = teamsStore.agentNameOf(node.id)}
			{@const agentInfo = agentName
				? agentSelection.agents.find((entry) => entry.name === agentName)
				: undefined}
			{@const summary = agentName ? teamsStore.getAgentCapabilities(agentName) : undefined}
			{@const modelLabel =
				summary?.model ||
				(agentInfo?.runtime_type && agentInfo.runtime_type !== 'myaaw'
					? agentInfo.runtime_preset || agentInfo.runtime_type
					: '')}
			{@const dropState = connectTargetState(node.id)}
			{@const hasInstructions = Boolean(node.instructions?.trim())}
			{@const canManageTeam = Boolean(
				agentName && node.canManageTeam && teamsStore.isRootDirect(node.id)
			)}
			{@const activity = agentName ? resolveAgentActivity(agentName) : null}
			{@const displayTitle = displayNameOf(node)}
			<div
				data-node-id={node.id}
				role="group"
				aria-label={displayTitle}
				class={[
					'group absolute z-20 flex touch-none flex-col justify-between rounded-xl border bg-card shadow-sm transition-all',
					dropState === 'valid'
						? 'border-primary ring-2 ring-primary/50'
						: dropState === 'invalid'
							? 'border-destructive ring-2 ring-destructive/40'
							: active
								? 'border-primary ring-2 ring-primary/35 shadow-md'
								: activity?.status === 'approval'
									? 'border-amber-500/80 ring-2 ring-amber-500/25 shadow-md'
									: activity?.status === 'working'
										? 'border-blue-500/80 ring-2 ring-blue-500/20 shadow-md'
										: 'border-border hover:border-border/80 hover:shadow-md',
					activity?.status === 'stopped' ? 'opacity-75' : ''
				]}
				style="left: {node.x}px; top: {node.y}px; width: {NODE_W}px; height: {NODE_H}px; cursor: grab;"
				onpointerdown={(event) => startDrag(event, node)}
			>
				{#if activity}
					<span
						title={activityTooltip(activity)}
						class={[
							'pointer-events-none absolute -top-2.5 right-2.5 z-10 inline-flex items-center gap-1 rounded-full border px-1.5 py-0.5 text-[10px] leading-none font-semibold shadow-xs',
							activity.status === 'working'
								? 'border-blue-500/40 bg-blue-50 text-blue-700 dark:bg-blue-950/90 dark:text-blue-300'
								: activity.status === 'approval'
									? 'border-amber-500/50 bg-amber-50 text-amber-800 dark:bg-amber-950/90 dark:text-amber-300'
									: activity.status === 'idle'
										? 'border-border bg-card text-muted-foreground'
										: 'border-border bg-muted text-muted-foreground'
						]}
					>
						{#if activity.status === 'working'}
							<span class="relative flex size-1.5 shrink-0">
								<span
									class="absolute inline-flex size-full animate-ping rounded-full bg-blue-500 opacity-75"
								></span>
								<span class="relative inline-flex size-1.5 rounded-full bg-blue-500"></span>
							</span>
							<span>
								{t('myaaw.teams.status_working')}{#if activity.activeCards.length > 1}
									· {activity.activeCards.length}
								{/if}
							</span>
						{:else if activity.status === 'approval'}
							<ShieldAlert class="size-2.5 shrink-0 text-amber-600 dark:text-amber-400" />
							<span>{t('myaaw.teams.status_approval')}</span>
						{:else if activity.status === 'idle'}
							<span class="size-1.5 shrink-0 rounded-full bg-emerald-500"></span>
							<span>{t('myaaw.teams.status_idle')}</span>
						{:else}
							<span class="size-1.5 shrink-0 rounded-full bg-muted-foreground/50"></span>
							<span>{t('myaaw.teams.status_stopped')}</span>
						{/if}
					</span>
				{/if}

				<div class="flex min-w-0 items-center gap-2.5 px-3 pt-2.5 pb-1.5">
					<TeamsAvatar {node} size={34} status={activity?.status} />
					<div class="min-w-0 flex-1">
						<div class="flex items-center gap-1.5">
							<button
								type="button"
								class="cursor-grab truncate rounded-sm text-left text-sm leading-tight font-semibold text-foreground"
								aria-pressed={active}
								onclick={(event) => {
									// Pointer taps are resolved by startDrag so dragging the title still moves the card.
									if (event.detail === 0) toggleNode(node.id);
								}}
							>
								{displayTitle}
							</button>
							{#if canManageTeam}
								<span
									class="shrink-0 text-emerald-600 dark:text-emerald-400"
									title={t('myaaw.teams.root_manager_badge')}
									aria-label={t('myaaw.teams.root_manager_badge')}
								>
									<ShieldCheck class="size-3.5" />
								</span>
							{/if}
							{#if hasInstructions}
								<span
									class="shrink-0 text-primary"
									title={t('myaaw.teams.has_instructions')}
									aria-label={t('myaaw.teams.has_instructions')}
								>
									<FileText class="size-3" />
								</span>
							{/if}
						</div>
						<p class="mt-0.5 flex items-center gap-1 truncate text-[11px] text-muted-foreground">
							{#if agentName && modelLabel}
								<Cpu class="size-3 shrink-0" />
								<span class="truncate" title={modelLabel}>{modelLabel}</span>
							{:else}
								<span>
									{node.kind === 'user'
										? t('myaaw.teams.role_root')
										: agentName
											? t('myaaw.teams.role_agent')
											: t('myaaw.teams.role_sample')}
								</span>
							{/if}
						</p>
					</div>
				</div>

				<!-- Capability summary strip -->
				<div
					class="flex items-center justify-between gap-2 rounded-b-xl border-t border-border/60 bg-muted/25 px-3 py-1 text-[11px] text-muted-foreground"
				>
					{#if agentName}
						<span class="inline-flex items-center gap-1">
							<Wrench class="size-3 shrink-0" />
							<span>
								{summary?.loaded
									? t('myaaw.teams.tools_count', { count: summary.toolsCount })
									: summary?.error
										? '—'
										: '…'}
							</span>
						</span>
						<span class="inline-flex items-center gap-1">
							<Sparkles class="size-3 shrink-0" />
							<span>
								{summary?.loaded
									? t('myaaw.teams.skills_count', { count: summary.skillsCount })
									: summary?.error
										? '—'
										: '…'}
							</span>
						</span>
					{:else if node.kind === 'user'}
						<span class="truncate">{node.description?.trim() || t('myaaw.teams.root_hint')}</span>
					{:else}
						<span class="truncate">{t('myaaw.teams.sample_badge')}</span>
					{/if}
				</div>

				<!-- Connect handle on right border -->
				<button
					type="button"
					data-connect-handle
					class="absolute top-1/2 -right-3 grid size-6 -translate-y-1/2 cursor-crosshair place-items-center rounded-full focus-visible:outline-none"
					aria-label={t('myaaw.teams.connect_from', { name: displayTitle })}
					title={t('myaaw.teams.connect_hint')}
					onpointerdown={(event) => startConnect(event, node)}
					onclick={(event) => {
						// Keyboard users can choose a report in the node's relations inspector.
						if (event.detail === 0) teamsStore.selectNode(node.id);
					}}
				>
					<span
						class={[
							'grid size-3.5 place-items-center rounded-full border-2 border-card bg-primary shadow-sm transition-transform group-hover:scale-110',
							active ? 'scale-110' : 'opacity-80 group-hover:opacity-100'
						]}
					>
						<span class="size-1 rounded-full bg-primary-foreground"></span>
					</span>
				</button>
			</div>
		{/each}
	</div>

	<!-- Minimap + Zoom controls -->
	<div
		class="absolute right-3 bottom-3 z-30 flex flex-col items-end gap-2 md:right-4 md:bottom-4"
		data-no-pan
	>
		{#if showMinimap}
			<div
				class="hidden overflow-hidden rounded-xl border bg-card/95 shadow-md backdrop-blur-sm sm:block"
				role="region"
				aria-label={t('myaaw.teams.minimap')}
			>
				<svg
					bind:this={minimapEl}
					role="presentation"
					width={MINIMAP_W}
					height={MINIMAP_H}
					class="block cursor-crosshair touch-none"
					onpointerdown={startMinimapPan}
				>
					<!-- Mini edges -->
					{#each teamsStore.edges as edge (edge.id)}
						{@const from = teamsStore.node(edge.parent)}
						{@const to = teamsStore.node(edge.child)}
						{#if from && to}
							{@const flowState = edgeActivityState(edge.parent, edge.child)}
							<line
								x1={(from.x + NODE_W / 2) * minimap.scale + minimap.offsetX}
								y1={(from.y + NODE_H / 2) * minimap.scale + minimap.offsetY}
								x2={(to.x + NODE_W / 2) * minimap.scale + minimap.offsetX}
								y2={(to.y + NODE_H / 2) * minimap.scale + minimap.offsetY}
								stroke={flowState === 'working'
									? '#3b82f6'
									: flowState === 'approval'
										? '#f59e0b'
										: 'var(--muted-foreground)'}
								stroke-opacity={flowState ? 0.9 : 0.45}
								stroke-width={flowState ? 1.5 : 1}
							/>
						{/if}
					{/each}

					<!-- Mini nodes -->
					{#each teamsStore.nodes as node (node.id)}
						{@const selected = teamsStore.selectedNodeId === node.id}
						{@const agentName = teamsStore.agentNameOf(node.id)}
						{@const activity = agentName ? resolveAgentActivity(agentName) : null}
						<rect
							x={node.x * minimap.scale + minimap.offsetX}
							y={node.y * minimap.scale + minimap.offsetY}
							width={Math.max(8, NODE_W * minimap.scale)}
							height={Math.max(5, NODE_H * minimap.scale)}
							rx="2.5"
							fill={node.kind === 'user'
								? 'var(--foreground)'
								: activity?.status === 'working'
									? '#3b82f6'
									: activity?.status === 'approval'
										? '#f59e0b'
										: activity?.status === 'idle'
											? '#10b981'
											: 'var(--muted-foreground)'}
							fill-opacity={node.kind === 'user'
								? 0.78
								: activity?.status === 'working' || activity?.status === 'approval'
									? 0.9
									: activity?.status === 'idle'
										? 0.55
										: 0.35}
							stroke={selected ? 'var(--primary)' : 'var(--card)'}
							stroke-width={selected ? 1.5 : 0.75}
						/>
					{/each}

					<!-- Visible viewport lens -->
					<rect
						x={minimap.viewRect.x}
						y={minimap.viewRect.y}
						width={minimap.viewRect.w}
						height={minimap.viewRect.h}
						rx="3"
						fill="var(--primary)"
						fill-opacity="0.1"
						stroke="var(--primary)"
						stroke-opacity="0.7"
						stroke-width="1.25"
					/>
				</svg>
			</div>
		{/if}

		<!-- Zoom controls -->
		<div
			class="flex items-center gap-1 rounded-full border bg-card/95 p-1 shadow-md backdrop-blur-sm"
		>
			<button
				type="button"
				class="grid size-7 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
				aria-label={t('myaaw.teams.zoom_out')}
				title={t('myaaw.teams.zoom_out')}
				onclick={() => zoomBy(0.9)}
			>
				<Minus class="size-3.5" />
			</button>
			<span class="min-w-10 text-center text-[11px] font-medium text-muted-foreground tabular-nums">
				{Math.round(scale * 100)}%
			</span>
			<button
				type="button"
				class="grid size-7 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
				aria-label={t('myaaw.teams.zoom_in')}
				title={t('myaaw.teams.zoom_in')}
				onclick={() => zoomBy(1.1)}
			>
				<Plus class="size-3.5" />
			</button>
			<span class="mx-0.5 h-4 w-px bg-border" aria-hidden="true"></span>
			<button
				type="button"
				class="grid size-7 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
				aria-label={t('myaaw.teams.fit_view')}
				title={t('myaaw.teams.fit_view')}
				onclick={fitView}
			>
				<Maximize2 class="size-3.5" />
			</button>
			<button
				type="button"
				class={[
					'hidden size-7 place-items-center rounded-full transition-colors sm:grid',
					showMinimap
						? 'bg-accent text-accent-foreground'
						: 'text-muted-foreground hover:bg-muted hover:text-foreground'
				]}
				aria-label={t('myaaw.teams.toggle_minimap')}
				aria-pressed={showMinimap}
				title={t('myaaw.teams.toggle_minimap')}
				onclick={() => (showMinimap = !showMinimap)}
			>
				<MapIcon class="size-3.5" />
			</button>
		</div>
	</div>
</div>

<style>
	.teams-edge-flow {
		animation: teams-edge-flow 1.1s linear infinite;
	}

	@keyframes teams-edge-flow {
		from {
			stroke-dashoffset: 32;
		}
		to {
			stroke-dashoffset: 0;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.teams-edge-flow {
			animation: none;
		}
	}
</style>
