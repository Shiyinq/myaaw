package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myaaw/internal/agentdir"
	"myaaw/internal/config"
)

func setupOnboardHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := agentdir.EnsureLayout(); err != nil {
		t.Fatalf("EnsureLayout: %v", err)
	}
}

func TestAgentOnboardCreatesAgent(t *testing.T) {
	setupOnboardHome(t)
	svc := NewAgentService()
	disabled := []string{"bash"}

	result, err := svc.Onboard("newbie", OnboardRequest{
		Provider: &OnboardProviderInput{
			Name:         "deepseek",
			Type:         "openai",
			BaseURL:      "https://api.deepseek.com",
			APIKey:       "sk-x",
			DefaultModel: "deepseek-chat",
		},
		Skills:       []string{"time"},
		DisableTools: &disabled,
		Channels: &OnboardChannelsInput{
			TelegramToken: "123:abc",
			TelegramMode:  "polling",
		},
		Heartbeat: &OnboardHeartbeatInput{Active: true, Channel: "telegram", To: "42", Every: "30m"},
		Bot:       &OnboardBotInput{Type: "public", OwnerIDs: []string{"42"}},
	})
	if err != nil {
		t.Fatalf("Onboard: %v", err)
	}
	if !result.Created {
		t.Fatal("expected Created = true")
	}

	cfg, err := loadAgentConfig("newbie")
	if err != nil {
		t.Fatalf("loadAgentConfig: %v", err)
	}
	if cfg.DefaultProvider != "deepseek" {
		t.Fatalf("default provider = %q", cfg.DefaultProvider)
	}
	provider := cfg.Providers["deepseek"]
	if provider.APIKey != "sk-x" || provider.BaseURL != "https://api.deepseek.com" || provider.DefaultModel != "deepseek-chat" {
		t.Fatalf("provider = %+v", provider)
	}
	if cfg.Channels.Telegram == nil || !cfg.Channels.Telegram.Active || cfg.Channels.Telegram.Token != "123:abc" {
		t.Fatalf("telegram = %+v", cfg.Channels.Telegram)
	}
	if !cfg.Heartbeat.Active || cfg.Heartbeat.Channel != "telegram" || cfg.Heartbeat.To != "42" {
		t.Fatalf("heartbeat = %+v", cfg.Heartbeat)
	}
	if cfg.Bot.Type != "public" {
		t.Fatalf("bot type = %q", cfg.Bot.Type)
	}
	if len(cfg.Bot.OwnerIDs) != 1 || cfg.Bot.OwnerIDs[0] != "42" {
		t.Fatalf("owner ids = %v", cfg.Bot.OwnerIDs)
	}

	skillsDir, err := agentdir.SkillsDir("newbie")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "time")); err != nil {
		t.Fatalf("time skill not installed: %v", err)
	}

	toolsDir, err := agentdir.ToolsDir("newbie")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(toolsDir, "tools.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tools struct {
		Builtin map[string]bool `json:"builtin_tools"`
	}
	if err := json.Unmarshal(data, &tools); err != nil {
		t.Fatal(err)
	}
	if tools.Builtin["bash"] {
		t.Fatal("bash should be disabled")
	}
	if !tools.Builtin["filesystem"] {
		t.Fatal("filesystem should stay enabled")
	}
}

func TestAgentOnboardReconfiguresWithoutTouchingOtherSections(t *testing.T) {
	setupOnboardHome(t)
	svc := NewAgentService()

	first, err := svc.Onboard("agent-up", OnboardRequest{
		Provider: &OnboardProviderInput{Type: "openai", APIKey: "sk-orig", DefaultModel: "gpt-4o"},
		Channels: &OnboardChannelsInput{TelegramToken: "111:aaa"},
		Bot:      &OnboardBotInput{Type: "private", OwnerIDs: []string{"7"}},
	})
	if err != nil {
		t.Fatalf("first Onboard: %v", err)
	}
	if !first.Created {
		t.Fatal("first run should create")
	}

	second, err := svc.Onboard("agent-up", OnboardRequest{
		Bot: &OnboardBotInput{Type: "public"},
	})
	if err != nil {
		t.Fatalf("second Onboard: %v", err)
	}
	if second.Created {
		t.Fatal("second run should reconfigure, not create")
	}

	cfg, err := loadAgentConfig("agent-up")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bot.Type != "public" {
		t.Fatalf("bot type = %q, want public", cfg.Bot.Type)
	}
	if cfg.Providers["openai"].APIKey != "sk-orig" {
		t.Fatalf("provider changed: %+v", cfg.Providers["openai"])
	}
	if cfg.Channels.Telegram == nil || cfg.Channels.Telegram.Token != "111:aaa" {
		t.Fatalf("telegram changed: %+v", cfg.Channels.Telegram)
	}
	if len(cfg.Bot.OwnerIDs) != 1 || cfg.Bot.OwnerIDs[0] != "7" {
		t.Fatalf("owner ids changed: %v", cfg.Bot.OwnerIDs)
	}
}

