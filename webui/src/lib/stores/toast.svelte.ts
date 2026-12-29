import type { Toast } from '$lib/types';
import { toast as sonnerToast } from 'svelte-sonner';

const DEFAULT_TOAST_DURATION = 4000;

/** Passes the lifetime so the CSS progress bar matches sonner's dismiss timer. */
function toastOptions(duration: number) {
	return { duration, style: `--toast-duration: ${duration}ms;` };
}

export const toastStore = {
	get items() {
		return [];
	},
	add: (message: string, type: Toast['type'] = 'info', duration = 3000) => {
		const options = toastOptions(duration);
		switch (type) {
			case 'success':
				sonnerToast.success(message, options);
				break;
			case 'error':
				sonnerToast.error(message, options);
				break;
			case 'warning':
				sonnerToast.warning(message, options);
				break;
			case 'info':
			default:
				sonnerToast.info(message, options);
				break;
		}
	},
	remove: (id: string) => {
		// sonner handles removal internally, or we can dismiss by id if we tracked it
		sonnerToast.dismiss(id);
	},
	success: (msg: string, duration = DEFAULT_TOAST_DURATION) =>
		sonnerToast.success(msg, toastOptions(duration)),
	error: (msg: string, duration = DEFAULT_TOAST_DURATION) =>
		sonnerToast.error(msg, toastOptions(duration)),
	info: (msg: string, duration = DEFAULT_TOAST_DURATION) =>
		sonnerToast.info(msg, toastOptions(duration)),
	warning: (msg: string, duration = DEFAULT_TOAST_DURATION) =>
		sonnerToast.warning(msg, toastOptions(duration))
};

export const addToast = toastStore.add;
