package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	myaaw "myaaw"
	agentruntime "myaaw/internal/agent/runtime"
	"myaaw/internal/agentdir"
	"myaaw/internal/auth/chatgpt"
	"myaaw/internal/config"
	"myaaw/internal/obs"
	"myaaw/internal/onboard"
)

var (
	ErrConfigNotFound   = errors.New("agent config not found")
	ErrProviderNotFound = errors.New("provider not found")
	ErrChannelNotFound  = errors.New("channel not found")
	ErrInvalidConfig    = errors.New("Invalid config")
)

type ProviderInput struct {
	Name          string
	Type          string
	BaseURL       string
	APIKey        string
	AuthMode      string
	CredentialID  string
	DefaultModel  string
	ThinkingLevel string
}

type ProviderPatch struct {
	Type          *string
	BaseURL       *string
	APIKey        *string
	AuthMode      *string
	CredentialID  *string
	DefaultModel  *string
	ThinkingLevel *string
}

type ChannelInput struct {
	Active         *bool
	Token          string
	Mode           string
	NgrokActive    *bool
	NgrokAuthToken string
}

type SecretState struct {
	Configured bool   `json:"configured"`
	Masked     string `json:"masked,omitempty"`
}

type ProviderView struct {
	Name          string              `json:"name"`
	Type          string              `json:"type"`
	BaseURL       string              `json:"base_url,omitempty"`
	DefaultModel  string              `json:"default_model,omitempty"`
	APIKey        SecretState         `json:"api_key"`
	AuthMode      string              `json:"auth_mode,omitempty"`
	CredentialID  string              `json:"credential_id,omitempty"`
	ThinkingLevel string              `json:"thinking_level,omitempty"`
	Connection    *ProviderConnection `json:"connection,omitempty"`
}

type ProvidersView struct {
	Default   string         `json:"default_provider"`
	Providers []ProviderView `json:"providers"`
}

type ChannelView struct {
	Name           string      `json:"name"`
	Active         bool        `json:"active"`
	Mode           string      `json:"mode,omitempty"`
	Token          SecretState `json:"token"`
	NgrokActive    bool        `json:"ngrok_active,omitempty"`
	NgrokAuthToken SecretState `json:"ngrok_auth_token,omitempty"`
}

type ChannelsView struct {
	Channels []ChannelView `json:"channels"`
}

type ServiceSecretView struct {
	Provider string      `json:"provider,omitempty"`
	APIKey   SecretState `json:"api_key"`
}

type RuntimeView struct {
	Type               string                     `json:"type"`
	Preset             string                     `json:"preset"`
	Command            string                     `json:"command,omitempty"`
	Args               []string                   `json:"args,omitempty"`
	WorkingDir         string                     `json:"working_dir,omitempty"`
	AdditionalDirs     []string                   `json:"additional_dirs,omitempty"`
	Model              string                     `json:"model,omitempty"`
	ThinkingLevel      string                     `json:"thinking_level,omitempty"`
	SessionMode        string                     `json:"session_mode,omitempty"`
	AuthSource         string                     `json:"auth_source,omitempty"`
	APIKeyEnv          string                     `json:"api_key_env,omitempty"`
	APIKey             SecretState                `json:"api_key"`
	PermissionMode     string                     `json:"permission_mode,omitempty"`
	MCPBridge          bool                       `json:"mcp_bridge"`
	IdleTimeoutSeconds int                        `json:"idle_timeout_seconds"`
	Capabilities       config.RuntimeCapabilities `json:"capabilities"`
}

type ConfigView struct {
	Runtime         RuntimeView                 `json:"runtime"`
	DefaultProvider string                      `json:"default_provider"`
	Providers       []ProviderView              `json:"providers"`
	Channels        []ChannelView               `json:"channels"`
	Bot             config.GlobalBotConfig      `json:"bot"`
	Heartbeat       config.HeartbeatConfig      `json:"heartbeat"`
	Cron            config.CronConfig           `json:"cron"`
	Transcriber     ServiceSecretView           `json:"transcriber"`
	Synthesizer     ServiceSecretView           `json:"synthesizer"`
	Observability   *config.ObservabilityConfig `json:"observability,omitempty"`
	Approvals       *config.ApprovalsConfig     `json:"approvals,omitempty"`
}

// ConfigService reads per-agent configuration with secrets masked.
type ConfigService struct {
	chatGPT    chatGPTSessions
	runtimeMgr *RuntimeManageService
}

func NewConfigService() *ConfigService {
	return &ConfigService{}
}

// SetRuntimeManager attaches the shared RuntimeManageService so option probes
// can reuse saved global API keys without exposing secrets to the client.
func (s *ConfigService) SetRuntimeManager(mgr *RuntimeManageService) {
	s.runtimeMgr = mgr
}

func (s *ConfigService) Providers(agentName string) (ProvidersView, error) {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ProvidersView{}, err
	}
	return ProvidersView{
		Default:   cfg.DefaultProvider,
		Providers: providerViews(cfg),
	}, nil
}

func (s *ConfigService) Channels(agentName string) (ChannelsView, error) {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ChannelsView{}, err
	}
	return ChannelsView{Channels: channelViews(cfg)}, nil
}

func (s *ConfigService) Config(agentName string) (ConfigView, error) {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ConfigView{}, err
	}
	return configView(cfg), nil
}

// RuntimeOptions probes the configured external CLI runtime for an agent and
// returns its live dynamic models, thinking levels, session modes, and Myaaw
// approval routing options.
func (s *ConfigService) RuntimeOptions(ctx context.Context, agentName string, refresh bool) (agentruntime.RuntimeOptions, error) {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return agentruntime.RuntimeOptions{}, err
	}
	rt := config.MergeRuntime(cfg.Runtime)
	workingDir := strings.TrimSpace(rt.WorkingDir)
	if workingDir == "" {
		if home, hErr := agentdir.Home(agentName); hErr == nil && home != "" {
			workingDir = filepath.Join(home, "workspace")
		}
	}
	return agentruntime.DiscoverRuntimeOptionsCached(ctx, agentName, rt, workingDir, refresh), nil
}

