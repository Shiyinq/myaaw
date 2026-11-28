import { toastStore } from '$lib/stores';
import type { GitRevertTurnResponse } from '$lib/types';

type Translate = (key: string, params?: Record<string, string | number>) => string;

/**
 * Reports the outcome of reverting an agent turn: which files came back and
 * which were left alone because they had been edited again since the turn.
 */
export function notifyRevertResult(result: GitRevertTurnResponse, t: Translate) {
	const reverted = result.reverted.length;
	if (reverted > 0) {
		toastStore.success(
			reverted === 1
				? t('myaaw.chat.files_revert_done_one')
				: t('myaaw.chat.files_revert_done', { count: reverted })
		);
	}
	const skipped = result.skipped.length;
	if (skipped > 0) {
		toastStore.info(
			skipped === 1
				? t('myaaw.chat.files_revert_skipped_one')
				: t('myaaw.chat.files_revert_skipped', { count: skipped })
		);
	}
}
