package handler

import (
	"errors"
	"strconv"
	"strings"

	"myaaw/internal/kanban"
	"myaaw/internal/teams"

	"github.com/gofiber/fiber/v3"
)

func parseQueryInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func parseQueryBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// cockpitTeamLayoutRequest is the JSON payload for PATCH /cockpit/teams/layout.
type cockpitTeamLayoutRequest struct {
	Nodes []teams.LayoutItem `json:"nodes"`
}

// --- Cockpit Team Handlers ---

// GetCockpitTeam returns the active Team delegation graph.
// @Summary      Get Cockpit team graph
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} teams.Graph
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/teams [get]
func (h *Handler) GetCockpitTeam(c fiber.Ctx) error {
	graph, err := h.cockpit.GetTeam()
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(graph)
}

// UpdateCockpitTeamSettings updates team-wide Cockpit settings such as the default per-agent parallel card limit.
// @Summary      Update Cockpit team settings
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body teams.SettingsPatch true "Team settings patch (default_max_concurrent_cards: 1-50, default 8)"
// @Success      200 {object} teams.Settings
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/teams/settings [patch]
func (h *Handler) UpdateCockpitTeamSettings(c fiber.Ctx) error {
	var patch teams.SettingsPatch
	if err := c.Bind().JSON(&patch); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	settings, err := h.cockpit.UpdateTeamSettings(patch)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(settings)
}

// UpsertCockpitTeamNode adds or updates a node on the Team canvas.
// @Summary      Upsert team node
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        nodeId path string true "Node ID ('user' or agent name)"
// @Param        request body teams.NodePatch false "Node patch (display_name max 20 chars, description max 160 chars, position, instructions max 2000 chars, max_concurrent_cards 0=team default or 1-50, and/or can_manage_team)"
// @Success      200 {object} teams.Node
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/teams/nodes/{nodeId} [put]
func (h *Handler) UpsertCockpitTeamNode(c fiber.Ctx) error {
	nodeID := strings.TrimSpace(c.Params("nodeId"))
	var patch teams.NodePatch
	if len(c.Body()) > 0 {
		if err := c.Bind().JSON(&patch); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
		}
	}
	node, err := h.cockpit.UpsertTeamNode(nodeID, patch)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(node)
}

