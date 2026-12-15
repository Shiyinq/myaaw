import { getRequestBase } from '$lib/constants';
import { signedSuffix } from '$lib/stores/mediaSign.svelte';
import { agentPath, client, request, toApiError } from './client';
import type {
	FileContent,
	FileListResponse,
	OKResponse,
	SearchMatch,
	SearchResponse
} from '$lib/types';

export interface FileSearchMatch extends SearchMatch {
	rel_path?: string;
	name?: string;
	is_dir?: boolean;
	size?: number;
}

export interface FileSearchResponse extends SearchResponse {
	matches: FileSearchMatch[];
	truncated?: boolean;
}

export interface FileSearchOptions {
	mode?: 'content' | 'name';
	limit?: number;
	signal?: AbortSignal;
}

/**
 * Fetches the bytes and saves them with a filename. A plain `<a download>` is
 * ignored for cross-origin URLs (a remote dashboard), which would open the file
 * instead of saving it.
 */
async function saveUrl(url: string, name: string) {
	try {
		const response = await fetch(url);
		if (!response.ok) throw new Error(String(response.status));
		const objectUrl = URL.createObjectURL(await response.blob());
		const anchor = document.createElement('a');
		anchor.href = objectUrl;
		anchor.download = name;
		document.body.append(anchor);
		anchor.click();
		anchor.remove();
		setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
	} catch {
		// Fall back to navigation when the download cannot be fetched (CORS,
		// offline, or a data URL the browser refuses to fetch).
		const anchor = document.createElement('a');
		anchor.href = url;
		anchor.download = name;
		document.body.append(anchor);
		anchor.click();
		anchor.remove();
	}
}

export const files = {
	list: (agent: string, path = '', conversationId = '') => {
		const q = new URLSearchParams({ path });
		if (conversationId) q.set('conversation_id', conversationId);
		return client<FileListResponse>(agentPath(agent, `/fs?${q.toString()}`));
	},
	read: (agent: string, path: string, conversationId = '') => {
		const q = new URLSearchParams({ path });
		if (conversationId) q.set('conversation_id', conversationId);
		return client<FileContent>(agentPath(agent, `/fs/read?${q.toString()}`));
	},
	search: (
		agent: string,
		query: string,
		path = '/home',
		conversationId = '',
		options: FileSearchOptions = {}
	) => {
		const q = new URLSearchParams({ q: query, path });
		if (conversationId) q.set('conversation_id', conversationId);
		if (options.mode) q.set('mode', options.mode);
		if (options.limit && options.limit > 0) q.set('limit', String(options.limit));
		return client<FileSearchResponse>(
			agentPath(agent, `/fs/search?${q.toString()}`),
			options.signal ? { signal: options.signal } : undefined
		);
	},
	write: (agent: string, path: string, content: string, conversationId = '') =>
		client<OKResponse>(agentPath(agent, '/fs/write'), {
			method: 'POST',
			body: { path, content, ...(conversationId ? { conversation_id: conversationId } : {}) }
		}),
	mkdir: (agent: string, path: string, conversationId = '') =>
		client<OKResponse>(agentPath(agent, '/fs/mkdir'), {
			method: 'POST',
			body: { path, ...(conversationId ? { conversation_id: conversationId } : {}) }
		}),
	rename: (agent: string, from: string, to: string, conversationId = '') =>
		client<OKResponse>(agentPath(agent, '/fs/rename'), {
			method: 'POST',
			body: { from, to, ...(conversationId ? { conversation_id: conversationId } : {}) }
		}),
	remove: (agent: string, path: string, recursive = false, conversationId = '') => {
		const q = new URLSearchParams({ path, recursive: String(recursive) });
		if (conversationId) q.set('conversation_id', conversationId);
		return client<OKResponse>(agentPath(agent, `/fs?${q.toString()}`), { method: 'DELETE' });
	},
	/**
	 * URL for the raw bytes. Media elements cannot send an Authorization header,
	 * so a short-lived per-path signature is used once /fs/sign has answered;
	 * never exposes the session access token in the URL.
	 */
	rawUrl: (
		agent: string,
		path: string,
		options: { download?: boolean; conversationId?: string } = {}
	) => {
		const convId = options.conversationId ?? '';
		const query = new URLSearchParams({ path });
		if (options.download) query.set('download', '1');
		const suffix = signedSuffix(agent, path, convId);
		if (suffix) {
			return `${getRequestBase()}${agentPath(agent, `/fs/raw?${query.toString()}&${suffix}`)}`;
		}
		// While signing is pending or unavailable, render a blank data URL so
		// no unauthenticated request is issued and the session token never travels in URLs.
		return 'data:,';
	},
	download: async (agent: string, path: string, conversationId = '') => {
		const query = new URLSearchParams({ path, download: '1' });
		if (conversationId) query.set('conversation_id', conversationId);
		const response = await request(agentPath(agent, `/fs/raw?${query.toString()}`));
		if (!response.ok) {
			throw await toApiError(response);
		}
		const objectUrl = URL.createObjectURL(await response.blob());
		const anchor = document.createElement('a');
		anchor.href = objectUrl;
		anchor.download = path.split('/').pop() || 'download';
		document.body.append(anchor);
		anchor.click();
		anchor.remove();
		setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
	},
	downloadUrl: saveUrl
};