// ProbeRuntimeOptions discovers live runtime options for a runtime selection
// that is not saved yet (the New Agent form, where the agent does not exist).
// Nothing is written; the candidate CLI is only probed.
func (s *ConfigService) ProbeRuntimeOptions(ctx context.Context, in OnboardRuntimeInput, refresh bool) (agentruntime.RuntimeOptions, error) {
	rt := config.MergeRuntime(&config.RuntimeConfig{
		Type:           in.Type,
		Preset:         in.Preset,
		Command:        in.Command,
		Args:           in.Args,
		WorkingDir:     in.WorkingDir,
		Model:          in.Model,
		ThinkingLevel:  in.ThinkingLevel,
		SessionMode:    in.SessionMode,
		AuthSource:     in.AuthSource,
		APIKeyEnv:      in.APIKeyEnv,
		APIKey:         in.APIKey,
		PermissionMode: in.PermissionMode,
	})
	if !rt.IsExternal() {
		return agentruntime.DiscoverRuntimeOptions(ctx, rt, ""), nil
	}
	if s.runtimeMgr != nil && rt.AuthSource == config.AuthSourceAPIKey && rt.APIKey == "" && rt.Preset != "" {
		if def, hasDef := s.runtimeMgr.RawDefaults(rt.Preset); hasDef && def.APIKey != "" {
			rt.APIKey = def.APIKey
			if rt.APIKeyEnv == "" && def.APIKeyEnv != "" {
				rt.APIKeyEnv = def.APIKeyEnv
			}
		}
	}
	if strings.TrimSpace(rt.Command) == "" {
		return agentruntime.RuntimeOptions{}, fmt.Errorf("%w: runtime.command is required", ErrInvalidConfig)
	}
	// The agent may not have a workspace yet (or the user typed a `~` path), so
	// expand `~` and fall back to os.TempDir() if the directory does not exist.
	workingDir := strings.TrimSpace(rt.WorkingDir)
	if workingDir == "~" || strings.HasPrefix(workingDir, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if workingDir == "~" {
				workingDir = home
			} else {
				workingDir = filepath.Join(home, workingDir[2:])
			}
		}
	}
	if workingDir != "" {
		if info, err := os.Stat(workingDir); err != nil || !info.IsDir() {
			workingDir = ""
		}
	}
	if workingDir == "" {
		workingDir = os.TempDir()
	}
	key := "probe:" + rt.Preset + ":" + rt.Command + ":" + strings.Join(rt.Args, ",") + ":" + workingDir
	return agentruntime.DiscoverRuntimeOptionsCached(ctx, key, rt, workingDir, refresh), nil
}

// configView builds the read shape of a config with every secret masked.
func configView(cfg *config.Config) ConfigView {
	return ConfigView{
		Runtime:         runtimeView(cfg.Runtime),
		DefaultProvider: cfg.DefaultProvider,
		Providers:       providerViews(cfg),
		Channels:        channelViews(cfg),
		Bot:             cfg.Bot,
		Heartbeat:       cfg.Heartbeat,
		Cron:            cfg.Cron,
		Transcriber: ServiceSecretView{
			Provider: cfg.Transcriber.Provider,
			APIKey:   secretState(cfg.Transcriber.APIKey),
		},
		Synthesizer: ServiceSecretView{
			Provider: cfg.Synthesizer.Provider,
			APIKey:   secretState(cfg.Synthesizer.APIKey),
		},
		Observability: mergedObservability(cfg.Observability),
		Approvals:     mergedApprovals(cfg.Approvals),
	}
}

func runtimeView(raw *config.RuntimeConfig) RuntimeView {
	merged := config.MergeRuntime(raw)
	idle := config.DefaultRuntimeIdleTimeoutSeconds
	if merged.IdleTimeoutSeconds != nil && *merged.IdleTimeoutSeconds > 0 {
		idle = *merged.IdleTimeoutSeconds
	}
	return RuntimeView{
		Type:               merged.Type,
		Preset:             merged.Preset,
		Command:            merged.Command,
		Args:               merged.Args,
		WorkingDir:         merged.WorkingDir,
		AdditionalDirs:     merged.AdditionalDirs,
		Model:              merged.Model,
		ThinkingLevel:      merged.ThinkingLevel,
		SessionMode:        merged.SessionMode,
		AuthSource:         merged.AuthSource,
		APIKeyEnv:          merged.APIKeyEnv,
		APIKey:             secretState(merged.APIKey),
		PermissionMode:     merged.PermissionMode,
		MCPBridge:          merged.MCPBridgeEnabled(),
		IdleTimeoutSeconds: idle,
		Capabilities:       config.CapabilitiesForRuntime(&merged),
	}
}

// mergedApprovals fills unset approval fields with the shipped defaults, which
// are what the agent runs with.
func mergedApprovals(raw *config.ApprovalsConfig) *config.ApprovalsConfig {
	merged := config.MergeApprovals(raw)
	return &merged
}

// mergedObservability fills the fields the agent config leaves unset with the
// shipped defaults, because those are what the agent runs with. Zero values
// are treated as unset, matching config.LoadBaseConfig. Overrides that live in
// the agent's .env are not visible to the control plane and are not reflected.
func mergedObservability(raw *config.ObservabilityConfig) *config.ObservabilityConfig {
	merged := config.DefaultObservability()
	defaultRedact := obs.DefaultRedactPatterns()
	merged.RedactPatterns = &defaultRedact
	if raw == nil {
		return &merged
	}
	if raw.Enabled != nil {
		merged.Enabled = raw.Enabled
	}
	if raw.RetentionDays != nil {
		merged.RetentionDays = raw.RetentionDays
	}
	if raw.MaxContentChars > 0 {
		merged.MaxContentChars = raw.MaxContentChars
	}
	if raw.StoreContent != nil {
		merged.StoreContent = raw.StoreContent
	}
	if raw.RedactPatterns != nil {
		merged.RedactPatterns = raw.RedactPatterns
	}
	if len(raw.ModelPrices) > 0 {
		merged.ModelPrices = raw.ModelPrices
	}
	if len(raw.ToolPrices) > 0 {
		merged.ToolPrices = raw.ToolPrices
	}
	return &merged
}

func loadAgentConfig(agentName string) (*config.Config, error) {
	if err := agentdirValidateAgent(agentName); err != nil {
		return nil, err
	}
	path, err := agentdir.ConfigPath(agentName)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrConfigNotFound
		}
		return nil, err
	}

	var cfg config.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	// Model and tool prices for this agent live next to config.json. The shared
	// tables under ~/.myaaw/config are a separate layer applied by the runtime; the
	// config view keeps only the agent's own inline/override values so saving an
	// unrelated setting cannot copy the whole shared table into the agent folder.
	models, tools, warnings := config.LoadPriceFiles(filepath.Dir(path))
	for _, warning := range warnings {
		log.Printf("Warning: %s", warning)
	}
	if len(models) > 0 || len(tools) > 0 {
		if cfg.Observability == nil {
			cfg.Observability = &config.ObservabilityConfig{}
		}
		if len(models) > 0 {
			merged := make(map[string]config.ModelPriceConfig, len(cfg.Observability.ModelPrices)+len(models))
			for name, price := range cfg.Observability.ModelPrices {
				merged[name] = price
			}
			for name, price := range models {
				merged[name] = price
			}
			cfg.Observability.ModelPrices = merged
		}
		if len(tools) > 0 {
			merged := make(map[string]config.ToolPriceConfig, len(cfg.Observability.ToolPrices)+len(tools))
			for name, price := range cfg.Observability.ToolPrices {
				merged[name] = price
			}
			for name, price := range tools {
				merged[name] = price
			}
			cfg.Observability.ToolPrices = merged
		}
	}
	return &cfg, nil
}

