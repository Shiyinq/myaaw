# Multi-Agent Guide

This guide explains how to run multiple isolated Myaaw agents on one machine: how to create them, configure providers and channels, run their servers, and understand the per-agent filesystem layout.

## 1. Overview

Myaaw supports multiple isolated agents under a single home directory:

```text
~/.myaaw/
├── agents.json
├── pids/
└── agents/
    ├── default/
    └── myfriend/
```

Each agent has its own:

- config and `.env`
- identity, memory, and workspace
- SQLite database
- skills, jobs, logs, cron, and tools
- LLM providers
- Telegram/Discord channels
- server process, port, and daemon name

The core model is:

> **One process = one agent.**

A running server or CLI session selects one agent at startup. It does not switch agents while running.

## 2. Agent names

Agent names are used as directory names and CLI arguments. Valid names follow:

```text
^[A-Za-z0-9][A-Za-z0-9_-]*$
```

Rules:

- only letters, numbers, `_`, and `-`
- must start with a letter or number
- no spaces, dots, slashes, or other special characters
- maximum 64 characters
- case-sensitive
- `pids` is reserved

Examples:

```text
valid:   default, myfriend, friend_2, agent-3, team1
invalid: my friend, ../admin, my.friend, my/friend, -agent, _agent, pids
```

## 3. Directory layout

```text
~/.myaaw/
├── config/                # shared configuration
│   ├── agents.json        # registry
│   ├── model_capabilities.json
│   ├── model_prices.json
│   └── tool_prices.json
├── controlplane/          # control-plane SQLite state (0700)
│   └── controlplane.db    # credentials, UI settings, and group chats (0600)
├── pids/                  # global daemon PID files
├── logs/                  # global logs (control plane, webui, daemons)
├── credentials/           # host-level credentials (ChatGPT)
├── webui/                 # optional dashboard bundle
└── agents/
    ├── default/
    │   ├── config/config.json
    │   ├── config/approvals.json
    │   ├── .env
    │   ├── home/
    │   │   ├── AGENTS.md
    │   │   ├── SECURITY.md
    │   │   ├── MEMORY.md
    │   │   ├── SOUL.md
    │   │   ├── TOOLS.md
    │   │   ├── USER.md
    │   │   ├── memory/
    │   │   └── workspace/
    │   │       ├── projects/
    │   │       └── downloads/
    │   ├── skills/
    │   ├── logs/
    │   ├── jobs/
    │   ├── user/
    │   │   └── uploads/
    │   ├── cron/
    │   ├── tools/
    │   ├── runtime/       # external CLI MCP bridge config & local sessions (when enabled)
    │   └── database/
    │       ├── myaaw.db
    │       ├── calendar/
    │       ├── cashflow/
    │       └── notes/
    └── myfriend/
        └── ...same structure
```

