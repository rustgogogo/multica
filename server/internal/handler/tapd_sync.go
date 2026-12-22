package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/service"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// Default schedule of the TAPD sync autopilot. Admins change it on the
// autopilot page like any other schedule trigger.
const (
	tapdSyncDefaultCron     = "0 * * * *"
	tapdSyncDefaultTimezone = "UTC"
)

type TapdWorkspaceLinkResponse struct {
	TapdWorkspaceID   string  `json:"tapd_workspace_id"`
	TapdWorkspaceName string  `json:"tapd_workspace_name"`
	ProjectID         string  `json:"project_id"`
	LastSyncedAt      *string `json:"last_synced_at"`
}

type TapdWorkspaceOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ListTapdWorkspacesResponse struct {
	Links []TapdWorkspaceLinkResponse `json:"links"`
}

type ListTapdWorkspaceOptionsResponse struct {
	Workspaces []TapdWorkspaceOption `json:"workspaces"`
}

func tapdLinkToResponse(l db.TapdProjectLink) TapdWorkspaceLinkResponse {
	return TapdWorkspaceLinkResponse{
		TapdWorkspaceID:   l.TapdWorkspaceID,
		TapdWorkspaceName: l.TapdWorkspaceName,
		ProjectID:         uuidToString(l.ProjectID),
		LastSyncedAt:      timestampToPtr(l.LastSyncedAt),
	}
}

// writeTapdUpstreamError maps a TAPD API failure onto a client response.
func writeTapdUpstreamError(w http.ResponseWriter, r *http.Request, action string, err error) {
	slog.Warn("tapd: "+action+" failed", append(logger.RequestAttrs(r), "error", err)...)
	if tapd.IsUnauthorized(err) {
		writeError(w, http.StatusBadGateway, "TAPD rejected the access token")
		return
	}
	writeError(w, http.StatusBadGateway, fmt.Sprintf("TAPD request failed: %v", err))
}

func (h *Handler) ListTapdWorkspaces(w http.ResponseWriter, r *http.Request) {
	if !h.requireTapdEnabled(w) {
		return
	}
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	links, err := h.Queries.ListTapdProjectLinks(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list TAPD workspaces")
		return
	}
	resp := ListTapdWorkspacesResponse{Links: make([]TapdWorkspaceLinkResponse, 0, len(links))}
	for _, l := range links {
		resp.Links = append(resp.Links, tapdLinkToResponse(l))
	}
	writeJSON(w, http.StatusOK, resp)
}

// ListTapdWorkspaceOptions lists the TAPD workspaces the access token's user
// participates in, for picking one to bind.
func (h *Handler) ListTapdWorkspaceOptions(w http.ResponseWriter, r *http.Request) {
	if !h.requireTapdEnabled(w) {
		return
	}
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	client, _, ok := h.tapdClientFor(w, r, wsID)
	if !ok {
		return
	}
	list, err := client.ListWorkspaces(r.Context())
	if err != nil {
		writeTapdUpstreamError(w, r, "list workspaces", err)
		return
	}
	resp := ListTapdWorkspaceOptionsResponse{Workspaces: make([]TapdWorkspaceOption, 0, len(list))}
	for _, ws := range list {
		resp.Workspaces = append(resp.Workspaces, TapdWorkspaceOption{ID: ws.ID, Name: ws.Name})
	}
	writeJSON(w, http.StatusOK, resp)
}

type BindTapdWorkspaceRequest struct {
	TapdWorkspaceID string `json:"tapd_workspace_id"`
}

