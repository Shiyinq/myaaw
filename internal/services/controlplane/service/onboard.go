package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"myaaw/internal/agentdir"
	"myaaw/internal/auth/chatgpt"
	"myaaw/internal/config"
	"myaaw/internal/onboard"
	"myaaw/internal/provider"
)

// OnboardProviderInput configures the LLM provider in one step.
type OnboardProviderInput struct {
	Name          string `json:"name,omitempty" example:"deepseek"`
	Type          string `json:"type" example:"openai"`
	BaseURL       string `json:"base_url,omitempty" example:"https://api.deepseek.com"`
	APIKey        string `json:"api_key,omitempty"`
	AuthMode      string `json:"auth_mode,omitempty"`
	CredentialID  string `json:"credential_id,omitempty"`
	DefaultModel  string `json:"model,omitempty" example:"deepseek-chat"`
	ThinkingLevel string `json:"thinking_level,omitempty"`
}

// OnboardChannelsInput configures Telegram and/or Discord.
type OnboardChannelsInput struct {
	TelegramToken      string `json:"telegram_token,omitempty"`
	TelegramMode       string `json:"telegram_mode,omitempty" example:"polling"`
	TelegramWebhookURL string `json:"telegram_webhook_url,omitempty"`
	DiscordToken       string `json:"discord_token,omitempty"`
	DisableTelegram    bool   `json:"disable_telegram,omitempty"`
	DisableDiscord     bool   `json:"disable_discord,omitempty"`
}

// OnboardHeartbeatInput configures the periodic self-check.
type OnboardHeartbeatInput struct {
	Active    bool   `json:"active"`
	Channel   string `json:"channel,omitempty" example:"telegram"`
	To        string `json:"to,omitempty" example:"123456789"`
	ThreadID  string `json:"thread_id,omitempty" example:"77"`
	SessionID string `json:"session_id,omitempty" example:"0f4e8b3a-1111-4222-8333-944455556666"`
	ChatType  string `json:"chat_type,omitempty" example:"dm"`
	Every     string `json:"every,omitempty" example:"30m"`
}

// OnboardBotInput configures access and owner IDs.
type OnboardBotInput struct {
	Type     string   `json:"type,omitempty" example:"private"`
	OwnerIDs []string `json:"owner_ids,omitempty"`
}

// OnboardRuntimeInput selects the execution engine (native myaaw or an external
// CLI agent such as antigravity, claude_code, omp, pi, codex, or custom_acp).
type OnboardRuntimeInput struct {
	Type               string   `json:"type,omitempty" example:"acp"`
	Preset             string   `json:"preset,omitempty" example:"antigravity"`
	Command            string   `json:"command,omitempty" example:"agy"`
	Args               []string `json:"args,omitempty"`
	WorkingDir         string   `json:"working_dir,omitempty"`
	AdditionalDirs     []string `json:"additional_dirs,omitempty"`
	Model              string   `json:"model,omitempty"`
	ThinkingLevel      string   `json:"thinking_level,omitempty"`
	SessionMode        string   `json:"session_mode,omitempty"`
	AuthSource         string   `json:"auth_source,omitempty" example:"cli_login"`
	APIKeyEnv          string   `json:"api_key_env,omitempty"`
	APIKey             string   `json:"api_key,omitempty"`
	PermissionMode     string   `json:"permission_mode,omitempty" example:"bridge"`
	MCPBridge          *bool    `json:"mcp_bridge,omitempty"`
	IdleTimeoutSeconds *int     `json:"idle_timeout_seconds,omitempty"`
}

// OnboardRequest is the one-shot create/reconfigure payload. Omitting a section
// keeps its current value; on a new agent the omitted parts fall back to the
// template defaults.
type OnboardRequest struct {
	Runtime  *OnboardRuntimeInput  `json:"runtime,omitempty"`
	Provider *OnboardProviderInput `json:"provider,omitempty"`
	// CloneProviderFrom copies ONLY a single configured native LLM provider entry
	// from the named source agent server-side (never copying channels, heartbeat,
	// cron, bot.owner_ids, approvals, tools, skills, or .env). Optional Provider
	// fields (name, model, thinking_level) override the cloned entry.
	CloneProviderFrom string                 `json:"clone_provider_from,omitempty"`
	CloneProviderName string                 `json:"clone_provider_name,omitempty"`
	Skills            []string               `json:"skills,omitempty"`
	DisableTools      *[]string              `json:"disable_tools,omitempty"`
	Channels          *OnboardChannelsInput  `json:"channels,omitempty"`
	Heartbeat         *OnboardHeartbeatInput `json:"heartbeat,omitempty"`
	Bot               *OnboardBotInput       `json:"bot,omitempty"`
	// AgentColor is the palette key the dashboard draws this agent with. Omitted
	// keeps whatever the registry already holds, so a reconfigure never resets
	// a colour the user picked earlier.
	AgentColor *string `json:"agent_color,omitempty"`
}