// DeleteCockpitTeamNode removes an agent node and its incident edges from the Team graph.
// @Summary      Delete team node
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        nodeId path string true "Agent node ID"
// @Success      200 {object} map[string]bool
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/teams/nodes/{nodeId} [delete]
func (h *Handler) DeleteCockpitTeamNode(c fiber.Ctx) error {
	nodeID := strings.TrimSpace(c.Params("nodeId"))
	if err := h.cockpit.RemoveTeamNode(nodeID); err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// SaveCockpitTeamLayout persists canvas coordinates for multiple Team nodes at once.
// @Summary      Save team layout
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body cockpitTeamLayoutRequest true "Node coordinates"
// @Success      200 {object} map[string]bool
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/teams/layout [patch]
func (h *Handler) SaveCockpitTeamLayout(c fiber.Ctx) error {
	var body cockpitTeamLayoutRequest
	if err := c.Bind().JSON(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if err := h.cockpit.SaveTeamLayout(body.Nodes); err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// CreateCockpitTeamEdge creates a directed delegation edge between two Team nodes.
// @Summary      Create team edge
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body teams.CreateEdgeInput true "Edge definition (label max 20 chars, hint max 280 chars)"
// @Success      201 {object} teams.Edge
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/teams/edges [post]
func (h *Handler) CreateCockpitTeamEdge(c fiber.Ctx) error {
	var in teams.CreateEdgeInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	edge, err := h.cockpit.CreateTeamEdge(in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(edge)
}

// UpdateCockpitTeamEdge updates a Team edge's role label or delegation hint.
// @Summary      Update team edge
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        edgeId path string true "Edge ID"
// @Param        request body teams.UpdateEdgeInput true "Edge patch (label max 20 chars, hint max 280 chars)"
// @Success      200 {object} teams.Edge
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/teams/edges/{edgeId} [patch]
func (h *Handler) UpdateCockpitTeamEdge(c fiber.Ctx) error {
	edgeID := strings.TrimSpace(c.Params("edgeId"))
	var in teams.UpdateEdgeInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	edge, err := h.cockpit.UpdateTeamEdge(edgeID, in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(edge)
}

// DeleteCockpitTeamEdge deletes a delegation edge from the Team graph.
// @Summary      Delete team edge
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        edgeId path string true "Edge ID"
// @Success      200 {object} map[string]bool
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/teams/edges/{edgeId} [delete]
func (h *Handler) DeleteCockpitTeamEdge(c fiber.Ctx) error {
	edgeID := strings.TrimSpace(c.Params("edgeId"))
	if err := h.cockpit.DeleteTeamEdge(edgeID); err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// --- Cockpit Kanban Handlers ---

// GetKanbanOverview returns lightweight global Cockpit Kanban counts, top
// spotlight cards, and live run states without loading full project boards.
// @Summary      Get Kanban overview summary
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        limit query int false "Max spotlight cards (default 12, max 50)"
// @Success      200 {object} service.KanbanOverviewResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/kanban/overview [get]
func (h *Handler) GetKanbanOverview(c fiber.Ctx) error {
	limit := parseQueryInt(c.Query("limit"))
	overview, err := h.cockpit.GetKanbanOverview(limit)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(overview)
}

// ListKanbanProjects lists Kanban projects with optional search and pagination.
// @Summary      List Kanban projects
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        q query string false "Search by project name, description, or working_dir"
// @Param        limit query int false "Page size (0 = all projects)"
// @Param        offset query int false "Pagination offset"
// @Param        include_id query string false "Ensure this project ID is included on page 0"
// @Success      200 {object} kanban.ProjectPage
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/kanban/projects [get]
func (h *Handler) ListKanbanProjects(c fiber.Ctx) error {
	filter := kanban.ProjectFilter{
		Search:    strings.TrimSpace(c.Query("q")),
		Limit:     parseQueryInt(c.Query("limit")),
		Offset:    parseQueryInt(c.Query("offset")),
		IncludeID: strings.TrimSpace(c.Query("include_id")),
	}
	page, err := h.cockpit.ListProjectsPage(filter)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(page)
}

// CreateKanbanProject creates a new Kanban project board.
// @Summary      Create Kanban project
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body kanban.CreateProjectInput true "Project definition"
// @Success      201 {object} kanban.Project
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /cockpit/kanban/projects [post]
func (h *Handler) CreateKanbanProject(c fiber.Ctx) error {
	var in kanban.CreateProjectInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	p, err := h.cockpit.CreateProject(in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(p)
}

// GetKanbanProject returns a Kanban project board with cards, live run states,
// server-computed facets, and pagination metadata.
// @Summary      Get Kanban project board
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        projectId path string true "Project ID"
// @Param        status query string false "Filter by card status"
// @Param        exclude_outcomes query bool false "Exclude failed and cancelled cards when status is empty"
// @Param        priority query string false "Filter by card priority (low, medium, high, urgent)"
// @Param        assignee query string false "Filter by assignee"
// @Param        q query string false "Search query"
// @Param        sort query string false "Sort field (updated_at, created_at, seq, title, status, priority, assignee)"
// @Param        dir query string false "Sort direction (asc, desc)"
// @Param        limit query int false "Page size (0 = all matching cards)"
// @Param        offset query int false "Pagination offset"
// @Param        per_status_limit query int false "Cap returned cards per status column (for Board view)"
// @Param        compact query bool false "Return lightweight card summaries without description/criteria/result_summary"
// @Success      200 {object} service.ProjectBoard
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/projects/{projectId} [get]
func (h *Handler) GetKanbanProject(c fiber.Ctx) error {
	projectID := strings.TrimSpace(c.Params("projectId"))
	filter := kanban.CardFilter{
		Status:          kanban.Status(strings.TrimSpace(c.Query("status"))),
		ExcludeOutcomes: parseQueryBool(c.Query("exclude_outcomes")),
		Priority:        kanban.Priority(strings.ToLower(strings.TrimSpace(c.Query("priority")))),
		Assignee:        strings.TrimSpace(c.Query("assignee")),
		Search:          strings.TrimSpace(c.Query("q")),
		SortBy:          strings.TrimSpace(c.Query("sort")),
		SortDir:         strings.TrimSpace(c.Query("dir")),
		Limit:           parseQueryInt(c.Query("limit")),
		Offset:          parseQueryInt(c.Query("offset")),
		PerStatusLimit:  parseQueryInt(c.Query("per_status_limit")),
		Compact:         parseQueryBool(c.Query("compact")),
	}
	board, err := h.cockpit.GetProjectBoard(projectID, filter)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(board)
}

// UpdateKanbanProject updates a Kanban project's metadata or working directory.
// @Summary      Update Kanban project
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        projectId path string true "Project ID"
// @Param        request body kanban.UpdateProjectInput true "Project patch"
// @Success      200 {object} kanban.Project
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/projects/{projectId} [patch]
func (h *Handler) UpdateKanbanProject(c fiber.Ctx) error {
	projectID := strings.TrimSpace(c.Params("projectId"))
	var in kanban.UpdateProjectInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	p, err := h.cockpit.UpdateProject(projectID, in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(p)
}

// DeleteKanbanProject deletes a non-default Kanban project and its cards.
// @Summary      Delete Kanban project
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        projectId path string true "Project ID"
// @Success      200 {object} map[string]bool
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/projects/{projectId} [delete]
func (h *Handler) DeleteKanbanProject(c fiber.Ctx) error {
	projectID := strings.TrimSpace(c.Params("projectId"))
	if err := h.cockpit.DeleteProject(projectID); err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// CreateKanbanCard creates a new Kanban card inside a project.
// @Summary      Create Kanban card
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        projectId path string true "Project ID"
// @Param        request body kanban.CreateCardInput true "Card definition"
// @Success      201 {object} kanban.Card
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      403 {object} common.ErrorResponse
// @Router       /cockpit/kanban/projects/{projectId}/cards [post]
func (h *Handler) CreateKanbanCard(c fiber.Ctx) error {
	projectID := strings.TrimSpace(c.Params("projectId"))
	var in kanban.CreateCardInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	card, err := h.cockpit.CreateCard(projectID, in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(card)
}

// GetKanbanCard returns full card details including subtasks, dependencies, comments, status history, and live run state.
// @Summary      Get Kanban card detail
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        cardId path string true "Card ID (e.g. '42' or '#42')"
// @Success      200 {object} service.CardDetailResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/cards/{cardId} [get]
func (h *Handler) GetKanbanCard(c fiber.Ctx) error {
	cardID := strings.TrimSpace(c.Params("cardId"))
	detail, err := h.cockpit.GetCardDetail(cardID)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(detail)
}

// UpdateKanbanCard updates fields, status, assignee, or dependencies on a Kanban card.
// @Summary      Update Kanban card
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        cardId path string true "Card ID"
// @Param        request body kanban.UpdateCardInput true "Card patch"
// @Success      200 {object} kanban.Card
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      403 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/cards/{cardId} [patch]
func (h *Handler) UpdateKanbanCard(c fiber.Ctx) error {
	cardID := strings.TrimSpace(c.Params("cardId"))
	var in kanban.UpdateCardInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	card, err := h.cockpit.UpdateCard(cardID, in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(card)
}

// DeleteKanbanCard deletes a Kanban card and its dependent metadata.
// @Summary      Delete Kanban card
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        cardId path string true "Card ID"
// @Success      200 {object} map[string]bool
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/cards/{cardId} [delete]
func (h *Handler) DeleteKanbanCard(c fiber.Ctx) error {
	cardID := strings.TrimSpace(c.Params("cardId"))
	if err := h.cockpit.DeleteCard(cardID); err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// ReviewKanbanCard approves or requests changes on a card in review.
// @Summary      Review Kanban card
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        cardId path string true "Card ID"
// @Param        request body kanban.ReviewCardInput true "Review decision"
// @Success      200 {object} kanban.Card
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      403 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/cards/{cardId}/review [post]
func (h *Handler) ReviewKanbanCard(c fiber.Ctx) error {
	cardID := strings.TrimSpace(c.Params("cardId"))
	var in kanban.ReviewCardInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	card, err := h.cockpit.ReviewCard(cardID, in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(card)
}

// AddKanbanCardComment posts a note, question, or answer on a Kanban card.
// @Summary      Add Kanban card comment
// @Tags         Cockpit
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        cardId path string true "Card ID"
// @Param        request body kanban.CreateCommentInput true "Comment payload"
// @Success      201 {object} kanban.Comment
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      403 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/cards/{cardId}/comments [post]
func (h *Handler) AddKanbanCardComment(c fiber.Ctx) error {
	cardID := strings.TrimSpace(c.Params("cardId"))
	var in kanban.CreateCommentInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	cm, err := h.cockpit.AddCardComment(cardID, in)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(cm)
}

// DispatchKanbanCard manually queues or re-dispatches execution for a card's assignee.
// @Summary      Dispatch Kanban card
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        cardId path string true "Card ID"
// @Success      200 {object} map[string]bool
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/cards/{cardId}/dispatch [post]
func (h *Handler) DispatchKanbanCard(c fiber.Ctx) error {
	cardID := strings.TrimSpace(c.Params("cardId"))
	if err := h.cockpit.DispatchCard(cardID); err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// StopKanbanCard cancels the active autonomous agent run for a Kanban card.
// @Summary      Stop Kanban card run
// @Tags         Cockpit
// @Produce      json
// @Security     BearerAuth
// @Param        cardId path string true "Card ID"
// @Success      200 {object} map[string]bool
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /cockpit/kanban/cards/{cardId}/stop [post]
func (h *Handler) StopKanbanCard(c fiber.Ctx) error {
	cardID := strings.TrimSpace(c.Params("cardId"))
	stopped, err := h.cockpit.StopCardRun(cardID)
	if err != nil {
		return mapCockpitError(c, err)
	}
	return c.JSON(fiber.Map{"stopped": stopped})
}

func mapCockpitError(c fiber.Ctx, err error) error {
	if code := teams.ErrorCode(err); code != "" {
		status := fiber.StatusBadRequest
		if errors.Is(err, teams.ErrEdgeNotFound) {
			status = fiber.StatusNotFound
		}
		return c.Status(status).JSON(fiber.Map{"error": err.Error(), "code": code})
	}
	switch {
	case errors.Is(err, kanban.ErrProjectNotFound), errors.Is(err, kanban.ErrCardNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, kanban.ErrForbidden), errors.Is(err, kanban.ErrDelegationDenied), errors.Is(err, kanban.ErrCoordinationDenied):
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, kanban.ErrDefaultProjectProtected),
		errors.Is(err, kanban.ErrInvalidInput),
		errors.Is(err, kanban.ErrInvalidStatus),
		errors.Is(err, kanban.ErrDependencyCycle),
		errors.Is(err, kanban.ErrMaxDepthExceeded),
		errors.Is(err, kanban.ErrMaxSubtasksExceeded),
		errors.Is(err, kanban.ErrMaxReviewRoundsExceeded),
		errors.Is(err, kanban.ErrInvalidWorkingDir):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
}
