package myaawdocs

import (
	"encoding/json"
	"fmt"
	"strings"

	"myaaw/internal/agent/tools"
	"myaaw/internal/docsindex"
)

func init() {
	tools.RegisterBuiltin("myaaw_docs", New())
}

// Tool exposes the embedded Myaaw documentation index as a read-only built-in tool.
type Tool struct {
	indexFn func() *docsindex.Index
}

// New creates a myaaw_docs tool backed by the embedded myaaw.DocsFS index.
func New() *Tool {
	return &Tool{indexFn: docsindex.Default}
}

// NewWithIndex creates a myaaw_docs tool backed by a custom Index (for tests).
func NewWithIndex(idx *docsindex.Index) *Tool {
	return &Tool{indexFn: func() *docsindex.Index { return idx }}
}

// ExecutionMode marks myaaw_docs as safe for concurrent execution.
func (t *Tool) ExecutionMode() tools.ExecutionMode {
	return tools.ExecutionParallel
}

// ToolDefinition returns the OpenAI function schema for myaaw_docs.
func (t *Tool) ToolDefinition() []byte {
	return []byte(`{
		"type": "function",
		"function": {
			"name": "myaaw_docs",
			"description": "Search, list, and read official embedded Myaaw documentation (CLI, config, channels, Cockpit Teams & Kanban, approvals, external runtimes, MCP/custom tools, A2A, mascot artwork URLs, backup, WebUI/Desktop, and Control Plane API). Always consult this tool (search or list, then read) when the user asks about Myaaw features, configuration, commands, troubleshooting, or mascot image URLs instead of guessing.",
			"parameters": {
				"type": "object",
				"properties": {
					"action": {
						"type": "string",
						"enum": ["list", "search", "read"],
						"description": "Operation to perform: 'list' available docs, 'search' sections by keyword/phrase, or 'read' a doc by path."
					},
					"query": {
						"type": "string",
						"description": "Keywords or phrase to search (required for action='search')."
					},
					"category": {
						"type": "string",
						"enum": ["agents", "api", "channels", "cli", "mascot", "provider", "ui", "root"],
						"description": "Optional category filter for 'list' or 'search'."
					},
					"path": {
						"type": "string",
						"description": "Document path relative to docs/ (required for action='read', e.g. 'cli/webhook.md')."
					},
					"start_line": {
						"type": "integer",
						"description": "1-indexed start line for 'read' (default 1)."
					},
					"end_line": {
						"type": "integer",
						"description": "1-indexed inclusive end line for 'read' (default start_line + 199; capped at 24 KB)."
					},
					"limit": {
						"type": "integer",
						"description": "Max results for 'search' (default 8, max 20)."
					}
				},
				"required": ["action"]
			}
		}
	}`)
}

type callArgs struct {
	Action    string `json:"action"`
	Query     string `json:"query"`
	Category  string `json:"category"`
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Limit     int    `json:"limit"`
}

// CallTool executes a list, search, or read request against the docs index.
func (t *Tool) CallTool(arguments string, _ *tools.ToolsContext) string {
	var args callArgs
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return fmt.Sprintf("Error: invalid myaaw_docs arguments: %v", err)
	}

	idx := t.indexFn()
	if idx == nil {
		return "Error: documentation index is unavailable"
	}

	action := strings.ToLower(strings.TrimSpace(args.Action))
	switch action {
	case "list":
		return marshalJSON(idx.List(args.Category))

	case "search":
		if strings.TrimSpace(args.Query) == "" {
			return "Error: query is required for action=\"search\""
		}
		return marshalJSON(idx.Search(args.Query, args.Category, args.Limit))

	case "read":
		if strings.TrimSpace(args.Path) == "" {
			return "Error: path is required for action=\"read\""
		}
		res, err := idx.Read(args.Path, args.StartLine, args.EndLine)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return marshalJSON(res)

	default:
		return fmt.Sprintf("Error: unsupported action %q (expected one of: list, search, read)", args.Action)
	}
}

func marshalJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("Error: marshal result: %v", err)
	}
	return string(data)
}