// PostTapdBindWorkspace binds a TAPD workspace by creating a Multica project
// named after it and linking the two. The TAPD workspace is looked up with
// the stored credentials, which both proves the token can read it and
// supplies the name. Binding an already-bound workspace returns the existing
// link without creating another project. The first link creates the
// tapd_sync system autopilot.
func (h *Handler) PostTapdBindWorkspace(w http.ResponseWriter, r *http.Request) {
	if !h.requireTapdEnabled(w) {
		return
	}
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	var req BindTapdWorkspaceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	tapdWorkspaceID := strings.TrimSpace(req.TapdWorkspaceID)
	if tapdWorkspaceID == "" {
		writeError(w, http.StatusBadRequest, "tapd_workspace_id is required")
		return
	}
	existing, err := h.Queries.GetTapdProjectLinkByTapdWorkspace(r.Context(), db.GetTapdProjectLinkByTapdWorkspaceParams{
		WorkspaceID:     wsID,
		TapdWorkspaceID: tapdWorkspaceID,
	})
	if err == nil {
		writeJSON(w, http.StatusOK, tapdLinkToResponse(existing))
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		slog.Warn("tapd: load link failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to link TAPD workspace")
		return
	}

	client, _, ok := h.tapdClientFor(w, r, wsID)
	if !ok {
		return
	}
	tapdWS, err := client.GetWorkspace(r.Context(), tapdWorkspaceID)
	if err != nil {
		writeTapdUpstreamError(w, r, "get workspace", err)
		return
	}
	name := tapdWS.Name
	if name == "" {
		name = tapdWorkspaceID
	}

	actor := parseUUID(userID)
	if _, err := h.ensureTapdSyncAutopilot(r.Context(), wsID, actor); err != nil {
		if errors.Is(err, errTapdNoAgent) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		slog.Warn("tapd: ensure sync autopilot failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to set up the TAPD sync autopilot")
		return
	}

	// The project and the link are created together so a failed link never
	// leaves an orphan project behind.
	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to link TAPD workspace")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)
	project, err := qtx.CreateProject(r.Context(), db.CreateProjectParams{
		WorkspaceID: wsID,
		Title:       sanitizeNullBytes(name),
		Status:      "planned",
		Priority:    "none",
		CreatorType: pgtype.Text{String: "member", Valid: true},
		CreatorID:   actor,
	})
	if err != nil {
		h.writeProjectWriteError(w, r, err, "create")
		return
	}
	link, err := qtx.UpsertTapdProjectLink(r.Context(), db.UpsertTapdProjectLinkParams{
		WorkspaceID:       wsID,
		TapdWorkspaceID:   tapdWorkspaceID,
		TapdWorkspaceName: name,
		ProjectID:         project.ID,
	})
	if err != nil {
		slog.Warn("tapd: save link failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to link TAPD workspace")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to link TAPD workspace")
		return
	}
	h.publish(protocol.EventProjectCreated, uuidToString(wsID), "member", userID, map[string]any{"project": projectToResponse(project)})
	writeJSON(w, http.StatusOK, tapdLinkToResponse(link))
}

