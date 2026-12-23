package agent

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"myaaw/internal/agentdir"
)

// EnsureMyaawConfig checks that the active agent directory exists and returns
// its root path.
func EnsureMyaawConfig() (string, error) {
	targetDir, err := agentdir.ActiveRoot()
	if err != nil {
		return "", err
	}

	if _, err := os.Stat(targetDir); os.IsNotExist(err) {
		return "", fmt.Errorf("agent directory %s not found. Please run 'myaaw onboard' or create the agent first", targetDir)
	}

	return targetDir, nil
}

// workspaceDirName is the directory inside the agent home where all generated
// projects, cloned repositories, downloads, and build artifacts must be stored.
const workspaceDirName = "workspace"

type SystemPromptBuilder struct {
	channelName  string
	homeDir      string
	workspaceDir string
	currentDir   string
}

func NewSystemPromptBuilder(channelName string) *SystemPromptBuilder {
	return newSystemPromptBuilder(channelName, os.Getwd, EnsureMyaawConfig)
}

func newSystemPromptBuilder(channelName string, getwd func() (string, error), ensureConfig func() (string, error)) *SystemPromptBuilder {
	myaawPath, err := ensureConfig()
	homeDir := ""
	workspaceDir := ""
	if err == nil {
		homeDir = filepath.Join(myaawPath, "home")
		var workspaceErr error
		workspaceDir, workspaceErr = ensureWorkspace(homeDir)
		if workspaceErr != nil {
			log.Printf("Error creating agent workspace: %v", workspaceErr)
		}
	} else {
		log.Printf("Error resolving agent config: %v", err)
	}

	// Local sessions run inside the user's project directory. Remote channels
	// (Telegram/Discord) use the server process directory, which is not useful
	// project context, so it is intentionally omitted for them.
	currentDir := ""
	if isLocalChannel(channelName) {
		if wd, err := getwd(); err == nil {
			currentDir = wd
		} else {
			log.Printf("Error getting current directory: %v", err)
		}
	}

	return &SystemPromptBuilder{
		channelName:  channelName,
		homeDir:      homeDir,
		workspaceDir: workspaceDir,
		currentDir:   currentDir,
	}
}

func (b *SystemPromptBuilder) Build() string {
	return b.BuildForRuntime(false, "", "")
}

// BuildForRuntime assembles the system prompt from the agent's home directory.
// When isExternal is true, Myaaw's native TOOLS.md (which documents built-in
// Myaaw filesystem/python/bash function names) is omitted so external coding
// agents use their own native file/shell tools without confusion, and an
// external runtime summary is appended instead.
func (b *SystemPromptBuilder) BuildForRuntime(isExternal bool, runtimeLabel, workingDir string) string {
	var sb strings.Builder

	// 0. Bootstrap (Highest Priority)
	bootstrap := b.readContent("BOOTSTRAP.md")
	if bootstrap != "" {
		sb.WriteString(bootstrap)
		sb.WriteString("\n\n")
	}

	// 1. Header & Identity
	// Load IDENTITY.md (Persona) and AGENTS.md (Instructions)
	identity := b.readContent("IDENTITY.md")
	if identity != "" {
		sb.WriteString(identity)
		sb.WriteString("\n\n")
	}

	agents := b.readContent("AGENTS.md")
	if agents != "" {
		sb.WriteString(agents)
		sb.WriteString("\n\n")
	}

	// Security rules load right after AGENTS.md so they sit next to the core
	// instructions, ahead of the runtime and workspace details that follow.
	security := b.readContent("SECURITY.md")
	if security != "" {
		sb.WriteString(security)
		sb.WriteString("\n\n")
	}

	// 2. Agent Home (Dynamic)
	if b.homeDir != "" {
		sb.WriteString("## Agent Home\n")
		fmt.Fprintf(&sb, "Agent home: %s\n\n", b.homeDir)
	}

	// 3. Runtime
	sb.WriteString("## Runtime\n")
	sb.WriteString("Platform: Myaaw\n")
	if isExternal {
		if label := strings.TrimSpace(runtimeLabel); label != "" {
			fmt.Fprintf(&sb, "Engine: %s (external runtime running on top of Myaaw)\n", label)
		} else {
			sb.WriteString("Engine: External runtime running on top of Myaaw\n")
		}
	} else {
		sb.WriteString("Engine: Myaaw (native)\n")
	}
	fmt.Fprintf(&sb, "OS: %s\n", runtime.GOOS)
	fmt.Fprintf(&sb, "Arch: %s\n", runtime.GOARCH)
	if isExternal {
		if strings.TrimSpace(workingDir) != "" {
			fmt.Fprintf(&sb, "Working directory: %s\n", strings.TrimSpace(workingDir))
		}
		sb.WriteString("You are running as an external agent runtime hosted on top of Myaaw. Use your own built-in file, search, and shell tools for coding and filesystem operations. Myaaw ecosystem capabilities (such as kanban, teams, cron, a2a_contact, extra_messages, myaaw_docs, and custom tools) are exposed via the attached Myaaw MCP server when enabled.\n")
	}
	sb.WriteString("\n")

	// 4. Workspace (Dynamic)
	// Expose absolute paths so the agent never has to guess where the workspace
	// is. The behavioral rules live in AGENTS.md.
	if b.workspaceDir != "" {
		projectsDir := filepath.Join(b.workspaceDir, "projects")
		downloadsDir := filepath.Join(b.workspaceDir, "downloads")
		mcpDir := filepath.Join(b.workspaceDir, "mcp")
		screenshotsDir := filepath.Join(b.workspaceDir, "screenshots")

		sb.WriteString("## Workspace\n")
		fmt.Fprintf(&sb, "Workspace root: %s\n", b.workspaceDir)
		fmt.Fprintf(&sb, "- Projects: %s/<project-name>/\n", projectsDir)
		fmt.Fprintf(&sb, "- Downloads: %s/\n", downloadsDir)
		fmt.Fprintf(&sb, "- Screenshots: %s/\n", screenshotsDir)
		fmt.Fprintf(&sb, "- MCP outputs: %s/ (working directory of MCP servers)\n\n", mcpDir)
	}

	// 4a. Active Project Working Directory (Per-chat optional override)
	// Exposed for both native and external runtimes when a conversation has an
	// attached working directory so tools and shell commands default there.
	if wd := strings.TrimSpace(workingDir); wd != "" && (!isExternal || wd != b.workspaceDir) {
		sb.WriteString("## Active Project Working Directory\n")
		fmt.Fprintf(&sb, "Project root: %s\n", wd)
		if !isExternal {
			sb.WriteString("This conversation is attached to the project directory above. Relative filesystem paths, bash commands, and python scripts run inside this directory by default; you still have access to the agent home and workspace.\n\n")
		} else {
			sb.WriteString("This conversation is attached to the project directory above. Use it as your primary working directory for reading, editing, searching, and running commands.\n\n")
		}
	}

	// 4b. File delivery
	// Identical on every surface: a per-channel sentence would change the cached
	// prompt prefix when a session moves between surfaces. The surface decides
	// how a referenced file is presented.
	sb.WriteString("## File & project delivery\n")
	sb.WriteString(deliveryInstruction)
	sb.WriteString("\n\n")

	// 5. Current Directory (Dynamic)
	// Only local CLI sessions have a meaningful project directory.
	if b.currentDir != "" {
		sb.WriteString("## Current Directory\n")
		fmt.Fprintf(&sb, "Myaaw launch directory: %s\n\n", b.currentDir)
	}

	// 6. Workspace / Context Injection
	// Order: SOUL, TOOLS (native only), USER
	files := []string{"SOUL.md", "TOOLS.md", "USER.md"}
	if isExternal {
		files = []string{"SOUL.md", "USER.md"}
	}

	for _, fileName := range files {
		content := b.readContent(fileName)
		if content != "" {
			fmt.Fprintf(&sb, "## %s\n", fileName)
			sb.WriteString(content)
			sb.WriteString("\n\n")
		}
	}

	return strings.TrimSpace(sb.String())
}