func providerViews(cfg *config.Config) []ProviderView {
	names := make([]string, 0, len(cfg.Providers))
	for name := range cfg.Providers {
		names = append(names, name)
	}
	sort.Strings(names)

	views := make([]ProviderView, 0, len(names))
	for _, name := range names {
		provider := cfg.Providers[name]
		views = append(views, providerView(name, provider))
	}
	return views
}

func channelViews(cfg *config.Config) []ChannelView {
	views := make([]ChannelView, 0, 2)
	if telegram := cfg.Channels.Telegram; telegram != nil {
		views = append(views, ChannelView{
			Name:           "telegram",
			Active:         telegram.Active,
			Mode:           telegram.Mode,
			Token:          secretState(telegram.Token),
			NgrokActive:    telegram.NgrokActive,
			NgrokAuthToken: secretState(telegram.NgrokAuthToken),
		})
	}
	if discord := cfg.Channels.Discord; discord != nil {
		views = append(views, ChannelView{
			Name:   "discord",
			Active: discord.Active,
			Token:  secretState(discord.Token),
		})
	}
	return views
}

func secretState(value string) SecretState {
	if value == "" {
		return SecretState{Configured: false}
	}
	return SecretState{Configured: true, Masked: "********"}
}

func (s *ConfigService) CreateProvider(agentName string, in ProviderInput) (ProviderView, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || strings.TrimSpace(in.Type) == "" {
		return ProviderView{}, ErrInvalidConfig
	}

	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ProviderView{}, err
	}
	if cfg.Providers == nil {
		cfg.Providers = make(map[string]config.ProviderConfig)
	}
	if _, exists := cfg.Providers[name]; exists {
		return ProviderView{}, ErrInvalidConfig
	}

	providerConfig := config.ProviderConfig{
		Type:          strings.TrimSpace(in.Type),
		BaseURL:       strings.TrimSpace(in.BaseURL),
		APIKey:        strings.TrimSpace(in.APIKey),
		AuthMode:      strings.TrimSpace(in.AuthMode),
		CredentialID:  strings.TrimSpace(in.CredentialID),
		DefaultModel:  strings.TrimSpace(in.DefaultModel),
		ThinkingLevel: strings.TrimSpace(in.ThinkingLevel),
	}
	if err := onboard.NormalizeProviderAuth(&providerConfig); err != nil {
		return ProviderView{}, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	cfg.Providers[name] = providerConfig
	if cfg.DefaultProvider == "" {
		cfg.DefaultProvider = name
	}
	if err := saveAgentConfig(agentName, cfg); err != nil {
		return ProviderView{}, err
	}

	return providerView(name, providerConfig), nil
}

func (s *ConfigService) UpdateProvider(agentName, id string, patch ProviderPatch) (ProviderView, error) {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ProviderView{}, err
	}
	providerConfig, exists := cfg.Providers[id]
	if !exists {
		return ProviderView{}, ErrProviderNotFound
	}

	if patch.Type != nil {
		nextType := strings.TrimSpace(*patch.Type)
		if nextType != providerConfig.Type {
			// Authentication material never crosses provider types.
			providerConfig.AuthMode, providerConfig.CredentialID = "", ""
			if strings.EqualFold(nextType, chatgpt.ProviderType) {
				providerConfig.APIKey, providerConfig.BaseURL = "", ""
			}
		}
		providerConfig.Type = nextType
	}
	if patch.BaseURL != nil {
		providerConfig.BaseURL = strings.TrimSpace(*patch.BaseURL)
	}
	if patch.APIKey != nil && *patch.APIKey != "" {
		providerConfig.APIKey = strings.TrimSpace(*patch.APIKey)
	}
	if patch.DefaultModel != nil {
		providerConfig.DefaultModel = strings.TrimSpace(*patch.DefaultModel)
	}
	if patch.ThinkingLevel != nil {
		providerConfig.ThinkingLevel = strings.ToLower(strings.TrimSpace(*patch.ThinkingLevel))
	}
	if patch.AuthMode != nil {
		providerConfig.AuthMode = strings.TrimSpace(*patch.AuthMode)
	}
	if patch.CredentialID != nil {
		providerConfig.CredentialID = strings.TrimSpace(*patch.CredentialID)
	}
	if err := onboard.NormalizeProviderAuth(&providerConfig); err != nil {
		return ProviderView{}, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}

	cfg.Providers[id] = providerConfig
	if err := saveAgentConfig(agentName, cfg); err != nil {
		return ProviderView{}, err
	}

	return providerView(id, providerConfig), nil
}

func (s *ConfigService) DeleteProvider(agentName, id string) error {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return err
	}
	if _, exists := cfg.Providers[id]; !exists {
		return ErrProviderNotFound
	}
	delete(cfg.Providers, id)

	if cfg.DefaultProvider == id {
		names := make([]string, 0, len(cfg.Providers))
		for name := range cfg.Providers {
			names = append(names, name)
		}
		sort.Strings(names)
		cfg.DefaultProvider = ""
		if len(names) > 0 {
			cfg.DefaultProvider = names[0]
		}
	}

	return saveAgentConfig(agentName, cfg)
}

func (s *ConfigService) SetDefaultProvider(agentName, id string) error {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return err
	}
	if _, exists := cfg.Providers[id]; !exists {
		return ErrProviderNotFound
	}
	cfg.DefaultProvider = id
	return saveAgentConfig(agentName, cfg)
}

func (s *ConfigService) UpsertChannel(agentName, channel string, in ChannelInput) (ChannelView, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ChannelView{}, err
	}

	switch channel {
	case "telegram":
		existing := cfg.Channels.Telegram
		if existing == nil {
			existing = &config.ChannelConfig{Active: true}
		}
		if in.Active != nil {
			existing.Active = *in.Active
		}
		if in.Token != "" {
			existing.Token = strings.TrimSpace(in.Token)
		}
		if in.Mode != "" {
			existing.Mode = strings.TrimSpace(in.Mode)
		}
		if in.NgrokActive != nil {
			existing.NgrokActive = *in.NgrokActive
		}
		if in.NgrokAuthToken != "" {
			existing.NgrokAuthToken = strings.TrimSpace(in.NgrokAuthToken)
		}
		cfg.Channels.Telegram = existing
	case "discord":
		existing := cfg.Channels.Discord
		if existing == nil {
			existing = &config.ChannelConfig{Active: true}
		}
		if in.Active != nil {
			existing.Active = *in.Active
		}
		if in.Token != "" {
			existing.Token = strings.TrimSpace(in.Token)
		}
		cfg.Channels.Discord = existing
	default:
		return ChannelView{}, ErrInvalidConfig
	}

	if err := saveAgentConfig(agentName, cfg); err != nil {
		return ChannelView{}, err
	}
	for _, view := range channelViews(cfg) {
		if view.Name == channel {
			return view, nil
		}
	}
	return ChannelView{}, ErrChannelNotFound
}

