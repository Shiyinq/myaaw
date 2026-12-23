package controlplane

import (
	"context"
	"os"
	"strings"

	_ "myaaw/internal/swagger/controlplane"
	"myaaw/internal/agentdir"
	"myaaw/internal/config"
	"myaaw/internal/services/controlplane/handler"
	cpMiddleware "myaaw/internal/services/controlplane/middleware"
	"myaaw/internal/services/controlplane/service"
	"myaaw/internal/utils"

	"github.com/gofiber/contrib/v3/swaggo"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
)

// NewApp builds the control-plane Fiber app. Public routes are registered
// first, then the bearer-token middleware, then the secured routes.
func NewApp() (*fiber.App, error) {
	return newApp("dev")
}

func newApp(version string) (*fiber.App, error) {
	app, _, _, _, _, _, err := newAppWithServices(version)
	return app, err
}

func newAppWithServices(version string) (*fiber.App, *service.AuthService, *service.GroupService, *service.RuntimeManageService, *service.ConfigService, *service.CockpitService, error) {
	if err := agentdir.EnsureLayout(); err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}

	cpdb, err := service.OpenControlPlaneDB()
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}
	auth, err := service.NewAuthServiceWithDB(cpdb)
	if err != nil {
		_ = cpdb.Close()
		return nil, nil, nil, nil, nil, nil, err
	}
	agents := service.NewAgentService()
	proxy := service.NewProxyService(agents)
	files := service.NewFileService()
	projects := service.NewProjectService(files)
	configSvc := service.NewConfigService()
	conversations := service.NewConversationService()
	logs := service.NewLogsService()
	serverSvc := service.NewServerService(agents)
	cronSvc := service.NewCronService(agents)
	skillsSvc := service.NewSkillService()
	toolsSvc := service.NewToolsService()
	contactsSvc := service.NewContactService()
	observabilitySvc := service.NewObservabilityService()
	approvalsSvc := service.NewApprovalsService()
	terminals := service.NewTerminalService()
	backups := service.NewBackupService(serverSvc)
	groupsSvc := service.NewGroupServiceWithDB(cpdb, agents)
	runtimeMgr := service.NewRuntimeManageService(cpdb, agents)
	cockpitSvc := service.NewCockpitServiceWithDB(cpdb, agents, auth)
	agents.SetRuntimeManager(runtimeMgr)
	agents.SetOnDelete(func(name string) {
		_ = cockpitSvc.RemoveAgent(name)
	})
	configSvc.SetRuntimeManager(runtimeMgr)
	proxy.SetGroups(groupsSvc)
	proxy.SetCockpit(cockpitSvc)
	h := handler.New(auth, agents, proxy, files, projects, configSvc, conversations, logs, serverSvc, cronSvc, skillsSvc, toolsSvc, contactsSvc, observabilitySvc, approvalsSvc, terminals, backups, groupsSvc)
	h.SetRuntimeManager(runtimeMgr)
	h.SetCockpit(cockpitSvc)

	app := fiber.New(fiber.Config{
		AppName:   "myaaw api",
		BodyLimit: config.A2AMaxRequestBytes,
		// Keep route params, query strings, and headers immutable so background
		// goroutines and SSE SendStreamWriter callbacks never observe recycled
		// fasthttp request buffers.
		Immutable: true,
	})
	app.Use(cors.New(corsConfig()))

	app.Get("/health", h.Health)
	app.Get("/docs", func(c fiber.Ctx) error {
		return c.Redirect().To("/docs/index.html")
	})
	app.Get("/docs/*", swaggo.New(swaggo.Config{
		InstanceName: "controlplane",
		Title:        "Myaaw Control Plane API",
	}))
	app.Post("/auth/login", h.Login)
	app.Post("/auth/refresh", h.Refresh)
	app.Post("/auth/logout", h.Logout)

	app.Use(cpMiddleware.RequireAuth(auth))

	app.Get("/version", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"version": version})
	})

	app.Get("/auth/me", h.Me)
	app.Get("/auth/logins", h.ListLogins)
	app.Get("/auth/logins/:id", h.GetLogin)
	app.Delete("/auth/logins/:id", h.LogoutLogin)
	app.Post("/auth/logout-all", h.LogoutAll)
	app.Post("/auth/change-password", h.ChangePassword)
	app.Put("/auth/username", h.ChangeUsername)

	app.Get("/settings", h.GetSettings)
	app.Patch("/settings", h.UpdateSettings)

	app.Get("/agents", h.ListAgents)
	app.Get("/bots/summary", h.BotsSummary)
	app.Get("/capabilities", h.GetCapabilities)
	app.Get("/runtimes", h.GetRuntimes)
	app.Get("/runtimes/manage", h.GetManagedRuntimes)
	app.Get("/runtimes/antigravity/usage", h.GetAntigravityUsage)
	app.Get("/runtimes/codex/usage", h.GetCodexUsage)
	app.Get("/runtimes/:id/manage", h.GetManagedRuntime)
	app.Put("/runtimes/:id/defaults", h.SaveRuntimeDefaults)
	app.Post("/runtimes/:id/install", h.InstallRuntime)
	app.Post("/runtimes/:id/update", h.UpdateRuntime)
	app.Post("/runtimes/:id/auth/session", h.OpenRuntimeAuthSession)
	app.Get("/runtimes/:id/auth/session/:sid/stream", h.StreamRuntimeAuthSession)
	app.Post("/runtimes/:id/auth/session/:sid/input", h.InputRuntimeAuthSession)
	app.Post("/runtimes/:id/auth/session/:sid/resize", h.ResizeRuntimeAuthSession)
	app.Delete("/runtimes/:id/auth/session/:sid", h.CloseRuntimeAuthSession)
	app.Post("/runtime/options", h.ProbeRuntimeOptions)
	app.Get("/agents/:name/runtime/options", h.GetAgentRuntimeOptions)
	app.Post("/agents/:name/onboard", h.OnboardAgent)
	app.Get("/agents/:name", h.GetAgent)
	app.Delete("/agents/:name", h.DeleteAgent)
	app.Post("/agents/:name/default", h.SetDefaultAgent)
	app.Post("/agents/:name/chat", h.Chat)
	app.Post("/agents/:name/chat/stream", h.ChatStream)
	app.Post("/agents/:name/chat/stop", h.ChatStop)
	app.Get("/agents/:name/chat/runs", h.ChatRuns)
	app.Get("/agents/:name/chat/run/:id/stream", h.ChatRunStream)
	app.Get("/agents/:name/events", h.Events)
	app.Get("/events", h.EventsAll)
	app.Post("/agents/:name/approvals/:id/decision", h.ApprovalDecision)
	app.Get("/agents/:name/approvals", h.GetApprovals)
	app.Delete("/agents/:name/approvals/grants/:key", h.RevokeApprovalGrant)
	app.Delete("/agents/:name/approvals/grants/:key/sessions/:conversation", h.RevokeApprovalGrantSession)
	app.Delete("/agents/:name/approvals/grants", h.ClearApprovalGrants)

	app.Get("/agents/:name/fs", h.ListFiles)
	app.Post("/agents/:name/fs/sign", h.SignFiles)
	app.Get("/agents/:name/fs/raw", h.RawFile)
	app.Get("/agents/:name/fs/read", h.ReadFile)
	app.Get("/agents/:name/fs/search", h.SearchFiles)
	app.Get("/agents/:name/context", h.ListContextFiles)
	app.Get("/agents/:name/context/file", h.ReadContextFile)
	app.Put("/agents/:name/context/file", h.WriteContextFile)

	// Host directory picker & empty folder creation for per-chat working dirs.
	app.Get("/workspace/roots", h.GetWorkspaceRoots)
	app.Get("/workspace/browse", h.BrowseWorkspace)
	app.Post("/agents/:name/workspace/mkdir", h.CreateWorkspaceFolder)

	app.Get("/agents/:name/project/status", h.ProjectStatus)
	app.Post("/agents/:name/project/build", h.BuildProject)
	app.Get("/agents/:name/project/preview/:token", h.ProjectPreview)
	app.Get("/agents/:name/project/preview/:token/*", h.ProjectPreview)

	app.Get("/agents/:name/skills", h.ListSkills)
	app.Post("/agents/:name/skills/:skill/install", h.InstallSkill)
	app.Get("/skills/builtin/:skill", h.GetBuiltinSkill)
	app.Get("/skills/builtin/:skill/file", h.GetBuiltinSkillFile)
	app.Get("/agents/:name/skills/:skill", h.GetSkill)
	app.Get("/agents/:name/skills/:skill/file", h.GetSkillFile)
	app.Patch("/agents/:name/skills/:skill", h.ToggleSkill)
	app.Delete("/agents/:name/skills/:skill", h.DeleteSkill)
	app.Delete("/agents/:name/skills/:skill/config", h.RemoveSkillConfig)

	app.Get("/agents/:name/tools", h.ListTools)
	app.Post("/agents/:name/tools/custom", h.CreateCustomTool)
	app.Patch("/agents/:name/tools/custom/:tool", h.PatchCustomTool)
	app.Delete("/agents/:name/tools/custom/:tool", h.DeleteCustomTool)
	app.Post("/agents/:name/tools/mcp", h.CreateMCPServer)
	app.Patch("/agents/:name/tools/mcp/:tool", h.PatchMCPServer)
	app.Delete("/agents/:name/tools/mcp/:tool", h.DeleteMCPServer)
	app.Patch("/agents/:name/tools/builtin/:tool", h.ToggleBuiltinTool)

	app.Get("/agents/:name/contacts", h.ListContacts)
	app.Post("/agents/:name/contacts", h.CreateContact)
	app.Patch("/agents/:name/contacts/:contact", h.UpdateContact)
	app.Delete("/agents/:name/contacts/:contact", h.DeleteContact)
	app.Post("/agents/:name/fs/write", h.WriteFile)
	app.Post("/agents/:name/fs/mkdir", h.Mkdir)
	app.Post("/agents/:name/fs/rename", h.RenameFile)
	app.Delete("/agents/:name/fs", h.DeleteFile)

	app.Get("/agents/:name/providers", h.ListProviders)
	app.Post("/agents/:name/providers", h.CreateProvider)
	app.Post("/agents/:name/providers/chatgpt/connect", h.ConnectChatGPT)
	app.Get("/agents/:name/providers/chatgpt/connect/:session", h.ChatGPTStatus)
	app.Delete("/agents/:name/providers/chatgpt/connect/:session", h.CancelChatGPT)
	app.Post("/agents/:name/providers/:id/disconnect", h.DisconnectProvider)
	app.Post("/providers/models", h.ListModels)
	app.Get("/models/capabilities", h.GetModelCapabilities)
	app.Get("/agents/:name/providers/:id/models", h.GetProviderModels)
	app.Put("/agents/:name/providers/:id", h.UpdateProvider)
	app.Delete("/agents/:name/providers/:id", h.DeleteProvider)
	app.Post("/agents/:name/providers/default", h.SetDefaultProvider)
	app.Get("/agents/:name/channels", h.ListChannels)
	app.Put("/agents/:name/channels/:channel", h.UpsertChannel)
	app.Delete("/agents/:name/channels/:channel", h.DeleteChannel)
	app.Get("/agents/:name/config", h.GetConfig)
	app.Patch("/agents/:name/config", h.PatchConfig)
	app.Post("/agents/:name/config/reset", h.ResetConfig)
	app.Patch("/agents/:name/config/reset", h.ResetConfigFields)
	app.Get("/agents/:name/conversations", h.ListConversations)
	app.Post("/agents/:name/conversations", h.CreateConversation)
	app.Get("/agents/:name/conversations/activity", h.ConversationActivity)
	app.Get("/agents/:name/conversations/projects", h.ListConversationProjects)
	app.Get("/agents/:name/chat-folders", h.ListChatFolders)
	app.Post("/agents/:name/chat-folders", h.CreateChatFolder)
	app.Patch("/agents/:name/chat-folders/:folder", h.RenameChatFolder)
	app.Delete("/agents/:name/chat-folders/:folder", h.DeleteChatFolder)
	app.Get("/agents/:name/conversations/:id", h.GetConversation)
	app.Get("/agents/:name/conversations/:id/attachments", h.ListConversationAttachments)
	app.Get("/agents/:name/conversations/:id/git/status", h.GetConversationGitStatus)
	app.Get("/agents/:name/conversations/:id/git/log", h.GetConversationGitLog)
	app.Get("/agents/:name/conversations/:id/git/diff", h.GetConversationGitDiff)
	app.Get("/agents/:name/conversations/:id/git/diffs", h.GetConversationGitDiffs)
	app.Get("/agents/:name/conversations/:id/git/commits/:hash", h.GetConversationGitCommitDetail)
	app.Post("/agents/:name/conversations/:id/git/stage", h.StageConversationGit)
	app.Post("/agents/:name/conversations/:id/git/unstage", h.UnstageConversationGit)
	app.Post("/agents/:name/conversations/:id/git/discard", h.DiscardConversationGit)
	app.Post("/agents/:name/conversations/:id/git/discard-hunk", h.DiscardConversationGitHunk)
	app.Post("/agents/:name/conversations/:id/git/revert-turn", h.RevertConversationGitTurn)
	app.Post("/agents/:name/conversations/:id/git/commit", h.CommitConversationGit)
	app.Get("/agents/:name/conversations/:id/git/branches", h.GetConversationGitBranches)
	app.Post("/agents/:name/conversations/:id/git/checkout", h.CheckoutConversationGit)
	app.Post("/agents/:name/conversations/:id/git/fetch", h.FetchConversationGit)
	app.Post("/agents/:name/conversations/:id/git/pull", h.PullConversationGit)
	app.Post("/agents/:name/conversations/:id/git/push", h.PushConversationGit)
	app.Get("/agents/:name/conversations/:id/git/stashes", h.GetConversationGitStashes)
	app.Post("/agents/:name/conversations/:id/git/stashes", h.SaveConversationGitStash)
	app.Post("/agents/:name/conversations/:id/git/stashes/apply", h.ApplyConversationGitStash)
	app.Post("/agents/:name/conversations/:id/git/stashes/pop", h.PopConversationGitStash)
	app.Post("/agents/:name/conversations/:id/git/stashes/drop", h.DropConversationGitStash)
	app.Patch("/agents/:name/conversations/:id", h.RenameConversation)
	app.Delete("/agents/:name/conversations/:id", h.DeleteConversation)
	app.Put("/agents/:name/conversations/:id/pin", h.PinConversation)
	app.Put("/agents/:name/conversations/:id/folder", h.MoveConversation)
	app.Post("/agents/:name/conversations/:id/read", h.MarkConversationRead)
	app.Post("/agents/:name/conversations/:id/interactions", h.RespondConversationInteraction)
	app.Get("/agents/:name/logs", h.ListLogs)
	app.Get("/agents/:name/logs/stream", h.StreamLogs)
	app.Get("/agents/:name/server/status", h.GetServerStatus)
	app.Post("/agents/:name/server/start", h.StartServer)
	app.Post("/agents/:name/server/stop", h.StopServer)
	app.Post("/agents/:name/server/restart", h.RestartServer)

	// A real PTY on the API host. Off unless MYAAW_TERMINAL=1; the status route
	// lets the UI explain why it is unavailable.
	app.Get("/agents/:name/terminal", h.TerminalStatus)
	app.Post("/agents/:name/terminal", h.OpenTerminal)
	app.Get("/agents/:name/terminal-stream", h.StreamTerminalsMux)
	app.Get("/agents/:name/terminal/:id", h.GetTerminal)
	app.Get("/agents/:name/terminal/:id/stream", h.StreamTerminal)
	app.Post("/agents/:name/terminal/:id/input", h.TerminalInput)
	app.Post("/agents/:name/terminal/:id/resize", h.ResizeTerminal)
	app.Post("/agents/:name/terminal/:id/heartbeat", h.TouchTerminal)
	app.Delete("/agents/:name/terminal/:id", h.CloseTerminal)
	app.Get("/agents/:name/cron", h.ListCron)
	app.Post("/agents/:name/cron", h.AddCron)
	app.Get("/agents/:name/cron/history", h.CronHistoryAll)
	app.Delete("/agents/:name/cron/:id", h.RemoveCron)
	app.Post("/agents/:name/cron/:id/run", h.RunCron)
	app.Get("/agents/:name/cron/:id/history", h.CronHistory)

	app.Get("/agents/:name/observability/summary", h.ObservabilitySummary)
	app.Get("/agents/:name/observability/sessions", h.ObservabilitySessions)
	app.Get("/agents/:name/observability/sessions/:id", h.ObservabilitySession)
	app.Get("/agents/:name/observability/sessions/:id/stats", h.ObservabilitySessionStats)
	app.Get("/agents/:name/observability/runs", h.ObservabilityRuns)
	app.Get("/agents/:name/observability/runs/:id", h.ObservabilityRun)
	app.Delete("/agents/:name/observability/runs", h.DeleteObservabilityRuns)

	// Host-level archives live outside the agent roots, so these routes are not
	// scoped to an agent: one archive can hold every agent plus the registry.
	app.Get("/backups", h.ListBackups)
	app.Post("/backups", h.CreateBackup)
	app.Get("/backups/:name", h.DownloadBackup)
	app.Delete("/backups/:name", h.DeleteBackup)
	app.Post("/backups/:name/restore", h.RestoreBackup)

	// Multi-agent group chat rooms and orchestrator endpoints.
	app.Get("/groups", h.ListGroups)
	app.Post("/groups", h.CreateGroup)
	app.Get("/groups/:id", h.GetGroup)
	app.Patch("/groups/:id", h.UpdateGroup)
	app.Delete("/groups/:id", h.DeleteGroup)
	app.Delete("/groups/:id/messages", h.ClearGroupMessages)
	app.Post("/groups/:id/messages", h.SendGroupMessage)
	app.Post("/groups/:id/interactions", h.RespondGroupInteraction)
	app.Post("/groups/:id/read", h.MarkGroupRead)
	app.Post("/groups/:id/stop", h.StopGroupRun)
	app.Post("/groups/:id/continue", h.ContinueGroupRun)
	app.Get("/groups/:id/attachments", h.ListGroupAttachments)
	app.Post("/groups/:id/uploads/sign", h.SignGroupUploads)
	app.Get("/groups/:id/uploads/:msgId/:file", h.DownloadGroupUpload)
	app.Get("/groups/:id/stream", h.StreamGroup)

	// Cockpit: single Team delegation map and multi-project autonomous Kanban.
	app.Get("/cockpit/teams", h.GetCockpitTeam)
	app.Patch("/cockpit/teams/settings", h.UpdateCockpitTeamSettings)
	app.Put("/cockpit/teams/nodes/:nodeId", h.UpsertCockpitTeamNode)
	app.Delete("/cockpit/teams/nodes/:nodeId", h.DeleteCockpitTeamNode)
	app.Patch("/cockpit/teams/layout", h.SaveCockpitTeamLayout)
	app.Post("/cockpit/teams/edges", h.CreateCockpitTeamEdge)
	app.Patch("/cockpit/teams/edges/:edgeId", h.UpdateCockpitTeamEdge)
	app.Delete("/cockpit/teams/edges/:edgeId", h.DeleteCockpitTeamEdge)

	app.Get("/cockpit/kanban/overview", h.GetKanbanOverview)
	app.Get("/cockpit/kanban/projects", h.ListKanbanProjects)
	app.Post("/cockpit/kanban/projects", h.CreateKanbanProject)
	app.Get("/cockpit/kanban/projects/:projectId", h.GetKanbanProject)
	app.Patch("/cockpit/kanban/projects/:projectId", h.UpdateKanbanProject)
	app.Delete("/cockpit/kanban/projects/:projectId", h.DeleteKanbanProject)
	app.Post("/cockpit/kanban/projects/:projectId/cards", h.CreateKanbanCard)
	app.Get("/cockpit/kanban/cards/:cardId", h.GetKanbanCard)
	app.Patch("/cockpit/kanban/cards/:cardId", h.UpdateKanbanCard)
	app.Delete("/cockpit/kanban/cards/:cardId", h.DeleteKanbanCard)
	app.Post("/cockpit/kanban/cards/:cardId/review", h.ReviewKanbanCard)
	app.Post("/cockpit/kanban/cards/:cardId/comments", h.AddKanbanCardComment)
	app.Post("/cockpit/kanban/cards/:cardId/dispatch", h.DispatchKanbanCard)
	app.Post("/cockpit/kanban/cards/:cardId/stop", h.StopKanbanCard)

	return app, auth, groupsSvc, runtimeMgr, configSvc, cockpitSvc, nil
}

