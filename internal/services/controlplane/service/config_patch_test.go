package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myaaw/internal/config"
)

func testConfig() *config.Config {
	return &config.Config{
		DefaultProvider: "openai",
		Providers: map[string]config.ProviderConfig{
			"openai": {Type: "openai", BaseURL: "https://api.openai.com", APIKey: "sk-secret", DefaultModel: "gpt-4o"},
		},
		Bot: config.GlobalBotConfig{
			Type:          "private",
			OwnerIDs:      []string{"1", "2"},
			MaxIterations: cpIntPtr(100),
			BlockedTools:  []string{"bash"},
		},
		Heartbeat:   config.HeartbeatConfig{Active: true, Channel: "telegram", To: "42", Every: "1h"},
		Cron:        config.CronConfig{Active: true},
		Transcriber: config.TranscriberConfig{Provider: "openai", APIKey: "sk-transcriber"},
	}
}

func loadTestConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := loadAgentConfig("myfriend")
	if err != nil {
		t.Fatalf("loadAgentConfig: %v", err)
	}
	return cfg
}

func TestConfigPatchQueueWorkers(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	workers := 6
	if _, err := svc.Patch("myfriend", ConfigPatch{Bot: &BotPatch{QueueWorkers: &workers}}); err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if cfg := loadTestConfig(t); cfg.Bot.QueueWorkers == nil || *cfg.Bot.QueueWorkers != 6 {
		t.Fatalf("queue_workers = %v, want 6", cfg.Bot.QueueWorkers)
	}

	tooLow := 0
	if _, err := svc.Patch("myfriend", ConfigPatch{Bot: &BotPatch{QueueWorkers: &tooLow}}); err == nil {
		t.Fatal("expected queue_workers=0 to be rejected")
	}

	tooHigh := config.MaxQueueWorkers + 1
	if _, err := svc.Patch("myfriend", ConfigPatch{Bot: &BotPatch{QueueWorkers: &tooHigh}}); err == nil {
		t.Fatal("expected queue_workers above the cap to be rejected")
	}

	view, err := svc.ResetFields("myfriend", ConfigResetRequest{Bot: []string{"queue_workers"}})
	if err != nil {
		t.Fatalf("ResetFields: %v", err)
	}
	if view.Bot.QueueWorkers == nil || *view.Bot.QueueWorkers != 4 {
		t.Fatalf("reset queue_workers = %v, want the template default 4", view.Bot.QueueWorkers)
	}
}

func TestConfigPatchUpdatesOnlyGivenFields(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	botType := "public"
	to := "99"
	cronActive := false
	view, err := svc.Patch("myfriend", ConfigPatch{
		Bot:       &BotPatch{Type: &botType},
		Heartbeat: &HeartbeatPatch{To: &to},
		Cron:      &CronPatch{Active: &cronActive},
	})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}

	cfg := loadTestConfig(t)
	if cfg.Bot.Type != "public" {
		t.Fatalf("bot type = %q, want public", cfg.Bot.Type)
	}
	if got := strings.Join(cfg.Bot.OwnerIDs, ","); got != "1,2" {
		t.Fatalf("owner_ids = %q, want unchanged", got)
	}
	if cfg.Bot.MaxIterations == nil || *cfg.Bot.MaxIterations != 100 {
		t.Fatalf("max_iterations changed: %v", cfg.Bot.MaxIterations)
	}
	if cfg.Heartbeat.To != "99" || cfg.Heartbeat.Channel != "telegram" || cfg.Heartbeat.Every != "1h" {
		t.Fatalf("heartbeat = %+v", cfg.Heartbeat)
	}
	if cfg.Cron.Active {
		t.Fatal("cron.active should be false")
	}
	if cfg.Transcriber.Provider != "openai" || cfg.Transcriber.APIKey != "sk-transcriber" {
		t.Fatalf("transcriber changed: %+v", cfg.Transcriber)
	}
	if !strings.Contains(view.Bot.Type, "public") {
		t.Fatalf("view does not reflect the update: %+v", view)
	}
}