func (s *ConfigService) DisableChannel(agentName, channel string) error {
	channel = strings.ToLower(strings.TrimSpace(channel))
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return err
	}

	switch channel {
	case "telegram":
		if cfg.Channels.Telegram == nil {
			return ErrChannelNotFound
		}
		cfg.Channels.Telegram.Active = false
	case "discord":
		if cfg.Channels.Discord == nil {
			return ErrChannelNotFound
		}
		cfg.Channels.Discord.Active = false
	default:
		return ErrChannelNotFound
	}

	return saveAgentConfig(agentName, cfg)
}

func saveAgentConfig(agentName string, cfg *config.Config) error {
	path, err := agentdir.ConfigPath(agentName)
	if err != nil {
		return err
	}
	// Price tables live in model_prices.json and tool_prices.json; never write
	// them back into config.json. Inline values from older agents are moved to
	// the files once, so an unrelated patch cannot drop them.
	saved := *cfg
	if cfg.Observability != nil {
		dir := filepath.Dir(path)
		if len(cfg.Observability.ModelPrices) > 0 {
			if _, statErr := os.Stat(filepath.Join(dir, config.ModelPricesFile)); os.IsNotExist(statErr) {
				if err := config.WriteModelPricesFile(dir, cfg.Observability.ModelPrices); err != nil {
					log.Printf("Warning: could not migrate inline model prices: %v", err)
				}
			}
		}
		if len(cfg.Observability.ToolPrices) > 0 {
			if _, statErr := os.Stat(filepath.Join(dir, config.ToolPricesFile)); os.IsNotExist(statErr) {
				if err := config.WriteToolPricesFile(dir, cfg.Observability.ToolPrices); err != nil {
					log.Printf("Warning: could not migrate inline tool prices: %v", err)
				}
			}
		}
		observability := *cfg.Observability
		observability.ModelPrices = nil
		observability.ToolPrices = nil
		saved.Observability = &observability
	}
	data, err := json.MarshalIndent(&saved, "", "    ")
	if err != nil {
		return err
	}
	return config.WriteConfigAtomic(path, append(data, '\n'))
}

func agentConfigDir(agentName string) (string, error) {
	path, err := agentdir.ConfigPath(agentName)
	if err != nil {
		return "", err
	}
	return filepath.Dir(path), nil
}

// resetPriceFiles removes an agent's price overrides so the shared tables under
// ~/.myaaw/config apply again.
func resetPriceFiles(agentName string) error {
	dir, err := agentConfigDir(agentName)
	if err != nil {
		return err
	}
	for _, name := range []string{config.ModelPricesFile, config.ToolPricesFile} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// writeFileAtomic writes data through a temp file in the same directory, so a
// crash mid-write cannot leave a truncated config.json behind.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpPath)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(path)
		if retryErr := os.Rename(tmpPath, path); retryErr != nil {
			os.Remove(tmpPath)
			return retryErr
		}
	}
	return nil
}

// ConfigPatch is a partial update for config.json. Every field is optional:
// absent fields are left untouched, present fields replace the current value.
// Keys are never removed; a field can only be set to a new value (including an
// empty one).
type RuntimePatch struct {
	Type               *string   `json:"type,omitempty"`
	Preset             *string   `json:"preset,omitempty"`
	Command            *string   `json:"command,omitempty"`
	Args               *[]string `json:"args,omitempty"`
	WorkingDir         *string   `json:"working_dir,omitempty"`
	AdditionalDirs     *[]string `json:"additional_dirs,omitempty"`
	Model              *string   `json:"model,omitempty"`
	ThinkingLevel      *string   `json:"thinking_level,omitempty"`
	SessionMode        *string   `json:"session_mode,omitempty"`
	AuthSource         *string   `json:"auth_source,omitempty"`
	APIKeyEnv          *string   `json:"api_key_env,omitempty"`
	APIKey             *string   `json:"api_key,omitempty"`
	PermissionMode     *string   `json:"permission_mode,omitempty"`
	MCPBridge          *bool     `json:"mcp_bridge,omitempty"`
	IdleTimeoutSeconds *int      `json:"idle_timeout_seconds,omitempty"`
}

type ConfigPatch struct {
	Runtime       *RuntimePatch       `json:"runtime,omitempty"`
	Bot           *BotPatch           `json:"bot,omitempty"`
	Heartbeat     *HeartbeatPatch     `json:"heartbeat,omitempty"`
	Cron          *CronPatch          `json:"cron,omitempty"`
	Transcriber   *SecretPatch        `json:"transcriber,omitempty"`
	Synthesizer   *SecretPatch        `json:"synthesizer,omitempty"`
	Observability *ObservabilityPatch `json:"observability,omitempty"`
	Approvals     *ApprovalsPatch     `json:"approvals,omitempty"`
}

// ApprovalsPatch updates the approvals section. Only present fields change;
// absent fields keep their current value. Pointing a list at [] clears it.
type ApprovalsPatch struct {
	Mode           *string   `json:"mode,omitempty"`
	TimeoutSeconds *int      `json:"timeout_seconds,omitempty"`
	Allow          *[]string `json:"allow,omitempty"`
	Deny           *[]string `json:"deny,omitempty"`
	Unattended     *string   `json:"unattended,omitempty"`
	Subagents      *string   `json:"subagents,omitempty"`
}

// ObservabilityPatch updates the observability section. Only present fields
// change; absent fields keep their current value.
type ObservabilityPatch struct {
	Enabled         *bool                              `json:"enabled,omitempty"`
	RetentionDays   *int                               `json:"retention_days,omitempty"`
	MaxContentChars *int                               `json:"max_content_chars,omitempty"`
	StoreContent    *bool                              `json:"store_content,omitempty"`
	RedactPatterns  []string                           `json:"redact_patterns,omitempty"`
	ModelPrices     map[string]config.ModelPriceConfig `json:"model_prices,omitempty"`
	ToolPrices      map[string]config.ToolPriceConfig  `json:"tool_prices,omitempty"`
}

