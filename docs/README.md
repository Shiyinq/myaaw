# Myaaw Documentation

Start with the [main README](../README.md) for installation and a feature overview. This directory is grouped by topic: agents, provider integrations, CLI, API, channels, then generated references.

## Agents

| Document | Description |
| :--- | :--- |
| [Multi-Agent Guide](agents/multi-agent.md) | Registry, agent commands, per-agent config, channels, ports, and servers. |
| [External Agent Runtimes](agents/external-agents.md) | Running Claude Code, Codex, Antigravity (`agy acp`), OpenCode, DeepSeek Harness (`dsh`), Pi, Oh My Pi (`omp`), and custom ACP CLIs inside isolated Myaaw agents with bridged approvals and MCP ecosystem tools. |
| [Multi-Agent Group Chat](agents/groups.md) | Shared multi-agent rooms, delta context sync, autonomous `@mention` discussion, Reply vs. Quotes, and guardrails. |
| [Multi-Agent Teams & Kanban](agents/teams-and-kanban.md) | Cockpit Team delegation DAG, 1-hop `<team>` context, Kanban lifecycle & review gates, `~/.myaaw/shared/kanban/` workspaces, parallel tool approvals, and current limitations. |
| [Team & Agent Management](agents/team-management.md) | Root-direct orchestrator management via the `teams` tool (`mcp:myaaw:teams`), single-source `can_manage_team` eligibility in Cockpit Teams, multi-orchestrator subtree isolation, safe `clone_provider_from`, context `.md` guardrails, and live WebUI SSE sync. |
| [Agent Loop](agents/agent-loop.md) | `RunEvents` engine, transcript v2, compaction, tools, and retries. |
| [Agent Context](agents/context.md) | What the agent knows per turn, the `<userinfo>`/`<attached>` blocks, and prompt-cache safety. |
| [Agent Attachments](agents/attachments.md) | Delivering agent-produced files: the `@attach` contract, per-surface previews, validation and security, persistence, and rendering. |
| [Extra Messages](agents/extra-messages.md) | Rich display and interactive UI blocks (`extra_messages`): multi-media, carousels, buttons, quick replies, dynamic forms, checklists, interaction round-trips, locking, and channel rendering. |
| [Project Attachments](agents/attachment-project.md) | Project directories end-to-end: detection, signed preview API, static serving, sandboxed builds, cache, limits, and the WebUI card/drawer. |
| [Thinking Levels](agents/thinking.md) | Reasoning effort per provider: catalog data, resolver rules, and wire shapes for Gemini, OpenAI, DeepSeek, and ChatGPT. |
| [Cron & Heartbeat](agents/cron-heartbeat.md) | Scheduled jobs, heartbeat ticks, delivery targets, session pinning, and multi-agent isolation. |
| [Agent Skills](agents/skills.md) | `SKILL.md` skills, discovery, prompt injection, and data isolation. |
| [MCP & Custom Tools](agents/mcp-and-custom-tools.md) | MCP servers, custom CLI tools, `tools.json`, and hot reloading. |
| [Observability](agents/observability.md) | Traces, token and context usage, model cost, retention, and OTLP export. |
| [Tool Approvals](agents/approvals.md) | Approval policy, grants, channel/API flows, and CLI/control-plane management. |
| [Computer Use](agents/computer-use.md) | macOS desktop automation: screenshots, mouse/keyboard, permissions, and safety. |

### Agent protocol (A2A)

| Document | Description |
| :--- | :--- |
| [A2A Guide](agents/protocol/a2a.md) | Enable the endpoint, call another agent, and manage contacts. |
| [A2A Protocol](agents/protocol/a2a-protocol.md) | Data model, task lifecycle, methods, streaming, and storage. |
| [A2A Interop](agents/protocol/a2a-interop.md) | Local and cross-server connections, plus non-Myaaw peers. |
| [A2A Spec Compliance](agents/protocol/a2a-spec-compliance.md) | Validation against the A2A v1.0 specification. |

## Provider integrations

| Document | Description |
| :--- | :--- |
| [Provider Integration Guide](provider/README.md) | Comparison, per-agent configuration, authentication/billing boundaries, model discovery, and security. |
| [Gemini](provider/gemini.md) | Native REST chat, API keys, model filters, tools/thought signatures, images, and separate Live/STT/TTS configuration. |
| [OpenAI-compatible](provider/openai-compatible.md) | OpenAI/DeepSeek/gateways/local servers, base URLs, Chat Completions, model discovery, and compatibility limits. |
| [ChatGPT Subscription](provider/chatgpt-subscription.md) | OAuth lifecycle, credential rotation/storage, setup/API contracts, Responses streaming, limitations, quotas, and recovery. |