func TestConfigPatchDoesNotDeleteKeys(t *testing.T) {
	root := setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	empty := []string{}
	if _, err := svc.Patch("myfriend", ConfigPatch{
		Bot: &BotPatch{OwnerIDs: &empty, BlockedTools: &empty},
	}); err != nil {
		t.Fatalf("Patch: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, "config", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"owner_ids"`, `"max_iterations"`, `"providers"`, `"transcriber"`} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("key %s was removed from config.json", key)
		}
	}

	cfg := loadTestConfig(t)
	if len(cfg.Bot.OwnerIDs) != 0 || len(cfg.Bot.BlockedTools) != 0 {
		t.Fatalf("slices were not cleared: %+v", cfg.Bot)
	}
}

func TestConfigPatchValidation(t *testing.T) {
	svc := NewConfigService()

	cases := []ConfigPatch{
		{Bot: &BotPatch{Type: cpStrPtr("secret")}},
		{Bot: &BotPatch{MaxIterations: cpIntPtr(0)}},
		{Heartbeat: &HeartbeatPatch{Channel: cpStrPtr("email")}},
		{Heartbeat: &HeartbeatPatch{Every: cpStrPtr("not-a-duration")}},
	}
	for _, patch := range cases {
		setupConfigAgent(t, testConfig())
		if _, err := svc.Patch("myfriend", patch); err == nil {
			t.Fatalf("Patch(%+v) should fail", patch)
		}
	}
}

func TestConfigPatchWarningBelowMax(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	_, err := svc.Patch("myfriend", ConfigPatch{
		Bot: &BotPatch{MaxIterations: cpIntPtr(5), WarningIterations: cpIntPtr(10)},
	})
	if err == nil {
		t.Fatal("warning_iterations >= max_iterations should fail")
	}
	if !strings.Contains(err.Error(), "Invalid config: warning_iterations must be lower than max_iterations") {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestConfigViewShowsEffectiveObservability(t *testing.T) {
	setupConfigAgent(t, testConfig())

	view, err := NewConfigService().Config("myfriend")
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if view.Observability == nil {
		t.Fatal("config without an observability section must still report the effective values")
	}
	if view.Observability.Enabled == nil || !*view.Observability.Enabled {
		t.Fatalf("enabled = %v", view.Observability.Enabled)
	}
	if view.Observability.RetentionDays == nil || *view.Observability.RetentionDays != config.DefaultObsRetentionDays {
		t.Fatalf("retention days = %v", view.Observability.RetentionDays)
	}
	if view.Observability.MaxContentChars != config.DefaultObsMaxContentChars {
		t.Fatalf("max content chars = %d", view.Observability.MaxContentChars)
	}
	if view.Observability.StoreContent == nil || !*view.Observability.StoreContent {
		t.Fatalf("store content = %v", view.Observability.StoreContent)
	}
	if view.Observability.RedactPatterns == nil || len(*view.Observability.RedactPatterns) == 0 {
		t.Fatal("the effective view must show the built-in redact patterns")
	}
}

func TestConfigPatchObservabilityWritesOnlyGivenFields(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	value := 4096
	view, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{MaxContentChars: &value},
	})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if view.Observability == nil || view.Observability.MaxContentChars != 4096 {
		t.Fatalf("patched view = %+v", view.Observability)
	}
	// The rest of the section still reads as the effective defaults.
	if view.Observability.RetentionDays == nil || *view.Observability.RetentionDays != config.DefaultObsRetentionDays {
		t.Fatalf("retention days = %v", view.Observability.RetentionDays)
	}

	cfg := loadTestConfig(t)
	if cfg.Observability == nil || cfg.Observability.MaxContentChars != 4096 {
		t.Fatalf("stored config = %+v", cfg.Observability)
	}
	if cfg.Observability.RetentionDays != nil {
		t.Fatalf("patch wrote retention_days = %v, want it untouched", cfg.Observability.RetentionDays)
	}
}

func TestConfigPatchObservabilityKeepsEverything(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	zero := 0
	view, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{RetentionDays: &zero},
	})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if view.Observability == nil || view.Observability.RetentionDays == nil || *view.Observability.RetentionDays != 0 {
		t.Fatalf("view retention days = %+v, want an explicit 0", view.Observability)
	}

	cfg := loadTestConfig(t)
	if cfg.Observability == nil || cfg.Observability.RetentionDays == nil || *cfg.Observability.RetentionDays != 0 {
		t.Fatalf("stored config = %+v, want an explicit 0", cfg.Observability)
	}
}

