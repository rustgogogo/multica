package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const (
	projectStatusTrendDefaultDays = 7
	projectStatusTrendMaxDays     = 30
)

// ProjectStatusTrendDay is how many of the project's issues sat in each
// status at the end of one local day.
type ProjectStatusTrendDay struct {
	Date   string           `json:"date"`
	Counts map[string]int64 `json:"counts"`
}

type ProjectStatusTrendResponse struct {
	Days []ProjectStatusTrendDay `json:"days"`
}

// GetProjectStatusTrend returns the daily status distribution of a project's
// issues over the last ?days= local days (default 7, at most 30), oldest
// first. ?tz= is an IANA zone that decides where each day ends; it defaults
// to UTC. Every day in the range is present, with empty counts when the
// project had no issues yet.
func (h *Handler) GetProjectStatusTrend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workspaceID := h.resolveWorkspaceID(r)
	idUUID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "project id")
	if !ok {
		return
	}
	wsUUID, ok := parseUUIDOrBadRequest(w, workspaceID, "workspace id")
	if !ok {
		return
	}
	project, err := h.Queries.GetProjectInWorkspace(ctx, db.GetProjectInWorkspaceParams{
		ID: idUUID, WorkspaceID: wsUUID,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	if !h.requireProjectVisible(w, r, workspaceID, project.ID, http.StatusNotFound, "project not found") {
		return
	}

	days := projectStatusTrendDefaultDays
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "days must be a positive integer")
			return
		}
		days = min(n, projectStatusTrendMaxDays)
	}
	tz := strings.TrimSpace(r.URL.Query().Get("tz"))
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tz must be an IANA time zone")
		return
	}

	rows, err := h.Queries.ListProjectDailyStatusCounts(ctx, db.ListProjectDailyStatusCountsParams{
		WorkspaceID: wsUUID,
		ProjectID:   project.ID,
		Tz:          loc.String(),
		DayCount:    int32(days),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load project status trend")
		return
	}

	byDate := make(map[string]map[string]int64, days)
	for _, row := range rows {
		if !row.Day.Valid {
			continue
		}
		date := row.Day.Time.Format(time.DateOnly)
		if byDate[date] == nil {
			byDate[date] = map[string]int64{}
		}
		byDate[date][row.Status] += row.IssueCount
	}
	today := time.Now().In(loc)
	resp := ProjectStatusTrendResponse{Days: make([]ProjectStatusTrendDay, 0, days)}
	for i := days - 1; i >= 0; i-- {
		date := today.AddDate(0, 0, -i).Format(time.DateOnly)
		counts := byDate[date]
		if counts == nil {
			counts = map[string]int64{}
		}
		resp.Days = append(resp.Days, ProjectStatusTrendDay{Date: date, Counts: counts})
	}
	writeJSON(w, http.StatusOK, resp)
}