## CLI

| Document | Description |
| :--- | :--- |
| [CLI Reference](cli/README.md) | Global flags, command groups, and conventions. |
| [Onboarding](cli/onboard.md) | Agent name, provider, channels, webhook, heartbeat; interactive or headless. |
| [Agent](cli/agent.md) | `agent list/create/use/delete`, name rules, and what create writes. |
| [Runtime](cli/runtime.md) | `runtime list [--check-auth] [--json]` — host CLI detection, versions, auth readiness, and agent usage. |
| [Chat](cli/chat.md) | Interactive TUI, one-shot messages, sessions, models, and file attachments. |
| [Voice](cli/voice.md) | Real-time voice and the classic STT/TTS pipeline. |
| [Service Management](cli/service.md) | Server daemon lifecycle, status, logs, and ports. |
| [API](cli/api.md) | `api run/start/stop/restart/status`, `--host`, `--terminal`, daemon name, and ports. |
| [WebUI](cli/webui.md) | `webui install/run/start/stop/update/uninstall/open`, port, and control-plane URL. |
| [Cron](cli/cron.md) | Scheduled jobs: cron expressions, intervals, one-time runs, and history. |
| [Backup & Restore](cli/backup.md) | Per-agent archives, database snapshots, and verified restore. |
| [Providers](cli/provider.md) | LLM provider integrations and models. |
| [ChatGPT Subscription](cli/chatgpt-subscription.md) | Local browser OAuth, headless credential references, reconnect/disconnect, privacy, and plan quotas. |
| [Channels](cli/channel.md) | Telegram and Discord setup. |
| [Webhook](cli/webhook.md) | Telegram webhook management. |
| [Logs](cli/logs.md) | Interactive log viewer and filtering. |
| [Config](cli/config.md) | Validate and inspect configuration. |
| [Utilities](cli/utilities.md) | `status`, `doctor`, `codesign`, `computer`, `version`, `update`, and shell completion. |

## API

| Document | Description |
| :--- | :--- |
| [Default Ports](api/ports.md) | The `MEOW` (`6369`) T9 port family across WebUI, Control Plane, Agents, and Desktop, plus overrides and backward compatibility. |
| [API](api/api.md) | Per-agent HTTP API for chat, conversation events, and SSE streaming. |
| [Control Plane API](api/control-plane.md) | Unified multi-agent API used by web, desktop, and mobile clients (`--host` defaults to loopback). |
| [Web Terminal](api/terminal.md) | Browser shell into the API host: enablement, lifecycle, and security. |

## WebUI

| Document | Description |
| :--- | :--- |
| [Desktop App](ui/desktop.md) | Native Wails v3 desktop application: installation (macOS, Windows, Ubuntu), remote connections, cookie isolation, architecture, and building from source. |
| [Security](ui/security.md) | Threat model, loopback, transport, in-memory access tokens, `HttpOnly` refresh cookies, login management, CORS, terminal, and tunnel vs SSH. |
| [Remote Connection](ui/remote-connection.md) | Same-origin `/api` proxy, Server URL, Tailscale/Cloudflare/ngrok/SSH, CORS, and desktop proxy isolation. |
| [Auth Reverse Proxy & nginx Guide](ui/auth-proxy-nginx.md) | Configuring nginx (Cloudflare, ngrok, Tailscale) and `MYAAW_TRUSTED_PROXIES` for spoof-resistant login IPs, `Secure` refresh cookies, and SSE streaming. |
| [Myaaw Mascot Design Brief](mascot/mascot-brief.md) | The twelve cats, their seated and waving profile pictures, and the full-body and head-only movement library. |
| [Myaaw Mascot Image Catalog](mascot/image.md) | Direct public GitHub URLs for all 49 official mascot PNG files (family sheet, painted concepts, circular-crop profiles, and sitting paintings). |
| [Myaaw Mascot History](mascot/history.md) | The original portrait, the raised-paw logo, and the evolution of the current mascot family. |

## Channels

| Document | Description |
| :--- | :--- |
| [Channels](channels/README.md) | How each conversation channel handles incoming messages. |
| [Telegram](channels/telegram.md) | Message flow, group/topic rules, sessions, implemented vs notes. |
| [Discord](channels/discord.md) | Message flow, per-channel sessions, intents, permissions, implemented vs notes. |

## Generated references

- [Control plane Swagger](../internal/swagger/controlplane/)
- [Server Swagger](../internal/swagger/agent/)