type BotPatch struct {
	Type                 *string           `json:"type,omitempty"`
	OwnerIDs             *[]string         `json:"owner_ids,omitempty"`
	Watermark            *bool             `json:"watermark,omitempty"`
	Stream               *bool             `json:"stream,omitempty"`
	MaxIterations        *int              `json:"max_iterations,omitempty"`
	WarningIterations    *int              `json:"warning_iterations,omitempty"`
	ContextMaxTokens     *int              `json:"context_max_tokens,omitempty"`
	MaxToolOutputBytes   *int              `json:"max_tool_output_bytes,omitempty"`
	RepeatToolCallLimit  *int              `json:"repeat_tool_call_limit,omitempty"`
	ToolTimeoutSeconds   *int              `json:"tool_timeout_seconds,omitempty"`
	RunTimeoutSeconds    *int              `json:"run_timeout_seconds,omitempty"`
	StreamTimeoutSeconds *int              `json:"stream_timeout_seconds,omitempty"`
	RequestRetries       *int              `json:"request_retries,omitempty"`
	QueueWorkers         *int              `json:"queue_workers,omitempty"`
	ComputerUse          *ComputerUsePatch `json:"computer_use,omitempty"`
	BlockedTools         *[]string         `json:"blocked_tools,omitempty"`
}

// ComputerUsePatch updates the desktop automation tool flag.
type ComputerUsePatch struct {
	Enabled *bool `json:"enabled,omitempty"`
}

type HeartbeatPatch struct {
	Active    *bool   `json:"active,omitempty"`
	Channel   *string `json:"channel,omitempty"`
	To        *string `json:"to,omitempty"`
	ThreadID  *string `json:"thread_id,omitempty"`
	SessionID *string `json:"session_id,omitempty"`
	ChatType  *string `json:"chat_type,omitempty"`
	Every     *string `json:"every,omitempty"`
}

type CronPatch struct {
	Active *bool `json:"active,omitempty"`
}

type SecretPatch struct {
	Provider *string `json:"provider,omitempty"`
	APIKey   *string `json:"api_key,omitempty"`
}

// ConfigResetRequest names the sections and bot fields to restore to their
// template defaults. It is used by PATCH /config/reset. A section accepts `true`
// (reset the whole section), a list of field names (reset only those), or false
// to leave it alone; an empty list also means the whole section.
type ConfigResetRequest struct {
	Bot           []string      `json:"bot,omitempty"`
	Heartbeat     *SectionReset `json:"heartbeat,omitempty"`
	Cron          *SectionReset `json:"cron,omitempty"`
	Transcriber   *SectionReset `json:"transcriber,omitempty"`
	Synthesizer   *SectionReset `json:"synthesizer,omitempty"`
	Observability *SectionReset `json:"observability,omitempty"`
	Approvals     *SectionReset `json:"approvals,omitempty"`
}

// SectionReset is a reset selector for a config section. `true` and `[]` reset
// the whole section, a non-empty list resets only the named fields, and false
// or null means "leave this section alone".
type SectionReset []string

func (s *SectionReset) UnmarshalJSON(data []byte) error {
	switch strings.TrimSpace(string(data)) {
	case "true":
		*s = []string{}
		return nil
	case "false", "null":
		*s = nil
		return nil
	}

	var fields []string
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		fields = []string{}
	}
	*s = fields
	return nil
}

// requestedFields reports whether a section reset was requested, and which
// fields it names. An empty list means the whole section.
func requestedFields(section *SectionReset) ([]string, bool) {
	if section == nil || *section == nil {
		return nil, false
	}
	return *section, true
}

// Patch applies a partial update and returns the resulting config view.
func (s *ConfigService) Patch(agentName string, patch ConfigPatch) (ConfigView, error) {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ConfigView{}, err
	}
	if err := applyConfigPatch(cfg, patch); err != nil {
		return ConfigView{}, err
	}
	if err := saveAgentConfig(agentName, cfg); err != nil {
		return ConfigView{}, err
	}
	if patch.Observability != nil {
		dir, err := agentConfigDir(agentName)
		if err != nil {
			return ConfigView{}, err
		}
		if patch.Observability.ModelPrices != nil {
			overrides := modelPriceOverrides(cfg.Observability.ModelPrices)
			path := filepath.Join(dir, config.ModelPricesFile)
			if len(overrides) == 0 {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					return ConfigView{}, err
				}
			} else if err := config.WriteModelPricesFile(dir, overrides); err != nil {
				return ConfigView{}, err
			}
		}
		if patch.Observability.ToolPrices != nil {
			overrides := toolPriceOverrides(cfg.Observability.ToolPrices)
			path := filepath.Join(dir, config.ToolPricesFile)
			if len(overrides) == 0 {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					return ConfigView{}, err
				}
			} else if err := config.WriteToolPricesFile(dir, overrides); err != nil {
				return ConfigView{}, err
			}
		}
	}
	return configView(cfg), nil
}

// modelPriceOverrides keeps only entries that differ from the shared table, so
// editing one price in the dashboard does not duplicate the whole catalog into
// an agent folder.
func modelPriceOverrides(effective map[string]config.ModelPriceConfig) map[string]config.ModelPriceConfig {
	global, _, _ := config.LoadGlobalPriceFiles()
	overrides := make(map[string]config.ModelPriceConfig)
	for name, price := range effective {
		if base, ok := global[name]; ok && reflect.DeepEqual(price, base) {
			continue
		}
		overrides[name] = price
	}
	return overrides
}

func toolPriceOverrides(effective map[string]config.ToolPriceConfig) map[string]config.ToolPriceConfig {
	_, global, _ := config.LoadGlobalPriceFiles()
	overrides := make(map[string]config.ToolPriceConfig)
	for name, price := range effective {
		if base, ok := global[name]; ok && reflect.DeepEqual(price, base) {
			continue
		}
		overrides[name] = price
	}
	return overrides
}

// ResetFields restores only the requested sections and bot fields.
func (s *ConfigService) ResetFields(agentName string, req ConfigResetRequest) (ConfigView, error) {
	cfg, err := loadAgentConfig(agentName)
	if err != nil {
		return ConfigView{}, err
	}
	tmpl, err := templateConfig()
	if err != nil {
		return ConfigView{}, err
	}

	if req.Bot != nil {
		resetBotFields(cfg, tmpl, req.Bot)
	}
	if fields, ok := requestedFields(req.Heartbeat); ok {
		resetHeartbeatFields(cfg, tmpl, fields)
	}
	if fields, ok := requestedFields(req.Cron); ok {
		resetCronFields(cfg, tmpl, fields)
	}
	if fields, ok := requestedFields(req.Transcriber); ok {
		resetTranscriberFields(cfg, tmpl, fields)
	}
	if fields, ok := requestedFields(req.Synthesizer); ok {
		resetSynthesizerFields(cfg, tmpl, fields)
	}
	if fields, ok := requestedFields(req.Observability); ok {
		resetObservabilityFields(cfg, tmpl, fields)
		if err := resetPriceFields(agentName, fields); err != nil {
			return ConfigView{}, err
		}
	}
	if fields, ok := requestedFields(req.Approvals); ok {
		resetApprovalsFields(cfg, tmpl, fields)
	}

	if err := saveAgentConfig(agentName, cfg); err != nil {
		return ConfigView{}, err
	}
	return configView(cfg), nil
}

