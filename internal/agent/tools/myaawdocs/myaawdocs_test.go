package myaawdocs

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"myaaw/internal/agent/tools"
	"myaaw/internal/docsindex"
)

func TestRegistrationAndSchema(t *testing.T) {
	found := false
	for _, name := range tools.GetBuiltinToolNames() {
		if name == "myaaw_docs" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("myaaw_docs not registered in builtin tools: %v", tools.GetBuiltinToolNames())
	}

	tool := New()
	if mode := tool.ExecutionMode(); mode != tools.ExecutionParallel {
		t.Fatalf("ExecutionMode() = %q, want %q", mode, tools.ExecutionParallel)
	}

	var schema struct {
		Type     string `json:"type"`
		Function struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Parameters  struct {
				Type       string         `json:"type"`
				Properties map[string]any `json:"properties"`
				Required   []string       `json:"required"`
			} `json:"parameters"`
		} `json:"function"`
	}
	if err := json.Unmarshal(tool.ToolDefinition(), &schema); err != nil {
		t.Fatalf("unmarshal ToolDefinition: %v", err)
	}
	if schema.Type != "function" || schema.Function.Name != "myaaw_docs" {
		t.Fatalf("unexpected schema header: %+v", schema)
	}
	if schema.Function.Description == "" {
		t.Fatal("ToolDefinition description is empty")
	}
	for _, prop := range []string{"action", "query", "category", "path", "start_line", "end_line", "limit"} {
		if _, ok := schema.Function.Parameters.Properties[prop]; !ok {
			t.Errorf("schema missing property %q", prop)
		}
	}
}

func TestCallToolActions(t *testing.T) {
	fsys := fstest.MapFS{
		"docs/README.md": &fstest.MapFile{
			Data: []byte("# Myaaw Docs\n\nOverview of Myaaw.\n"),
		},
		"docs/cli/webhook.md": &fstest.MapFile{
			Data: []byte("# Webhook CLI\n\nConfigure telegram webhook mode with ngrok.\n"),
		},
	}
	idx, err := docsindex.NewFromFS(fsys, "docs")
	if err != nil {
		t.Fatalf("NewFromFS: %v", err)
	}
	tool := NewWithIndex(idx)

	// list
	listOut := tool.CallTool(`{"action":"list"}`, nil)
	var listRes docsindex.ListResult
	if err := json.Unmarshal([]byte(listOut), &listRes); err != nil {
		t.Fatalf("unmarshal list result: %v\nraw: %s", err, listOut)
	}
	if listRes.Count != 2 {
		t.Fatalf("list count = %d, want 2", listRes.Count)
	}

	// search
	searchOut := tool.CallTool(`{"action":"search","query":"telegram webhook","limit":5}`, nil)
	var searchRes docsindex.SearchResult
	if err := json.Unmarshal([]byte(searchOut), &searchRes); err != nil {
		t.Fatalf("unmarshal search result: %v\nraw: %s", err, searchOut)
	}
	if searchRes.Count != 1 || searchRes.Hits[0].Path != "cli/webhook.md" {
		t.Fatalf("unexpected search result: %+v", searchRes)
	}

	// read
	readOut := tool.CallTool(`{"action":"read","path":"docs/cli/webhook.md","start_line":1,"end_line":10}`, nil)
	var readRes docsindex.ReadResult
	if err := json.Unmarshal([]byte(readOut), &readRes); err != nil {
		t.Fatalf("unmarshal read result: %v\nraw: %s", err, readOut)
	}
	if readRes.Path != "cli/webhook.md" || !strings.Contains(readRes.Content, "telegram webhook") {
		t.Fatalf("unexpected read result: %+v", readRes)
	}

	// Error cases
	for _, tc := range []struct {
		name string
		args string
		want string
	}{
		{"invalid json", `{not json`, "Error:"},
		{"missing action", `{}`, "Error:"},
		{"unknown action", `{"action":"delete"}`, "Error:"},
		{"search missing query", `{"action":"search"}`, "Error:"},
		{"read missing path", `{"action":"read"}`, "Error:"},
		{"read traversal", `{"action":"read","path":"../.env"}`, "Error:"},
		{"read missing doc", `{"action":"read","path":"cli/missing.md"}`, "Error:"},
	} {
		out := tool.CallTool(tc.args, nil)
		if !strings.HasPrefix(out, tc.want) {
			t.Errorf("%s: got %q, want prefix %q", tc.name, out, tc.want)
		}
	}
}

func TestDefaultToolReadsRootDocsAndWebUIReadmes(t *testing.T) {
	tool := New()

	for _, tc := range []struct {
		path        string
		wantPath    string
		wantContain string
	}{
		{"README.md", "README.md", "My AI Agent Well"},
		{"docs/README.md", "docs/README.md", "Myaaw"},
		{"webui/README.md", "webui/README.md", "SvelteKit"},
		{"docs/cli/webhook.md", "cli/webhook.md", "webhook"},
	} {
		rawArgs, _ := json.Marshal(map[string]any{
			"action":     "read",
			"path":       tc.path,
			"start_line": 1,
			"end_line":   25,
		})
		out := tool.CallTool(string(rawArgs), nil)
		var res docsindex.ReadResult
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("read %s failed to unmarshal: %v\nraw: %s", tc.path, err, out)
		}
		if res.Path != tc.wantPath {
			t.Errorf("read %s: path = %q, want %q", tc.path, res.Path, tc.wantPath)
		}
		if !strings.Contains(strings.ToLower(res.Content), strings.ToLower(tc.wantContain)) {
			t.Errorf("read %s: content missing %q", tc.path, tc.wantContain)
		}
	}
}
