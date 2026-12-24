import type { Attachment, FileChange } from './chat';
import type { ExtraMessage } from './extra';

export interface ContentPart {
	type: string;
	text?: string;
	image_url?: { url?: string };
}

export interface ToolCall {
	id?: string;
	type?: string;
	function?: {
		name?: string;
		arguments?: string | Record<string, unknown>;
	};
}

export interface Message {
	role: string;
	content: string | ContentPart[];
	images?: string[];
	tool_calls?: ToolCall[];
	tool_call_id?: string;
	is_error?: boolean;
	/** Terminal warning marker persisted on assistant messages (e.g. run_timeout). */
	notice?: string;
	/** Transcript trim applied before the request that produced this assistant turn. */
	compaction?: {
		tokens_before?: number;
		tokens_after?: number;
		dropped_messages?: number;
	};
	/** Provider retry attempts for the request that produced this assistant turn. */
	retries?: number[];
	name?: string;
	/** Sender metadata for group/topic messages (display only). */
	sender_id?: string;
	sender_name?: string;
	sender_username?: string;
	thought?: string;
	action?: string;
	action_input?: string;
	/** Stable transcript-entry id, used to address uploaded files. */
	id?: string;
	uploads?: Upload[];
	/** UTC timestamp of the stored message, serialised by the agent. */
	created_at?: string;
	/** How long the turn took, set on the final assistant message. */
	duration_ms?: number;
	/** Files delivered with this answer, so a reopened chat renders them again. */
	attachments?: Attachment[];
	/** Structured rich display / interactive blocks emitted by extra_messages. */
	extra_messages?: ExtraMessage[];
	/** Project files this turn created, edited, or removed. */
	file_changes?: FileChange[];
	/** Snapshot trees the change summary was computed from, for revert. */
	file_changes_before_tree?: string;
	file_changes_after_tree?: string;
}

/** A file a user attached to a message; persisted on the agent. */
export interface Upload {
	name: string;
	path: string;
	mime_type?: string;
	size?: number;
}

export interface ConversationSummary {
	id: string;
	user_id: number;
	title: string;
	/** Chat target the session belongs to, e.g. a Telegram topic. Empty for CLI/API/DM. */
	scope?: string;
	/** Display name of the chat target (group/server name). */
	chat_name?: string;
	/** Display name of the forum topic, when the target has one. */
	topic_name?: string;
	/** The chat has named topics; its chat-level scope is the default topic. */
	is_forum?: boolean;
	/** Platform that owns the session: telegram, discord, api, or cli. */
	channel?: string;
	active: boolean;
	message_count: number;
	created_at: string;
	updated_at: string;
	/** Newest turn this user acknowledged; null when never opened. Shared by every device. */
	read_at?: string | null;
	pinned?: boolean;
	pinned_at?: string | null;
	folder_id?: string | null;
	working_dir?: string;
	working_dir_exists?: boolean;
	has_git?: boolean;
}

/** One user-created group of conversations. */
export interface ChatFolder {
	id: string;
	name: string;
	count: number;
	created_at: string;
	updated_at: string;
}

export interface ChatFolderList {
	folders: ChatFolder[] | null;
}

/** What a folder deletion removed, so the UI can leave a deleted transcript. */
export interface ChatFolderDelete {
	ok: boolean;
	deleted_chats: number;
	deleted_ids: string[] | null;
}

export interface ConversationPage {
	conversations: ConversationSummary[];
	total: number;
	limit: number;
	offset: number;
	has_more: boolean;
}

/** Aggregated project working directory across an agent's conversations. */
export interface ConversationProject {
	working_dir: string;
	name: string;
	conversation_count: number;
	latest_conversation_id: string;
	latest_title: string;
	last_active_at: string;
	exists: boolean;
	has_git: boolean;
	git_branch?: string;
}

export interface ConversationProjectsResponse {
	projects: ConversationProject[];
	total: number;
	limit: number;
	offset: number;
	has_more: boolean;
}

/** One calendar day in the activity histogram. */
export interface ActivityDay {
	date: string;
	count: number;
}

/** Per-day count of conversations created by the signed-in user. */
export interface ConversationActivity {
	from: number;
	to: number;
	total: number;
	days: ActivityDay[];
}

/** One of the user's questions, located in the whole stored transcript. */
export interface ConversationTurn {
	index: number;
	text: string;
}

/** One file that appears in a conversation, from either side. */
export interface ConversationAttachment {
	/** Virtual path the dashboard fetches through `/fs/raw`. */
	path: string;
	file_name: string;
	mime_type?: string;
	/** Rendering kind: image, video, audio, pdf, file, or project. */
	kind: string;
	/** For a project: static, react, svelte, next, vite, or source. */
	project_type?: string;
	size?: number;
	origin: 'agent' | 'user';
	/** Transcript entry that carried the file, used by "Show in chat". */
	message_id?: string;
	message_index: number;
	created_at?: string;
}

/** One page of a conversation's attachments, oldest first. */
export interface ConversationAttachmentPage {
	items: ConversationAttachment[];
	/** Every file after deduplication and kind filtering. */
	total: number;
	offset: number;
	has_more: boolean;
}

export interface ConversationDetail {
	id: string;
	user_id: number;
	title: string;
	/** Chat target the session belongs to, e.g. a Telegram topic. Empty for CLI/API/DM. */
	scope?: string;
	chat_name?: string;
	topic_name?: string;
	is_forum?: boolean;
	/** Platform that owns the session: telegram, discord, api, or cli. */
	channel?: string;
	active: boolean;
	created_at: string;
	updated_at: string;
	working_dir?: string;
	working_dir_exists?: boolean;
	has_git?: boolean;
	git_branch?: string;
	messages: Message[];
	total_messages: number;
	limit: number;
	offset: number;
	has_more: boolean;
	/** Every question of the conversation, not only the returned messages. */
	turns: ConversationTurn[];
}

/** One project's preview state, as reported by /project/status. */
export interface ProjectStatus {
	path: string;
	type: string;
	state: 'idle' | 'building' | 'ready' | 'failed';
	entry?: string;
	url?: string;
	expires_at?: number;
	logs?: string;
	error?: string;
	file_count?: number;
	size?: number;
	download_only?: boolean;
}