func TestConfigPatchRedactPatterns(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	patterns := []string{`token-[0-9]{6}`}
	view, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{RedactPatterns: patterns},
	})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if view.Observability.RedactPatterns == nil || len(*view.Observability.RedactPatterns) != 1 || (*view.Observability.RedactPatterns)[0] != patterns[0] {
		t.Fatalf("redact patterns = %+v", view.Observability.RedactPatterns)
	}

	invalid := []string{`token-(`}
	if _, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{RedactPatterns: invalid},
	}); err == nil {
		t.Fatal("an invalid regular expression must be rejected")
	}
}

func TestConfigPatchCanDisableRedaction(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	empty := []string{}
	view, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{RedactPatterns: empty},
	})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if view.Observability.RedactPatterns == nil || len(*view.Observability.RedactPatterns) != 0 {
		t.Fatalf("view redact patterns = %+v, want an explicit empty list", view.Observability.RedactPatterns)
	}

	cfg := loadTestConfig(t)
	if cfg.Observability == nil || cfg.Observability.RedactPatterns == nil || len(*cfg.Observability.RedactPatterns) != 0 {
		t.Fatalf("stored redact patterns = %+v, want an explicit empty list", cfg.Observability)
	}
}

func TestConfigPatchMigratesInlinePricesToFiles(t *testing.T) {
	cfgWithPrices := testConfig()
	cfgWithPrices.Observability = &config.ObservabilityConfig{
		ModelPrices: map[string]config.ModelPriceConfig{"legacy": {Input: 1, Output: 2}},
		ToolPrices:  map[string]config.ToolPriceConfig{"legacy_tool": {PerCall: 0.5}},
	}
	setupConfigAgent(t, cfgWithPrices)
	svc := NewConfigService()

	value := 120
	if _, err := svc.Patch("myfriend", ConfigPatch{Bot: &BotPatch{MaxIterations: &value}}); err != nil {
		t.Fatalf("Patch: %v", err)
	}

	dir, err := agentConfigDir("myfriend")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, config.ModelPricesFile)); err != nil {
		t.Fatalf("model prices file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, config.ToolPricesFile)); err != nil {
		t.Fatalf("tool prices file missing: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "model_prices") || strings.Contains(string(raw), "tool_prices") {
		t.Fatalf("config.json still contains price maps: %s", raw)
	}

	reloaded := loadTestConfig(t)
	if got := reloaded.Observability.ModelPrices["legacy"].Input; got != 1 {
		t.Fatalf("migrated model price = %v", got)
	}
	if got := reloaded.Observability.ToolPrices["legacy_tool"].PerCall; got != 0.5 {
		t.Fatalf("migrated tool price = %v", got)
	}
}

func TestConfigPatchToolPrices(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	prices := map[string]config.ToolPriceConfig{"tavily_search": {PerCall: 0.008}}
	view, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{ToolPrices: prices},
	})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if got := view.Observability.ToolPrices["tavily_search"].PerCall; got != 0.008 {
		t.Fatalf("tool price = %v", got)
	}
	cfg := loadTestConfig(t)
	if cfg.Observability == nil || cfg.Observability.ToolPrices["tavily_search"].PerCall != 0.008 {
		t.Fatalf("stored tool prices = %+v", cfg.Observability)
	}

	if _, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{ToolPrices: map[string]config.ToolPriceConfig{
			"bad": {PerCall: -1},
		}},
	}); err == nil {
		t.Fatal("a negative tool price must be rejected")
	}
}

