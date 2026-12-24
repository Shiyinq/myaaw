/**
 * Shared zoom and pan math for Mermaid diagrams: the inline card and the
 * fullscreen viewer both keep the diagram centred and scale around the pointer.
 */

export interface PanZoomTransform {
	scale: number;
	offsetX: number;
	offsetY: number;
}

export interface PanZoomPoint {
	x: number;
	y: number;
}

const MIN_DRAG_DISTANCE = 4;

export function clampScale(value: number, min: number, max: number): number {
	return Math.min(max, Math.max(min, value));
}

/** Pointer position relative to the element's centre, matching `transform-origin`. */
export function viewportPoint(
	element: HTMLElement,
	clientX: number,
	clientY: number
): PanZoomPoint {
	const rect = element.getBoundingClientRect();
	return {
		x: clientX - rect.left - rect.width / 2,
		y: clientY - rect.top - rect.height / 2
	};
}

/**
 * Scales around a viewport point so the detail under the cursor stays put. At
 * the resting scale (1) the pan offset resets so the diagram stays centred.
 */
export function zoomAround(
	current: PanZoomTransform,
	scale: number,
	point: PanZoomPoint | null
): PanZoomTransform {
	if (scale <= 1.0001) return { scale, offsetX: 0, offsetY: 0 };
	if (!point) return { ...current, scale };
	const ratio = scale / current.scale;
	return {
		scale,
		offsetX: point.x - (point.x - current.offsetX) * ratio,
		offsetY: point.y - (point.y - current.offsetY) * ratio
	};
}

export interface PanZoomOptions {
	element: HTMLElement;
	get: () => PanZoomTransform;
	set: (next: PanZoomTransform) => void;
	minScale: number;
	maxScale: number;
	/** `always` zooms on the wheel; `modifier` (default) keeps plain scrolling. */
	wheelZoom?: 'always' | 'modifier';
	/** Clamps the transform after every change (e.g. keep the diagram in frame). */
	clamp?: (next: PanZoomTransform) => PanZoomTransform;
	onDragChange?: (dragging: boolean) => void;
	onPointerDown?: (event: PointerEvent) => void;
	onClick?: (event: MouseEvent, moved: boolean) => void;
}

export interface PanZoomHandle {
	zoomBy: (factor: number, clientX?: number, clientY?: number) => void;
	reset: () => void;
	destroy: () => void;
}

/**
 * Wires wheel zoom, double-click zoom, drag-to-pan, and two-finger pinch on an
 * element. Returns controls for toolbar buttons plus a cleanup function.
 */
