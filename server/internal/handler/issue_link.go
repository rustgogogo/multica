package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/multica-ai/multica/server/internal/logger"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// Issue link limits. A link is any http(s) URL attached to an issue with an
// optional title, listed under the description.
const (
	issueLinkMaxPerRequest = 20
	issueLinkMaxPerIssue   = 100
	issueLinkMaxURLLen     = 2048
	issueLinkMaxTitleLen   = 200
)

type IssueLinkResponse struct {
	ID            string `json:"id"`
	IssueID       string `json:"issue_id"`
	URL           string `json:"url"`
	Title         string `json:"title"`
	CreatedByType string `json:"created_by_type"`
	CreatedByID   string `json:"created_by_id"`
	CreatedAt     string `json:"created_at"`
}

func issueLinkToResponse(l db.IssueLink) IssueLinkResponse {
	return IssueLinkResponse{
		ID:            uuidToString(l.ID),
		IssueID:       uuidToString(l.IssueID),
		URL:           l.Url,
		Title:         l.Title,
		CreatedByType: l.CreatedByType,
		CreatedByID:   uuidToString(l.CreatedByID),
		CreatedAt:     timestampToString(l.CreatedAt),
	}
}

type IssueLinksResponse struct {
	Links []IssueLinkResponse `json:"links"`
}

type CreateIssueLinksRequest struct {
	Links []struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	} `json:"links"`
}

// normalizeIssueLinkURL accepts absolute http(s) URLs only, so a stored link
// can never run script or open a local file when clicked.
func normalizeIssueLinkURL(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > issueLinkMaxURLLen {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	return s, true
}

func (h *Handler) ListIssueLinks(w http.ResponseWriter, r *http.Request) {
	issue, ok := h.loadIssueForUser(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	rows, err := h.Queries.ListIssueLinks(r.Context(), db.ListIssueLinksParams{
		WorkspaceID: issue.WorkspaceID,
		IssueID:     issue.ID,
	})
	if err != nil {
		slog.Warn("list issue links failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to list links")
		return
	}
	resp := IssueLinksResponse{Links: make([]IssueLinkResponse, 0, len(rows))}
	for _, l := range rows {
		resp.Links = append(resp.Links, issueLinkToResponse(l))
	}
	writeJSON(w, http.StatusOK, resp)
}

// CreateIssueLinks adds one or more links in a single request. Either every
// link is added or none is.
func (h *Handler) CreateIssueLinks(w http.ResponseWriter, r *http.Request) {
	issue, ok := h.loadIssueForUser(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	var req CreateIssueLinksRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Links) == 0 {
		writeError(w, http.StatusBadRequest, "links is required")
		return
	}
	if len(req.Links) > issueLinkMaxPerRequest {
		writeError(w, http.StatusBadRequest, "too many links in one request")
		return
	}
	type linkInput struct{ url, title string }
	inputs := make([]linkInput, 0, len(req.Links))
	for _, l := range req.Links {
		u, ok := normalizeIssueLinkURL(l.URL)
		if !ok {
			writeError(w, http.StatusBadRequest, "each link needs a valid http or https URL")
			return
		}
		title := strings.TrimSpace(sanitizeNullBytes(l.Title))
		if utf8.RuneCountInString(title) > issueLinkMaxTitleLen {
			writeError(w, http.StatusBadRequest, "link title is too long")
			return
		}
		inputs = append(inputs, linkInput{url: u, title: title})
	}

	workspaceID := uuidToString(issue.WorkspaceID)
	actorType, actorID := h.resolveActor(r, userID, workspaceID)
	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add links")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)
	if _, err := qtx.LockIssueForWrite(r.Context(), db.LockIssueForWriteParams{
		ID:          issue.ID,
		WorkspaceID: issue.WorkspaceID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "issue not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to add links")
		return
	}
	count, err := qtx.CountIssueLinks(r.Context(), db.CountIssueLinksParams{
		WorkspaceID: issue.WorkspaceID,
		IssueID:     issue.ID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add links")
		return
	}
	if int(count)+len(inputs) > issueLinkMaxPerIssue {
		writeError(w, http.StatusConflict, "this issue has too many links")
		return
	}
	resp := IssueLinksResponse{Links: make([]IssueLinkResponse, 0, len(inputs))}
	for _, in := range inputs {
		row, err := qtx.CreateIssueLink(r.Context(), db.CreateIssueLinkParams{
			WorkspaceID:   issue.WorkspaceID,
			IssueID:       issue.ID,
			Url:           in.url,
			Title:         in.title,
			CreatedByType: actorType,
			CreatedByID:   parseUUID(actorID),
		})
		if err != nil {
			slog.Warn("create issue link failed", append(logger.RequestAttrs(r), "error", err)...)
			writeError(w, http.StatusInternalServerError, "failed to add links")
			return
		}
		resp.Links = append(resp.Links, issueLinkToResponse(row))
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add links")
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) DeleteIssueLink(w http.ResponseWriter, r *http.Request) {
	issue, ok := h.loadIssueForUser(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	linkID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "linkId"), "link id")
	if !ok {
		return
	}
	n, err := h.Queries.DeleteIssueLink(r.Context(), db.DeleteIssueLinkParams{
		ID:          linkID,
		IssueID:     issue.ID,
		WorkspaceID: issue.WorkspaceID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete link")
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "link not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
