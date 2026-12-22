package handler

import (
	"net/http"

	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// ListIssuesAwaitingReply returns the ids of open agent-assigned issues where
// the agent wrote the latest comment, so the issue is waiting on a member.
// Backs the "awaiting reply" sub-status on issue lists.
func (h *Handler) ListIssuesAwaitingReply(w http.ResponseWriter, r *http.Request) {
	workspaceID := h.resolveWorkspaceID(r)
	wsUUID, ok := parseUUIDOrBadRequest(w, workspaceID, "workspace id")
	if !ok {
		return
	}
	hidden, ok := h.requestHiddenProjects(w, r, workspaceID)
	if !ok {
		return
	}
	ids, err := h.Queries.ListIssueIDsAwaitingMemberReply(r.Context(), db.ListIssueIDsAwaitingMemberReplyParams{
		WorkspaceID:      wsUUID,
		HiddenProjectIds: hidden.Param(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list issues awaiting reply")
		return
	}
	issueIDs := make([]string, len(ids))
	for i, id := range ids {
		issueIDs[i] = uuidToString(id)
	}
	writeJSON(w, http.StatusOK, map[string][]string{"issue_ids": issueIDs})
}