export function attachPanZoom(options: PanZoomOptions): PanZoomHandle {
	const { element, get, set, minScale, maxScale } = options;
	const wheelZoom = options.wheelZoom ?? 'modifier';

	let activePointers = 0;
	let panPointer: number | null = null;
	let dragging = false;
	let panStartX = 0;
	let panStartY = 0;
	let panOriginX = 0;
	let panOriginY = 0;
	let pinchDistance = 0;
	let moved = false;

	const commit = (next: PanZoomTransform) => {
		set(options.clamp ? options.clamp(next) : next);
	};

	const setDragging = (next: boolean) => {
		if (dragging === next) return;
		dragging = next;
		options.onDragChange?.(next);
	};

	const zoomBy = (factor: number, clientX?: number, clientY?: number) => {
		const current = get();
		const scale = clampScale(current.scale * factor, minScale, maxScale);
		if (Math.abs(scale - current.scale) < 0.001) return;
		const point =
			clientX != null && clientY != null ? viewportPoint(element, clientX, clientY) : null;
		commit(zoomAround(current, scale, point));
	};

	const onWheel = (event: WheelEvent) => {
		if (wheelZoom === 'modifier' && !event.ctrlKey && !event.metaKey) return;
		event.preventDefault();
		zoomBy(event.deltaY < 0 ? 1.15 : 1 / 1.15, event.clientX, event.clientY);
	};

	const onDoubleClick = (event: MouseEvent) => {
		event.preventDefault();
		if (get().scale > 1.001) {
			reset();
			return;
		}
		const point = viewportPoint(element, event.clientX, event.clientY);
		const scale = clampScale(2.5, minScale, maxScale);
		commit(zoomAround(get(), scale, point));
	};

	const onPointerDown = (event: PointerEvent) => {
		activePointers += 1;
		moved = false;
		options.onPointerDown?.(event);
		if (activePointers > 1) {
			setDragging(false);
			panPointer = null;
			return;
		}
		if (get().scale <= 1.001) return;
		if (event.pointerType === 'mouse' && event.button !== 0) return;
		panPointer = event.pointerId;
		panStartX = event.clientX;
		panStartY = event.clientY;
		const current = get();
		panOriginX = current.offsetX;
		panOriginY = current.offsetY;
		setDragging(true);
		element.setPointerCapture?.(event.pointerId);
	};

	const onPointerMove = (event: PointerEvent) => {
		if (activePointers > 1) return;
		if (panPointer !== event.pointerId || !dragging) return;
		if (
			!moved &&
			Math.hypot(event.clientX - panStartX, event.clientY - panStartY) > MIN_DRAG_DISTANCE
		) {
			moved = true;
		}
		const current = get();
		commit({
			scale: current.scale,
			offsetX: panOriginX + (event.clientX - panStartX),
			offsetY: panOriginY + (event.clientY - panStartY)
		});
	};

	const onPointerUp = (event: PointerEvent) => {
		activePointers = Math.max(0, activePointers - 1);
		if (panPointer !== event.pointerId) return;
		panPointer = null;
		setDragging(false);
		element.releasePointerCapture?.(event.pointerId);
	};

	const onTouchMove = (event: TouchEvent) => {
		if (event.touches.length !== 2) {
			pinchDistance = 0;
			return;
		}
		event.preventDefault();
		const [first, second] = [event.touches[0], event.touches[1]];
		const distance = Math.hypot(first.clientX - second.clientX, first.clientY - second.clientY);
		if (pinchDistance > 0) {
			const current = get();
			const scale = clampScale(current.scale * (distance / pinchDistance), minScale, maxScale);
			if (Math.abs(scale - current.scale) > 0.001) {
				const point = viewportPoint(
					element,
					(first.clientX + second.clientX) / 2,
					(first.clientY + second.clientY) / 2
				);
				commit(zoomAround(current, scale, point));
			}
		}
		pinchDistance = distance;
	};

	const onTouchEnd = () => {
		pinchDistance = 0;
	};

	const onClick = (event: MouseEvent) => {
		const wasMoved = moved;
		moved = false;
		options.onClick?.(event, wasMoved);
	};

	function reset() {
		activePointers = 0;
		panPointer = null;
		pinchDistance = 0;
		moved = false;
		setDragging(false);
		commit({ scale: 1, offsetX: 0, offsetY: 0 });
	}

	element.addEventListener('wheel', onWheel, { passive: false });
	element.addEventListener('dblclick', onDoubleClick);
	element.addEventListener('pointerdown', onPointerDown);
	element.addEventListener('pointermove', onPointerMove);
	element.addEventListener('pointerup', onPointerUp);
	element.addEventListener('pointercancel', onPointerUp);
	element.addEventListener('touchmove', onTouchMove, { passive: false });
	element.addEventListener('touchend', onTouchEnd);
	element.addEventListener('touchcancel', onTouchEnd);
	element.addEventListener('click', onClick);

	return {
		zoomBy,
		reset,
		destroy() {
			element.removeEventListener('wheel', onWheel);
			element.removeEventListener('dblclick', onDoubleClick);
			element.removeEventListener('pointerdown', onPointerDown);
			element.removeEventListener('pointermove', onPointerMove);
			element.removeEventListener('pointerup', onPointerUp);
			element.removeEventListener('pointercancel', onPointerUp);
			element.removeEventListener('touchmove', onTouchMove);
			element.removeEventListener('touchend', onTouchEnd);
			element.removeEventListener('touchcancel', onTouchEnd);
			element.removeEventListener('click', onClick);
		}
	};
}