// ResetConfig restores the whole config.json to the embedded template.
func (s *ConfigService) ResetConfig(agentName string) (ConfigView, error) {
	tmpl, err := templateConfig()
	if err != nil {
		return ConfigView{}, err
	}
	if err := saveAgentConfig(agentName, tmpl); err != nil {
		return ConfigView{}, err
	}
	if err := resetPriceFiles(agentName); err != nil {
		return ConfigView{}, err
	}
	return configView(tmpl), nil
}

func applyConfigPatch(cfg *config.Config, patch ConfigPatch) error {
	if patch.Bot != nil {
		if err := applyBotPatch(&cfg.Bot, *patch.Bot); err != nil {
			return err
		}
	}
	if patch.Runtime != nil {
		if err := applyRuntimePatch(&cfg.Runtime, *patch.Runtime, &cfg.Bot); err != nil {
			return err
		}
	} else if cfg.Runtime != nil && patch.Bot != nil {
		if err := config.ValidateRuntime(cfg.Runtime, &cfg.Bot); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
	}
	if patch.Heartbeat != nil {
		if err := applyHeartbeatPatch(&cfg.Heartbeat, *patch.Heartbeat); err != nil {
			return err
		}
	}
	if patch.Cron != nil && patch.Cron.Active != nil {
		cfg.Cron.Active = *patch.Cron.Active
	}
	if patch.Transcriber != nil {
		applySecretPatch(&cfg.Transcriber.Provider, &cfg.Transcriber.APIKey, *patch.Transcriber)
	}
	if patch.Synthesizer != nil {
		applySecretPatch(&cfg.Synthesizer.Provider, &cfg.Synthesizer.APIKey, *patch.Synthesizer)
	}
	if patch.Observability != nil {
		if err := applyObservabilityPatch(&cfg.Observability, *patch.Observability); err != nil {
			return err
		}
	}
	if patch.Approvals != nil {
		if err := applyApprovalsPatch(&cfg.Approvals, *patch.Approvals); err != nil {
			return err
		}
	}
	return nil
}

func applyRuntimePatch(target **config.RuntimeConfig, patch RuntimePatch, bot *config.GlobalBotConfig) error {
	next := config.MergeRuntime(*target)
	if patch.Preset != nil {
		preset := strings.TrimSpace(*patch.Preset)
		next.Preset = preset
		if p, ok := config.LookupRuntimePreset(preset); ok {
			next.Type = p.Type
			next.Command = p.DefaultCommand
			next.Args = append([]string(nil), p.DefaultArgs...)
			if p.DefaultAPIKeyEnv != "" {
				next.APIKeyEnv = p.DefaultAPIKeyEnv
			}
			if p.DefaultAuth != "" {
				next.AuthSource = p.DefaultAuth
			}
		}
	}
	if patch.Type != nil {
		next.Type = *patch.Type
	}
	if patch.Command != nil {
		next.Command = *patch.Command
	}
	if patch.Args != nil {
		next.Args = append([]string(nil), (*patch.Args)...)
	}
	if patch.WorkingDir != nil {
		next.WorkingDir = *patch.WorkingDir
	}
	if patch.AdditionalDirs != nil {
		next.AdditionalDirs = append([]string(nil), (*patch.AdditionalDirs)...)
	}
	if patch.Model != nil {
		next.Model = *patch.Model
	}
	if patch.ThinkingLevel != nil {
		next.ThinkingLevel = *patch.ThinkingLevel
	}
	if patch.SessionMode != nil {
		next.SessionMode = *patch.SessionMode
	}
	if patch.AuthSource != nil {
		next.AuthSource = *patch.AuthSource
	}
	if patch.APIKeyEnv != nil {
		next.APIKeyEnv = *patch.APIKeyEnv
	}
	if patch.APIKey != nil {
		next.APIKey = *patch.APIKey
	}
	if patch.PermissionMode != nil {
		next.PermissionMode = *patch.PermissionMode
	}
	if patch.MCPBridge != nil {
		v := *patch.MCPBridge
		next.MCPBridge = &v
	}
	if patch.IdleTimeoutSeconds != nil {
		v := *patch.IdleTimeoutSeconds
		next.IdleTimeoutSeconds = &v
	}
	next = config.MergeRuntime(&next)
	if err := config.ValidateRuntime(&next, bot); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	if !next.IsExternal() {
		*target = nil
	} else {
		*target = &next
	}
	return nil
}

func applyApprovalsPatch(target **config.ApprovalsConfig, patch ApprovalsPatch) error {
	next := config.DefaultApprovals()
	if *target != nil {
		next = *(*target)
	}
	if patch.Mode != nil {
		next.Mode = *patch.Mode
	}
	if patch.TimeoutSeconds != nil {
		next.TimeoutSeconds = patch.TimeoutSeconds
	}
	if patch.Allow != nil {
		next.Allow = append([]string{}, (*patch.Allow)...)
	}
	if patch.Deny != nil {
		next.Deny = append([]string{}, (*patch.Deny)...)
	}
	if patch.Unattended != nil {
		next.Unattended = *patch.Unattended
	}
	if patch.Subagents != nil {
		next.Subagents = *patch.Subagents
	}
	next = config.NormalizeApprovals(next)
	if err := config.ValidateApprovals(&next); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	*target = &next
	return nil
}

func applyObservabilityPatch(obs **config.ObservabilityConfig, patch ObservabilityPatch) error {
	if *obs == nil {
		*obs = &config.ObservabilityConfig{}
	}
	current := *obs

	if patch.Enabled != nil {
		current.Enabled = cpBoolPtr(*patch.Enabled)
	}
	if patch.RetentionDays != nil {
		if *patch.RetentionDays < 0 {
			return ErrInvalidConfig
		}
		current.RetentionDays = cpIntPtr(*patch.RetentionDays)
	}
	if patch.MaxContentChars != nil {
		if *patch.MaxContentChars < 0 {
			return ErrInvalidConfig
		}
		current.MaxContentChars = *patch.MaxContentChars
	}
	if patch.StoreContent != nil {
		current.StoreContent = cpBoolPtr(*patch.StoreContent)
	}
	if patch.RedactPatterns != nil {
		for _, pattern := range patch.RedactPatterns {
			if _, err := regexp.Compile(pattern); err != nil {
				return ErrInvalidConfig
			}
		}
		patterns := append([]string{}, patch.RedactPatterns...)
		current.RedactPatterns = &patterns
	}
	if patch.ModelPrices != nil {
		for model, price := range patch.ModelPrices {
			if strings.TrimSpace(model) == "" || price.Input < 0 || price.CacheHitRate() < 0 || price.Output < 0 {
				return ErrInvalidConfig
			}
		}
		current.ModelPrices = patch.ModelPrices
	}
	if patch.ToolPrices != nil {
		for name, price := range patch.ToolPrices {
			if strings.TrimSpace(name) == "" || price.PerCall < 0 {
				return ErrInvalidConfig
			}
		}
		current.ToolPrices = patch.ToolPrices
	}
	return nil
}

