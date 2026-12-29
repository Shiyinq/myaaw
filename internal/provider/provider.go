package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"myaaw/internal/auth/chatgpt"
	"myaaw/internal/config"
	"strings"
	"time"
)

// modelListTimeout bounds model discovery. The onboarding wizard and the
// dashboard call it interactively, so a slow or unreachable provider must fail
// fast instead of waiting for the chat timeout.
const modelListTimeout = 15 * time.Second

// StopReason describes why an assistant turn ended.
type StopReason string

const (
	StopNormal        StopReason = "normal"
	StopMaxIterations StopReason = "max_iterations"
	StopLength        StopReason = "length"
	StopError         StopReason = "error"
	StopAborted       StopReason = "aborted"
)

// Persisted presentation markers on terminal assistant messages. Channels use
// them to render an explicit notice row instead of treating the message as an
// ordinary answer; providers ignore them.
const (
	NoticeRunTimeout      = "run_timeout"
	NoticeStreamTimeout   = "stream_timeout"
	NoticeRunAborted      = "run_aborted"
	NoticeMaxIterations   = "max_iterations"
	NoticeOutputTruncated = "output_truncated"
	NoticeProviderError   = "provider_error"
)

type Message struct {
	Role    string      `json:"role" bson:"role"`
	Name    string      `json:"name,omitempty" bson:"name,omitempty"`
	Content interface{} `json:"content,omitempty" bson:"content,omitempty"`
	Images  []string    `json:"images,omitempty" bson:"images,omitempty"`
	// ID is the stable transcript-entry id, used to address the files a user
	// uploaded with that message.
	ID string `json:"id,omitempty" bson:"id,omitempty"`
	// Sender metadata for messages that arrive from a shared chat (a group or a
	// forum topic). These fields are display-only and are not sent to providers;
	// the model learns who is speaking from the <userinfo> block at the top of
	// the message content instead.
	SenderID       string     `json:"sender_id,omitempty" bson:"sender_id,omitempty"`
	SenderName     string     `json:"sender_name,omitempty" bson:"sender_name,omitempty"`
	SenderUsername string     `json:"sender_username,omitempty" bson:"sender_username,omitempty"`
	Uploads        []Upload   `json:"uploads,omitempty" bson:"uploads,omitempty"`
	ToolCalls      []ToolCall `json:"tool_calls,omitempty" bson:"tool_calls,omitempty"`
	ToolCallID     string     `json:"tool_call_id,omitempty" bson:"tool_call_id,omitempty"`
	// ProviderMetadata holds opaque continuation state, not displayable reasoning.
	// Preserve it when persisting or copying assistant turns. Other providers
	// deliberately do not serialize this field onto their wire requests.
	ProviderMetadata map[string]json.RawMessage `json:"provider_metadata,omitempty" bson:"provider_metadata,omitempty"`
	// ReAct Trace Fields (UI metadata; not sent to providers)
	Thought     string `json:"thought,omitempty" bson:"thought,omitempty"`
	Action      string `json:"action,omitempty" bson:"action,omitempty"`
	ActionInput string `json:"action_input,omitempty" bson:"action_input,omitempty"`
	Observation string `json:"observation,omitempty" bson:"observation,omitempty"`
	// Attachments are files delivered with this turn. They are presentation
	// metadata persisted with the transcript so a reopened chat renders the same
	// previews. Providers never receive them: every adapter maps fields onto its
	// own wire type.
	Attachments []MessageAttachment `json:"attachments,omitempty" bson:"attachments,omitempty"`
	// ExtraMessages are rich display/interactive blocks emitted by the
	// extra_messages tool. Like Attachments, they are presentation metadata
	// persisted with the transcript and never sent raw to LLM providers.
	ExtraMessages []ExtraMessage `json:"extra_messages,omitempty" bson:"extra_messages,omitempty"`
	// FileChanges summarises the files the turn created, edited, or removed.
	// Like Attachments it is presentation metadata: persisted so a reopened
	// chat renders the same change card, and never sent to providers.
	FileChanges []FileChange `json:"file_changes,omitempty" bson:"file_changes,omitempty"`
	// FileChangesBeforeTree and FileChangesAfterTree are the worktree snapshot
	// trees the summary was computed from. They let the dashboard revert the
	// turn's edits without overwriting later changes.
	FileChangesBeforeTree string `json:"file_changes_before_tree,omitempty" bson:"file_changes_before_tree,omitempty"`
	FileChangesAfterTree  string `json:"file_changes_after_tree,omitempty" bson:"file_changes_after_tree,omitempty"`
	// Trace stores all ReAct steps as JSON array for final response
	Trace []ReactStep `json:"trace,omitempty" bson:"trace,omitempty"`
	// Token Usage
	Usage Usage `json:"usage,omitempty" bson:"usage,omitempty"`
	// Transcript metadata (agent loop v2)
	IsError      bool   `json:"is_error,omitempty" bson:"is_error,omitempty"`
	ErrorMessage string `json:"error_message,omitempty" bson:"error_message,omitempty"`
	// Notice marks a terminal message that should render as an explicit warning
	// rather than a normal answer. It is presentation metadata, persisted with
	// the transcript and never sent to providers.
	Notice string `json:"notice,omitempty" bson:"notice,omitempty"`
	// Compaction records the transcript trim that happened before the request
	// that produced this assistant message, so the timeline can rebuild the
	// compaction row after a reload.
	Compaction *ContextCompaction `json:"compaction,omitempty" bson:"compaction,omitempty"`
	// Retries lists provider retry attempts for the request that produced this
	// assistant message, so retry rows survive a reload.
	Retries    []int      `json:"retries,omitempty" bson:"retries,omitempty"`
	DurationMs int64      `json:"duration_ms,omitempty" bson:"duration_ms,omitempty"`
	StopReason StopReason `json:"stop_reason,omitempty" bson:"stop_reason,omitempty"`
	Version    int        `json:"v,omitempty" bson:"v,omitempty"`
	// CreatedAt is when the message entered the transcript, stored in UTC. A nil
	// timestamp means the message predates per-message times.
	CreatedAt *time.Time `json:"created_at,omitempty" bson:"created_at,omitempty"`
}

