package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/service"
)

// PostPullTapdStoryBugs fetches unresolved TAPD bugs linked to a TAPD story
// issue that are owned by the current TAPD token user, and creates unassigned
// Multica sub-issues for any that do not already exist.
func (h *Handler) PostPullTapdStoryBugs(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	issue, ok := h.loadIssueForUser(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	svc := service.NewTapdSyncService(h.Queries, h.IssueService, h.TapdSecretBox)
	res, err := svc.PullStoryBugs(r.Context(), issue.WorkspaceID, issue.ID, "member", parseUUID(userID))
	switch {
	case errors.Is(err, service.ErrTapdNotStory):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, service.ErrTapdNotConfigured):
		writeError(w, http.StatusConflict, "configure TAPD credentials first")
		return
	case errors.Is(err, service.ErrTapdItemNotLinked):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "issue not found")
		return
	case err != nil:
		slog.Warn("tapd: pull story bugs failed", append(logger.RequestAttrs(r), "issue_id", uuidToString(issue.ID), "error", err)...)
		writeError(w, http.StatusBadGateway, "failed to pull TAPD bugs")
		return
	}
	writeJSON(w, http.StatusOK, res)
}