// deliveryInstruction has to stay identical for every channel. The prompt is
// cached by prefix, so a surface-specific sentence would invalidate the cache
// whenever a session switches between the terminal and a chat surface.
const deliveryInstruction = "Deliver only the files or outputs that answer the user's request. " +
	"For deliverable files and media (documents, images, audio/video, archives, reports) you create, " +
	"generate, download, export, or modify for the user: if the extra_messages tool is available, " +
	"deliver them with extra_messages (type: \"media\", using absolute local path or http/https url — " +
	"supported natively across Web, Telegram, and Discord) and do not repeat the same path with " +
	"@attach(...). If extra_messages is not available, attach each file in your final answer with " +
	"@attach(/absolute/path) (one directive per file). " +
	"For projects (extra_messages accepts files only, never directories): " +
	"if an Active Project Working Directory is set for this conversation, NEVER attach the project " +
	"folder or its source files (the project is already attached to this chat; only deliver specific " +
	"generated or exported files/media the user explicitly asked for). " +
	"Otherwise, when no Active Project Working Directory is set and you build a standalone project, " +
	"attach only the project directory once with @attach(/absolute/path/to/project) and nothing else — " +
	"do not attach its individual source files, HTML/CSS/JS, assets, dependencies, or build caches. " +
	"Never deliver or attach temporary helpers, debug scripts, probes, logs, caches, or scratch files. " +
	"Always use absolute paths, and never base64-encode a file or paste its contents into the reply."

// isLocalChannel reports whether the channel runs in the user's local working
// directory and should therefore receive current-directory context.
func isLocalChannel(channelName string) bool {
	switch strings.ToLower(channelName) {
	case "cli", "voice-classic":
		return true
	default:
		return false
	}
}

// EnsureWorkspace prepares the agent workspace under ~/.myaaw/agents/<agent>/home and returns
// its absolute path. It is safe to call repeatedly, so onboarding and command
// startup can use it to make the workspace visible before the first request.
func EnsureWorkspace() (string, error) {
	myaawPath, err := EnsureMyaawConfig()
	if err != nil {
		return "", err
	}
	return ensureWorkspace(filepath.Join(myaawPath, "home"))
}

// ensureWorkspace creates the workspace directory tree and returns its path.
// The workspace is the only location where the agent should create generated
// projects and downloads. It lives inside the allowed filesystem root.
func ensureWorkspace(homeDir string) (string, error) {
	if homeDir == "" {
		return "", fmt.Errorf("agent home directory is empty")
	}

	workspaceDir := filepath.Join(homeDir, workspaceDirName)
	dirs := []string{
		workspaceDir,
		filepath.Join(workspaceDir, "projects"),
		filepath.Join(workspaceDir, "downloads"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return workspaceDir, fmt.Errorf("create workspace directory %s: %w", dir, err)
		}
	}

	return workspaceDir, nil
}

func (b *SystemPromptBuilder) readContent(fileName string) string {
	if b.homeDir == "" {
		return ""
	}
	path := filepath.Join(b.homeDir, fileName)
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(content)
}