// ContextCompaction describes one transcript trim applied before a request.
type ContextCompaction struct {
	TokensBefore    int `json:"tokens_before"`
	TokensAfter     int `json:"tokens_after"`
	DroppedMessages int `json:"dropped_messages,omitempty"`
}

// FileChange is one file an agent turn created, edited, or removed. It is
// presentation metadata: persisted with the transcript so a reopened chat
// renders the same change summary, and never sent to a provider.
type FileChange struct {
	// Path is repository-relative, matching the Git diff API used to review it.
	Path      string `json:"path" bson:"path"`
	Additions int    `json:"additions,omitempty" bson:"additions,omitempty"`
	Deletions int    `json:"deletions,omitempty" bson:"deletions,omitempty"`
	// Kind is added, modified, deleted, or renamed.
	Kind string `json:"kind,omitempty" bson:"kind,omitempty"`
}

// MessageAttachment is a file delivered with an assistant turn. It is
// presentation metadata: persisted with the transcript so a reopened chat
// renders the same previews, and never sent to a provider.
type MessageAttachment struct {
	FileName    string `json:"file_name"`
	MimeType    string `json:"mime_type,omitempty"`
	Path        string `json:"path,omitempty"`
	Kind        string `json:"kind,omitempty"`
	ProjectType string `json:"project_type,omitempty"`
	Size        int64  `json:"size,omitempty"`
}

type UsageDetail struct {
	Modality   string `json:"modality,omitempty" bson:"modality,omitempty"`
	TokenCount int    `json:"token_count,omitempty" bson:"token_count,omitempty"`
}

// ModelUsage associates one external protocol usage report with the model
// that served it. An empty Model means the report cannot be attributed.
type ModelUsage struct {
	Model string
	Usage Usage
	// AmbiguousTokens means the runtime did not specify how its counts overlap.
	AmbiguousTokens bool
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens,omitempty" bson:"prompt_tokens,omitempty"`
	CompletionTokens int `json:"completion_tokens,omitempty" bson:"completion_tokens,omitempty"`
	TotalTokens      int `json:"total_tokens,omitempty" bson:"total_tokens,omitempty"`
	ThoughtsTokens   int `json:"thoughts_tokens,omitempty" bson:"thoughts_tokens,omitempty"`
	// CachedInputTokens is the share of PromptTokens served from the provider
	// prompt cache. Providers that do not report it leave it at zero.
	CachedInputTokens int           `json:"cached_input_tokens,omitempty" bson:"cached_input_tokens,omitempty"`
	Details           []UsageDetail `json:"details,omitempty" bson:"details,omitempty"`
}

