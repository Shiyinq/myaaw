export const MYAAW_FILE_REF_MIME = 'application/x-myaaw-file-ref';

export interface WorkspaceFileRef {
	/** Project-relative path (no leading `/project/` or `/`). */
	path: string;
	/** File or folder basename. */
	name: string;
	/** True when dragging a directory rather than a regular file. */
	isDir?: boolean;
}

function normalizeRelativePath(rawPath: string): string {
	return rawPath
		.trim()
		.replace(/^\/project\/?/, '')
		.replace(/^\/+/, '');
}

/**
 * Populates a DragEvent's DataTransfer with a workspace file/folder reference
 * (path-only metadata, never file contents) plus a `text/plain` path fallback.
 */
export function setWorkspaceFileDragData(event: DragEvent, ref: WorkspaceFileRef): void {
	const dt = event.dataTransfer;
	if (!dt) return;
	const cleanPath = normalizeRelativePath(ref.path) || ref.name.trim();
	if (!cleanPath) return;
	const cleanName = ref.name.trim() || cleanPath.split('/').pop() || cleanPath;
	const payload: WorkspaceFileRef = {
		path: cleanPath,
		name: cleanName,
		...(ref.isDir ? { isDir: true } : {})
	};
	dt.effectAllowed = 'copy';
	dt.setData(MYAAW_FILE_REF_MIME, JSON.stringify(payload));
	dt.setData('text/plain', cleanPath);
}

/**
 * Returns true while a drag carrying a workspace file reference is in progress.
 * Safe to call inside `dragenter` and `dragover` where `getData` is restricted.
 */
export function hasWorkspaceFileDragData(event: DragEvent): boolean {
	const types = event.dataTransfer?.types;
	if (!types) return false;
	return Array.from(types).includes(MYAAW_FILE_REF_MIME);
}

/**
 * Extracts a validated workspace file reference from a `drop` DragEvent.
 * Returns null if the drag does not carry a valid Myaaw workspace file ref.
 */
export function readWorkspaceFileDragData(event: DragEvent): WorkspaceFileRef | null {
	const raw = event.dataTransfer?.getData(MYAAW_FILE_REF_MIME);
	if (!raw) return null;
	try {
		const parsed = JSON.parse(raw) as Partial<WorkspaceFileRef> | null;
		if (!parsed || typeof parsed !== 'object' || typeof parsed.path !== 'string') {
			return null;
		}
		const cleanPath = normalizeRelativePath(parsed.path);
		if (!cleanPath) return null;
		const cleanName =
			typeof parsed.name === 'string' && parsed.name.trim()
				? parsed.name.trim()
				: cleanPath.split('/').pop() || cleanPath;
		return {
			path: cleanPath,
			name: cleanName,
			isDir: Boolean(parsed.isDir)
		};
	} catch {
		return null;
	}
}
