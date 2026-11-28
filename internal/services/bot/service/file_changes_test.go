package service

import (
	"testing"

	"myaaw/internal/provider"
)

func TestAttachFileChangesToFinalAssistant(t *testing.T) {
	transcript := []provider.Message{
		{Role: "user", Content: "build the page"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "c1", Function: provider.FunctionCall{Name: "filesystem"}}}},
		{Role: "tool", ToolCallID: "c1", Content: "ok"},
		{Role: "assistant", Content: "done"},
	}
	changes := []provider.FileChange{{Path: "index.html", Additions: 4, Kind: "added"}}

	attachFileChangesToFinalAssistant(transcript, changes, "tree-before", "tree-after")

	if len(transcript[1].FileChanges) != 0 {
		t.Fatalf("intermediate assistant message got changes: %+v", transcript[1].FileChanges)
	}
	if len(transcript[3].FileChanges) != 1 || transcript[3].FileChanges[0].Path != "index.html" {
		t.Fatalf("final assistant message changes = %+v", transcript[3].FileChanges)
	}
	if transcript[3].FileChangesBeforeTree != "tree-before" || transcript[3].FileChangesAfterTree != "tree-after" {
		t.Fatalf("snapshot trees = %q / %q", transcript[3].FileChangesBeforeTree, transcript[3].FileChangesAfterTree)
	}
}

func TestAttachFileChangesToFinalAssistantWithoutChanges(t *testing.T) {
	transcript := []provider.Message{
		{Role: "assistant", Content: "done"},
		{Role: "assistant", FileChanges: []provider.FileChange{{Path: "stale.txt"}}},
	}

	// No changes this turn, so the transcript keeps whatever it had.
	attachFileChangesToFinalAssistant(transcript, nil, "b", "a")

	if len(transcript[1].FileChanges) != 1 || transcript[1].FileChanges[0].Path != "stale.txt" {
		t.Fatalf("transcript mutated: %+v", transcript[1].FileChanges)
	}
}
