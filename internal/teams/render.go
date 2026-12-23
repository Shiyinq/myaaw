package teams

import (
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"

	"myaaw/internal/agentdir"
)

// RenderContext produces the 1-hop <team>...</team> prompt context block for
// agentName from this Store. Returns "" when agentName has neither edges nor
// custom node instructions, adding zero prompt tokens for agents outside Team.
func (s *Store) RenderContext(agentName string) string {
	if s == nil {
		return ""
	}
	graph, err := s.GetGraph()
	if err != nil {
		return ""
	}
	return RenderContextFromGraph(graph, agentName)
}

// RenderContextForAgent opens ~/.myaaw/controlplane/controlplane.db in read-only
// mode (when it exists) and renders the 1-hop <team> block for agentName.
// Errors or a missing database quietly return "" so chat turns are never blocked.
func RenderContextForAgent(agentName string) string {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID {
		return ""
	}
	path, err := agentdir.ControlPlaneDBPath()
	if err != nil || path == "" {
		return ""
	}
	return RenderContextFromDBPath(path, agentName)
}

// RenderContextFromDBPath opens path read-only and renders the <team> block for agentName.
func RenderContextFromDBPath(path, agentName string) string {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID || strings.TrimSpace(path) == "" {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	dsn := "file:" + path + "?mode=ro&_busy_timeout=2000"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return ""
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	st := NewStore(db)
	return st.RenderContext(agentName)
}

// RenderContextFromGraph builds the compact 1-hop <team> XML block from graph
// for agentName. Only agentName's own instructions, direct managers, direct
// reports (1 layer), and sibling peers grouped by shared manager are included.
func RenderContextFromGraph(graph Graph, agentName string) string {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID {
		return ""
	}

	instructions := ""
	rootDisplayName := ""
	canManageTeam := false
	for _, n := range graph.Nodes {
		if n.ID == agentName {
			instructions = sanitizeMultiline(n.Instructions, MaxInstructionsRunes)
			canManageTeam = n.CanManageTeam
		}
		if n.ID == UserActorID {
			rootDisplayName = sanitizeSingleLine(n.DisplayName, MaxDisplayNameRunes)
		}
	}

	var (
		managers      []Edge
		directReports []Edge
		managerSet    = make(map[string]struct{})
		isRootDirect  = false
	)
	for _, e := range graph.Edges {
		if e.Child == agentName {
			managers = append(managers, e)
			managerSet[e.Parent] = struct{}{}
			if e.Parent == UserActorID {
				isRootDirect = true
			}
		}
		if e.Parent == agentName {
			directReports = append(directReports, e)
		}
	}

	// Group sibling peers by shared direct manager so multi-manager DAGs never
	// mix peers from unrelated branches.
	peersByManager := make(map[string][]Edge)
	if len(managerSet) > 0 {
		for _, e := range graph.Edges {
			if e.Child == agentName {
				continue
			}
			if _, ok := managerSet[e.Parent]; ok {
				peersByManager[e.Parent] = append(peersByManager[e.Parent], e)
			}
		}
	}

	if instructions == "" && len(managers) == 0 && len(directReports) == 0 {
		return ""
	}

	sort.Slice(managers, func(i, j int) bool { return managers[i].Parent < managers[j].Parent })
	sort.Slice(directReports, func(i, j int) bool { return directReports[i].Child < directReports[j].Child })

	var b strings.Builder
	b.WriteString("<team>\n")

	if instructions != "" {
		b.WriteString("Role instructions: ")
		b.WriteString(instructions)
		b.WriteByte('\n')
	}

	if len(managers) > 0 {
		parts := make([]string, 0, len(managers))
		for _, e := range managers {
			lbl := sanitizeSingleLine(e.Label, MaxLabelRunes)
			mgr := e.Parent
			if mgr == UserActorID && rootDisplayName != "" {
				if lbl != "" {
					parts = append(parts, fmt.Sprintf("%s (%s, your role: %s)", mgr, rootDisplayName, lbl))
				} else {
					parts = append(parts, fmt.Sprintf("%s (%s)", mgr, rootDisplayName))
				}
			} else if lbl != "" {
				parts = append(parts, fmt.Sprintf("%s (your role: %s)", mgr, lbl))
			} else {
				parts = append(parts, mgr)
			}
		}
		b.WriteString("Managers: ")
		b.WriteString(strings.Join(parts, ", "))
		b.WriteByte('\n')
	}

	if len(directReports) > 0 {
		b.WriteString("Direct reports (can assign via kanban tool):\n")
		for _, e := range directReports {
			b.WriteString("- ")
			b.WriteString(e.Child)
			if lbl := sanitizeSingleLine(e.Label, MaxLabelRunes); lbl != "" {
				b.WriteString(" [")
				b.WriteString(lbl)
				b.WriteByte(']')
			}
			if hint := sanitizeSingleLine(e.Hint, MaxHintRunes); hint != "" {
				b.WriteString(" — ")
				b.WriteString(hint)
			}
			b.WriteByte('\n')
		}
	}

	if len(peersByManager) > 0 {
		mgrKeys := sortedKeys(peersByManager)
		b.WriteString("Peers (can coordinate on shared cards, cannot assign):\n")
		for _, mgr := range mgrKeys {
			peers := peersByManager[mgr]
			sort.Slice(peers, func(i, j int) bool { return peers[i].Child < peers[j].Child })
			parts := make([]string, 0, len(peers))
			for _, e := range peers {
				item := e.Child
				if lbl := sanitizeSingleLine(e.Label, MaxLabelRunes); lbl != "" {
					item += " [" + lbl + "]"
				}
				parts = append(parts, item)
			}
			b.WriteString("- under ")
			b.WriteString(mgr)
			b.WriteString(": ")
			b.WriteString(strings.Join(parts, ", "))
			b.WriteByte('\n')
		}
	}

	// Keep the behavioral rule crisp and proportional to what this agent can do.
	switch {
	case len(directReports) > 0:
		b.WriteString("Rules: Answer simple requests directly. When delegating work to a direct report, call `kanban` (`create_card`, optionally with `parent_id` for subtasks) with clear scope and criteria, then reply briefly without waiting. Never assign outside your direct reports. Multiple cards assigned to the same agent run in parallel by default — if two tasks must run sequentially or edit conflicting files in the same repo, link them with `blocked_by` on `create_card` (or inspect active work via `list_cards` first). Store and exchange cross-agent files inside the Kanban card's `working_dir` (which defaults to `~/.myaaw/shared/kanban/<project_id>` when no custom directory is set), never inside another agent's `~/.myaaw/agents/<other>/` folder. When reviewing subtasks in `review`, use `kanban` (`review_card`) to approve or request changes. When woken by a kanban trigger, complete your card with `kanban` (`submit_result`).\n")
	default:
		b.WriteString("Rules: When woken by a kanban trigger, execute the assigned card within its scope and finish with `kanban` (`submit_result`). If another `in_progress` card assigned to you in a parallel session conflicts on the same repository/files or must finish first, call `kanban` (`move_status`, `status=\"blocked\"`, `blocked_by=[...]`) so you are woken automatically once it completes. Store and exchange cross-agent files inside the card's `working_dir` (such as `~/.myaaw/shared/kanban/<project_id>` or the attached project directory), never inside another agent's `~/.myaaw/agents/<other>/` folder. You cannot assign new cards to managers or peers.\n")
	}

	if isRootDirect && canManageTeam {
		b.WriteString("Team management: Because you are directly under Root with team management enabled, you can use the `teams` tool to inspect and manage agents, read/edit agent `.md` context files (except `SECURITY.md` and `BOOTSTRAP.md`), and manage nodes and delegation edges within your team subtree. When the user asks to create or manage a \"swarm\" / \"swarm agent\" / \"agent swarm\", treat \"swarm\" as an alias for the Cockpit Team and use the `teams` tool.\n")
	}

	b.WriteString("</team>")
	return b.String()
}
