package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/service"
)

var tapdItemIDPattern = regexp.MustCompile(`^[0-9]{1,32}$`)

type tapdImportRequest struct {
	Source     string `json:"source"`
	ExternalID string `json:"external_id"`
}

// PostTapdImport imports one TAPD story or bug into the project its TAPD
// workspace is linked to, and responds with the issue. It backs "open in
// Multica" links for items no sync has imported yet; an item that is already
// imported is returned as is.
func (h *Handler) PostTapdImport(w http.ResponseWriter, r *http.Request) {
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
	var req tapdImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var kind tapd.ItemKind
	switch strings.TrimSpace(req.Source) {
	case "tapd_story":
		kind = tapd.KindStory
	case "tapd_bug":
		kind = tapd.KindBug
	default:
		writeError(w, http.StatusBadRequest, "source must be tapd_story or tapd_bug")
		return
	}
	externalID := strings.TrimSpace(req.ExternalID)
	if !tapdItemIDPattern.MatchString(externalID) {
		writeError(w, http.StatusBadRequest, "external_id must be a TAPD item ID")
		return
	}

	svc := service.NewTapdSyncService(h.Queries, h.IssueService, h.TapdSecretBox)
	issue, err := svc.ImportItem(r.Context(), wsID, kind, externalID, "member", parseUUID(userID))
	switch {
	case errors.Is(err, service.ErrTapdNotConfigured):
		writeError(w, http.StatusConflict, "configure TAPD credentials first")
		return
	case errors.Is(err, service.ErrTapdItemNotLinked), errors.Is(err, service.ErrTapdItemNotFound):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		slog.Warn("tapd: import item failed", append(logger.RequestAttrs(r), "tapd_id", externalID, "error", err)...)
		writeError(w, http.StatusBadGateway, "failed to import the TAPD item")
		return
	}
	writeJSON(w, http.StatusOK, IssueExternalRefResponse{
		ID:         uuidToString(issue.ID),
		Identifier: fmt.Sprintf("%s-%d", h.getIssuePrefix(r.Context(), wsID), issue.Number),
	})
}
