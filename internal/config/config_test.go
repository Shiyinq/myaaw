package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// LoadBaseConfig must apply an explicit 0 from config.json instead of falling
// back to the default retention.
func TestLoadBaseConfigReadsThinkingLevelEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LLM_THINKING_LEVEL", " high ")

	dir := filepath.Join(home, ".myaaw", "agents", "default", "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	previous := LLMProviderThinkingLevel
	t.Cleanup(func() { LLMProviderThinkingLevel = previous })
	LLMProviderThinkingLevel = ""

	LoadBaseConfig()
	if LLMProviderThinkingLevel != "high" {
		t.Fatalf("thinking level = %q, want high", LLMProviderThinkingLevel)
	}
}

func TestParseToolPrices(t *testing.T) {
	prices := parseToolPrices("tavily_search=0.008; image_gen=0.04; bad; negative=-1")
	if len(prices) != 2 {
		t.Fatalf("prices = %+v, want only the valid positive entries", prices)
	}
	if prices["tavily_search"].PerCall != 0.008 || prices["image_gen"].PerCall != 0.04 {
		t.Fatalf("prices = %+v", prices)
	}
	if got := parseToolPrices(""); got != nil {
		t.Fatalf("empty = %+v, want nil", got)
	}
}

func TestLoadBaseConfigRedactNoneDisables(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("OBS_REDACT_PATTERNS", "none")

	dir := filepath.Join(home, ".myaaw", "agents", "default", "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	original := ObsRedactPatterns
	t.Cleanup(func() { ObsRedactPatterns = original })
	ObsRedactPatterns = nil

	LoadBaseConfig()
	if ObsRedactPatterns == nil {
		t.Fatal("OBS_REDACT_PATTERNS=none must produce an explicit empty list")
	}
	if len(ObsRedactPatterns) != 0 {
		t.Fatalf("redact patterns = %+v, want none", ObsRedactPatterns)
	}
}

func TestLoadBaseConfigHonorsZeroRetention(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// godotenv does not override the process environment, so this pins the
	// starting value even when the repository has a .env file.
	t.Setenv("OBS_RETENTION_DAYS", "30")

	dir := filepath.Join(home, ".myaaw", "agents", "default", "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"observability":{"retention_days":0}}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	original := ObsRetentionDays
	t.Cleanup(func() { ObsRetentionDays = original })
	ObsRetentionDays = 30

	LoadBaseConfig()
	if ObsRetentionDays != 0 {
		t.Fatalf("retention days = %d, want an explicit 0 from config.json", ObsRetentionDays)
	}
}

func TestObservabilityConfigKeepsAnExplicitZeroRetention(t *testing.T) {
	var withZero Config
	if err := json.Unmarshal([]byte(`{"observability":{"retention_days":0}}`), &withZero); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if withZero.Observability == nil || withZero.Observability.RetentionDays == nil {
		t.Fatalf("observability = %+v", withZero.Observability)
	}
	if *withZero.Observability.RetentionDays != 0 {
		t.Fatalf("retention days = %d, want an explicit 0", *withZero.Observability.RetentionDays)
	}

	var omitted Config
	if err := json.Unmarshal([]byte(`{"observability":{}}`), &omitted); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if omitted.Observability == nil || omitted.Observability.RetentionDays != nil {
		t.Fatalf("an omitted retention must stay nil, got %+v", omitted.Observability)
	}
}

func TestValidateAgentConfigClampsObservability(t *testing.T) {
	originalRetention, originalChars := ObsRetentionDays, ObsMaxContentChars
	t.Cleanup(func() {
		ObsRetentionDays = originalRetention
		ObsMaxContentChars = originalChars
	})

	ObsRetentionDays = -5
	ObsMaxContentChars = 0
	validateAgentConfig()
	if ObsRetentionDays != 0 {
		t.Fatalf("retention days = %d, want 0", ObsRetentionDays)
	}
	if ObsMaxContentChars != 16384 {
		t.Fatalf("max content chars = %d, want the default 16384", ObsMaxContentChars)
	}

	ObsRetentionDays = 7
	ObsMaxContentChars = 2048
	validateAgentConfig()
	if ObsRetentionDays != 7 || ObsMaxContentChars != 2048 {
		t.Fatalf("observability = %d/%d, want 7/2048 left untouched", ObsRetentionDays, ObsMaxContentChars)
	}
}

func TestEffectiveObservabilityDefaults(t *testing.T) {
	originalEnabled, originalStore := ObsEnabled, ObsStoreContent
	originalRetention, originalChars := ObsRetentionDays, ObsMaxContentChars
	t.Cleanup(func() {
		ObsEnabled, ObsStoreContent = originalEnabled, originalStore
		ObsRetentionDays, ObsMaxContentChars = originalRetention, originalChars
	})

	ObsEnabled = true
	ObsStoreContent = false
	ObsRetentionDays = 30
	ObsMaxContentChars = 16384

	settings := EffectiveObservability()
	if settings.Enabled == nil || !*settings.Enabled {
		t.Fatal("observability should be enabled")
	}
	if settings.StoreContent == nil || *settings.StoreContent {
		t.Fatal("store_content should be false")
	}
	if settings.RetentionDays == nil || *settings.RetentionDays != 30 || settings.MaxContentChars != 16384 {
		t.Fatalf("settings = %+v", settings)
	}
}

func TestValidateAgentConfigClampsQueueWorkers(t *testing.T) {
	original := QueueWorkers
	t.Cleanup(func() { QueueWorkers = original })

	QueueWorkers = 0
	validateAgentConfig()
	if QueueWorkers != 1 {
		t.Fatalf("queue workers = %d, want the minimum of 1", QueueWorkers)
	}

	QueueWorkers = MaxQueueWorkers + 5
	validateAgentConfig()
	if QueueWorkers != MaxQueueWorkers {
		t.Fatalf("queue workers = %d, want the cap of %d", QueueWorkers, MaxQueueWorkers)
	}

	QueueWorkers = 3
	validateAgentConfig()
	if QueueWorkers != 3 {
		t.Fatalf("queue workers = %d, want 3 left untouched", QueueWorkers)
	}
}

func approvalsIntPtr(v int) *int { return &v }

func TestValidateApprovals(t *testing.T) {
	valid := ApprovalsConfig{
		Mode:           "manual",
		TimeoutSeconds: approvalsIntPtr(60),
		Allow:          []string{"filesystem:read_file", "*"},
		Deny:           []string{"python", "bash"},
		Unattended:     "allow",
		Subagents:      "inherit",
	}
	if err := ValidateApprovals(&valid); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	// Zero means "no expiry" and is valid.
	noExpiry := ApprovalsConfig{TimeoutSeconds: approvalsIntPtr(0)}
	if err := ValidateApprovals(&noExpiry); err != nil {
		t.Fatalf("zero timeout rejected: %v", err)
	}

	cases := []ApprovalsConfig{
		{Mode: "maybe"},
		{TimeoutSeconds: approvalsIntPtr(-1)},
		{TimeoutSeconds: approvalsIntPtr(3601)},
		{Unattended: "maybe"},
		{Subagents: "maybe"},
		{Allow: []string{"has space"}},
		{Allow: []string{"bash"}, Deny: []string{"bash"}},
	}
	for i, cfg := range cases {
		if err := ValidateApprovals(&cfg); err == nil {
			t.Errorf("case %d should be rejected: %+v", i, cfg)
		}
	}
}

func TestMergeAndNormalizeApprovals(t *testing.T) {
	merged := MergeApprovals(nil)
	if merged.Mode != "manual" || merged.Unattended != "allow" || merged.Subagents != "inherit" {
		t.Fatalf("defaults = %+v", merged)
	}
	if len(merged.Allow) == 0 {
		t.Fatal("default allow list should not be empty")
	}
	if merged.TimeoutSeconds == nil || *merged.TimeoutSeconds != 0 {
		t.Fatalf("default timeout = %v, want 0 (no expiry)", merged.TimeoutSeconds)
	}

	raw := &ApprovalsConfig{Mode: " OFF ", Allow: []string{" bash ", "", "bash", "filesystem:read_file"}}
	merged = MergeApprovals(raw)
	if merged.Mode != " OFF " {
		t.Fatalf("merge should not normalize: %q", merged.Mode)
	}
	norm := NormalizeApprovals(merged)
	if norm.Mode != "off" {
		t.Fatalf("mode = %q", norm.Mode)
	}
	if len(norm.Allow) != 2 || norm.Allow[0] != "bash" || norm.Allow[1] != "filesystem:read_file" {
		t.Fatalf("allow = %v", norm.Allow)
	}
}

func TestDefaultApprovalsIncludesTeamsAndRespectsExplicitRemoval(t *testing.T) {
	defaults := DefaultApprovals()
	has := func(list []string, target string) bool {
		for _, k := range list {
			if k == target {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"teams", "mcp:myaaw:teams", "myaaw_docs", "mcp:myaaw:myaaw_docs"} {
		if !has(defaults.Allow, want) {
			t.Fatalf("DefaultApprovals().Allow missing %q: %v", want, defaults.Allow)
		}
	}

	// LoadBaseConfig with an explicit empty allow list in config.json must respect user removal.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".myaaw", "agents", "default", "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"approvals":{"allow":[],"deny":["teams:delete_agent"]}}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	origAllow, origDeny := ApprovalsAllow, ApprovalsDeny
	t.Cleanup(func() {
		ApprovalsAllow = origAllow
		ApprovalsDeny = origDeny
	})

	LoadBaseConfig()
	if len(ApprovalsAllow) != 0 {
		t.Fatalf("explicit empty approvals.allow should stay empty, got %v", ApprovalsAllow)
	}
	if len(ApprovalsDeny) != 1 || ApprovalsDeny[0] != "teams:delete_agent" {
		t.Fatalf("approvals.deny = %v, want [teams:delete_agent]", ApprovalsDeny)
	}

	// Existing agent with untouched pre-teams default allow list (ending in kanban + mcp:myaaw:kanban)
	// automatically gets "teams", "mcp:myaaw:teams", "myaaw_docs", and "mcp:myaaw:myaaw_docs" seeded.
	legacyJSON := `{
		"approvals": {
			"mode": "manual",
			"allow": [
				"filesystem:list_directory",
				"filesystem:list_allowed_directories",
				"filesystem:read_file",
				"filesystem:read_multiple_files",
				"filesystem:directory_tree",
				"filesystem:search_files",
				"filesystem:grep_search",
				"filesystem:get_file_info",
				"computer:screenshot",
				"computer:wait",
				"computer:list_windows",
				"kanban",
				"mcp:myaaw:kanban"
			],
			"deny": []
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(legacyJSON), 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	LoadBaseConfig()
	for _, want := range []string{"teams", "mcp:myaaw:teams", "myaaw_docs", "mcp:myaaw:myaaw_docs"} {
		if !has(ApprovalsAllow, want) {
			t.Fatalf("legacy pre-teams default approvals.allow should auto-seed %q, got %v", want, ApprovalsAllow)
		}
	}

	// Existing agent with untouched kanban+teams default allow list automatically gets
	// "myaaw_docs" and "mcp:myaaw:myaaw_docs" seeded without duplicating "teams".
	legacyTeamsAllow := []string{
		"filesystem:list_directory",
		"filesystem:list_allowed_directories",
		"filesystem:read_file",
		"filesystem:read_multiple_files",
		"filesystem:directory_tree",
		"filesystem:search_files",
		"filesystem:grep_search",
		"filesystem:get_file_info",
		"computer:screenshot",
		"computer:wait",
		"computer:list_windows",
		"kanban",
		"mcp:myaaw:kanban",
		"teams",
		"mcp:myaaw:teams",
	}
	mergedLegacyTeams := MergeApprovals(&ApprovalsConfig{Allow: legacyTeamsAllow})
	for _, want := range []string{"teams", "mcp:myaaw:teams", "myaaw_docs", "mcp:myaaw:myaaw_docs"} {
		if !has(mergedLegacyTeams.Allow, want) {
			t.Fatalf("MergeApprovals on legacy kanban+teams list missing %q: %v", want, mergedLegacyTeams.Allow)
		}
	}
	if len(mergedLegacyTeams.Allow) != len(defaultApprovalsAllow) {
		t.Fatalf("MergeApprovals on legacy kanban+teams list duplicated entries: got len=%d want %d (%v)", len(mergedLegacyTeams.Allow), len(defaultApprovalsAllow), mergedLegacyTeams.Allow)
	}

	// Legacy allow list with explicit deny on "teams" or "myaaw_docs" must NOT seed the denied key.
	legacyDeniedJSON := `{
		"approvals": {
			"mode": "manual",
			"allow": [
				"filesystem:list_directory",
				"filesystem:list_allowed_directories",
				"filesystem:read_file",
				"filesystem:read_multiple_files",
				"filesystem:directory_tree",
				"filesystem:search_files",
				"filesystem:grep_search",
				"filesystem:get_file_info",
				"computer:screenshot",
				"computer:wait",
				"computer:list_windows",
				"kanban",
				"mcp:myaaw:kanban"
			],
			"deny": ["teams", "myaaw_docs"]
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(legacyDeniedJSON), 0o600); err != nil {
		t.Fatalf("write legacy denied config: %v", err)
	}
	LoadBaseConfig()
	if has(ApprovalsAllow, "teams") || has(ApprovalsAllow, "myaaw_docs") {
		t.Fatalf("explicitly denied keys must not be seeded into allow: %v", ApprovalsAllow)
	}

	// Deny "*" blocks all auto-seeding.
	mergedDenyAll := MergeApprovals(&ApprovalsConfig{Allow: legacyTeamsAllow, Deny: []string{"*"}})
	if has(mergedDenyAll.Allow, "myaaw_docs") || has(mergedDenyAll.Allow, "mcp:myaaw:myaaw_docs") {
		t.Fatalf("deny '*' must prevent auto-seeding myaaw_docs: %v", mergedDenyAll.Allow)
	}

	// Custom user allow list (where user removed teams/myaaw_docs or customized entries) must NOT auto-seed.
	customJSON := `{"approvals":{"mode":"manual","allow":["filesystem:read_file","kanban"],"deny":[]}}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(customJSON), 0o600); err != nil {
		t.Fatalf("write custom config: %v", err)
	}
	LoadBaseConfig()
	for _, forbidden := range []string{"teams", "mcp:myaaw:teams", "myaaw_docs", "mcp:myaaw:myaaw_docs"} {
		if has(ApprovalsAllow, forbidden) {
			t.Fatalf("custom approvals.allow must not auto-seed %q: %v", forbidden, ApprovalsAllow)
		}
	}
}
