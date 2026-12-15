import { getRequestBase } from '$lib/constants';
import { client, request, toApiError } from './client';
import type {
	BackupCreated,
	BackupList,
	BackupRequest,
	BackupRestoreRequest,
	BackupRestoreResult,
	OKResponse
} from '$lib/types';

/** One archive, addressed by its file name inside the backup directory. */
function archivePath(name: string) {
	return `/backups/${encodeURIComponent(name)}`;
}

export const backups = {
	list: () => client<BackupList>('/backups'),
	create: (body: BackupRequest = {}) => client<BackupCreated>('/backups', { method: 'POST', body }),
	remove: (name: string) => client<OKResponse>(archivePath(name), { method: 'DELETE' }),
	restore: (name: string, body: BackupRestoreRequest = {}) =>
		client<BackupRestoreResult>(`${archivePath(name)}/restore`, { method: 'POST', body }),
	/** Archive endpoint URL (never carries a query token). */
	downloadUrl: (name: string) => `${getRequestBase()}${archivePath(name)}`,
	download: async (name: string) => {
		const response = await request(archivePath(name));
		if (!response.ok) {
			throw await toApiError(response);
		}
		const objectUrl = URL.createObjectURL(await response.blob());
		const anchor = document.createElement('a');
		anchor.href = objectUrl;
		anchor.download = name;
		document.body.append(anchor);
		anchor.click();
		anchor.remove();
		setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
	}
};
