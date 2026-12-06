package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseAntigravityUsageJSON(t *testing.T) {
	sample := `{"conversation_id":"","status":"SUCCESS","response":"...","command":{"name":"usage","data":{"description":"Within each group, models share a weekly limit and a 5-hour limit.","groups":[{"name":"Gemini Models","description":"Models within this group: Gemini 4 Neon","buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","description":"You have used some of your weekly limit.","window":"weekly","remaining_fraction":0.8095119595527649,"reset_time":"2026-12-13T07:41:19Z"},{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":0.2811155319213867,"reset_time":"2026-12-06T12:41:19Z"}]},{"name":"Claude and GPT models","buckets":[{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0,"reset_time":"2026-12-10T17:56:11Z"},{"id":"3p-5h","name":"Five Hour Limit Remaining","window":"5h","disabled":true,"remaining_fraction":1}]}]}}}`

	got, err := parseAntigravityUsageJSON(sample)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Available {
		t.Fatalf("expected available=true")
	}
	if len(got.Groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(got.Groups))
	}
	if got.Groups[0].Name != "Gemini Models" || len(got.Groups[0].Buckets) != 2 {
		t.Fatalf("unexpected first group: %+v", got.Groups[0])
	}
	if !got.Groups[1].Buckets[1].Disabled {
		t.Fatalf("expected 3p-5h bucket to be disabled")
	}
}

func TestFetchAntigravityUsageCached(t *testing.T) {
	InvalidateAntigravityUsageCache()
	t.Cleanup(InvalidateAntigravityUsageCache)

	tmpDir := t.TempDir()
	counterFile := filepath.Join(tmpDir, "count.txt")
	fakeAgy := filepath.Join(tmpDir, "agy-fake")
	script := `#!/bin/sh
echo "x" >> "` + counterFile + `"
cat <<'EOF'
{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.8,"reset_time":"2026-12-13T07:41:19Z"},{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":0.25,"reset_time":"2026-12-06T12:41:19Z"}]}]}}}
EOF
`
	if err := os.WriteFile(fakeAgy, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake agy: %v", err)
	}

	first := FetchAntigravityUsageCached(context.Background(), fakeAgy, false)
	if !first.Available || first.Error != "" || len(first.Groups) != 1 || first.Cached {
		t.Fatalf("unexpected first response: %+v", first)
	}

	second := FetchAntigravityUsageCached(context.Background(), fakeAgy, false)
	if !second.Cached || len(second.Groups) != 1 {
		t.Fatalf("expected cached response on second call, got %+v", second)
	}

	third := FetchAntigravityUsageCached(context.Background(), fakeAgy, true)
	if third.Cached || len(third.Groups) != 1 {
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
