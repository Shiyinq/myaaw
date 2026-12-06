package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParseCodexRateLimitsResult_DualAndSingleWindow(t *testing.T) {
	dual := json.RawMessage(`{
		"planType": "pro",
		"rateLimits": {
			"primary": {"usedPercent": 42, "windowDurationMins": 300, "resetsAt": 1775580000},
			"secondary": {"usedPercent": 15, "windowDurationMins": 10080, "resetsAt": 1776100000}
		},
		"credits": {"hasCredits": true, "unlimited": false, "balance": "12.50"}
	}`)

	got, err := parseCodexRateLimitsResult(dual)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.PlanType != "pro" || len(got.Windows) != 2 {
		t.Fatalf("unexpected dual result: %+v", got)
	}
	if got.Windows[0].Window != "5h" || got.Windows[1].Window != "weekly" {
		t.Fatalf("expected [5h, weekly], got %+v", got.Windows)
	}
	if got.Credits == nil || got.Credits.Balance != "12.50" {
		t.Fatalf("unexpected credits: %+v", got.Credits)
	}

	single := json.RawMessage(`{
		"planType": "plus",
		"rateLimits": {
			"primary": {"usedPercent": 1, "windowDurationMins": 10080, "resetsAt": 1776100000},
			"secondary": null
		},
		"credits": {"hasCredits": false, "unlimited": false, "balance": 0}
	}`)

	gotSingle, err := parseCodexRateLimitsResult(single)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotSingle.PlanType != "plus" || len(gotSingle.Windows) != 1 || gotSingle.Windows[0].Window != "weekly" {
		t.Fatalf("unexpected single result: %+v", gotSingle)
	}
	if gotSingle.Credits == nil || gotSingle.Credits.Balance != "0" {
		t.Fatalf("unexpected single credits: %+v", gotSingle.Credits)
	}
}

func TestFetchCodexUsageCached(t *testing.T) {
	InvalidateCodexUsageCache()
	t.Cleanup(InvalidateCodexUsageCache)

	tmpDir := t.TempDir()
	counterFile := filepath.Join(tmpDir, "count.txt")
	fakeCodex := filepath.Join(tmpDir, "codex-fake")
	script := `#!/bin/sh
echo "x" >> "` + counterFile + `"
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*)
      echo '{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":"codex"}}}'
      ;;
    *'"method":"account/rateLimits/read"'*)
      echo '{"jsonrpc":"2.0","id":2,"result":{"planType":"plus","rateLimits":{"primary":{"usedPercent":1,"windowDurationMins":10080,"resetsAt":1776100000}},"credits":{"hasCredits":false,"unlimited":false,"balance":0}}}'
      exit 0
      ;;
  esac
done
`
	if err := os.WriteFile(fakeCodex, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake codex: %v", err)
	}

	first := FetchCodexUsageCached(context.Background(), fakeCodex, false)
	if !first.Available || first.Error != "" || len(first.Windows) != 1 || first.Cached {
		t.Fatalf("unexpected first response: %+v", first)
	}

	second := FetchCodexUsageCached(context.Background(), fakeCodex, false)
	if !second.Cached || len(second.Windows) != 1 {
		t.Fatalf("expected cached response on second call, got %+v", second)
	}

	third := FetchCodexUsageCached(context.Background(), fakeCodex, true)
	if third.Cached || len(third.Windows) != 1 {
		t.Fatalf("expected fresh response on refresh=true, got %+v", third)
	}

	rawCount, err := os.ReadFile(counterFile)
	if err != nil {
		t.Fatalf("read counter: %v", err)
	}
	lines := 0
	for _, b := range rawCount {
		if b == '\n' {
			lines++
		}
	}
	if lines != 2 {
		t.Fatalf("expected CLI invoked twice (initial + refresh), got %d", lines)
	}
}