func TestConfigResetObservabilityRestoresTheTemplate(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	value := 2048
	if _, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{MaxContentChars: &value},
	}); err != nil {
		t.Fatalf("Patch: %v", err)
	}

	view, err := svc.ResetFields("myfriend", ConfigResetRequest{Observability: wholeSection()})
	if err != nil {
		t.Fatalf("ResetFields: %v", err)
	}
	if view.Observability == nil || view.Observability.MaxContentChars != config.DefaultObsMaxContentChars {
		t.Fatalf("reset view = %+v", view.Observability)
	}

	// The template is the source of truth for a fresh agent, so it must carry
	// the redaction patterns, not only rely on the recorder defaults.
	cfg := loadTestConfig(t)
	if cfg.Observability == nil || cfg.Observability.RedactPatterns == nil || len(*cfg.Observability.RedactPatterns) != 4 {
		t.Fatalf("template redact patterns = %+v", cfg.Observability)
	}
}

func TestConfigResetFields(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	view, err := svc.ResetFields("myfriend", ConfigResetRequest{
		Bot:       []string{"type"},
		Heartbeat: wholeSection(),
	})
	if err != nil {
		t.Fatalf("ResetFields: %v", err)
	}

	cfg := loadTestConfig(t)
	if cfg.Bot.Type != "private" {
		t.Fatalf("bot type = %q, want reset to private", cfg.Bot.Type)
	}
	if got := strings.Join(cfg.Bot.OwnerIDs, ","); got != "1,2" {
		t.Fatalf("owner_ids = %q, want untouched", got)
	}
	if cfg.Heartbeat.Active || cfg.Heartbeat.Every != "30m" || cfg.Heartbeat.To != "" {
		t.Fatalf("heartbeat not reset to template: %+v", cfg.Heartbeat)
	}
	if !strings.Contains(view.Bot.Type, "private") {
		t.Fatalf("view does not reflect reset: %+v", view)
	}
}

func TestConfigResetFieldsWholeBot(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	if _, err := svc.ResetFields("myfriend", ConfigResetRequest{Bot: []string{}}); err != nil {
		t.Fatalf("ResetFields: %v", err)
	}
	cfg := loadTestConfig(t)
	if cfg.Bot.Type != "private" || len(cfg.Bot.OwnerIDs) != 0 || len(cfg.Bot.BlockedTools) != 0 {
		t.Fatalf("bot section not reset to template: %+v", cfg.Bot)
	}
}

func TestConfigResetFull(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	if _, err := svc.ResetConfig("myfriend"); err != nil {
		t.Fatalf("ResetConfig: %v", err)
	}
	cfg := loadTestConfig(t)
	if cfg.DefaultProvider != "" || len(cfg.Providers) != 0 {
		t.Fatalf("providers not reset: %+v", cfg.Providers)
	}
	if cfg.Bot.Type != "private" {
		t.Fatalf("bot type = %q", cfg.Bot.Type)
	}
	if cfg.Transcriber.Provider != "" || cfg.Synthesizer.Provider != "" {
		t.Fatalf("voice services not reset: %+v %+v", cfg.Transcriber, cfg.Synthesizer)
	}
	if cfg.Heartbeat.Active {
		t.Fatal("heartbeat should be inactive after reset")
	}
}

func cpStrPtr(v string) *string { return &v }

// wholeSection asks for a full section reset, the JSON `true` form.
func wholeSection() *SectionReset {
	fields := SectionReset{}
	return &fields
}

// sectionFields asks for a field-level reset, the JSON `["field"]` form.
func sectionFields(fields ...string) *SectionReset {
	value := SectionReset(append([]string{}, fields...))
	return &value
}

