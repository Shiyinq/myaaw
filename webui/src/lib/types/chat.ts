export interface Usage {
	prompt_tokens: number;
	completion_tokens: number;
	total_tokens: number;
}

/**
 * How full the model's context window is for the newest request. `tokens` is the
 * exact input count the provider reported; the breakdown rows are the
 * pre-request estimate and are shown with a ~.
 */
export interface ContextUsage {
	tokens: number;
	window: number;
	system_tokens: number;
	tool_tokens: number;
	message_tokens: number;
}

export interface Attachment {
	file_name: string;
	mime_type?: string;
	/** Virtual path the WebUI fetches through `/fs/raw`. */
	path?: string;
	/** Rendering kind: image, video, audio, pdf, file, or project. */
	kind?: string;
	/** For a project: static, react, svelte, next, vite, or source. */
	project_type?: string;
	/** Byte length of the referenced file, when known. */
	size?: number;
}

/** One project file an agent turn created, edited, or removed. */
export interface FileChange {
	/** Repository-relative path. */
	path: string;
	additions?: number;
	deletions?: number;
	/** added, modified, deleted, or renamed. */
	kind?: string;
}

import type { FilePreviewKind } from '$lib/utils/filePreview';
import type { ExtraMessage } from './extra';

/** One image, video, audio, or document opened in the full-screen lightbox. */
export interface LightboxImage {
	src: string;
	name: string;
	/** URL used by the download button; falls back to `src` (data URLs work). */
	downloadSrc?: string;
	/** Preview kind; defaults to `'image'` for legacy image-only callers. */
	kind?: FilePreviewKind;
	/** highlight.js language id for `'code'` items. */
	language?: string;
	/** Short human-readable type badge, e.g. "PDF", "Markdown", "MP4". */
	label?: string;
	/** Agent name + virtual path for on-demand text reads and URL signing. */
	agent?: string;
	path?: string;
	/** Resolved full host filesystem path (used when copying the path). */
	hostPath?: string;
	/** Byte length for metadata display and text-preview size guard. */
	size?: number;
	/** Optional compact metadata shown next to the title (e.g. source label). */
	meta?: string;
}

/** Where a quoted excerpt came from, so the model and the reader can tell. */
export type AskQuoteSource = 'answer' | 'thinking' | 'tool' | 'file';

/** One excerpt of an agent reply or workspace file the user attached to their next message. */
export interface AskQuote {
	id: string;
	text: string;
	source: AskQuoteSource;
	/** Tool name for `tool` excerpts, or `file:<path>:<lines>` for file excerpts. */
	label?: string;
	/** Row id of the source element, so the card can jump back to it. */
	sourceId?: string;
	/** Character offsets inside that row, so only the quoted text is marked. */
	startOffset?: number;
	endOffset?: number;
	/** Optional project-relative file path when quoted from an open file or diff viewer. */
	filePath?: string;
	/** Optional 1-based start line number for file quotes. */
	startLine?: number;
	/** Optional 1-based end line number for file quotes. */
	endLine?: number;
}

export interface ChatRequest {
	text: string;
	/** Lets the client stop this run with `POST /chat/stop`. */
	request_id?: string;
	conversation_id?: string;
	working_dir?: string;
	images?: string[];
	files?: ChatFile[];
	/** Rewinds the transcript: 0 regenerates the last turn, N edits an earlier one. */
	rewind_user_offset?: number;
}

/** An uploaded document, sent base64 and persisted on the agent. */
export interface ChatFile {
	name: string;
	mime_type?: string;
	data_base64: string;
}

export interface TimelineItem {
	kind: string;
	text?: string;
	id?: string;
	name?: string;
	arguments?: string;
	result?: string;
	is_error?: boolean;
	attempt?: number;
	tokens_before?: number;
	tokens_after?: number;
	dropped_messages?: number;
	subagent?: string;
	args?: string;
	notice?: string;
}

export interface ApprovalPrompt {
	approval_id: string;
	tool_name: string;
	action?: string;
	args_summary?: string;
	/** Full raw argument JSON, when the source carries it (the chat stream does). */
	args?: string;
	subagent?: string;
}

export type ApprovalDecision = 'allow_once' | 'allow_session' | 'allow_always' | 'deny';

export interface ChatResponse {
	text: string;
	conversation_id?: string;
	run_id?: string;
	timeline?: TimelineItem[];
	usage?: Usage;
	attachments?: Attachment[];
	extra_messages?: ExtraMessage[];
	file_changes?: FileChange[];
	status?: 'approval_required' | string;
	approval?: ApprovalPrompt;
}

/** An in-flight (or recently finished) run a client can attach to. */
export interface ChatRunInfo {
	request_id: string;
	conversation_id?: string;
	scope?: string;
	streaming: boolean;
	started_at: string;
	finished_at?: string;
}

export type ChatStreamEvent =
	| 'run'
	| 'thought'
	| 'chunk'
	| 'conversation'
	| 'tool'
	| 'tool_result'
	| 'retry'
	| 'notice'
	| 'approval_required'
	| 'approval_resolved'
	| 'compaction'
	| 'context'
	| 'extra_messages'
	| 'done'
	| 'error';