// OnboardResult reports what was written.
type OnboardResult struct {
	Created  bool       `json:"created"`
	Config   ConfigView `json:"config"`
	Warnings []string   `json:"warnings,omitempty"`
}

// Onboard creates an agent when the name is free and reconfigures it otherwise,
// using the same core as `myaaw onboard` / `agent create`.
func (s *AgentService) Onboard(name string, req OnboardRequest) (OnboardResult, error) {
	if err := agentdir.ValidateName(name); err != nil {
		return OnboardResult{}, fmt.Errorf("%w: %v", ErrInvalidAgentName, err)
	}
	existed := agentdir.AgentInitialized(name)

	// The palette key is validated before anything is created: a bad one must not
	// leave a half-made agent behind while the call reports a failure.
	iconColor := ""
	if req.AgentColor != nil {
		iconColor = strings.TrimSpace(*req.AgentColor)
		if !agentdir.ValidAgentColor(iconColor) {
			return OnboardResult{}, fmt.Errorf("%w: agent_color %q is not in the palette", ErrInvalidConfig, iconColor)
		}
	}

	input, providerThinkingLevel, err := buildOnboardInput(name, req, s.runtimeMgr)
	if err != nil {
		return OnboardResult{}, err
	}

	// setActive is false: the API always targets an explicit agent and must not
	// change the control-plane process's active agent.
	a2aWarning, err := onboard.Initialize(name, false)
	if err != nil {
		return OnboardResult{}, err
	}
	appliedCfg, warnings, err := onboard.Apply(name, input, 0)
	if err != nil {
		return OnboardResult{}, err
	}
	if providerThinkingLevel != "" && input.ProviderName != "" && appliedCfg != nil {
		if pc, ok := appliedCfg.Providers[input.ProviderName]; ok && pc.ThinkingLevel != providerThinkingLevel {
			pc.ThinkingLevel = providerThinkingLevel
			appliedCfg.Providers[input.ProviderName] = pc
			if err := saveAgentConfig(name, appliedCfg); err != nil {
				return OnboardResult{}, err
			}
		}
	}
	// The registry entry exists only after Initialize, and the colour is written
	// last: a failed apply must not leave a colour saved for a config that was
	// never written.
	if iconColor != "" {
		if err := agentdir.SetAgentColor(name, iconColor); err != nil {
			return OnboardResult{}, err
		}
	}
	if a2aWarning != nil {
		warnings = append(warnings, "A2A contacts were not updated: "+a2aWarning.Error())
	}

	view, err := NewConfigService().Config(name)
	if err != nil {
		return OnboardResult{}, err
	}
	return OnboardResult{Created: !existed, Config: view, Warnings: warnings}, nil
}