func TestConfigResetSectionFields(t *testing.T) {
	setupConfigAgent(t, testConfig())
	svc := NewConfigService()

	// Heartbeat: two edits, reset only `every`.
	if _, err := svc.Patch("myfriend", ConfigPatch{Heartbeat: &HeartbeatPatch{
		Every: cpStrPtr("5m"),
		To:    cpStrPtr("999"),
	}}); err != nil {
		t.Fatalf("Patch heartbeat: %v", err)
	}
	view, err := svc.ResetFields("myfriend", ConfigResetRequest{Heartbeat: sectionFields("every")})
	if err != nil {
		t.Fatalf("ResetFields heartbeat: %v", err)
	}
	if view.Heartbeat.Every == "5m" {
		t.Fatalf("every was not reset: %+v", view.Heartbeat)
	}
	if view.Heartbeat.To != "999" {
		t.Fatalf("reset touched `to`: %+v", view.Heartbeat)
	}

	// Observability: two edits, reset only the retention.
	retention := 5
	chars := 2048
	if _, err := svc.Patch("myfriend", ConfigPatch{Observability: &ObservabilityPatch{
		RetentionDays:   &retention,
		MaxContentChars: &chars,
	}}); err != nil {
		t.Fatalf("Patch observability: %v", err)
	}
	view, err = svc.ResetFields("myfriend", ConfigResetRequest{Observability: sectionFields("retention_days")})
	if err != nil {
		t.Fatalf("ResetFields observability: %v", err)
	}
	if view.Observability == nil {
		t.Fatal("observability disappeared")
	}
	if view.Observability.RetentionDays != nil && *view.Observability.RetentionDays == retention {
		t.Fatalf("retention_days was not reset: %+v", view.Observability)
	}
	if view.Observability.MaxContentChars != chars {
		t.Fatalf("reset touched max_content_chars: %+v", view.Observability)
	}

	// Approvals: two edits, reset only the mode.
	if _, err := svc.Patch("myfriend", ConfigPatch{Approvals: &ApprovalsPatch{
		Mode:           cpStrPtr("off"),
		TimeoutSeconds: cpIntPtr(5),
	}}); err != nil {
		t.Fatalf("Patch approvals: %v", err)
	}
	view, err = svc.ResetFields("myfriend", ConfigResetRequest{Approvals: sectionFields("mode")})
	if err != nil {
		t.Fatalf("ResetFields approvals: %v", err)
	}
	if view.Approvals == nil {
		t.Fatal("approvals disappeared")
	}
	if view.Approvals.Mode == "off" {
		t.Fatalf("mode was not reset: %+v", view.Approvals)
	}
	if view.Approvals.TimeoutSeconds == nil || *view.Approvals.TimeoutSeconds != 5 {
		t.Fatalf("reset touched timeout_seconds: %+v", view.Approvals)
	}

	// `false` means "leave this section alone".
	inactive := SectionReset(nil)
	view, err = svc.ResetFields("myfriend", ConfigResetRequest{Heartbeat: &inactive})
	if err != nil {
		t.Fatalf("ResetFields false: %v", err)
	}
	if view.Heartbeat.To != "999" {
		t.Fatalf("false reset changed the section: %+v", view.Heartbeat)
	}
}

func TestConfigPatchWritesOnlyPriceOverrides(t *testing.T) {
	dir := setupConfigAgent(t, testConfig())
	globalDir := filepath.Join(os.Getenv("HOME"), ".myaaw", "config")
	if err := os.MkdirAll(globalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteModelPricesFile(globalDir, map[string]config.ModelPriceConfig{
		"base": {Input: 1, Output: 2},
	}); err != nil {
		t.Fatal(err)
	}

	svc := NewConfigService()
	effective := map[string]config.ModelPriceConfig{
		"base":   {Input: 1, Output: 2},
		"custom": {Input: 5, Output: 6},
	}
	if _, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{ModelPrices: effective},
	}); err != nil {
		t.Fatalf("Patch: %v", err)
	}

	overridePath := filepath.Join(dir, "config", config.ModelPricesFile)
	data, err := os.ReadFile(overridePath)
	if err != nil {
		t.Fatalf("override file: %v", err)
	}
	var written map[string]config.ModelPriceConfig
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatal(err)
	}
	if _, ok := written["base"]; ok {
		t.Fatalf("shared entry was copied into the override: %+v", written)
	}
	if written["custom"].Input != 5 {
		t.Fatalf("edited entry missing: %+v", written)
	}

	// A patch that only contains shared values must remove the override file.
	if _, err := svc.Patch("myfriend", ConfigPatch{
		Observability: &ObservabilityPatch{ModelPrices: map[string]config.ModelPriceConfig{
			"base": {Input: 1, Output: 2},
		}},
	}); err != nil {
		t.Fatalf("Patch reset: %v", err)
	}
	if _, err := os.Stat(overridePath); !os.IsNotExist(err) {
		t.Fatalf("override file should be removed: %v", err)
	}
}
