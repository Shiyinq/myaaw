/**
 * Helpers for local image references inside Markdown files (e.g. a workspace
 * README that points at `docs/mascot/image/myaaw.png`). Remote URLs, data URLs
 * and fragments are left to the browser.
 */

import { filesStore } from '$lib/stores/files.svelte';
import { ensureSigned } from '$lib/stores/mediaSign.svelte';

const URL_SCHEME = /^[a-z][a-z0-9+.-]*:/i;

/** Decodes the entities that DOMPurify/highlight.js leave in attributes and text. */
export function decodeHtmlEntities(value: string): string {
	if (!value.includes('&')) return value;
	return value.replace(/&(?:#x([0-9a-fA-F]+)|#([0-9]+)|([a-zA-Z]+));/g, (full, hex, dec, named) => {
		if (hex) return String.fromCodePoint(Number.parseInt(hex, 16));
		if (dec) return String.fromCodePoint(Number.parseInt(dec, 10));
		switch (named) {
			case 'amp':
				return '&';
			case 'lt':
				return '<';
			case 'gt':
				return '>';
			case 'quot':
				return '"';
			case 'apos':
				return "'";
			default:
				return full;
		}
	});
}

/**
 * Resolves a relative image reference against the Markdown file that contains
 * it, returning a virtual filesystem path (e.g. `/project/docs/mascot/…`), or
 * null for external URLs and paths that would escape the project root.
 */
export function resolveMarkdownImagePath(docPath: string, src: string): string | null {
	const value = src.trim();
	if (!value || value.startsWith('#') || value.startsWith('//') || URL_SCHEME.test(value)) {
		return null;
	}
	const withoutSuffix = value.split('#')[0].split('?')[0];
	if (!withoutSuffix) return null;
	let pathname = withoutSuffix;
	try {
		pathname = decodeURIComponent(withoutSuffix);
	} catch {
		// Keep the raw value when it is not valid percent-encoding.
	}
	if (!pathname) return null;

	const projectScoped = docPath === '/project' || docPath.startsWith('/project/');
	const root = projectScoped ? '/project' : '';
	const dir = docPath.replace(/[^/]*$/, '');
	const combined = pathname.startsWith('/') ? `${root}${pathname}` : `${dir}${pathname}`;

	const parts: string[] = [];
	for (const segment of combined.split('/')) {
		if (!segment || segment === '.') continue;
		if (segment === '..') {
			if (parts.length === 0) return null;
			parts.pop();
			continue;
		}
		parts.push(segment);
	}
	if (parts.length === 0) return null;
	const resolved = `/${parts.join('/')}`;
	if (projectScoped && resolved !== '/project' && !resolved.startsWith('/project/')) {
		return null;
	}
	return resolved;
}

/** Extracts image sources from raw Markdown so they can be signed up front. */
export function collectMarkdownImageSources(markdown: string): string[] {
	const sources: string[] = [];
	const add = (value: string | undefined) => {
		const src = value?.trim();
		if (src) sources.push(decodeHtmlEntities(src));
	};

	for (const match of markdown.matchAll(
		/<img\b[^>]*\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>"']+))/gi
	)) {
		add(match[1] ?? match[2] ?? match[3]);
	}
	for (const match of markdown.matchAll(/!\[[^\]]*]\(\s*<?([^)\s>]+)>?/g)) {
		add(match[1]);
	}
	for (const match of markdown.matchAll(/^\s*\[[^\]]+\]:\s*<?([^\s>]+)>?/gm)) {
		add(match[1]);
	}
	return sources;
}

export interface WorkspaceMarkdownSources {
	agent: () => string | undefined | null;
	/** Virtual path of the Markdown file that owns the references. */
	docPath: () => string | undefined | null;
	content: () => string;
	conversationId?: () => string | undefined | null;
	/** Skip work until the surrounding preview is actually rendering Markdown. */
	enabled?: () => boolean;
}

/**
 * Resolves and signs local images referenced by a Markdown file. Pass the
 * returned `resolve` callback to `Markdown.svelte`'s `resolveImageSrc` prop.
 */
export function useWorkspaceMarkdownImages(sources: WorkspaceMarkdownSources) {
	const paths = $derived.by(() => {
		if (sources.enabled && !sources.enabled()) return [];
		const docPath = sources.docPath();
		const content = sources.content();
		if (!docPath || !content) return [];
		const resolved = new Set<string>();
		for (const src of collectMarkdownImageSources(content)) {
			const local = resolveMarkdownImagePath(docPath, src);
			if (local) resolved.add(local);
		}
		return [...resolved];
	});

	$effect(() => {
		const agent = sources.agent();
		if (!agent || paths.length === 0) return;
		void ensureSigned(agent, paths, sources.conversationId?.() ?? '');
	});

	function resolve(src: string): string {
		const agent = sources.agent();
		const docPath = sources.docPath();
		if (!agent || !docPath) return src;
		const local = resolveMarkdownImagePath(docPath, src);
		if (!local) return src;
		return filesStore.rawUrl(agent, local, {
			conversationId: sources.conversationId?.() ?? ''
		});
	}

	return { resolve };
}