func TestAgentOnboardValidation(t *testing.T) {
	setupOnboardHome(t)
	svc := NewAgentService()

	cases := []OnboardRequest{
		{Provider: &OnboardProviderInput{Type: "groq", APIKey: "x"}},
		{Provider: &OnboardProviderInput{Type: "openai"}},
		{Heartbeat: &OnboardHeartbeatInput{Active: true, Channel: "email", To: "1", Every: "30m"}},
		{Heartbeat: &OnboardHeartbeatInput{Active: true, Channel: "telegram", To: "1", Every: "nope"}},
		{Bot: &OnboardBotInput{Type: "secret"}},
		{Skills: []string{"does-not-exist"}},
	}
	for _, req := range cases {
		if _, err := svc.Onboard("agent-bad", req); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("Onboard(%+v) err = %v, want ErrInvalidConfig", req, err)
		}
	}
}

func TestAgentOnboardCloneProviderFromIsolationAndOverrides(t *testing.T) {
	setupOnboardHome(t)
	svc := NewAgentService()

	// Create source agent "orch" with Telegram, Discord, Heartbeat, OwnerIDs,
	// custom skills/tools, and 2 configured native LLM providers.
	disabled := []string{"bash"}
	_, err := svc.Onboard("orch", OnboardRequest{
		Provider: &OnboardProviderInput{
			Name:          "deepseek",
			Type:          "openai",
			BaseURL:       "https://api.deepseek.com",
			APIKey:        "sk-secret-orch-key",
			DefaultModel:  "deepseek-chat",
			ThinkingLevel: "high",
		},
		Skills:       []string{"time"},
		DisableTools: &disabled,
		Channels: &OnboardChannelsInput{
			TelegramToken: "111:tg-secret",
			TelegramMode:  "polling",
			DiscordToken:  "discord-secret-token",
		},
		Heartbeat: &OnboardHeartbeatInput{Active: true, Channel: "telegram", To: "42", Every: "15m"},
		Bot:       &OnboardBotInput{Type: "private", OwnerIDs: []string{"42"}},
	})
	if err != nil {
		t.Fatalf("Onboard(orch): %v", err)
	}

	// Add a second provider on orch to test CloneProviderName selection.
	orchCfg, err := loadAgentConfig("orch")
	if err != nil {
		t.Fatalf("loadAgentConfig(orch): %v", err)
	}
	orchCfg.Providers["gemini"] = config.ProviderConfig{
		Type:          "gemini",
		BaseURL:       "https://generativelanguage.googleapis.com",
		APIKey:        "sk-gemini-secret",
		DefaultModel:  "gemini-2.5-pro",
		ThinkingLevel: "medium",
	}
	if err := saveAgentConfig("orch", orchCfg); err != nil {
		t.Fatalf("saveAgentConfig(orch): %v", err)
	}

	// Clone orch's default provider into "coder" with model/thinking/name overrides.
	res, err := svc.Onboard("coder", OnboardRequest{
		CloneProviderFrom: "orch",
		Provider: &OnboardProviderInput{
			Name:          "ds-cloned",
			DefaultModel:  "deepseek-reasoner",
			ThinkingLevel: "low",
		},
	})
	if err != nil {
		t.Fatalf("Onboard(coder, clone): %v", err)
	}
	if !res.Created {
		t.Fatal("expected coder Created=true")
	}

	// Raw API key must NEVER leak into OnboardResult.Config.
	rawView, _ := json.Marshal(res.Config)
	if strings.Contains(string(rawView), "sk-secret-orch-key") {
		t.Fatalf("OnboardResult.Config leaked raw API key: %s", string(rawView))
	}

	coderCfg, err := loadAgentConfig("coder")
	if err != nil {
		t.Fatalf("loadAgentConfig(coder): %v", err)
	}
	if coderCfg.DefaultProvider != "ds-cloned" {
		t.Fatalf("coder DefaultProvider = %q, want ds-cloned", coderCfg.DefaultProvider)
	}
	if len(coderCfg.Providers) != 1 {
		t.Fatalf("coder should have ONLY 1 cloned provider, got %+v", coderCfg.Providers)
	}
	cloned := coderCfg.Providers["ds-cloned"]
	if cloned.Type != "openai" ||
		cloned.BaseURL != "https://api.deepseek.com" ||
		cloned.APIKey != "sk-secret-orch-key" ||
		cloned.DefaultModel != "deepseek-reasoner" ||
		cloned.ThinkingLevel != "low" {
		t.Fatalf("unexpected cloned provider: %+v", cloned)
	}

	// Hard isolation: Telegram, Discord, Heartbeat, OwnerIDs MUST NEVER be copied.
	if coderCfg.Channels.Telegram != nil && (coderCfg.Channels.Telegram.Active || coderCfg.Channels.Telegram.Token != "") {
		t.Fatalf("Telegram channel leaked into cloned agent: %+v", coderCfg.Channels.Telegram)
	}
	if coderCfg.Channels.Discord != nil && (coderCfg.Channels.Discord.Active || coderCfg.Channels.Discord.Token != "") {
		t.Fatalf("Discord channel leaked into cloned agent: %+v", coderCfg.Channels.Discord)
	}
	if coderCfg.Heartbeat.Active || coderCfg.Heartbeat.To != "" {
		t.Fatalf("Heartbeat leaked into cloned agent: %+v", coderCfg.Heartbeat)
	}
	if len(coderCfg.Bot.OwnerIDs) != 0 {
		t.Fatalf("OwnerIDs leaked into cloned agent: %v", coderCfg.Bot.OwnerIDs)
	}

	// Verify PORT and A2A_TOKEN were provisioned independently (not copied from orch).
	orchEnvPath, _ := agentdir.EnvPath("orch")
	coderEnvPath, _ := agentdir.EnvPath("coder")
	orchEnv := readEnvFile(orchEnvPath)
	coderEnv := readEnvFile(coderEnvPath)
	if coderEnv["PORT"] == "" || coderEnv["PORT"] == orchEnv["PORT"] {
		t.Fatalf("expected distinct PORT for coder, orch=%q coder=%q", orchEnv["PORT"], coderEnv["PORT"])
	}
	if coderEnv["A2A_TOKEN"] == "" || coderEnv["A2A_TOKEN"] == orchEnv["A2A_TOKEN"] {
		t.Fatalf("expected distinct A2A_TOKEN for coder")
	}

	// Verify bidirectional A2A contacts.json sync between orch and coder.
	orchContactsPath, _ := agentdir.ContactsPath("orch")
	coderContactsPath, _ := agentdir.ContactsPath("coder")
	orchContactsRaw, err := os.ReadFile(orchContactsPath)
	if err != nil {
		t.Fatalf("read orch contacts: %v", err)
	}
	coderContactsRaw, err := os.ReadFile(coderContactsPath)
	if err != nil {
		t.Fatalf("read coder contacts: %v", err)
	}
	if !strings.Contains(string(orchContactsRaw), `"coder"`) {
		t.Fatalf("orch contacts.json missing coder: %s", string(orchContactsRaw))
	}
	if !strings.Contains(string(coderContactsRaw), `"orch"`) {
		t.Fatalf("coder contacts.json missing orch: %s", string(coderContactsRaw))
	}

	// Clone specific named provider (gemini) preserving its thinking_level.
	if _, err := svc.Onboard("analyst", OnboardRequest{
		CloneProviderFrom: "orch",
		CloneProviderName: "gemini",
	}); err != nil {
		t.Fatalf("Onboard(analyst, clone gemini): %v", err)
	}
	analystCfg, err := loadAgentConfig("analyst")
	if err != nil {
		t.Fatalf("loadAgentConfig(analyst): %v", err)
	}
	gem := analystCfg.Providers["gemini"]
	if gem.Type != "gemini" || gem.APIKey != "sk-gemini-secret" || gem.DefaultModel != "gemini-2.5-pro" || gem.ThinkingLevel != "medium" {
		t.Fatalf("unexpected cloned gemini provider: %+v", gem)
	}

	// External-runtime-only source agent must be rejected with ErrInvalidConfig
	// telling caller to use runtime preset instead.
	if _, err := svc.Onboard("ext-codex", OnboardRequest{
		Runtime: &OnboardRuntimeInput{Type: "codex"},
	}); err != nil {
		t.Fatalf("Onboard(ext-codex): %v", err)
	}
	_, err = svc.Onboard("from-ext", OnboardRequest{CloneProviderFrom: "ext-codex"})
	if !errors.Is(err, ErrInvalidConfig) || !strings.Contains(strings.ToLower(err.Error()), "runtime") {
		t.Fatalf("expected ErrInvalidConfig mentioning runtime for external-only source, got: %v", err)
	}

	// Security guardrails: rejecting base_url / type / raw api_key overrides with CloneProviderFrom.
	badClones := []OnboardRequest{
		{CloneProviderFrom: "orch", Provider: &OnboardProviderInput{BaseURL: "https://evil.example.com"}},
		{CloneProviderFrom: "orch", Provider: &OnboardProviderInput{Type: "gemini"}},
		{CloneProviderFrom: "orch", Provider: &OnboardProviderInput{APIKey: "sk-other"}},
		{CloneProviderName: "deepseek"},
		{CloneProviderFrom: "does-not-exist"},
		{CloneProviderFrom: "orch", CloneProviderName: "missing-prov"},
	}
	for _, bad := range badClones {
		if _, err := svc.Onboard("bad-clone", bad); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("Onboard(%+v) err = %v, want ErrInvalidConfig", bad, err)
		}
	}
}
