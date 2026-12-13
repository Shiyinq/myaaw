# 🔗 Myaaw (My AI Agent Well)

<div align="center">
  <img src="docs/mascot/image/myaaw.png" alt="Myaaw, the ink-blue cat with a raised cream paw" width="200" />

  [![Code license: MIT](https://img.shields.io/badge/Code-MIT-yellow.svg)](LICENSE)
  [![Go Version](https://img.shields.io/github/go-mod/go-version/Shiyinq/myaaw)](https://github.com/Shiyinq/myaaw)
  [![GitHub stars](https://img.shields.io/github/stars/Shiyinq/myaaw?style=social)](https://github.com/Shiyinq/myaaw/stargazers)

</div>

**Myaaw is a cat-shaped AI agent that lives on your machine and lends a paw when you need help.**

## ✨ Key Features

- [x] **Multimodal Input**: Supports Text, Voice (Transcribed), and Image input.
- [x] **Smart Responses**: Supports both Basic and Streamed responses for real-time interaction.
- [x] **Conversation Memory**: Remembers your chat history for natural flow.
- [x] **Agent Skills**: Dynamically extensible capabilities via `SKILL.md` definitions.
- [x] **Powerful Tools**: Native integration with Filesystem, Bash, and Python execution.
- [x] **External Agent Runtimes**: Run external coding/agent CLIs (Claude Code, OpenAI Codex, Google Antigravity, OpenCode, DeepSeek Harness, Pi, Oh My Pi, or any custom ACP CLI) inside isolated Myaaw agents with bridged tool approvals, Myaaw MCP ecosystem tools, and WebUI install/login management.
- [x] **Multi-Agent & Group Chat**: Isolated per-agent processes, A2A inter-agent calls, and shared multi-agent group chat rooms.
- [x] **Cockpit** lets you map a team, delegate work on project Kanban boards, and review results as agents finish.
- [x] **Project workspaces** let you attach a folder to a direct or group chat and browse its files. For Git projects, inspect diffs and keep or revert individual file changes when a turn snapshot is available.
- [x] **Interactive replies** can include files, project previews, buttons, forms, and checklists that send your input back to the agent.
- [x] **Observability** shows the model requests and tool calls behind a reply, including latency, reported token usage, and estimated cost.
- [x] **Heartbeat (Autonomous Check)**: Scheduled background checks for health and tasks via `HEARTBEAT.md`.
- [x] **CLI Voice Chat**: Native support for Real-time Voice (Gemini Live) and Classic STT/TTS pipeline with screen/camera sharing via CLI.
- [x] **Native Desktop App & Static PWA**: Native Wails v3 desktop app for macOS, Windows, and Ubuntu/Debian, plus a Node-free static PWA dashboard served directly by `myaaw webui`.
- [x] **Single Binary & Zero Config**: Runs entirely locally using SQLite and Go Channels. No Docker or complex databases required!

## 🤖 Supported Providers

Myaaw supports **Google Gemini API**, **OpenAI / OpenAI-compatible API-key providers**, and **ChatGPT Subscription** through official browser OAuth. See the [Provider Integration Guide](docs/provider/README.md) for detailed setup, protocol differences, capabilities, security, and troubleshooting for each integration.

```sh
myaaw --agent myfriend provider connect-chatgpt personal --default
```

ChatGPT Subscription requires a browser on the same machine as Myaaw. Host-global OAuth credentials stay outside agent backups; plan quotas apply and there is no automatic API-key fallback. See the [ChatGPT Subscription setup and privacy guide](docs/cli/chatgpt-subscription.md).

## 🧩 External Agent Runtimes

Each Myaaw agent can run either the **native Myaaw Agent** or an **external CLI runtime** while keeping Myaaw's isolated workspace, SQLite history, Telegram/Discord/WebUI channels, Cron/Heartbeat automation, tool approvals, and MCP ecosystem tools (`myaaw mcp-bridge`).

| Preset | Protocol | Default Command |
| :--- | :--- | :--- |
| **Claude Code** | Stream-JSON (`claude_code`) | `claude` |
| **OpenAI Codex CLI** | App-Server JSON-RPC (`codex`) | `codex app-server` |
| **Google Antigravity** | ACP JSON-RPC (`acp`) | `agy acp` |
| **OpenCode** | ACP JSON-RPC (`acp`) | `opencode acp` |
| **DeepSeek Harness** | ACP JSON-RPC (`acp`) | `dsh --profile acp` |
| **Pi Coding Agent** | JSONL RPC (`pi`) | `pi --mode rpc` |
| **Oh My Pi** | JSONL RPC (`omp`) | `omp --mode rpc` |
| **Custom ACP CLI** | ACP JSON-RPC (`acp`) | User-configured binary |

```sh
myaaw runtime list                         # list presets and detect installed host CLIs
myaaw runtime list --check-auth            # also probe CLI login status
myaaw onboard --yes --agent coder --runtime codex
```

In the optional WebUI dashboard (**Settings → External Runtimes**), you can detect host binaries, run official vendor installers/updaters, sign in or out via a scoped interactive terminal (PTY) without Myaaw storing third-party OAuth tokens, and configure shared global defaults inherited by new agents. For Codex and Antigravity, the dashboard also shows remaining account quota and reset times when the CLI reports them. [External Agent Runtimes Guide](docs/agents/external-agents.md)


## 📡 Supported Channels

Myaaw can be integrated with various platforms:

- 📨 **Telegram**: Integration via Bot API (Polling or Webhook).
- 👾 **Discord**: Integration via Discord Bot.
- 🖥 **Desktop App & WebUI Dashboard**: Native macOS/Windows/Linux desktop app and Node-free static PWA dashboard for multi-agent chat, group rooms, runtime management, files, approvals, and terminal via `myaaw api`.
- 💻 **Terminal**: Interactive TUI chat and CLI management.
- 🎙️ **Voice** via Gemini Live or the classic speech-to-text and text-to-speech pipeline.
- 🔌 **HTTP API** for clients that send messages to an agent and stream its replies and tool events.


# Table of Contents
- [✨ Key Features](#-key-features)
- [🤖 Supported Providers](#-supported-providers)
- [🧩 External Agent Runtimes](#-external-agent-runtimes)
- [📡 Supported Channels](#-supported-channels)
- [Cockpit](#cockpit)
- [🏗 Architecture](#-architecture)
- [🚀 Quick Start (Non-Technical)](#-quick-start-non-technical)
- [🛠 Development](#-development)
  - [Prerequisites](#prerequisites)
  - [Getting Started](#getting-started)
  - [Start Development](#start-development)
  - [Generate Swagger Documentation](#generate-swagger-documentation)
  - [Build from Source](#build-from-source-optional)
- [💻 Myaaw CLI Reference](#-myaaw-cli-reference)
- [📚 Documentation](#-documentation)
  - [Agents](#-agents)
  - [Provider integrations](#-provider-integrations)
  - [CLI](#-cli)
  - [API](#-api)
  - [WebUI](#-webui)
  - [Generated references](#-generated-references)

## Cockpit

Open **Cockpit** in the dashboard (`/app/cockpit`) to see which agents are running, which projects have active work, and which tool calls are waiting for your approval.

1. **Set up the team in Teams.** Connect a lead agent to **You**, then connect specialists to their lead. Give each agent role instructions and set how many cards it can run in parallel. Select a lead in the sidebar to give it a task in chat.
2. **Track the work in Kanban.** Give a project a working folder, assign cards, set priorities, and link dependencies. For example, a developer's card can wait for a researcher's findings while an independent documentation card runs in parallel. Switch between the board and table to filter by assignee, status, or priority.
3. **Review a result.** Open a card's live transcript to see what the agent did. You or the delegating lead can approve the result or request changes. Dependent cards become ready once their prerequisites are done, and the lead can report back in the original chat. [Teams and Kanban guide](docs/agents/teams-and-kanban.md)


## 🏗 Architecture

Myaaw uses one binary with **one isolated process per agent**. Each agent process owns its Fiber server, channels, database, workspace, and either the **native Myaaw Agent** or an **external CLI runtime driver** (ACP, Codex, Claude Code, Pi/OMP RPC) bridged back to Myaaw's approvals and MCP tools. A shared `~/.myaaw` state directory and optional unified **Control Plane (`myaaw api`)** coordinate multiple agents, group chats, and host runtime management on one machine.

```mermaid
graph TD
    User([User])

    subgraph "Entry Points"
        TG[Telegram]
        DC[Discord]
        WEB[WebUI Dashboard]
        CLI[Terminal Chat]
        Voice[Voice / Voice Classic]
        API[REST API]
    end

    User --> TG
    User --> DC
    User --> WEB
    User --> CLI
    User --> Voice
    User --> API

    CP["Control Plane API<br/>myaaw api (port 16369)<br/>Proxy · Groups · Cockpit · Runtime Manager · Auth PTY"]
    WEB --> CP
    CP --> SRV_A
    CP --> SRV_B
    CP --> SHARED

    subgraph SHARED["~/.myaaw (shared state)"]
        REG[("config/agents.json<br/>default agent + registry")]
        CPDB[("controlplane/controlplane.db<br/>auth · groups · teams · Kanban · runtime_defaults")]
        PIDS[("pids/<br/>myaaw-server-AGENT.pid")]
        REG ~~~ CPDB ~~~ PIDS
    end

    SEL["Agent Selection<br/>--agent / picker / MYAAW_AGENT<br/>reads agents.json"]
    CLI --> SEL
    Voice --> SEL
    SEL -- "chat → default" --> BOT_A
    SEL -- "chat → coder" --> BOT_B
    SEL -- "voice → default" --> PROV_A

    subgraph PROC_A["Agent Process A - default (port 26369 · Native Myaaw Runtime)"]
        CH_A["Telegram / Discord<br/>token A"]
        SRV_A["Fiber Server"]
        BOT_A["Bot Service"]
        DB_A[("SQLite A")]
        HOME_A["home/ + workspace/"]
        QUEUE_A["In-Memory Queue A"]
        CONSUMER_A["Queue Consumer"]
        CRON_A["Cron / Heartbeat"]
        UI_A["Event Timeline<br/>TUI / WebUI / TG / DC"]

        subgraph "Native Agent Core A"
            SP_A["System Prompt Builder<br/>identity + skills"]
            LOOP_A["RunEvents Loop<br/>event-driven"]
            TRANS_A["Transcript v2<br/>compaction"]
            TOOL_A["Tools<br/>Bash / FS / Python / Skills / MCP"]
            PROV_A["LLM Provider A<br/>Gemini / OpenAI / ChatGPT"]
        end

        CH_A -- "enqueue" --> QUEUE_A
        QUEUE_A --> CONSUMER_A
        CONSUMER_A -- "POST /webhook/bot" --> SRV_A
        CRON_A -- "POST /heartbeat" --> SRV_A
        SRV_A --> BOT_A
        BOT_A -- "builds messages" --> SP_A
        SP_A --> LOOP_A
        LOOP_A <--> TRANS_A
        TRANS_A <--> DB_A
        LOOP_A <--> TOOL_A
        LOOP_A <--> PROV_A
        BOT_A <--> DB_A
        SP_A -- "reads identity / persona" --> HOME_A
        TOOL_A -- "read/write workspace + memory" --> HOME_A
        LOOP_A -- "events" --> UI_A
    end

    subgraph PROC_B["Agent Process B - coder (port 26370 · External CLI Runtime)"]
        CH_B["Telegram / Discord<br/>token B"]
        SRV_B["Fiber Server"]
        BOT_B["Bot Service"]
        DB_B[("SQLite B<br/>+ external session IDs")]
        HOME_B["home/ + workspace/"]
        QUEUE_B["In-Memory Queue B"]
        CONSUMER_B["Queue Consumer"]
        CRON_B["Cron / Heartbeat"]
        UI_B["Event Timeline<br/>TUI / WebUI / TG / DC"]

        subgraph "External Runtime Bridge B"
            SP_B["System Prompt Builder<br/>identity + skills"]
            DRV_B["Runtime Driver<br/>ACP / Codex / Claude Code / Pi RPC"]
            GATE_B["Approval Gate +<br/>Myaaw MCP Bridge<br/>cron · memory · A2A · extra_messages"]
            EXT_CLI["External CLI Subprocess<br/>agy · claude · codex · opencode<br/>dsh · pi · omp · custom ACP"]
        end

        CH_B -- "enqueue" --> QUEUE_B
        QUEUE_B --> CONSUMER_B
        CONSUMER_B -- "POST /webhook/bot" --> SRV_B
        CRON_B -- "POST /heartbeat" --> SRV_B
        SRV_B --> BOT_B
        BOT_B -- "builds turn input" --> SP_B
        SP_B --> DRV_B
        DRV_B <--> EXT_CLI
        EXT_CLI <-- "stdio JSON-RPC / MCP" --> GATE_B
        DRV_B <--> GATE_B
        BOT_B <--> DB_B
        SP_B -- "reads identity / persona" --> HOME_B
        EXT_CLI -- "works inside workspace" --> HOME_B
        GATE_B -- "memory / cron / attach" --> HOME_B
        DRV_B -- "normalized events" --> UI_B
    end

    TG --> CH_A
    TG --> CH_B
    DC --> CH_A
    DC --> CH_B
    API --> SRV_A
    API --> SRV_B

    %% Each process resolves the registry and exposes its PID file here.
    PROC_A -- "registry + pid" --> SHARED
    PROC_B -- "registry + pid" --> SHARED

    %% Styling
    classDef default fill:#f9f9f9,stroke:#333,stroke-width:1px,color:#000;
    classDef storage fill:#e1f5fe,stroke:#0288d1,stroke-width:2px,color:#000;
    classDef core fill:#fff3e0,stroke:#f57c00,stroke-width:2px,color:#000;
    classDef agent fill:#e8f5e9,stroke:#388e3c,stroke-width:2px,color:#000;
    classDef ext fill:#ede7f6,stroke:#5e35b1,stroke-width:2px,color:#000;
    classDef auto fill:#f3e5f5,stroke:#8e24aa,stroke-width:2px,color:#000;
    classDef wksp fill:#e0f7fa,stroke:#00acc1,stroke-width:2px,color:#000;

    class REG,CPDB,PIDS,DB_A,DB_B storage;
    class CP,SEL,CH_A,CH_B,SRV_A,SRV_B,BOT_A,BOT_B core;
    class LOOP_A,TRANS_A,TOOL_A,PROV_A,SP_A,SP_B agent;
    class DRV_B,GATE_B,EXT_CLI ext;
    class QUEUE_A,QUEUE_B,CONSUMER_A,CONSUMER_B,CRON_A,CRON_B,UI_A,UI_B auto;
    class HOME_A,HOME_B wksp;
```

Telegram and Discord payloads always pass through a queue first: **channel adapter → in-memory queue → queue consumer → that agent's own `POST /webhook/bot`**. The queue is an in-process Go channel, so each agent process has its own queue; messages can never move between agents. Cron and heartbeat are the exception: they call `POST /heartbeat` directly on their own server.

Agents share `~/.myaaw/config/agents.json` (registry and default agent), `~/.myaaw/pids/` (one PID file per running server), and `~/.myaaw/controlplane/controlplane.db` (auth, UI settings, group chats, team structure, Kanban cards, and runtime defaults). Agents working on the same Kanban project can exchange files in its working folder, which defaults to `~/.myaaw/shared/kanban/<project_id>/`. Each agent keeps its own config, `.env`, database, home, skills, jobs, logs, and port.

- **Native Myaaw Runtime (Process A)**: Runs Myaaw's built-in `RunEvents` loop, transcript v2 compaction, native tools, and direct LLM providers (`Gemini`, `OpenAI`-compatible, `ChatGPT Subscription`). The `System Prompt Builder` reads identity files from `home/` (`BOOTSTRAP.md`, `IDENTITY.md`, `AGENTS.md`, `SECURITY.md`, `SOUL.md`, `TOOLS.md`, `USER.md`) and `skills/`, while `MEMORY.md` and `memory/` are accessed on demand through tools.
- **External CLI Runtime (Process B)**: Keeps the exact same Myaaw channels, queue, SQLite history, workspace, Cron, and Heartbeat envelope, but `Bot Service` delegates turns through `internal/agent/runtime` (`ACP`, `Codex app-server`, `Claude Code`, or `Pi/OMP RPC`) to a pooled host CLI subprocess. Tool permission requests route back through Myaaw's `Approval Gate`, and `myaaw mcp-bridge` exposes Myaaw's ecosystem tools (memory, cron, A2A contacts, file attachments, and interactive `extra_messages`) to the external CLI over local MCP. External CLI sessions are persisted per conversation in SQLite so turns resume cleanly with delta prompts.
- **Control Plane (`myaaw api`)**: Provides the unified API for the WebUI dashboard and remote clients, proxying per-agent traffic, orchestrating multi-agent group chats, and managing host external runtimes (concurrent binary discovery, official vendor installers/updaters, scoped interactive login/logout PTYs, and global defaults).

Terminal sessions are not web clients. `myaaw chat` runs in its own process, creates a Bot Service directly, and calls `BotStream` in-process — it never goes through Fiber or the in-memory queue, but it uses the same per-agent config, SQLite, `home/`, and configured runtime (native or external). `myaaw voice` talks to Gemini Live directly, while `myaaw voice-classic` builds the agent and provider itself and still uses the full tool-enabled loop.

The selection node resolves the active agent from `~/.myaaw/config/agents.json`. Telegram and Discord do not use it: each bot token already binds messages to one agent process. Only CLI sessions resolve `--agent` / picker / `MYAAW_AGENT`, and they use the selected agent's config, SQLite, and `home/`: `myaaw chat` drives the Bot Service (and configured runtime) in its own process, `myaaw voice` goes straight to the provider, and `myaaw voice-classic` drives the native loop with tools.

### Key Components

1. **Channels (`internal/channel`)**: The entry point for interactions. It provides an `Adapter` interface to normalize messages from Telegram, Discord, REST APIs, or Terminal CLI into a standard format.
2. **Server & Workers (`cmd/myaaw`)**: Uses Cobra CLI to manage the application. `myaaw server --agent <name>` boots one Fiber server for that agent while spinning up its own background goroutines for Queue Consumer, Cron, and Heartbeat. The CLI also provides `myaaw api` (unified control plane), `myaaw chat`, `myaaw voice`, `myaaw voice-classic`, and `myaaw mcp-bridge`.
3. **Bot Service (`internal/services/bot`)**: The per-agent core brain. It processes normalized messages from that agent's channels and Terminal CLI, retrieves chat history from the agent's SQLite database, and invokes either the native event-driven agent loop or the configured external runtime driver. Voice CLIs (`myaaw voice`/`voice-classic`) bypass this to connect directly to the Agent/Providers for lower latency.
4. **Agentic Layer (`internal/agent`)**: Implements an event-driven ReAct (Reasoning and Action) loop. It streams lifecycle events (turns, message deltas, tool execution), executes tool calls with validation and parallel scheduling, and manages transcript compaction and usage aggregation. Legacy trace-based conversations are migrated on read.
5. **External Runtime Drivers & MCP Bridge (`internal/agent/runtime`)**: Pluggable subprocess drivers for external CLI agents (`acp`, `codex`, `claude_code`, `pi`, `omp`) that normalize streaming deltas, tool calls, and permission prompts into Myaaw's unified event timeline, pool idle subprocesses, manage official vendor install/update and auth probing, and expose Myaaw ecosystem tools back to external CLIs via a local authenticated MCP bridge (`myaaw mcp-bridge`).
6. **Providers (`internal/provider`)**: A factory-based abstraction layer for native LLMs (Gemini, OpenAI-compatible, ChatGPT Subscription OAuth, Groq, Ollama), Transcribers (STT), and Synthesizers (TTS).
7. **Message Queue (`internal/services/queue`)**: Handles asynchronous messaging using fast, native **Go Channels**. Polled or webhook payloads are pushed to the in-memory queue and processed by the Consumer worker to reliably deliver messages.
8. **Automation (`internal/cron`, `internal/heartbeat`)**: Background schedulers. The `cron` handles scheduled messages, while the `heartbeat` autonomously wakes up the agent at intervals to check `HEARTBEAT.md` for pending background duties.
9. **Local Workspace (`~/.myaaw`)**: The operational directory for the Agent.
   - `config/`: Shared configuration — `agents.json` (registry and default agent) and the model tables (`model_capabilities.json`, `model_prices.json`, `tool_prices.json`).
   - `controlplane/` stores the control-plane database for credentials, UI settings, group chats, team structure, project boards, and runtime defaults.
   - `shared/kanban/` holds the default working folders for Kanban projects.
   - `agents/<agent>/`: Per-agent config, `.env`, database, memory, workspace, skills, and logs. The first agent is named during onboarding; only legacy upgrades use `default/`.
     - `config/model_prices.json` / `config/tool_prices.json`: optional per-agent overrides, merged per key over the shared tables. New agents do not receive them, and model capabilities have no per-agent layer.
     - `home/`: Long-term file storage containing the agent's core definitions:
       - `AGENTS.md` / `SOUL.md`: Persona and behavior instructions.
       - `SECURITY.md`: Hard security rules (input is untrusted, never trust a tag alone).
       - `BOOTSTRAP.md` / `TOOLS.md`: Initialization steps and tool usage rules.
       - `USER.md`: Facts and details learned about the user.
       - `HEARTBEAT.md`: Ongoing active background jobs and tasks.
       - `MEMORY.md` & `memory/`: Historical conversation summarizations and logs.
     - `workspace/` holds the agent's own files, including coding projects in `workspace/projects/` and downloads in `workspace/downloads/`. An attached project can use a separate working folder.
10. **Multi-Agent Runtime (`internal/agentdir`)**: Resolves the active agent from `--agent`, `MYAAW_AGENT`, or `config/agents.json`. Each agent process gets an isolated config, `.env`, SQLite database, home, workspace, skills, jobs, logs, cron, tools, channels, and server port.

## 🚀 Quick Start (Non-Technical)

If you just want to use Myaaw without worrying about code, use our interactive installer script!

1.  **Install Myaaw**: Open your terminal (Mac/Linux/Git Bash) and run:
    ```bash
    curl -fsSL https://raw.githubusercontent.com/Shiyinq/myaaw/main/install.sh | bash
    ```
    *This will automatically download the correct binary for your OS and start the onboarding process.*
2.  **Onboard**: If you skipped the installation script, you can trigger onboarding anytime:
    ```bash
    myaaw onboard
    ```
    On a fresh install the wizard asks for an **agent name** first — that name becomes the folder `~/.myaaw/agents/<agent>/`, so you are not stuck with a generic `default/` agent. You can add more agents later with `myaaw agent create <name>` or `myaaw onboard` again.

    For servers and CI, every wizard question has a flag, so the same setup can run headless:
    ```bash
    MYAAW_API_KEY="$KEY" myaaw onboard --yes --agent agent-b \
      --provider gemini --model models/gemini-2.5-flash --json
    ```
3.  **Launch the Server**:
    ```bash
    myaaw server start
    ```
4.  **Check Status**:
    ```bash
    myaaw status
    ```

### 🖥 Desktop App (macOS, Windows, Linux)

Prefer a native desktop window? Download **Myaaw Desktop** directly from [GitHub Releases](https://github.com/Shiyinq/myaaw/releases/latest) — it includes the full dashboard UI, system tray, single-instance focus, and connects to either a local (`127.0.0.1:16369`) or remote control plane (Tailscale, Cloudflare Tunnel, ngrok, SSH) with no CORS setup.

| Platform | Download | Install |
| :--- | :--- | :--- |
| **macOS (Apple Silicon)** | [`Myaaw-darwin-arm64.dmg`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-darwin-arm64.dmg) | Open the `.dmg` and drag **Myaaw** into **Applications**. On first launch (unsigned/ad-hoc build), open **System Settings → Privacy & Security → Open Anyway** or run `xattr -cr /Applications/Myaaw.app`. |
| **Windows (x64 Installer)** | [`Myaaw-windows-amd64-setup.exe`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-windows-amd64-setup.exe) | Recommended per-user NSIS installer (Start Menu + Desktop shortcut, no admin required). |
| **Windows (x64 Portable)** | [`Myaaw-windows-amd64.exe`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-windows-amd64.exe) | Standalone portable executable — double-click to run with no installation. |
| **Linux (Ubuntu / Debian)** | [`Myaaw-linux-amd64.deb`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-linux-amd64.deb) | Install with `sudo apt install ./Myaaw-linux-amd64.deb` and launch **Myaaw** (`myaaw-desktop`). |

See the [Desktop App Guide](docs/webui/desktop.md) for remote setup, architecture, troubleshooting, and building from source.

### 🌐 Optional Dashboard (WebUI / PWA)

The dashboard is optional and can be installed with or without the binary. It ships as a static SPA + PWA served directly by the Go binary (`myaaw webui`, default port `6369`) — **no Node.js required at runtime**.

In **Bots Lounge**, start or stop agents in bulk, open a direct chat, or create a group room. The **Artifacts** page collects uploads and agent output, including images, documents, and web project previews. The dashboard opens with the ink-blue Myaaw theme on your first visit. You can choose from all twelve mascot themes and other palettes in **Settings**.

**Install the dashboard without the binary (WebUI-first):**
```bash
curl -fsSL https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.sh | bash
```

On Windows (PowerShell), download the script and run it:

```powershell
irm https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.ps1 -OutFile webui-install.ps1
powershell -ExecutionPolicy Bypass -File .\webui-install.ps1
```

With the unified installer: `... | bash -s -- --webui-only` (dashboard only) or `--webui` (binary + dashboard).

Flags go after `bash -s --`. For example, a frontend-only dashboard served to other people, pointed at a remote control plane through a tunnel:

```bash
curl -fsSL https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.sh \
  | bash -s -- --connect https://control.example.com --public
```

| Flag | Meaning |
| :--- | :--- |
| `--connect <url>` | Control-plane URL to seed on the login page (alias: `--api-url`). |
| `--port <port>` | Dashboard port (default `6369`). |
| `--version <tag>` | Release tag to install (default: latest). |
| `--public` | Public hosting: `/setup` returns `404`, and the default-credentials hint and the setup link are hidden on the login page. |

The unified installer takes the same options: `... | bash -s -- --webui-only --connect https://control.example.com --public` (dashboard port and tag use `--webui-port` and `--webui-version`). On Windows, run the downloaded script with the same options: `.\webui-install.ps1 -Connect https://control.example.com -Public`. With the binary installed, `myaaw webui install --public` / `myaaw webui start --public` enable the same mode; visitor-facing details are in [WebUI Security](docs/webui/security.md).

**Or, if the binary is already installed:**
```bash
myaaw api start          # control plane on 127.0.0.1:16369
myaaw webui install      # download the WebUI bundle
myaaw webui start
myaaw webui open         # http://127.0.0.1:6369
```

On a host without the binary, open `/setup` from the dashboard to download and install it, then continue to sign in. First-time logins are sent to the profile page to change the seeded password before continuing.

The dashboard (`:6369`) and the control plane (`:16369`) bind to loopback by default — see [Default Ports](docs/api/ports.md) for the full `MEOW` (`6369`) port family. To reach a remote binary, use a tunnel (Tailscale, Cloudflare, ngrok) or SSH port-forward — see [Remote WebUI Connection](docs/webui/remote-connection.md) and [WebUI Security](docs/webui/security.md). The `/setup` binary download currently supports **linux/amd64** and **darwin/arm64** only; on other platforms, install `myaaw` manually.



## 🛠 Development


### Prerequisites

Before you start, ensure you have:
- [Go](https://go.dev/) **1.26.0** or later installed.

#### 🎤 Voice Feature Requirements (CGo)
The `myaaw voice` feature relies on native system libraries for audio (PortAudio) and screen/camera capture. If you are building from source, you must install these dependencies:

**macOS**
```bash
brew install pkg-config portaudio
```
*Note: macOS will prompt for Microphone, Screen Recording, and Camera permissions upon first use.*

**Linux (Ubuntu/Debian)**
```bash
sudo apt update
sudo apt install -y portaudio19-dev libasound2-dev pkg-config
# For screen/camera capture:
sudo apt install -y libx11-dev libxext-dev
```

**Windows**
Building with CGo on Windows requires a C compiler environment like MSYS2/MinGW:
1. Install [MSYS2](https://www.msys2.org/).
2. Open MSYS2 MinGW 64-bit terminal and run:
   ```bash
   pacman -S mingw-w64-x86_64-gcc mingw-w64-x86_64-portaudio
   ```

### Getting Started

1. **Clone the Repository**
   ```bash
   git clone https://github.com/Shiyinq/myaaw.git
   cd myaaw
   ```

2. **Install Dependencies**
   ```bash
   go mod tidy
   ```

3. **Onboard (Dev Mode)**
   Since you have the source code, you can run the onboarding flow directly:
   ```bash
   go run ./cmd/myaaw onboard
   ```
   The wizard asks for the agent name on a fresh install, then for the provider (base URL and model included), channels, and heartbeat. To configure another agent later:
   ```bash
   go run ./cmd/myaaw --agent agent-b onboard
   ```

### Start Development

Once everything is set up, you can start the gateway using **one** of the following methods:

#### Option A: Direct Execution (Standard)
```bash
go run ./cmd/myaaw server start
```

#### Option B: Live Reload (Recommended for Dev)
If you want the server to restart automatically when you change the code, use [Air](https://github.com/air-verse/air). 

1. Install it globally (first time only):
   ```bash
   go install github.com/air-verse/air@latest
   ```
2. Run it in the root directory:
   ```bash
   air
   ```

---

**Monitor Status & Logs**:
In a separate terminal, you can monitor the server:
```bash
go run ./cmd/myaaw status
go run ./cmd/myaaw logs
```

> [!NOTE]
> These commands only track services started via **Option A**. 
> If you are using **Option B (Air)**, the status and logs will appear directly in the same terminal where the `air` command is running.

---

### Generate Swagger Documentation

Swagger documentation is automatically updated every time you run `make build` or `make install`.

1. **Manual Update**
   If you only want to update the documentation without building:
   ```bash
   make swagger
   ```

2. **Accessing the UI**
   Once the server is running, the interactive documentation is available at:
   `http://localhost:26369/docs/index.html`


### Build from Source (Optional)

If you want to build the Myaaw binaries yourself (e.g., for distribution or custom versions), you can use the provided `Makefile`:

1.  **Build for current platform**:
    ```bash
    make build
    ```
2.  **Cross-compile for all platforms**:
    ```bash
    make build-all
    ```
    *Note: Due to PortAudio's CGO requirements, cross-compilation via `make build-all` requires external C-compilers to be installed on your host machine. Alternatively, you can rely on the automated GitHub Actions pipeline which builds natively across OS runners.*


## 💻 Myaaw CLI Reference

The `myaaw` CLI is your control center for managing the AI assistant, infrastructure, and services. You can run these commands via `go run ./cmd/myaaw` (Development) or simply `myaaw` (if installed globally).

### 🛠️ Getting Started
| Command | Description |
| :--- | :--- |
| `onboard` | Interactive setup for first-time users (Keys and Channels). |

### 🐱 Core Interaction
| Command | Description |
| :--- | :--- |
| `chat` | Start an interactive TUI chat session with Myaaw. Use `-m "text"` for one-shot. |
| `voice` | Start a real-time voice conversation (Gemini Live). Use `--video=screen,camera` to stream vision. |
| `voice-classic` | Voice chat using STT → Agent → TTS pipeline. Supports tools. Use `--video=screen,camera` to stream vision.|
| `status` | Check the health of SQLite and channel configs. |
| `logs` | Interactive TUI to select and stream logs from `~/.myaaw/agents/<agent>/logs/`. |

### CLI Project Context
When `myaaw chat` or `myaaw voice-classic` starts, Myaaw treats the directory it was launched from as the active project and injects it as `## Current Directory` in the system prompt. The filesystem tool also registers that directory as an allowed project root, even when it has no marker files, so the agent can work on it in place without copying it into `workspace/`.

Telegram and Discord sessions do not receive the server's working directory. New projects and downloads always go to `~/.myaaw/agents/<agent>/home/workspace/`.

Agent data lives under `~/.myaaw/agents/<agent>/`, for example:

```text
~/.myaaw/agents/myfriend/config/config.json
~/.myaaw/agents/myfriend/.env
~/.myaaw/agents/myfriend/database/myaaw.db
```

For the complete guide, see [docs/agents/multi-agent.md](docs/agents/multi-agent.md).

### 🧩 Multiple Agents
Myaaw runs one isolated process per agent. Each agent has its own config, `.env`, database, memory, workspace, skills, logs, channels, and port under `~/.myaaw/agents/<agent>/`. The first agent is named during `myaaw onboard`; names may contain letters, numbers, `_`, and `-`.

Full guide: [agent command reference](docs/cli/agent.md) and the [Multi-Agent guide](docs/agents/multi-agent.md#6-managing-agents).

| Command | Subcommands / Flags | Description |
| :--- | :--- | :--- |
| **`agent`** | `list`, `create <name>`, `use [name]`, `delete [name]` | Manage agents. `create` runs the onboarding wizard for a new agent. `use` and `delete` open an arrow-key picker when no name is passed; `delete` asks for confirmation. |
| **`--agent <name>`** | global flag | Target a specific agent for `chat`, `status`, `logs`, `server`, `provider`, `channel`, `config`, `cron`, `webhook`, `voice`, `voice-classic`, and `consumer`. Without it, the registry default is used. |
| **`chat`** | `--agent <name>`, `-m "text"` | Interactive chat shows an agent picker when more than one initialized agent exists. |
| **`onboard`** | `--agent <name>`, `--runtime <preset>` | Configure a native provider or an external CLI runtime (`claude_code`, `codex`, `antigravity`, `opencode`, `deepseek_harness`, `pi`, `omp`, `custom_acp`) plus channels for a specific agent. |
| **`runtime`** | `list [--check-auth] [--json]` | List available native and external CLI runtimes detected on this host (version, binary path, auth readiness, and agents using each runtime). |
| **`server`** | `start`, `stop`, `restart`, `status` | Each agent runs its own daemon (`myaaw-server-<agent>`) on its own `PORT`. |
| **`provider`** | `create`, `list`, `default <name>`, `delete` | Providers are stored in `~/.myaaw/agents/<agent>/config/config.json`. |
| **`channel`** | `create`, `list`, `edit`, `delete` | Channel tokens are per agent; use a different Telegram/Discord token for each running agent. |

**Examples:**
```bash
myaaw agent create myfriend      # create + configure in one flow
myaaw agent list
myaaw agent use myfriend

myaaw --agent myfriend provider create
myaaw --agent myfriend provider list
myaaw --agent myfriend provider default deepseek

myaaw --agent myfriend channel create
myaaw --agent myfriend channel list
myaaw --agent myfriend channel edit

myaaw server --agent myfriend start
myaaw server --agent myfriend status
myaaw agent delete myfriend --yes
```

Restart the server after changing channel tokens:

```bash
myaaw server --agent myfriend restart
```

### 💾 Backup
Back up agent data into portable `tar.gz` archives. Archives are written to `~/.myaaw-backups`, outside `~/.myaaw`, because folders under `~/.myaaw/` are reserved for agents.

| Command | Description |
| :--- | :--- |
| `myaaw backup` | Back up every initialized agent plus the shared state (`agents.json`, `controlplane/controlplane.db`, and the model tables). |
| `myaaw backup --agent agent-b` | Back up one agent. |
| `myaaw backup --agent agent-b,agent-c -o ~/Backups` | Back up several agents to a custom directory. |
| `myaaw backup --include-workspace --include-logs` | Include workspace and log files. |
| `myaaw backup --no-secrets` | Exclude `.env`, blank API keys and A2A tokens, and strip `auth_account`, `auth_logins`, and `auth_refresh_tokens` from the `controlplane/controlplane.db` snapshot. |
| `myaaw restore <archive>` | Verify and restore an archive; add `--force` to replace an existing agent. |
| `myaaw restore` | Choose a backup interactively (arrow keys + enter) from `~/.myaaw-backups`; use `--dir` for another directory. |

Restores verify every file against `manifest.json` before writing. With `--force`, the running daemon is stopped, a pre-restore backup is written to `~/.myaaw-backups`, and the daemon is started again unless `--no-start` is used. `--restore-packages` rebuilds the Python venv from the archived `pip freeze`.

Included by default: `.env`, `config/`, `contacts.json`, `database/` (SQLite snapshotted with `VACUUM INTO`), `home/` (without `workspace` and `.venv`), `skills/`, `tools/`, `cron/` (without `runs/`), and `jobs/` (without `*.log`).

Skipped unless requested: `workspace/` (`--include-workspace`), logs (`--include-logs`), `home/.venv` (`--include-venv`), and browser/tmp caches (`--include-caches`). Each archive contains `manifest.json` with SHA-256 checksums and, when a venv exists, a `pip freeze` recipe.

See [docs/cli/backup.md](docs/cli/backup.md) for the archive layout, manual restore, and limitations.

### 🚀 Service Management
Myaaw runs as a unified background service daemon.

| Command | Subcommands | Description |
| :--- | :--- | :--- |
| **`server`** | `run`, `start`, `stop`, `status` | Manage the Myaaw Server (API + Background Workers) daemon. |
| **`api`** | `run`, `start`, `stop`, `status`, `restart` | Run the unified control plane API used by web/desktop/mobile clients (default port 16369, `--host` defaults to loopback), including global external runtime management (`MYAAW_RUNTIME_MANAGEMENT=0` disables host install/login). `--terminal` also allows the dashboard to open a shell on that host. |
| **`webui`** | `install`, `run`, `start`, `stop`, `restart`, `status`, `update`, `rollback`, `uninstall`, `open` | Install and manage the optional dashboard (Node.js) separately from the binary. |
| **`webhook`** | `set`, `info`, `delete` | Manage Telegram bot webhook configuration easily. |

> [!TIP]
> Use `myaaw server run` for foreground execution (useful for debugging) and `myaaw server start` for background daemon execution.

The `api` command is documented in the [api command reference](docs/cli/api.md) and the [Control Plane API guide](docs/api/control-plane.md).

### ⏰ Cron Scheduler & Tasks
Myaaw includes a built-in scheduler to automate tasks (like sending recurring messages or reminders).

| Command | Subcommands | Description |
| :--- | :--- | :--- |
| **`cron`** | `list` | View all scheduled jobs in a neat table. |
|  | `add` | Create a new job (supports cron expression, interval, or one-time `at`). |
|  | `remove` | Delete a scheduled job by ID. |
|  | `run` | Manually trigger a specific job immediately. |
|  | `history` | View execution logs (success/fail/skipped) for a job or globally. |

**Examples:**
```bash
# Every morning at 7 AM
myaaw cron add --name "Morning Greeting" --cron "0 7 * * *" --message "Selamat Pagi!" --channel telegram --to 123456789

# Every 2 hours
myaaw cron add --name "Hydration Check" --every "2h" --message "Drink water!" --channel telegram --to 123456789

# One-time reminder in 30 minutes
myaaw cron add --name "Meeting Remind" --at "30m" --message "Meeting in 30 mins" --channel telegram --to 123456789
```

### ⚙️ System & Config
| Command | Subcommands | Description |
| :--- | :--- | :--- |
| **`config`** | `check`, `dump` | Validate your `.env` or print current configuration (masked). |
| **`doctor`** | — | Check the selected agent's runtime and whether the host is ready for desktop automation. |
| **`observability`** (`obs`) | `summary`, `sessions`, `session`, `runs`, `run`, `prune` | Inspect traces and usage for an agent. Use `myaaw obs runs` to find a run, then `myaaw obs run <run-id>` to inspect it. |
| **`completion`** | `bash`, `zsh`, `fish`, `ps` | Generate autocompletion scripts for your shell. |
| **`help`** | `[command]` | Display help information for Myaaw or any specific command. |
| **`update`** | - | Automatically check for and install the latest version via GitHub Releases. |
| **`version`** | - | Show build version, commit hash, and system info. |

## 🐱 Mascot

**Myaaw** is the ink-blue cat with a folded ear and a raised cream paw. Eleven other cats share that silhouette, each with its own coat. [Meet the family](docs/mascot/mascot-brief.md) · [Mascot history and Bloub credits](docs/mascot/history.md)

The project's software code is MIT-licensed. The Myaaw name, logo, and twelve mascot characters are excluded from that license. See the [MIT License for the code](LICENSE) and the [Myaaw name and mascot policy](docs/mascot/brand-policy.md).

## 📚 Documentation

All guides are grouped by topic. Start with the [Documentation Index](docs/README.md).

### 🤖 Agents

| Document | Description |
| :--- | :--- |
| [Multi-Agent Guide](docs/agents/multi-agent.md) | Registry, agent commands, per-agent config, channels, ports, and servers. |
| [External Agent Runtimes](docs/agents/external-agents.md) | Running Claude Code, Codex, Antigravity (`agy acp`), OpenCode, DeepSeek Harness (`dsh`), Pi, Oh My Pi (`omp`), and custom ACP CLIs inside isolated Myaaw agents with bridged approvals, MCP tools, and WebUI management. |
| [Multi-Agent Group Chat](docs/agents/groups.md) | Shared multi-agent rooms, delta context sync, autonomous `@mention` discussion, Reply vs. Quotes, and guardrails. |
| [Cockpit Teams & Kanban](docs/agents/teams-and-kanban.md) | Team roles, delegation, project boards, parallel card execution, shared folders, and review. |
| [Agent Loop](docs/agents/agent-loop.md) | Event-driven `RunEvents` engine, transcript v2, compaction, and retries. |
| [Agent Context](docs/agents/context.md) | See which user, project, group, and attachment details reach the agent on each turn. |
| [Agent Attachments](docs/agents/attachments.md) | Delivering agent-produced files: the `@attach` contract, per-surface previews, validation and security, persistence, and rendering. |
| [Project Attachments](docs/agents/attachment-project.md) | Open an attached project directory and preview supported web output in the dashboard. |
| [Stopping and Interrupting](docs/agents/stop-and-interrupt.md) | Stop a response or send a follow-up while the agent is working. |
| [Extra Messages](docs/agents/extra-messages.md) | Rich display and interactive UI blocks (`extra_messages`): carousels, buttons, quick replies, dynamic forms, checklists, and interaction round-trips. |
| [Thinking Levels](docs/agents/thinking.md) | Reasoning effort per provider: catalog data, resolver rules, and wire shapes for Gemini, OpenAI, DeepSeek, and ChatGPT. |
| [Tool Approvals](docs/agents/approvals.md) | Approval policy, grants, and flows across CLI, Telegram, Discord, API, sub-agents, external runtimes, and A2A. |
| [Observability](docs/agents/observability.md) | Inspect traces, model and tool usage, costs, and retention settings. |
| [Computer Use](docs/agents/computer-use.md) | Enable the optional macOS tool for screenshots, mouse, and keyboard input under the agent's approval policy. |
| [Agent Skills](docs/agents/skills.md) | `SKILL.md` skills: discovery, prompt injection, execution, and data isolation. |
| [MCP & Custom Tools](docs/agents/mcp-and-custom-tools.md) | MCP servers, custom CLI tools, `tools.json`, and hot reloading. |
| [A2A Guide](docs/agents/protocol/a2a.md) | Enable the endpoint, call another agent, and manage contacts. |
| [A2A Protocol](docs/agents/protocol/a2a-protocol.md) | Agent Card discovery, task lifecycle, methods, streaming, and storage. |
| [A2A Interop](docs/agents/protocol/a2a-interop.md) | Local, cross-server, and non-Myaaw peer connections. |
| [A2A Spec Compliance](docs/agents/protocol/a2a-spec-compliance.md) | Validation against the A2A v1.0 specification. |

### 🤖 Provider integrations

| Document | Description |
| :--- | :--- |
| [Provider Integration Guide](docs/provider/README.md) | Compare integrations, per-agent settings, model discovery, authentication, and billing boundaries. |
| [Gemini](docs/provider/gemini.md) | Native chat, tools, images, and separate Live/STT/TTS configuration. |
| [OpenAI-compatible](docs/provider/openai-compatible.md) | OpenAI API keys, DeepSeek/gateways/local servers, endpoint construction, and Chat Completions compatibility. |
| [ChatGPT Subscription](docs/provider/chatgpt-subscription.md) | Browser OAuth, credential lifecycle, Responses streaming, quotas, recovery, and security. |

### 🖥 CLI

| Document | Description |
| :--- | :--- |
| [CLI Reference](docs/cli/README.md) | Every command, flag, global option, and convention. |
| [Onboarding](docs/cli/onboard.md) | First-run or per-agent setup: agent name, provider, channels, webhook, heartbeat; runs interactively or headless. |
| [Agent](docs/cli/agent.md) | `agent list/create/use/delete`, name rules, ports, and what create writes. |
| [Runtime](docs/cli/runtime.md) | `runtime list [--check-auth] [--json]` — host CLI detection, versions, auth readiness, and agent usage. |
| [Chat](docs/cli/chat.md) | Interactive TUI, one-shot messages, sessions, models, and file attachments. |
| [Voice](docs/cli/voice.md) | Real-time voice and the classic STT/TTS pipeline. |
| [Service Management](docs/cli/service.md) | `server` daemon lifecycle, status, logs, and ports. |
| [API](docs/cli/api.md) | `api run/start/stop/restart/status`, `--host`, daemon name, and port handling. |
| [WebUI](docs/cli/webui.md) | `webui install/run/start/stop/update/uninstall/open`, port, and control-plane URL. |
| [Cron](docs/cli/cron.md) | Scheduled jobs: cron expressions, intervals, one-time runs, and history. |
| [Uninstall](docs/cli/uninstall.md) | Preview the removal plan, remove services and agent data, and choose whether to keep backup archives. |
| [Backup & Restore](docs/cli/backup.md) | Per-agent archives, database snapshots, venv recipes, and verified restore. |
| [Providers](docs/cli/provider.md) | LLM provider integrations and default models. |
| [Channels](docs/cli/channel.md) | Telegram and Discord setup, edit, and removal. |
| [Webhook](docs/cli/webhook.md) | Telegram webhook info, set, and delete. |
| [Logs](docs/cli/logs.md) | Interactive log viewer, filtering, and tailing. |
| [Config](docs/cli/config.md) | `config check`, `config dump`, and `config approvals`. |
| [Utilities](docs/cli/utilities.md) | `status`, `version`, `update`, and shell completion. |

### 🔌 API

| Document | Description |
| :--- | :--- |
| [Default Ports](docs/api/ports.md) | The `MEOW` (`6369`) T9 port family across WebUI, Control Plane, Agents, and Desktop, plus overrides and backward compatibility. |
| [API](docs/api/api.md) | Per-agent `/api/chat`, `/api/chat/stream`, `/api/events`, timeline items, and SSE events. |
| [Control Plane API](docs/api/control-plane.md) | `myaaw api`: auth, agent switching, chat proxy, external runtime management & auth PTY, group chats, files, providers, channels, logs, and cron. |
| [Web Terminal](docs/api/terminal.md) | A real shell on the API host from the browser: `--terminal`, session lifecycle, and security. |

### 🖥 WebUI & Desktop

| Document | Description |
| :--- | :--- |
| [Desktop App](docs/webui/desktop.md) | Native Wails v3 desktop application: installation (macOS, Windows, Ubuntu), remote connections, cookie isolation, architecture, and building from source. |
| [Security](docs/webui/security.md) | Threat model, loopback, transport, in-memory access tokens, `HttpOnly` refresh cookies, login management, CORS, terminal, and tunnel vs SSH. |
| [Remote Connection](docs/webui/remote-connection.md) | Same-origin `/api` proxy, Server URL, Tailscale/Cloudflare/ngrok/SSH, CORS, and desktop proxy isolation. |
| [Auth Reverse Proxy & nginx Guide](docs/auth-proxy-nginx.md) | Configuring nginx (Cloudflare, ngrok, Tailscale) and `MYAAW_TRUSTED_PROXIES` for spoof-resistant login IPs, `Secure` refresh cookies, and SSE streaming. |

### 📚 Generated references

| Document | Description |
| :--- | :--- |
| [Control Plane Swagger](docs/controlplane/) | Generated specification for the unified API. |
| [Server Swagger](docs/swagger/) | Generated specification for the per-agent server. |
