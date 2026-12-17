/**
 * Action to move the node to a target element (default: body)
 * Useful for modals and tooltips.
 */
export function portal(node: HTMLElement, target: HTMLElement | string | null = 'body') {
	let targetEl: HTMLElement | null = null;

	function update(newTarget: HTMLElement | string | null) {
		if (!newTarget) {
			if (targetEl && node.parentNode === targetEl) targetEl.removeChild(node);
			targetEl = null;
			return;
		}
		targetEl = typeof newTarget === 'string' ? document.querySelector(newTarget) : newTarget;

		if (targetEl) {
			targetEl.appendChild(node);
		}
	}

	function destroy() {
		if (targetEl && node.parentNode === targetEl) {
			targetEl.removeChild(node);
		}
	}

	update(target);

	return {
		update,
		destroy
	};
}
