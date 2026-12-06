import type { AgentConfig, RuntimeCapabilities, SecretState } from './config';
import type { ChatRunInfo } from './chat';
import type { ConversationSummary } from './conversations';

export interface AgentInfo {
	name: string;
	default: boolean;
	running: boolean;
	port?: number;
	base_url?: string;
	/** RFC3339 UTC instant the agent was created (used for sorting). */
	created_at?: string;
	/** Bloub palette key; absent from an older control plane, read it with `colorOf()`. */
	agent_color?: string;
	runtime_type?: string;
	runtime_preset?: string;
}

export interface DetectedRuntime {
	id: string;
	label: string;
	description: string;
	type: string;
	default_command?: string;
	default_args?: string[];
	default_api_key_env?: string;
	default_auth?: string;
	capabilities: RuntimeCapabilities;
	tos_notice?: string;
	installed: boolean;
	binary_path?: string;
	version?: string;
}

export interface RuntimesResponse {
	runtimes: DetectedRuntime[];
}

export interface RuntimeInstallMethod {
	id: string;
	label: string;
	command_preview: string;
	source_url: string;
	available: boolean;
	missing_tool?: string;
	recommended: boolean;
	manual_download?: boolean;
}

export type RuntimeAuthStatus =
	| 'authenticated'
	| 'free_tier'
	| 'unauthenticated'
	| 'api_key_configured'
	| 'unknown'
	| 'not_applicable';

export interface RuntimeAuthInfo {
	status: RuntimeAuthStatus;
	detail?: string;
	supports_login: boolean;
	supports_logout: boolean;
	supports_headless: boolean;
	login_command?: string;
	logout_command?: string;
}

export interface RuntimeDefaultsView {
	preset: string;
	command?: string;
	args?: string[];
	model?: string;
	thinking_level?: string;
	session_mode?: string;
	auth_source?: string;
	api_key_env?: string;
	api_key: SecretState;
	permission_mode?: string;
	mcp_bridge: boolean;
	updated_at?: string;
}

export interface RuntimeDefaultsInput {
	command?: string;
	args?: string[];
	model?: string;
	thinking_level?: string;
	session_mode?: string;
	auth_source?: string;
	api_key_env?: string;
	api_key?: string;
	clear_api_key?: boolean;
	permission_mode?: string;
	mcp_bridge?: boolean;
	apply_to_agents?: string[];
}

export interface ManagedRuntimeView extends DetectedRuntime {
	docs_url?: string;
	install_methods: RuntimeInstallMethod[];
	update_method?: RuntimeInstallMethod;
	auth: RuntimeAuthInfo;
	defaults: RuntimeDefaultsView;
	used_by_agents: string[];
}

export interface ManagedRuntimesResponse {
	management_enabled: boolean;
	runtimes: ManagedRuntimeView[];
}

export interface RuntimeAuthSessionInfo {
	id: string;
	preset: string;
	mode: string;
	command_preview: string;
	cols: number;
	rows: number;
}

export interface RuntimeOptionItem {
	value: string;
	label: string;
	description?: string;
	group?: string;
	context_window?: number;
	thinking?: boolean;
	vision?: boolean;
	thinking_levels?: string[];
}

export interface RuntimeOptionGroup {
	config_id?: string;
	current?: string;
	options: RuntimeOptionItem[];
	allow_custom?: boolean;
}

export interface RuntimeOptions {
	runtime_type: string;
	runtime_preset: string;
	models: RuntimeOptionGroup;
	thinking: RuntimeOptionGroup;
	session_modes: RuntimeOptionGroup;
	approval_modes: RuntimeOptionGroup;
	warning?: string;
}

export interface AntigravityUsageBucket {
	id: string;
	name: string;
	description?: string;
	window: 'weekly' | '5h' | string;
	remaining_fraction: number;
	reset_time?: string;
	disabled?: boolean;
}

export interface AntigravityUsageGroup {
	name: string;
	description?: string;
	buckets: AntigravityUsageBucket[];
}

export interface AntigravityUsage {
	available: boolean;
	description?: string;
	groups: AntigravityUsageGroup[];
	fetched_at?: string;
	cached?: boolean;
	error?: string;
}

export interface CodexUsageWindow {
	id: string;
	name: string;
	window: 'weekly' | '5h' | string;
	window_duration_mins?: number;
	used_percent: number;
	remaining_fraction: number;
	reset_time?: string;
}

export interface CodexUsageCredits {
	has_credits: boolean;
	unlimited: boolean;
	balance?: string;
}

export interface CodexUsage {
	available: boolean;
	plan_type?: string;
	windows: CodexUsageWindow[];
	credits?: CodexUsageCredits | null;
	fetched_at?: string;
	cached?: boolean;
	error?: string;
}

export interface OnboardRuntime {
	type?: string;
	preset?: string;
	command?: string;
	args?: string[];
	working_dir?: string;
	additional_dirs?: string[];
	model?: string;
	thinking_level?: string;
	session_mode?: string;
	auth_source?: string;
	api_key_env?: string;
	api_key?: string;
	permission_mode?: string;
	mcp_bridge?: boolean;
	idle_timeout_seconds?: number;
}

export interface AgentsResponse {
	agents: AgentInfo[];
}

export interface BotSidebarSummary {
	agent: string;
	latest_conversation_id?: string;
	latest_title?: string;
	latest_preview?: string;
	latest_updated_at?: string;
	latest_read_at?: string | null;
	recent_conversations?: ConversationSummary[];
	active_runs?: ChatRunInfo[];
}

export interface BotsSummaryResponse {
	bots: BotSidebarSummary[];
}

export interface OnboardProvider {
	type: string;
	auth_mode?: 'oauth';
	credential_id?: string;
	name?: string;
	base_url?: string;
	api_key?: string;
	model?: string;
}

export interface OnboardChannels {
	telegram_token?: string;
	telegram_mode?: string;
	telegram_webhook_url?: string;
	discord_token?: string;
	disable_telegram?: boolean;
	disable_discord?: boolean;
}

export interface OnboardHeartbeat {
	active?: boolean;
	channel?: string;
	to?: string;
	every?: string;
}

export interface OnboardBot {
	type?: string;
	owner_ids?: string[];
}

export interface OnboardRequest {
	runtime?: OnboardRuntime;
	provider?: OnboardProvider;
	skills?: string[];
	disable_tools?: string[];
	channels?: OnboardChannels;
	heartbeat?: OnboardHeartbeat;
	bot?: OnboardBot;
	/** Palette key stored in the registry; omitted keeps the current colour. */
	agent_color?: string;
}

export interface OnboardResponse {
	created: boolean;
	config: AgentConfig;
	warnings: string[] | null;
}

/** One built-in skill or tool the onboarding wizard can install or enable. */
export interface CapabilityEntry {
	name: string;
	description?: string;
}

/**
 * One provider preset the wizard offers, with the endpoint and model it
 * prefills. Presets can share a wire `type`: DeepSeek speaks the OpenAI
 * protocol and is stored as `type: openai` with its own endpoint.
 */
export interface ProviderOption {
	id: string;
	type: string;
	label: string;
	default_base_url?: string;
	default_model?: string;
}

/** Global onboarding catalog: a not-yet-created agent has no skills or tools. */
export interface CapabilitiesView {
	providers: ProviderOption[];
	skills: CapabilityEntry[];
	tools: CapabilityEntry[];
}
