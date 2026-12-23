# Myaaw Tools Documentation

A comprehensive collection of tools for the Myaaw application, providing various functionalities for data management, web services, file operations, and more.

## Overview

The Myaaw Tools package contains a set of specialized tools that can be used within the Myaaw application. Each tool is designed to handle specific tasks and provides a standardized interface for integration.

## Available Tools

### 1. [File System Tool](./filesystem/README.md)

**Function**: `filesystem`

- Comprehensive file and directory management
- Security-restricted to allowed directories
- Multiple operations: read, write, edit, move, delete, search

### 2. [Python Execution Tool](./python/README.md)

**Function**: `python`

- Dynamic Python code execution
- Package installation support
- Temporary environment with input/output handling

### 3. [Bash Execution Tool](./bash/README.md)

**Function**: `bash`

- Execute bash commands
- Manage files and directories
- Run scripts and utilities

### 4. [Cron Tool](./cron/README.md)

**Function**: `cron`

- Manage scheduled jobs (list, add, remove, run, history)
- Supports Cron, Interval, and One-Time schedules
- Integration with messaging channels (Telegram, Discord)

### 5. [A2A Contact Tool](./contact/README.md)

**Function**: `a2a_contact`

- Manage the contact book and delegate tasks over the Agent2Agent (A2A) protocol
- Actions: `send` (delegate), `list`, `get` (contact + remote Agent Card capabilities), `add` (register a contact)
- Contacts live in `~/.myaaw/agents/<agent>/contacts.json`; see [A2A Guide](../../../docs/agents/protocol/a2a.md) and [A2A Interop Guide](../../../docs/agents/protocol/a2a-interop.md)

### 6. [A2A Input Tool](./a2ainput/README.md)

**Function**: `a2a_input`

- Ask an A2A caller for missing information and pause the task in `TASK_STATE_INPUT_REQUIRED` state
- Only available while handling an A2A task

### 7. [A2A Auth Request Tool](./a2aauth/README.md)

**Function**: `a2a_auth_request`

- Ask an A2A caller to authenticate/authorize and pause the task in `TASK_STATE_AUTH_REQUIRED` state
- Only available while handling an A2A task

### 8. [Extra Messages Tool](./extramessages/README.md)

**Function**: `extra_messages`

- Present rich display and interactive UI blocks alongside an answer: multi-file `media` (1–10 local or URL items), `carousel`, `buttons`, `quick_replies`, dynamic `form` (10 field types), `checklist`, `callout`, `summary`, and `link_preview`
- Atomic single-use locking and structured `<interaction>` round-trips across WebUI (DM & Group), Telegram, Discord, and CLI
- Reuses the `@attach(...)` local path sandbox; see [Extra Messages Guide](../../../docs/agents/extra-messages.md)

### 9. [Kanban Tool](./kanban/README.md)

**Function**: `kanban`

- Manage Cockpit Kanban projects and task cards for multi-agent Team delegation, subtasks (`parent_id`), default parallel execution (with agentic `blocked_by` self-blocking), review gates, and lateral teammate questions
- Works identically from native agents and external CLI runtimes via `myaaw mcp-bridge` (`mcp:myaaw:kanban`), writing directly to `~/.myaaw/controlplane/controlplane.db` (SQLite WAL)
- Auto-captures caller identity, `origin_chat_ref`, and `working_dir` from the active turn; see [Multi-Agent Teams & Kanban](../../../docs/agents/teams-and-kanban.md)

### 10. [Teams Tool](./teams/README.md)

**Function**: `teams`

- Dynamically exposed **only** to eligible Root-direct orchestrators (`user -> agent` edge + `team_nodes.can_manage_team = 1` in Cockpit Teams; hidden from `/app/tools`, ignores `tools.json`, and permanently excluded from `subagent`)
- Inspect agents and host runtimes/capabilities, provision/update/delete isolated agents (reusing `onboard.Initialize`/`Apply` and `AgentService.Delete` with safe secret-free `clone_provider_from`), manage safe `.md` context files (hard-blocking `SECURITY.md` and `BOOTSTRAP.md`), control daemons, and edit the caller's own team subtree (`SubtreeOf(caller)`)
- Works identically from native agents and external CLI runtimes via `myaaw mcp-bridge` (`mcp:myaaw:teams`), emitting `team.updated` and `agent.updated` outbox events for live WebUI Cockpit sync; see [Team & Agent Management](../../../docs/agents/team-management.md)

