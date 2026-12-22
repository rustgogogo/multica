package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// IssueExternalRefResponse names the issue imported from an external item.
type IssueExternalRefResponse struct {
	ID         string `json:"id"`
	Identifier string `json:"identifier"`
}

// GetIssueByExternalRef finds the issue imported from an external item, e.g.
// ?source=tapd_story&external_id=1100000001000000123. It backs links from the
// external tool into Multica; 404 when no visible issue came from that item.
func (h *Handler) GetIssueByExternalRef(w http.ResponseWriter, r *http.Request) {
	workspaceID := h.resolveWorkspaceID(r)
	wsUUID, ok := parseUUIDOrBadRequest(w, workspaceID, "workspace id")
	if !ok {
		return
	}
	source := strings.TrimSpace(r.URL.Query().Get("source"))
	externalID := strings.TrimSpace(r.URL.Query().Get("external_id"))
	if source == "" || externalID == "" {
		writeError(w, http.StatusBadRequest, "source and external_id are required")
		return
	}
	hidden, ok := h.requestHiddenProjects(w, r, workspaceID)
	if !ok {
		return
	}
	issue, err := h.Queries.GetIssueByExternalRef(r.Context(), db.GetIssueByExternalRefParams{
		WorkspaceID:    wsUUID,
		ExternalSource: pgtype.Text{String: source, Valid: true},
		ExternalID:     pgtype.Text{String: externalID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !hidden.CanSeeProject(issue.ProjectID)) {
		writeError(w, http.StatusNotFound, "issue not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to look up issue")
		return
	}
	writeJSON(w, http.StatusOK, IssueExternalRefResponse{
		ID:         uuidToString(issue.ID),
		Identifier: fmt.Sprintf("%s-%d", h.getIssuePrefix(r.Context(), wsUUID), issue.Number),
	})
}
