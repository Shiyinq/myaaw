package handler

import (
	"myaaw/internal/services/controlplane/service"

	"github.com/gofiber/fiber/v3"
)

type Handler struct {
	auth          *service.AuthService
	agents        *service.AgentService
	proxy         *service.ProxyService
	files         *service.FileService
	projects      *service.ProjectService
	config        *service.ConfigService
	conversations *service.ConversationService
	logs          *service.LogsService
	server        *service.ServerService
	cron          *service.CronService
	skills        *service.SkillService
	tools         *service.ToolsService
	contacts      *service.ContactService
	observability *service.ObservabilityService
	approvals     *service.ApprovalsService
	terminals     *service.TerminalService
	backups       *service.BackupService
	groups        *service.GroupService
	runtimes      *service.RuntimeManageService
	workspace     *service.WorkspaceService
	git           *service.GitService
	cockpit       *service.CockpitService
}

func New(
	auth *service.AuthService,
	agents *service.AgentService,
	proxy *service.ProxyService,
	files *service.FileService,
	projects *service.ProjectService,
	configSvc *service.ConfigService,
	conversations *service.ConversationService,
	logs *service.LogsService,
	server *service.ServerService,
	cronSvc *service.CronService,
	skillsSvc *service.SkillService,
	toolsSvc *service.ToolsService,
	contactsSvc *service.ContactService,
	observabilitySvc *service.ObservabilityService,
	approvalsSvc *service.ApprovalsService,
	terminals *service.TerminalService,
	backupsSvc *service.BackupService,
	groupsSvc *service.GroupService,
) *Handler {
	if conversations != nil && groupsSvc != nil {
		conversations.SetGroupWorkingDirResolver(groupsSvc.ResolveWorkingDir)
	}
	return &Handler{
		auth:          auth,
		agents:        agents,
		proxy:         proxy,
		files:         files,
		projects:      projects,
		config:        configSvc,
		conversations: conversations,
		logs:          logs,
		server:        server,
		cron:          cronSvc,
		skills:        skillsSvc,
		tools:         toolsSvc,
		contacts:      contactsSvc,
		observability: observabilitySvc,
		approvals:     approvalsSvc,
		terminals:     terminals,
		backups:       backupsSvc,
		groups:        groupsSvc,
		workspace:     service.NewWorkspaceService(),
		git:           service.NewGitService(conversations),
	}
}

// SetRuntimeManager attaches the global external runtime management service.
func (h *Handler) SetRuntimeManager(mgr *service.RuntimeManageService) {
	h.runtimes = mgr
}

// SetCockpit attaches the Cockpit Teams & Kanban service.
func (h *Handler) SetCockpit(cockpit *service.CockpitService) {
	h.cockpit = cockpit
}

// Health reports whether the control plane is accepting requests.
// @Summary      Health check
// @Tags         System
// @Produce      json
// @Success      200 {object} HealthResponse
// @Router       /health [get]
func (h *Handler) Health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}