func applyBotPatch(bot *config.GlobalBotConfig, patch BotPatch) error {
	if patch.Type != nil {
		t := strings.ToLower(strings.TrimSpace(*patch.Type))
		if t != "private" && t != "public" {
			return ErrInvalidConfig
		}
		bot.Type = t
	}
	if patch.OwnerIDs != nil {
		bot.OwnerIDs = append([]string{}, (*patch.OwnerIDs)...)
	}
	if patch.Watermark != nil {
		bot.Watermark = *patch.Watermark
	}
	if patch.Stream != nil {
		bot.Stream = cpBoolPtr(*patch.Stream)
	}
	if patch.MaxIterations != nil {
		if *patch.MaxIterations < 1 {
			return ErrInvalidConfig
		}
		bot.MaxIterations = cpIntPtr(*patch.MaxIterations)
	}
	if patch.WarningIterations != nil {
		bot.WarningIterations = cpIntPtr(*patch.WarningIterations)
	}
	if patch.ContextMaxTokens != nil {
		bot.ContextMaxTokens = cpIntPtr(*patch.ContextMaxTokens)
	}
	if patch.MaxToolOutputBytes != nil {
		bot.MaxToolOutputBytes = cpIntPtr(*patch.MaxToolOutputBytes)
	}
	if patch.RepeatToolCallLimit != nil {
		bot.RepeatToolCallLimit = cpIntPtr(*patch.RepeatToolCallLimit)
	}
	if patch.ToolTimeoutSeconds != nil {
		bot.ToolTimeoutSeconds = cpIntPtr(*patch.ToolTimeoutSeconds)
	}
	if patch.RunTimeoutSeconds != nil {
		bot.RunTimeoutSeconds = cpIntPtr(*patch.RunTimeoutSeconds)
	}
	if patch.StreamTimeoutSeconds != nil {
		bot.StreamTimeoutSeconds = cpIntPtr(*patch.StreamTimeoutSeconds)
	}
	if patch.RequestRetries != nil {
		bot.RequestRetries = cpIntPtr(*patch.RequestRetries)
	}
	if patch.QueueWorkers != nil {
		if *patch.QueueWorkers < 1 || *patch.QueueWorkers > config.MaxQueueWorkers {
			return ErrInvalidConfig
		}
		bot.QueueWorkers = cpIntPtr(*patch.QueueWorkers)
	}
	if patch.BlockedTools != nil {
		bot.BlockedTools = append([]string{}, (*patch.BlockedTools)...)
	}
	if patch.ComputerUse != nil && patch.ComputerUse.Enabled != nil {
		if bot.ComputerUse == nil {
			bot.ComputerUse = &config.ComputerUseConfig{}
		}
		bot.ComputerUse.Enabled = *patch.ComputerUse.Enabled
	}
	if bot.MaxIterations != nil && bot.WarningIterations != nil && *bot.WarningIterations >= *bot.MaxIterations {
		return fmt.Errorf("%w: warning_iterations must be lower than max_iterations", ErrInvalidConfig)
	}
	return nil
}

func applyHeartbeatPatch(hb *config.HeartbeatConfig, patch HeartbeatPatch) error {
	if patch.Active != nil {
		hb.Active = *patch.Active
	}
	if patch.Channel != nil {
		channel := strings.ToLower(strings.TrimSpace(*patch.Channel))
		if channel != "" && channel != "telegram" && channel != "discord" {
			return ErrInvalidConfig
		}
		hb.Channel = channel
	}
	if patch.To != nil {
		hb.To = strings.TrimSpace(*patch.To)
	}
	if patch.ThreadID != nil {
		threadID := strings.TrimSpace(*patch.ThreadID)
		if err := onboard.ValidateThreadID(threadID); err != nil {
			return ErrInvalidConfig
		}
		hb.ThreadID = threadID
	}
	if patch.SessionID != nil {
		hb.SessionID = strings.TrimSpace(*patch.SessionID)
	}
	if patch.ChatType != nil {
		chatType := strings.ToLower(strings.TrimSpace(*patch.ChatType))
		if err := onboard.ValidateHeartbeatChatType(chatType); err != nil {
			return ErrInvalidConfig
		}
		hb.ChatType = chatType
	}
	if patch.Every != nil {
		every := strings.TrimSpace(*patch.Every)
		if d, err := time.ParseDuration(every); err != nil || d <= 0 {
			return ErrInvalidConfig
		}
		hb.Every = every
	}
	// A field that cannot apply to the saved channel is dropped instead of
	// lingering in config.json and misleading the next run.
	switch hb.Channel {
	case "telegram":
		hb.ChatType = ""
	case "discord":
		hb.ThreadID = ""
	default:
		hb.ThreadID = ""
		hb.ChatType = ""
	}
	return nil
}

func applySecretPatch(provider, apiKey *string, patch SecretPatch) {
	if patch.Provider != nil {
		*provider = strings.TrimSpace(*patch.Provider)
	}
	if patch.APIKey != nil {
		*apiKey = strings.TrimSpace(*patch.APIKey)
	}
}