An agent may add `config/model_prices.json` or `config/tool_prices.json` to override the shared
tables. New agents do not receive those files; the shared tables under `~/.myaaw/config/` apply
by default. The merge is per key, so an override only replaces the entries it names and can add
new ones. It applies to that agent alone: the runtime reads the active agent's config directory.
`model_capabilities.json` has no per-agent layer; a copy inside an agent folder is ignored.
See [Overriding prices](observability.md#overriding-prices) for the full precedence.

`~/.myaaw/config/agents.json` stores the registry:

```json
{
  "default": "default",
  "agents": {
    "default": {
      "created_at": "2026-10-19"
    },
    "myfriend": {
      "created_at": "2026-10-19"
    }
  }
}
```

## 4. First install and migration

### Fresh install

```bash
myaaw onboard
```

On a fresh install the wizard asks for an agent name first, so the data lands under the name you choose:

```text
~/.myaaw/agents/<name>/
```

That agent becomes the registry default. Only legacy upgrades keep the name `default`.

To initialize a specific agent directly (no name prompt):

```bash
myaaw --agent myfriend onboard
```

### Moving an older layout

Older builds kept each agent directly under `~/.myaaw/<name>/` and even migrated
a single shared layout automatically. That automatic migration is gone: new
installs only use `~/.myaaw/agents/<name>/`, and existing data has to be moved
by hand once:

```bash
mkdir -p ~/.myaaw/agents
mv ~/.myaaw/myfriend ~/.myaaw/agents/myfriend
```

The registry is migrated automatically to `~/.myaaw/config/agents.json`. After moving an old agent directory, run any `myaaw` command to register the directories again, and check that `myaaw agent list` shows every agent.

## 5. Selecting an agent

### In `myaaw chat`

```bash
myaaw chat
```

If more than one initialized agent exists, Myaaw shows an arrow-key picker:

```text
Select an agent
  > myfriend (default)
    default
```

Use `↑`/`↓` and `Enter`.

For one-shot messages:

```bash
myaaw chat -m "hello" --agent myfriend
```

Without `--agent`, the registry default is used.

### With the global flag

```bash
myaaw --agent myfriend <command>
```

Examples:

```bash
myaaw --agent myfriend status
myaaw --agent myfriend provider list
myaaw --agent myfriend channel list
myaaw --agent myfriend logs
```

### With environment variables

```bash
MYAAW_AGENT=myfriend myaaw chat
```

If both `--agent` and `MYAAW_AGENT` are present, `--agent` wins.

### Selection fallback

If the registry default points to a missing agent but another initialized agent exists, Myaaw selects the first initialized agent so commands can still run.

## 6. Managing agents

### List

```bash
myaaw agent list
```

### Create

```bash
myaaw agent create myfriend
```

This is the onboarding wizard for a new agent, starting at the provider step. It asks for the provider and model, then the skills to install (**none by default**), the built-in tools to keep (**all by default**), channels, heartbeat, and owner. Nothing is written until you save the **Review** step; at that point Myaaw creates `~/.myaaw/agents/myfriend/` from the embedded template, assigns a unique port, writes `.env`, installs only the selected skills under `skills/<name>/`, writes `tools/tools.json`, rewrites legacy paths, registers the agent, and wires A2A. Cancelling with `Ctrl+C` before Review leaves nothing behind.

It also **auto-wires A2A contacts**: the new agent gets a generated `A2A_TOKEN`, its `contacts.json` is populated with every other initialized agent (name, URL, and that agent's `A2A_TOKEN`), and the new agent is added to each other agent's `contacts.json` with the new token. The agent is never added to its own contacts. Agents can therefore delegate to each other immediately after restart — no manual `contacts.json` edits. Agents without an `A2A_TOKEN` (open mode) are added as contacts without a token.

Delegation from chat goes through the `a2a_contact` tool, which covers `send`, `status` (async polling), artifact download, and contact management. Other A2A v1.0 operations (cancel, task listing, streaming, subscribe, extended card, push configs) are available on the server but not exposed to the agent; see the coverage table in the [A2A guide](protocol/a2a.md#scope-of-the-a2a_contact-tool).

Use `myaaw agent create <name> --yes ...` for a headless run; the flags are the same as [onboarding](../cli/onboard.md#headless-mode-ci-scripts).

### Set default

```bash
myaaw agent use
```

Shows an arrow-key picker. Or pass a name:

```bash
myaaw agent use myfriend
```

### Delete

```bash
myaaw agent delete
```

Shows an arrow-key picker and confirmation. Or:

```bash
myaaw agent delete myfriend
```

Deletion removes the agent directory and its data. The current default agent cannot be deleted.

Use `--yes` to skip the confirmation prompt when a name is provided:

```bash
myaaw agent delete myfriend --yes
```

### Provisioning via Root-Direct Orchestrators (`teams` tool)

In Cockpit Teams, an eligible **Root-direct orchestrator** (an agent connected directly under `user` with `can_manage_team = 1`) can also create, update, start/stop/restart, and delete specialist agents through the built-in `teams` tool. Under the hood, `teams` calls the exact same `service.AgentService.Onboard` (`onboard.Initialize` + `onboard.Apply`) and `service.AgentService.Delete` core as the CLI and WebUI — preserving **one process = one isolated agent**, allocating a free `PORT`, generating a unique `A2A_TOKEN`, and keeping bidirectional `contacts.json` synchronized across all agents automatically (without ever exposing raw secrets or copying Telegram/Discord channels). See [Team & Agent Management](team-management.md).

### Onboard a specific agent

```bash
myaaw --agent myfriend onboard
```

This loads or creates `~/.myaaw/agents/myfriend/` and runs the provider/channel setup wizard for that agent.

## 7. Providers per agent

Provider configuration is stored in:

```text
~/.myaaw/agents/<agent>/config/config.json
```

Commands:

```bash
myaaw --agent myfriend provider create
myaaw --agent myfriend provider list
myaaw --agent myfriend provider default deepseek
myaaw --agent myfriend provider delete
```

`provider create` asks for:

- provider type
- provider name
- base URL
- API key
- default model

The first provider becomes the default for that agent.

Example config:

```json
{
  "default_provider": "deepseek",
  "providers": {
    "deepseek": {
      "type": "openai",
      "base_url": "https://api.deepseek.com",
      "api_key": "sk-...",
      "default_model": "deepseek-chat"
    }
  }
}
```

## 8. Channels per agent

Channel configuration is stored in the same per-agent config file.

Commands:

```bash
myaaw --agent myfriend channel create
myaaw --agent myfriend channel list
myaaw --agent myfriend channel edit
myaaw --agent myfriend channel delete
```

Telegram example:

```json
{
  "channels": {
    "telegram": {
      "active": true,
      "token": "BOT_TOKEN_MYFRIEND",
      "mode": "polling"
    }
  }
}
```

Rules:

- Each running agent should use a different Telegram/Discord bot token.
- Two agents using the same token will compete for the same Telegram updates.
- Restart the agent server after changing channel tokens:

```bash
myaaw server --agent myfriend restart
```

## 9. Servers per agent

Each agent runs its own Fiber server:

```bash
myaaw server --agent myfriend start
myaaw server --agent myfriend status
myaaw server --agent myfriend restart
myaaw server --agent myfriend stop
```

`myaaw start`, `myaaw stop`, and `myaaw restart` are aliases for the active agent.

Without `--agent`, the registry default is used.

### Ports

Ports are read from `PORT` in:

```text
~/.myaaw/agents/<agent>/.env
```

New agents receive the lowest port that is not used by another registered agent. The first agent gets `26369` whatever it is called:

```text
first agent  → 26369
second agent → 26370
third agent  → 26371
```

The port is written once and preserved on later onboarding runs. `myaaw onboard --port N` (headless) is rejected when `N` is already assigned to another agent or something else is listening on it. Port selection is serialized with a lock in `~/.myaaw/.ports.lock`, so two onboarding runs at the same time cannot pick the same port.

`MYAAW_BASE_URL` is also set for the agent, for example:

```env
PORT=26370
MYAAW_BASE_URL=http://localhost:26370
```

### Daemon names and logs

Each agent has its own daemon name:

```text
myaaw-server-default
myaaw-server-myfriend
```

PID files:

```text
~/.myaaw/pids/myaaw-server-myfriend.pid
```

Server logs:

```text
~/.myaaw/agents/myfriend/logs/
```

## 10. Per-agent resources

| Resource | Path |
|---|---|
| Config | `~/.myaaw/agents/<agent>/config/config.json` |
| Environment | `~/.myaaw/agents/<agent>/.env` |
| Home / identity | `~/.myaaw/agents/<agent>/home` |
| Memory | `~/.myaaw/agents/<agent>/home/MEMORY.md` and `memory/` |
| Workspace | `~/.myaaw/agents/<agent>/home/workspace` |
| Skills | `~/.myaaw/agents/<agent>/skills` |
| Jobs | `~/.myaaw/agents/<agent>/jobs` |
| Logs | `~/.myaaw/agents/<agent>/logs` |
| Cron | `~/.myaaw/agents/<agent>/cron` |
| Tools | `~/.myaaw/agents/<agent>/tools` |
| SQLite | `~/.myaaw/agents/<agent>/database/myaaw.db` |
| Skill data | `~/.myaaw/agents/<agent>/database/<skill>/` (skills may also write under `config/`) |
| PID files | `~/.myaaw/pids/` (shared directory, per-agent files) |
| Registry | `~/.myaaw/config/agents.json` (shared) |

Back up an agent with `myaaw backup --agent <name>`; the archive includes `config/*` and `database/*` generically, so data from any skill is covered. Restore it with `myaaw restore <archive>`. See the [Backup Guide](../cli/backup.md).

## 11. Filesystem isolation

The filesystem tool for an active agent allows:

```text
~/.myaaw/agents/<active-agent>/home
~/.myaaw/agents/<active-agent>/skills
~/.myaaw/agents/<active-agent>/jobs
+ the current project directory (local CLI sessions only)
```

Paths under another agent's directory are rejected.

Local CLI sessions also inject the launch directory as `## Current Directory` and register it as a project. Telegram/Discord sessions do not receive the server process working directory.

## 12. Skill data isolation

Bash and Python subprocesses receive:

```text
MYAAW_AGENT=<agent-name>
MYAAW_AGENT_ROOT=<absolute-agent-root>
```

Built-in skills such as `calendar`, `cashflow`, and `notes` use `MYAAW_AGENT_ROOT` to store data:

```text
~/.myaaw/agents/<agent>/database/<skill>/
```

If the environment variable is absent, scripts fall back to:

```text
~/.myaaw/agents/default/database/<skill>/
```

`MYAAW_AGENT` is available for custom skills and debugging. Agent identity variables are applied last, so Bash tool arguments cannot override them.

## 13. Development workflow

The development consumer scripts build the binary once and run one agent:

```bash
./start-consumer-myaaw.sh            # agent default
./start-consumer-myaaw.sh myfriend   # agent myfriend

./stop-consumer-myaaw.sh             # agent default
./stop-consumer-myaaw.sh myfriend    # agent myfriend
```

Files:

```text
tmp/myaaw
tmp/consumer-myaaw-<agent>.pid
tmp/consumer-myaaw-<agent>.log
```

You do not need to install the binary multiple times for multiple agents.

## 14. Troubleshooting

### `Agent "default" is not initialized`

Run:

```bash
myaaw onboard
```

or create/choose an agent:

```bash
myaaw agent create myfriend
myaaw agent use myfriend
```

### Server fails to start

Check:

- Is the port already in use?
- Does another agent use the same `PORT`?
- Is the Telegram token already used by another running agent?

### Wrong provider/channel is used

Check the active agent:

```bash
myaaw --agent <name> status
myaaw --agent <name> config check
```

Check the config path:

```text
~/.myaaw/agents/<agent>/config/config.json
```

### Wrong calendar/cashflow/notes data

Each agent writes to its own database directory. If data appears in the wrong place, check whether the skill was run manually without `MYAAW_AGENT_ROOT`.

### Agent cannot access the current project

The current directory is registered only for local `myaaw chat` and `myaaw voice-classic` sessions. Confirm that the directory is not the user home or another agent's directory.

## 15. Limitations

- Bash and Python are not OS-sandboxed. They can access other paths according to OS permissions. Filesystem-tool isolation does not restrict Bash/Python.
- Migration moves data; it does not create a full backup.
- The agent picker is used for interactive `myaaw chat`; one-shot messages use the default agent unless `--agent` is passed.
- `~/.myaaw/config/agents.json` writes are atomic, but concurrent `agent create/use/delete` operations are not file-locked.
- Skills that use hardcoded global paths may need to be updated to use `MYAAW_AGENT_ROOT`.

## 16. Command reference

| Command | Purpose |
|---|---|
| `myaaw chat` | Interactive chat with agent picker |
| `myaaw chat --agent <name>` | Chat with a specific agent |
| `myaaw chat -m "..." --agent <name>` | One-shot message |
| `myaaw agent list` | List initialized agents |
| `myaaw agent create <name>` | Create an agent |
| `myaaw agent use [name]` | Set default agent |
| `myaaw agent delete [name]` | Delete an agent |
| `myaaw --agent <name> onboard` | Configure a specific agent |
| `myaaw --agent <name> provider ...` | Manage providers |
| `myaaw --agent <name> channel ...` | Manage channels |
| `myaaw server --agent <name> start` | Start an agent server |
| `myaaw server --agent <name> status` | Check server status |
| `myaaw --agent <name> status` | Check agent configuration and DB |
| `myaaw --agent <name> logs` | View that agent's logs |
| `myaaw --agent <name> config check` | Validate that agent's config |