func Run(addr, version string) error {
	app, auth, groupsSvc, runtimeMgr, configSvc, cockpitSvc, err := newAppWithServices(version)
	if err != nil {
		return err
	}
	bridgeCtx, cancelBridge := context.WithCancel(context.Background())
	defer cancelBridge()
	auth.StartMaintenance(bridgeCtx)
	groupsSvc.StartEventBridge(bridgeCtx)
	cockpitSvc.StartDispatcher(bridgeCtx)
	runtimeMgr.Warmup(bridgeCtx)
	configSvc.WarmupProviderModels(bridgeCtx)
	return app.Listen(addr)
}

// corsConfig allows the local dashboards by default. A browser on another
// origin (a remote dashboard or a tunnel) must opt in through ALLOWED_ORIGINS;
// native desktop/mobile clients do not send an Origin and are unaffected.
func corsConfig() cors.Config {
	cfg := cors.Config{
		AllowMethods: []string{"GET", "POST", "HEAD", "PUT", "DELETE", "PATCH", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Myaaw-Client", "X-Myaaw-Device"},
	}

	raw := strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS"))
	switch {
	case raw == "*":
		cfg.AllowOrigins = []string{"*"}
		cfg.AllowCredentials = false
	case raw != "":
		origins := utils.ParseAllowedOrigins(raw)
		cfg.AllowOrigins = origins
		hasWildcard := false
		for _, o := range origins {
			if o == "*" {
				hasWildcard = true
				break
			}
		}
		cfg.AllowCredentials = !hasWildcard
	default:
		cfg.AllowOriginsFunc = utils.IsLoopbackOrigin
		cfg.AllowCredentials = true
	}
	return cfg
}