func buildOnboardInput(name string, req OnboardRequest, runtimeMgr *RuntimeManageService) (onboard.Input, string, error) {
	var (
		in                    onboard.Input
		providerThinkingLevel string
	)
	existing := readConfigIfExists(name)

	if req.Runtime != nil {
		rt := config.RuntimeConfig{
			Type:               req.Runtime.Type,
			Preset:             req.Runtime.Preset,
			Command:            req.Runtime.Command,
			Args:               req.Runtime.Args,
			WorkingDir:         req.Runtime.WorkingDir,
			AdditionalDirs:     req.Runtime.AdditionalDirs,
			Model:              req.Runtime.Model,
			ThinkingLevel:      req.Runtime.ThinkingLevel,
			SessionMode:        req.Runtime.SessionMode,
			AuthSource:         req.Runtime.AuthSource,
			APIKeyEnv:          req.Runtime.APIKeyEnv,
			APIKey:             req.Runtime.APIKey,
			PermissionMode:     req.Runtime.PermissionMode,
			MCPBridge:          req.Runtime.MCPBridge,
			IdleTimeoutSeconds: req.Runtime.IdleTimeoutSeconds,
		}
		if existing != nil && existing.Runtime != nil && rt.APIKey == "" {
			rt.APIKey = existing.Runtime.APIKey
		}
		// Seed omitted fields on a new external agent (and fallback API key) from
		// Global Runtime Defaults saved in Settings.
		presetKey := strings.TrimSpace(rt.Preset)
		if presetKey == "" {
			presetKey = strings.TrimSpace(rt.Type)
		}
		if runtimeMgr != nil && presetKey != "" && presetKey != config.RuntimeTypeMyaaw {
			if def, hasDef := runtimeMgr.RawDefaults(presetKey); hasDef {
				if strings.TrimSpace(rt.Command) == "" && def.Command != "" {
					rt.Command = def.Command
				}
				if len(rt.Args) == 0 && len(def.Args) > 0 {
					rt.Args = append([]string(nil), def.Args...)
				}
				if existing == nil {
					if rt.Model == "" && def.Model != "" {
						rt.Model = def.Model
					}
					if rt.ThinkingLevel == "" && def.ThinkingLevel != "" {
						rt.ThinkingLevel = def.ThinkingLevel
					}
					if rt.SessionMode == "" && def.SessionMode != "" {
						rt.SessionMode = def.SessionMode
					}
					if rt.AuthSource == "" && def.AuthSource != "" {
						rt.AuthSource = def.AuthSource
					}
					if rt.APIKeyEnv == "" && def.APIKeyEnv != "" {
						rt.APIKeyEnv = def.APIKeyEnv
					}
					if rt.PermissionMode == "" && def.PermissionMode != "" {
						rt.PermissionMode = def.PermissionMode
					}
					if rt.MCPBridge == nil {
						mcpVal := def.MCPBridge
						rt.MCPBridge = &mcpVal
					}
				}
				effectiveAuth := strings.TrimSpace(rt.AuthSource)
				if effectiveAuth == "" {
					effectiveAuth = def.AuthSource
				}
				if effectiveAuth == config.AuthSourceAPIKey && rt.APIKey == "" && def.APIKey != "" {
					rt.APIKey = def.APIKey
				}
			}
		}
		merged := config.MergeRuntime(&rt)
		var botCheck *config.GlobalBotConfig
		if req.Bot != nil {
			botCheck = &config.GlobalBotConfig{Type: req.Bot.Type}
		} else if existing != nil {
			botCheck = &existing.Bot
		}
		if err := config.ValidateRuntime(&merged, botCheck); err != nil {
			return in, "", fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		in.Runtime = &merged
	}

	cloneFrom := strings.TrimSpace(req.CloneProviderFrom)
	cloneName := strings.TrimSpace(req.CloneProviderName)
	if cloneName != "" && cloneFrom == "" {
		return in, "", fmt.Errorf("%w: clone_provider_name requires clone_provider_from", ErrInvalidConfig)
	}

	if cloneFrom != "" {
		srcName, srcPC, err := resolveClonedProvider(cloneFrom, cloneName)
		if err != nil {
			return in, "", err
		}
		providerType := strings.ToLower(strings.TrimSpace(srcPC.Type))
		providerName := srcName
		if providerName == "" {
			providerName = providerType
		}
		model := strings.TrimSpace(srcPC.DefaultModel)
		thinking := strings.ToLower(strings.TrimSpace(srcPC.ThinkingLevel))

		if req.Provider != nil {
			p := req.Provider
			if reqType := strings.ToLower(strings.TrimSpace(p.Type)); reqType != "" && reqType != providerType {
				return in, "", fmt.Errorf("%w: provider.type cannot be changed when using clone_provider_from", ErrInvalidConfig)
			}
			if reqURL := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/"); reqURL != "" && reqURL != strings.TrimRight(strings.TrimSpace(srcPC.BaseURL), "/") {
				return in, "", fmt.Errorf("%w: provider.base_url cannot be overridden when using clone_provider_from", ErrInvalidConfig)
			}
			if strings.TrimSpace(p.APIKey) != "" || strings.TrimSpace(p.CredentialID) != "" {
				return in, "", fmt.Errorf("%w: provider credentials cannot be combined with clone_provider_from", ErrInvalidConfig)
			}
			if reqName := strings.TrimSpace(p.Name); reqName != "" {
				providerName = reqName
			}
			if reqModel := strings.TrimSpace(p.DefaultModel); reqModel != "" {
				model = reqModel
			}
			if reqThinking := strings.ToLower(strings.TrimSpace(p.ThinkingLevel)); reqThinking != "" {
				thinking = reqThinking
			}
		}

		if providerType == chatgpt.ProviderType {
			pc := config.ProviderConfig{
				Type:         providerType,
				AuthMode:     srcPC.AuthMode,
				CredentialID: strings.TrimSpace(srcPC.CredentialID),
				APIKey:       srcPC.APIKey,
				BaseURL:      srcPC.BaseURL,
			}
			if err := onboard.NormalizeProviderAuth(&pc); err != nil {
				return in, "", fmt.Errorf("%w: %v", ErrInvalidConfig, err)
			}
			if model == "" {
				return in, "", fmt.Errorf("%w: select a ChatGPT Subscription model from live discovery", ErrInvalidConfig)
			}
			in.ProviderName, in.ProviderType, in.ProviderModel = providerName, providerType, model
			in.ProviderAuthMode, in.ProviderCredentialID = pc.AuthMode, pc.CredentialID
		} else {
			baseURL := strings.TrimRight(strings.TrimSpace(srcPC.BaseURL), "/")
			if baseURL == "" {
				baseURL = provider.DefaultBaseURL(providerType)
			}
			if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
				return in, "", fmt.Errorf("%w: provider base_url must start with http:// or https://", ErrInvalidConfig)
			}
			apiKey := strings.TrimSpace(srcPC.APIKey)
			if apiKey == "" || onboard.IsTemplateValue(apiKey) {
				return in, "", fmt.Errorf("%w: source provider api_key is not configured", ErrInvalidConfig)
			}
			if model == "" {
				model = provider.DefaultModel(providerType)
			}
			if model == "" {
				return in, "", fmt.Errorf("%w: provider model is required", ErrInvalidConfig)
			}
			in.ProviderName = providerName
			in.ProviderType = providerType
			in.ProviderBaseURL = baseURL
			in.ProviderAPIKey = apiKey
			in.ProviderAuthMode = strings.TrimSpace(srcPC.AuthMode)
			in.ProviderModel = model
		}
		providerThinkingLevel = thinking
	} else if req.Provider != nil {
		p := req.Provider
		providerType := strings.ToLower(strings.TrimSpace(p.Type))
		if providerType != "openai" && providerType != "gemini" && providerType != chatgpt.ProviderType {
			return in, "", fmt.Errorf("%w: provider.type must be openai, gemini, or openai_chatgpt", ErrInvalidConfig)
		}
		providerName := strings.TrimSpace(p.Name)
		if providerName == "" {
			providerName = providerType
		}

		var saved config.ProviderConfig
		if existing != nil {
			saved = existing.Providers[providerName]
		}

		if providerType == chatgpt.ProviderType {
			credentialID := strings.TrimSpace(p.CredentialID)
			if credentialID == "" && saved.Type == providerType {
				credentialID = saved.CredentialID
			}
			pc := config.ProviderConfig{Type: providerType, AuthMode: p.AuthMode, CredentialID: credentialID, APIKey: p.APIKey, BaseURL: p.BaseURL}
			if err := onboard.NormalizeProviderAuth(&pc); err != nil {
				return in, "", fmt.Errorf("%w: %v", ErrInvalidConfig, err)
			}
			model := strings.TrimSpace(p.DefaultModel)
			if model == "" && saved.Type == providerType {
				model = saved.DefaultModel
			}
			if model == "" {
				return in, "", fmt.Errorf("%w: select a ChatGPT Subscription model from live discovery", ErrInvalidConfig)
			}
			in.ProviderName, in.ProviderType, in.ProviderModel = providerName, providerType, model
			in.ProviderAuthMode, in.ProviderCredentialID = pc.AuthMode, pc.CredentialID
		} else {
			baseURL := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
			if baseURL == "" {
				baseURL = saved.BaseURL
			}
			if baseURL == "" {
				baseURL = provider.DefaultBaseURL(providerType)
			}
			if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
				return in, "", fmt.Errorf("%w: provider base_url must start with http:// or https://", ErrInvalidConfig)
			}

			apiKey := strings.TrimSpace(p.APIKey)
			if apiKey == "" {
				apiKey = saved.APIKey
			}
			if onboard.IsTemplateValue(apiKey) {
				apiKey = ""
			}
			if apiKey == "" {
				return in, "", fmt.Errorf("%w: provider api_key is required", ErrInvalidConfig)
			}

			model := strings.TrimSpace(p.DefaultModel)
			if model == "" {
				model = saved.DefaultModel
			}
			if model == "" {
				model = provider.DefaultModel(providerType)
			}
			if model == "" {
				return in, "", fmt.Errorf("%w: provider model is required", ErrInvalidConfig)
			}

			in.ProviderName = providerName
			in.ProviderType = providerType
			in.ProviderBaseURL = baseURL
			in.ProviderAPIKey = apiKey
			in.ProviderModel = model
		}

		providerThinkingLevel = strings.ToLower(strings.TrimSpace(p.ThinkingLevel))
		if providerThinkingLevel == "" && saved.Type == providerType {
			providerThinkingLevel = strings.ToLower(strings.TrimSpace(saved.ThinkingLevel))
		}
	}

	if req.Channels != nil {
		c := req.Channels
		if token := strings.TrimSpace(c.TelegramToken); token != "" {
			if err := onboard.ValidateTelegramToken(token); err != nil {
				return in, "", fmt.Errorf("%w: %v", ErrInvalidConfig, err)
			}
			mode := strings.ToLower(strings.TrimSpace(c.TelegramMode))
			if mode == "" {
				mode = "polling"
			}
			if mode != "polling" && mode != "webhook" {
				return in, "", fmt.Errorf("%w: telegram_mode must be polling or webhook", ErrInvalidConfig)
			}
			webhookURL := strings.TrimRight(strings.TrimSpace(c.TelegramWebhookURL), "/")
			if mode == "webhook" {
				if err := onboard.ValidateWebhookURL(webhookURL); err != nil {
					return in, "", fmt.Errorf("%w: %v", ErrInvalidConfig, err)
				}
			}
			in.TelegramToken = token
			in.TelegramMode = mode
			in.TelegramWebhookURL = webhookURL
		}
		in.DiscordToken = strings.TrimSpace(c.DiscordToken)
		in.DisableTelegram = c.DisableTelegram
		in.DisableDiscord = c.DisableDiscord
	}

	if req.Heartbeat != nil {
		h := req.Heartbeat
		in.HeartbeatSet = true
		in.Heartbeat = h.Active
		if h.Active {
			channel := strings.ToLower(strings.TrimSpace(h.Channel))
			if channel != "telegram" && channel != "discord" {
				return in, "", fmt.Errorf("%w: heartbeat.channel must be telegram or discord", ErrInvalidConfig)
			}
			to := strings.TrimSpace(h.To)
			if err := onboard.ValidateChatID(to); err != nil {
				return in, "", fmt.Errorf("%w: heartbeat.to: %v", ErrInvalidConfig, err)
			}
			every := strings.TrimSpace(h.Every)
			if every == "" {
				every = "30m"
			}
			if d, err := time.ParseDuration(every); err != nil || d <= 0 {
				return in, "", fmt.Errorf("%w: heartbeat.every must be a positive duration", ErrInvalidConfig)
			}
			threadID := strings.TrimSpace(h.ThreadID)
			if err := onboard.ValidateThreadID(threadID); err != nil {
				return in, "", fmt.Errorf("%w: heartbeat.thread_id: %v", ErrInvalidConfig, err)
			}
			chatType := strings.ToLower(strings.TrimSpace(h.ChatType))
			if err := onboard.ValidateHeartbeatChatType(chatType); err != nil {
				return in, "", fmt.Errorf("%w: heartbeat.chat_type: %v", ErrInvalidConfig, err)
			}
			in.HeartbeatChannel = channel
			in.HeartbeatTo = to
			in.HeartbeatThreadID = threadID
			in.HeartbeatSessionID = strings.TrimSpace(h.SessionID)
			in.HeartbeatChatType = chatType
			in.HeartbeatEvery = every
		}
	}

	if req.Bot != nil {
		if botType := strings.ToLower(strings.TrimSpace(req.Bot.Type)); botType != "" {
			if botType != "private" && botType != "public" {
				return in, "", fmt.Errorf("%w: bot.type must be private or public", ErrInvalidConfig)
			}
			in.BotType = botType
		}
		if req.Bot.OwnerIDs != nil {
			in.OwnersSet = true
			in.OwnerIDs = append([]string{}, req.Bot.OwnerIDs...)
		}
	}

	if req.Skills != nil {
		skills, err := onboard.ParseOnboardSelection(strings.Join(req.Skills, ","), onboard.BuiltinSkillNames(), "skills")
		if err != nil {
			return in, "", fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		in.Skills = skills
		// An empty list is meaningful: it disables installed built-in skills
		// without deleting their folders.
		in.SkillsSet = true
	}

	if req.DisableTools != nil {
		disabled, err := onboard.ParseOnboardSelection(strings.Join(*req.DisableTools, ","), onboard.BuiltinToolNames(), "disable_tools")
		if err != nil {
			return in, "", fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		in.DisabledTools = disabled
		in.UpdateTools = true
	}

	return in, providerThinkingLevel, nil
}

// resolveClonedProvider reads ONLY a single configured native LLM provider
// entry from sourceAgent's config.json. It never reads or copies channels,
// heartbeat, cron, bot, approvals, tools, skills, or .env.
func resolveClonedProvider(sourceAgent, providerName string) (string, config.ProviderConfig, error) {
	sourceAgent = strings.TrimSpace(sourceAgent)
	providerName = strings.TrimSpace(providerName)
	if err := agentdir.ValidateName(sourceAgent); err != nil {
		return "", config.ProviderConfig{}, fmt.Errorf("%w: invalid clone_provider_from agent name %q: %v", ErrInvalidConfig, sourceAgent, err)
	}
	if !agentdir.AgentInitialized(sourceAgent) {
		return "", config.ProviderConfig{}, fmt.Errorf("%w: clone_provider_from agent %q not found", ErrInvalidConfig, sourceAgent)
	}
	srcCfg := readConfigIfExists(sourceAgent)
	if srcCfg == nil {
		return "", config.ProviderConfig{}, fmt.Errorf("%w: could not read config for clone_provider_from agent %q", ErrInvalidConfig, sourceAgent)
	}

	if providerName != "" {
		pc, ok := srcCfg.Providers[providerName]
		if !ok {
			return "", config.ProviderConfig{}, fmt.Errorf("%w: source agent %q has no provider named %q", ErrInvalidConfig, sourceAgent, providerName)
		}
		if !isUsableNativeProvider(pc) {
			return "", config.ProviderConfig{}, fmt.Errorf("%w: provider %q on source agent %q has no configured native credentials; use a runtime preset instead", ErrInvalidConfig, providerName, sourceAgent)
		}
		return providerName, pc, nil
	}

	if defName := strings.TrimSpace(srcCfg.DefaultProvider); defName != "" {
		if pc, ok := srcCfg.Providers[defName]; ok && isUsableNativeProvider(pc) {
			return defName, pc, nil
		}
	}

	keys := make([]string, 0, len(srcCfg.Providers))
	for k := range srcCfg.Providers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if pc := srcCfg.Providers[k]; isUsableNativeProvider(pc) {
			return k, pc, nil
		}
	}

	if srcCfg.Runtime != nil {
		merged := config.MergeRuntime(srcCfg.Runtime)
		if merged.IsExternal() {
			return "", config.ProviderConfig{}, fmt.Errorf(
				"%w: source agent %q uses external runtime %q and has no configured native LLM provider; use a runtime preset instead of clone_provider_from",
				ErrInvalidConfig, sourceAgent, merged.Preset,
			)
		}
	}
	return "", config.ProviderConfig{}, fmt.Errorf(
		"%w: source agent %q has no configured native LLM provider; configure provider or use a runtime preset instead",
		ErrInvalidConfig, sourceAgent,
	)
}

func isUsableNativeProvider(pc config.ProviderConfig) bool {
	pType := strings.ToLower(strings.TrimSpace(pc.Type))
	switch pType {
	case chatgpt.ProviderType:
		return strings.TrimSpace(pc.CredentialID) != ""
	case "openai", "gemini":
		apiKey := strings.TrimSpace(pc.APIKey)
		return apiKey != "" && !onboard.IsTemplateValue(apiKey)
	default:
		return false
	}
}

// readConfigIfExists reads config.json without requiring the agent to be
// initialized, so creating a brand-new agent can still reuse defaults.
func readConfigIfExists(name string) *config.Config {
	path, err := agentdir.ConfigPath(name)
	if err != nil {
		return nil
	}
	cfg, err := onboard.LoadConfig(path)
	if err != nil {
		return nil
	}
	return cfg
}