### 11. [Myaaw Docs Tool](./myaawdocs/README.md)

**Function**: `myaaw_docs`

- Read-only, offline search (`search`), directory listing (`list`), and windowed reader (`read`) over the official Myaaw Markdown documentation embedded directly in the binary (`myaaw.DocsFS`)
- Weighted BM25-lite search with fence-aware Markdown sectioning, compound/sub-token indexing, and 24 KB line-aligned reads; includes the official mascot artwork URL catalog (`mascot/image.md`) without embedding PNG binaries
- Enabled and auto-allowed by default (`defaultApprovalsAllow`), toggleable per agent in `/app/tools`, and exposed to external CLI runtimes via `myaaw mcp-bridge` (`mcp:myaaw:myaaw_docs`)

## Tool Integration

### Factory Pattern

All tools implement the `ToolsFactory` interface:

```go
type ToolsFactory interface {
    CallTool(arguments string) string
}
```

### Tool Registration

Tools are registered in the `toolsMap` within `NewTools()`:

```go
toolsMap: map[string]ToolsFactory{
    "bash":       bash.NewBashTool(),
    "filesystem": filesystem.NewFileSystemTool(),
    "python":     python.NewPythonTool(),
}
```

## Configuration

### Environment Variables

Some tools require environment variables:

- **Tavily Tool**: `TAVILY_API_KEY` - API key for Tavily search service

### Data Storage

Tools with persistent data store files in the `data/` directory:

- **Notes**: `data/notes/`
- **Cash Flow**: `data/cashflow/cashflow.json`
- **Calendar**: `data/calendar/calendar.json`

### Security

- **File System Tool**: Restricted to `~/myaaw_home` directory
- **Python Tool**: Temporary execution environment
- **All Tools**: Input validation and error handling

## Usage Examples

### Basic Tool Call

```go
result := NewTools("bash", `{"command": "echo 'Hello World'"}`)
```

### Tool with Complex Parameters

```go
result := NewTools("python", `{
    "code": "print('Hello World')",
    "packages": ["requests"]
}`)
```

## Error Handling

All tools provide comprehensive error handling:

- **Input Validation**: Validates required parameters
- **JSON Parsing**: Handles malformed JSON input
- **External API Errors**: Manages network and API failures
- **File System Errors**: Handles file operations gracefully
- **Security Violations**: Prevents unauthorized access

## Performance Considerations

- **Local Tools**: Fast execution with minimal overhead
- **API Tools**: Subject to external service availability and rate limits
- **File Operations**: Efficient JSON file handling
- **Python Execution**: Temporary environment with automatic cleanup

## Security Features

- **Input Sanitization**: All user inputs are validated
- **Path Restrictions**: File system access is limited to safe directories
- **Temporary Execution**: Python code runs in isolated environments
- **Error Message Sanitization**: Prevents information leakage
- **No System Access**: Tools cannot access system-level resources

## Best Practices

### Tool Selection

- Choose the most appropriate tool for your task
- Consider performance implications for API-based tools
- Use local tools for sensitive data operations

### Error Handling

- Always handle tool execution errors
- Validate tool responses before processing
- Implement fallback mechanisms for critical operations

### Data Management

- Regular backups of tool data files
- Monitor storage usage for persistent tools
- Clean up temporary data when appropriate

### Security

- Validate all tool inputs
- Use appropriate permissions for file operations
- Monitor tool usage for security concerns

## Development

### Adding New Tools

1. Create a new directory in `internal/agent/tools/`
2. Implement the `ToolsFactory` interface
3. Add tool registration in `tools.go`
4. Update `tools.json` with tool schema
5. Create comprehensive documentation

### Tool Testing

- Unit tests for individual tool functions
- Integration tests for tool interactions
- Error condition testing
- Performance benchmarking

## License

This tools package is part of the Myaaw application and follows the same licensing terms.
