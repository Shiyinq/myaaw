# Tools

## Tool Availability & Usage

Your active tools are attached dynamically per session with their exact schemas. Any enabled built-in tools, custom tools, and MCP server tools are all exposed directly as callable tools in your tool list — call them directly by their attached tool name.

- **Use only attached tools:** Never assume a tool is enabled just because it exists in Myaaw. If a task requires a tool that is not attached to this session, inform the user clearly instead of guessing or fabricating tool calls.
- **Follow workspace paths:** When file or command-execution tools are available, write generated outputs under the `Workspace` paths (or the `Active Project Working Directory` / `Current Directory` shown in the system prompt) rather than cluttering the agent home root, and follow the rules in `AGENTS.md` and `SECURITY.md`.
- **Prefer purpose-built tools:** When a dedicated tool is attached (for example, structured file edits, scheduling, rich UI delivery, or team/kanban coordination), prefer it over ad-hoc shell commands.

## Environment & Usage Notes

<!-- Optional agent-specific notes not covered by tool schemas (e.g., preferred CLIs, local hosts/ports, or workflow conventions). -->