// ReactStep represents a single step in the ReAct loop
type ReactStep struct {
	Thought          string `json:"thought,omitempty" bson:"thought,omitempty"`
	Action           string `json:"action,omitempty" bson:"action,omitempty"`
	ActionInput      string `json:"action_input,omitempty" bson:"action_input,omitempty"`
	Observation      string `json:"observation,omitempty" bson:"observation,omitempty"`
	ThoughtSignature string `json:"thought_signature,omitempty" bson:"thought_signature,omitempty"`
	StepGroup        int    `json:"step_group,omitempty" bson:"step_group,omitempty"`
}

type ToolCall struct {
	Index    *int         `json:"index,omitempty"`
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type,omitempty"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name             string      `json:"name"`
	Arguments        interface{} `json:"arguments"`
	ThoughtSignature string      `json:"thought_signature,omitempty"`
}

type ContentItem struct {
	Type     string     `json:"type"`
	Text     string     `json:"text,omitempty"`
	ImageURL *ImageInfo `json:"image_url,omitempty"`
}

type ImageInfo struct {
	URL string `json:"url,omitempty"`
}

// Upload is one file a user attached to a message. It is persisted to disk;
// the provider only ever sees its path, never the raw bytes.
type Upload struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	MimeType string `json:"mime_type,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

type LLMProvider interface {
	ProviderName() string
	Chat(modelName string, messages []Message, tools []map[string]interface{}) (Message, error)
	// ChatStream is the legacy streaming API. New code should prefer
	// ChatStreamEvents, which exposes deltas and an explicit stop reason.
	ChatStream(modelName string, messages []Message, callback func(Message) error, tools []map[string]interface{}) error
	ChatStreamEvents(ctx context.Context, modelName string, messages []Message, tools []map[string]interface{}, onEvent func(StreamEvent) error) error
	Models() ([]string, error)
	DefaultModel(modelName string) string
}

type Transcriber interface {
	Transcribe(audioFile []byte) (string, error)
}

type Synthesizer interface {
	Synthesize(ctx context.Context, text string) ([]byte, string, error)
}

type factoryLLM func(baseURL string, apiKey string, defaultModel string) LLMProvider
type factoryTranscriber func(apiKey string, defaultModel string) Transcriber
type factorySynthesizer func(apiKey string, defaultModel string) (Synthesizer, error)

var LLMproviderFactories = map[string]factoryLLM{
	"ollama": NewOllamaProvider,
	"openai": NewOpenAIProvider,
	"gemini": NewGeminiProvider,
	"groq":   NewGroqProvider,
}

var defaultLLMModels = map[string]string{
	"ollama": "qwen2.5:1.5b-instruct",
	"openai": "gpt-4o",
	"gemini": "models/gemini-3-flash-preview",
	"groq":   "llama-3.2-1b-preview",
}

// DefaultModel returns the built-in model used when a provider config omits
// default_model.
func DefaultModel(providerName string) string {
	return defaultLLMModels[providerName]
}

// IsKnownLLMProvider includes credential-backed providers without API-key factories.
func IsKnownLLMProvider(providerName string) bool {
	if providerName == chatgpt.ProviderType {
		return true
	}
	_, ok := LLMproviderFactories[providerName]
	return ok
}

// ModelsFor fetches the model list for a provider using an explicit base URL.
// Unlike CreateLLMProvider it never touches the process-wide
// config.LLMProviderBaseURL, so concurrent callers (CLI wizard, control-plane
// API) cannot race on that global.
func ModelsFor(providerType, baseURL, apiKey string) ([]string, error) {
	providerType = strings.ToLower(strings.TrimSpace(providerType))
	if providerType == chatgpt.ProviderType {
		return nil, errors.New("ChatGPT Subscription requires a signed-in credential; use ModelsForConfig with auth_mode oauth and credential_id")
	}
	factory, exists := LLMproviderFactories[providerType]
	if !exists {
		return nil, fmt.Errorf("unknown llm provider %q", providerType)
	}

	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL(providerType)
	}
	if baseURL == "" {
		return nil, fmt.Errorf("no base URL configured for provider %q", providerType)
	}

	return factory(baseURL, strings.TrimSpace(apiKey), defaultLLMModels[providerType]).Models()
}

// DefaultBaseURL returns the public endpoint used when a provider config omits
// base_url. Providers build request URLs by appending their own path, so the
// value must not include a trailing slash.
func DefaultBaseURL(providerName string) string {
	switch providerName {
	case "openai", chatgpt.ProviderType:
		return "https://api.openai.com"
	case "gemini":
		return "https://generativelanguage.googleapis.com"
	case "groq":
		return "https://api.groq.com/openai"
	case "ollama":
		return "http://localhost:11434"
	default:
		return ""
	}
}

var TranscriberFactories = map[string]factoryTranscriber{
	"groq":   NewGroqTranscriber,
	"gemini": NewGeminiTranscriber,
}

var defaultTranscriberModels = map[string]string{
	"groq":   "whisper-large-v3-turbo",
	"gemini": "models/gemini-2.5-flash",
}

var SynthesizerFactories = map[string]factorySynthesizer{
	"gemini": NewGeminiSynthesizer,
}

var defaultSynthesizerModels = map[string]string{
	"gemini": "gemini-2.5-flash-preview-tts",
}

// CreateLLMProviderFromConfig uses explicit credentials without changing globals.
func CreateLLMProviderFromConfig(cfg config.ProviderConfig) (LLMProvider, error) {
	cfg.Type = strings.ToLower(strings.TrimSpace(cfg.Type))
	if cfg.Type == chatgpt.ProviderType {
		return NewChatGPTProvider(cfg)
	}
	if strings.EqualFold(strings.TrimSpace(cfg.AuthMode), "oauth") {
		return nil, errors.New("OAuth credentials require provider type openai_chatgpt (ChatGPT Subscription)")
	}
	factory, exists := LLMproviderFactories[cfg.Type]
	if !exists {
		return nil, errors.New("unknown llm provider")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL(cfg.Type)
	}
	model := cfg.DefaultModel
	if model == "" {
		model = DefaultModel(cfg.Type)
	}
	return factory(baseURL, cfg.APIKey, model), nil
}

// ModelsForConfig supports account-specific OAuth discovery as well as API keys.
func ModelsForConfig(cfg config.ProviderConfig) ([]string, error) {
	if strings.ToLower(strings.TrimSpace(cfg.Type)) != chatgpt.ProviderType &&
		!strings.EqualFold(strings.TrimSpace(cfg.AuthMode), "oauth") {
		return ModelsFor(cfg.Type, cfg.BaseURL, cfg.APIKey)
	}
	p, err := CreateLLMProviderFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	return p.Models()
}

func CreateLLMProvider(providerName string, apiKey string) (LLMProvider, error) {
	if providerName == chatgpt.ProviderType {
		return CreateLLMProviderFromConfig(config.ProviderConfig{
			Type: providerName, BaseURL: config.LLMProviderBaseURL, APIKey: apiKey,
			DefaultModel: config.LLMDefaultModel, AuthMode: config.LLMProviderAuthMode,
			CredentialID: config.LLMProviderCredentialID,
		})
	}
	factory, exists := LLMproviderFactories[providerName]
	if !exists {
		return nil, errors.New("unknown llm provider")
	}
	defaultModel := config.LLMDefaultModel
	if defaultModel == "" {
		defaultModel = defaultLLMModels[providerName]
	}

	return factory(config.LLMProviderBaseURL, apiKey, defaultModel), nil
}

func CreateTranscriber(providerName string, apiKey string) (Transcriber, error) {
	factory, exists := TranscriberFactories[providerName]
	if !exists {
		return nil, errors.New("unknown transcriber provider")
	}
	defaultModel := defaultTranscriberModels[providerName]

	return factory(apiKey, defaultModel), nil
}

func CreateSynthesizer(providerName string, apiKey string) (Synthesizer, error) {
	factory, exists := SynthesizerFactories[providerName]
	if !exists {
		return nil, errors.New("unknown synthesizer provider")
	}
	defaultModel := defaultSynthesizerModels[providerName]
	return factory(apiKey, defaultModel)
}

func argsToString(i interface{}) string {
	if str, ok := i.(string); ok {
		return str
	}

	jsonData, err := json.Marshal(i)
	if err != nil {
		return fmt.Sprintf("%v", i)
	}

	return string(jsonData)
}