// DeleteTapdWorkspaceLink stops syncing one TAPD workspace. Issues already
// imported stay in their project.
func (h *Handler) DeleteTapdWorkspaceLink(w http.ResponseWriter, r *http.Request) {
	if !h.requireTapdEnabled(w) {
		return
	}
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	tapdWorkspaceID := strings.TrimSpace(chi.URLParam(r, "tapdWorkspaceId"))
	if err := h.Queries.DeleteTapdProjectLink(r.Context(), db.DeleteTapdProjectLinkParams{
		WorkspaceID:     wsID,
		TapdWorkspaceID: tapdWorkspaceID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to unlink TAPD workspace")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PostTapdSync runs the sync now as a manual run of the tapd_sync system
// autopilot, so it shows up in the autopilot's run history like scheduled
// runs. Responds with the finished run.
func (h *Handler) PostTapdSync(w http.ResponseWriter, r *http.Request) {
	if !h.requireTapdEnabled(w) {
		return
	}
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	ap, err := h.Queries.GetAutopilotByWorkspaceAndSystemType(r.Context(), db.GetAutopilotByWorkspaceAndSystemTypeParams{
		WorkspaceID: wsID,
		SystemType:  pgtype.Text{String: service.TapdSyncSystemType, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "link a TAPD workspace to a project first")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load the TAPD sync autopilot")
		return
	}
	run, _, err := h.AutopilotService.DispatchAutopilotManual(r.Context(), ap, pgtype.UUID{}, nil, parseUUID(userID))
	if err != nil || run == nil {
		slog.Warn("tapd: manual sync failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to run TAPD sync")
		return
	}
	writeJSON(w, http.StatusOK, runToResponse(*run))
}

var errTapdNoAgent = errors.New("the TAPD sync autopilot needs an agent as its assignee; create an agent first")

// ensureTapdSyncAutopilot returns the workspace's tapd_sync system autopilot,
// creating it (active, hourly schedule) on first use and re-activating it if
// a disconnect paused it.
//
// Autopilots require an assignee, but a system run never dispatches to it.
// The assignee defaults to the workspace's oldest active agent; admins can
// change it on the autopilot page.
func (h *Handler) ensureTapdSyncAutopilot(ctx context.Context, wsID, actor pgtype.UUID) (db.Autopilot, error) {
	key := db.GetAutopilotByWorkspaceAndSystemTypeParams{
		WorkspaceID: wsID,
		SystemType:  pgtype.Text{String: service.TapdSyncSystemType, Valid: true},
	}
	ap, err := h.Queries.GetAutopilotByWorkspaceAndSystemType(ctx, key)
	if err == nil {
		if ap.Status != "paused" {
			return ap, nil
		}
		resumed, err := h.Queries.ResumeSystemAutopilot(ctx, ap.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ap, nil
		}
		if err != nil {
			return db.Autopilot{}, fmt.Errorf("resume tapd sync autopilot: %w", err)
		}
		if err := h.recordAutopilotRuleVersion(ctx, h.Queries, resumed, "member", actor); err != nil {
			slog.Warn("tapd: record resume rule version failed", "error", err)
		}
		h.publishTapdAutopilot(protocol.EventAutopilotUpdated, resumed, actor)
		return resumed, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.Autopilot{}, err
	}

	agents, err := h.Queries.ListAgents(ctx, wsID)
	if err != nil {
		return db.Autopilot{}, fmt.Errorf("list agents: %w", err)
	}
	if len(agents) == 0 {
		return db.Autopilot{}, errTapdNoAgent
	}
	nextRun, err := computeNextRun(tapdSyncDefaultCron, tapdSyncDefaultTimezone)
	if err != nil {
		return db.Autopilot{}, err
	}

	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return db.Autopilot{}, err
	}
	defer tx.Rollback(ctx)
	qtx := h.Queries.WithTx(tx)
	created, err := qtx.CreateAutopilot(ctx, db.CreateAutopilotParams{
		WorkspaceID:   wsID,
		Title:         "TAPD sync",
		Description:   pgtype.Text{String: "Imports TAPD stories and bugs of the linked TAPD workspaces as issues. Managed by the TAPD integration; it cannot be deleted.", Valid: true},
		AssigneeType:  "agent",
		AssigneeID:    agents[0].ID,
		Status:        "active",
		ExecutionMode: "run_only",
		CreatedByType: "member",
		CreatedByID:   actor,
		SystemType:    key.SystemType,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// A concurrent bind created it first.
			return h.Queries.GetAutopilotByWorkspaceAndSystemType(ctx, key)
		}
		return db.Autopilot{}, fmt.Errorf("create tapd sync autopilot: %w", err)
	}
	if _, err := qtx.CreateAutopilotTrigger(ctx, db.CreateAutopilotTriggerParams{
		AutopilotID:     created.ID,
		Kind:            "schedule",
		Enabled:         true,
		CronExpression:  pgtype.Text{String: tapdSyncDefaultCron, Valid: true},
		Timezone:        pgtype.Text{String: tapdSyncDefaultTimezone, Valid: true},
		NextRunAt:       nextRunTimestamp(nextRun),
		PublishedByType: pgtype.Text{String: "member", Valid: true},
		PublishedByID:   actor,
		CreatedByType:   pgtype.Text{String: "member", Valid: true},
		CreatedByID:     actor,
	}); err != nil {
		return db.Autopilot{}, fmt.Errorf("create tapd sync trigger: %w", err)
	}
	if err := h.recordAutopilotRuleVersion(ctx, qtx, created, "member", actor); err != nil {
		return db.Autopilot{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return db.Autopilot{}, err
	}
	h.publishTapdAutopilot(protocol.EventAutopilotCreated, created, actor)
	return created, nil
}

// pauseTapdSyncAutopilot stops scheduled syncs after a disconnect.
func (h *Handler) pauseTapdSyncAutopilot(ctx context.Context, wsID, actor pgtype.UUID) {
	ap, err := h.Queries.GetAutopilotByWorkspaceAndSystemType(ctx, db.GetAutopilotByWorkspaceAndSystemTypeParams{
		WorkspaceID: wsID,
		SystemType:  pgtype.Text{String: service.TapdSyncSystemType, Valid: true},
	})
	if err != nil {
		return
	}
	paused, err := h.Queries.SystemPauseAutopilot(ctx, ap.ID)
	if err != nil {
		return
	}
	if err := h.recordAutopilotRuleVersion(ctx, h.Queries, paused, "member", actor); err != nil {
		slog.Warn("tapd: record pause rule version failed", "error", err)
	}
	h.publishTapdAutopilot(protocol.EventAutopilotUpdated, paused, actor)
}

func (h *Handler) publishTapdAutopilot(eventType string, ap db.Autopilot, actor pgtype.UUID) {
	h.publish(eventType, uuidToString(ap.WorkspaceID), "member", uuidToString(actor), map[string]any{
		"autopilot": autopilotToResponse(ap, nil),
	})
}