// resetBotFields copies the named bot fields from the template. An empty list
// resets the whole bot section.
func resetBotFields(cfg, tmpl *config.Config, fields []string) {
	if len(fields) == 0 {
		cfg.Bot = tmpl.Bot
		return
	}
	for _, field := range fields {
		switch field {
		case "type":
			cfg.Bot.Type = tmpl.Bot.Type
		case "owner_ids":
			cfg.Bot.OwnerIDs = append([]string{}, tmpl.Bot.OwnerIDs...)
		case "watermark":
			cfg.Bot.Watermark = tmpl.Bot.Watermark
		case "stream":
			cfg.Bot.Stream = tmpl.Bot.Stream
		case "max_iterations":
			cfg.Bot.MaxIterations = tmpl.Bot.MaxIterations
		case "warning_iterations":
			cfg.Bot.WarningIterations = tmpl.Bot.WarningIterations
		case "context_max_tokens":
			cfg.Bot.ContextMaxTokens = tmpl.Bot.ContextMaxTokens
		case "max_tool_output_bytes":
			cfg.Bot.MaxToolOutputBytes = tmpl.Bot.MaxToolOutputBytes
		case "repeat_tool_call_limit":
			cfg.Bot.RepeatToolCallLimit = tmpl.Bot.RepeatToolCallLimit
		case "tool_timeout_seconds":
			cfg.Bot.ToolTimeoutSeconds = tmpl.Bot.ToolTimeoutSeconds
		case "run_timeout_seconds":
			cfg.Bot.RunTimeoutSeconds = tmpl.Bot.RunTimeoutSeconds
		case "stream_timeout_seconds":
			cfg.Bot.StreamTimeoutSeconds = tmpl.Bot.StreamTimeoutSeconds
		case "request_retries":
			cfg.Bot.RequestRetries = tmpl.Bot.RequestRetries
		case "queue_workers":
			cfg.Bot.QueueWorkers = tmpl.Bot.QueueWorkers
		case "blocked_tools":
			cfg.Bot.BlockedTools = append([]string{}, tmpl.Bot.BlockedTools...)
		case "computer_use":
			cfg.Bot.ComputerUse = tmpl.Bot.ComputerUse
		}
	}
}

func resetHeartbeatFields(cfg, tmpl *config.Config, fields []string) {
	if len(fields) == 0 {
		cfg.Heartbeat = tmpl.Heartbeat
		return
	}
	for _, field := range fields {
		switch field {
		case "active":
			cfg.Heartbeat.Active = tmpl.Heartbeat.Active
		case "every":
			cfg.Heartbeat.Every = tmpl.Heartbeat.Every
		case "to":
			cfg.Heartbeat.To = tmpl.Heartbeat.To
		case "thread_id":
			cfg.Heartbeat.ThreadID = tmpl.Heartbeat.ThreadID
		case "session_id":
			cfg.Heartbeat.SessionID = tmpl.Heartbeat.SessionID
		case "chat_type":
			cfg.Heartbeat.ChatType = tmpl.Heartbeat.ChatType
		case "channel":
			cfg.Heartbeat.Channel = tmpl.Heartbeat.Channel
		}
	}
}

func resetCronFields(cfg, tmpl *config.Config, fields []string) {
	if len(fields) == 0 {
		cfg.Cron = tmpl.Cron
		return
	}
	for _, field := range fields {
		if field == "active" {
			cfg.Cron.Active = tmpl.Cron.Active
		}
	}
}

func resetTranscriberFields(cfg, tmpl *config.Config, fields []string) {
	if len(fields) == 0 {
		cfg.Transcriber = tmpl.Transcriber
		return
	}
	for _, field := range fields {
		switch field {
		case "provider":
			cfg.Transcriber.Provider = tmpl.Transcriber.Provider
		case "api_key":
			cfg.Transcriber.APIKey = tmpl.Transcriber.APIKey
		}
	}
}

func resetSynthesizerFields(cfg, tmpl *config.Config, fields []string) {
	if len(fields) == 0 {
		cfg.Synthesizer = tmpl.Synthesizer
		return
	}
	for _, field := range fields {
		switch field {
		case "provider":
			cfg.Synthesizer.Provider = tmpl.Synthesizer.Provider
		case "api_key":
			cfg.Synthesizer.APIKey = tmpl.Synthesizer.APIKey
		}
	}
}

func resetObservabilityFields(cfg, tmpl *config.Config, fields []string) {
	if len(fields) == 0 {
		cfg.Observability = tmpl.Observability
		return
	}
	if cfg.Observability == nil || tmpl.Observability == nil {
		return
	}
	for _, field := range fields {
		switch field {
		case "enabled":
			cfg.Observability.Enabled = tmpl.Observability.Enabled
		case "retention_days":
			cfg.Observability.RetentionDays = tmpl.Observability.RetentionDays
		case "max_content_chars":
			cfg.Observability.MaxContentChars = tmpl.Observability.MaxContentChars
		case "store_content":
			cfg.Observability.StoreContent = tmpl.Observability.StoreContent
		case "redact_patterns":
			if tmpl.Observability.RedactPatterns == nil {
				cfg.Observability.RedactPatterns = nil
				continue
			}
			patterns := append([]string{}, (*tmpl.Observability.RedactPatterns)...)
			cfg.Observability.RedactPatterns = &patterns
		case "model_prices":
			cfg.Observability.ModelPrices = tmpl.Observability.ModelPrices
		case "tool_prices":
			cfg.Observability.ToolPrices = tmpl.Observability.ToolPrices
		}
	}
}

func resetApprovalsFields(cfg, tmpl *config.Config, fields []string) {
	if len(fields) == 0 {
		cfg.Approvals = tmpl.Approvals
		return
	}
	if cfg.Approvals == nil || tmpl.Approvals == nil {
		return
	}
	for _, field := range fields {
		switch field {
		case "mode":
			cfg.Approvals.Mode = tmpl.Approvals.Mode
		case "timeout_seconds":
			cfg.Approvals.TimeoutSeconds = tmpl.Approvals.TimeoutSeconds
		case "allow":
			cfg.Approvals.Allow = append([]string{}, tmpl.Approvals.Allow...)
		case "deny":
			cfg.Approvals.Deny = append([]string{}, tmpl.Approvals.Deny...)
		case "unattended":
			cfg.Approvals.Unattended = tmpl.Approvals.Unattended
		case "subagents":
			cfg.Approvals.Subagents = tmpl.Approvals.Subagents
		}
	}
}

// resetPriceFields removes the per-agent override file named by the reset. A
// field-level reset falls back to the global table, not to a copied template.
func resetPriceFields(agentName string, fields []string) error {
	if len(fields) == 0 {
		return resetPriceFiles(agentName)
	}
	dir, err := agentConfigDir(agentName)
	if err != nil {
		return err
	}
	remove := func(name string) error {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if sectionsContain(fields, "model_prices") {
		if err := remove(config.ModelPricesFile); err != nil {
			return err
		}
	}
	if sectionsContain(fields, "tool_prices") {
		if err := remove(config.ToolPricesFile); err != nil {
			return err
		}
	}
	return nil
}

func sectionsContain(fields []string, name string) bool {
	for _, field := range fields {
		if field == name {
			return true
		}
	}
	return false
}

// templateConfig reads the embedded config template, which doubles as the
// single source of truth for default values.
func templateConfig() (*config.Config, error) {
	data, err := myaaw.DefaultMyaawDir.ReadFile(".myaaw/config/config.json")
	if err != nil {
		return nil, err
	}
	var cfg config.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func cpBoolPtr(v bool) *bool { return &v }
func cpIntPtr(v int) *int    { return &v }
