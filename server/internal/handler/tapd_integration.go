package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/service"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// TAPD integration status. Saving credentials resets the status to
// unverified; verifying moves it to connected or error.
const (
	tapdStatusNotConfigured = "not_configured"
	tapdStatusUnverified    = "unverified"
	tapdStatusConnected     = "connected"
	tapdStatusError         = "error"
)

// tapdVerifyErrorMaxLen bounds the TAPD error text kept on the row.
const tapdVerifyErrorMaxLen = 500

// TapdIntegrationResponse never carries the access token.
type TapdIntegrationResponse struct {
	Configured     bool    `json:"configured"`
	Status         string  `json:"status"`
	LastVerifiedAt *string `json:"last_verified_at"`
	LastError      *string `json:"last_error"`
	// AutopilotID is the tapd_sync system autopilot that owns the sync
	// schedule and run history; nil until a TAPD workspace is linked.
	AutopilotID *string `json:"autopilot_id"`
}

func (h *Handler) tapdIntegrationResponse(ctx context.Context, row db.TapdIntegration) TapdIntegrationResponse {
	resp := TapdIntegrationResponse{
		Configured:     true,
		Status:         row.Status,
		LastVerifiedAt: timestampToPtr(row.LastVerifiedAt),
		LastError:      textToPtr(row.LastError),
	}
	if ap, err := h.Queries.GetAutopilotByWorkspaceAndSystemType(ctx, db.GetAutopilotByWorkspaceAndSystemTypeParams{
		WorkspaceID: row.WorkspaceID,
		SystemType:  pgtype.Text{String: service.TapdSyncSystemType, Valid: true},
	}); err == nil {
		id := uuidToString(ap.ID)
		resp.AutopilotID = &id
	}
	return resp
}

// newTapdClient builds the client used to check an access token against TAPD.
// Tests replace it to point at a fake TAPD server.
var newTapdClient = func(accessToken string) *tapd.Client {
	return tapd.NewClient(tapd.Config{AccessToken: accessToken})
}

// requireTapdSecretBox answers 503 when the handler was built without a TAPD
// secret box. The server always wires one; only hand-built handlers lack it.
func (h *Handler) requireTapdSecretBox(w http.ResponseWriter) bool {
	if h.TapdSecretBox == nil {
		writeError(w, http.StatusServiceUnavailable, "TAPD integration is unavailable")
		return false
	}
	return true
}

// tapdClientFor loads and decrypts the workspace's TAPD credentials. It
// writes the error response itself and returns ok=false on failure.
func (h *Handler) tapdClientFor(w http.ResponseWriter, r *http.Request, workspaceID pgtype.UUID) (*tapd.Client, db.TapdIntegration, bool) {
	if !h.requireTapdSecretBox(w) {
		return nil, db.TapdIntegration{}, false
	}
	row, err := h.Queries.GetTapdIntegration(r.Context(), workspaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "configure TAPD credentials first")
		return nil, row, false
	}
	if err != nil {
		slog.Warn("tapd: load integration failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to load TAPD integration")
		return nil, row, false
	}
	token, err := h.TapdSecretBox.Open(row.AccessTokenEncrypted)
	if err != nil {
		slog.Warn("tapd: decrypt token failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusConflict, "the stored TAPD token cannot be decrypted; save the access token again")
		return nil, row, false
	}
	return newTapdClient(string(token)), row, true
}

func (h *Handler) GetTapdIntegration(w http.ResponseWriter, r *http.Request) {
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	row, err := h.Queries.GetTapdIntegration(r.Context(), wsID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, TapdIntegrationResponse{Status: tapdStatusNotConfigured})
		return
	}
	if err != nil {
		slog.Warn("tapd: load integration failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to load TAPD integration")
		return
	}
	writeJSON(w, http.StatusOK, h.tapdIntegrationResponse(r.Context(), row))
}

// PutTapdIntegrationRequest saves (or replaces) the TAPD access token.
type PutTapdIntegrationRequest struct {
	AccessToken string `json:"access_token"`
}

func (h *Handler) PutTapdIntegration(w http.ResponseWriter, r *http.Request) {
	if !h.requireTapdSecretBox(w) {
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
	var req PutTapdIntegrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	accessToken := strings.TrimSpace(req.AccessToken)
	if accessToken == "" {
		writeError(w, http.StatusBadRequest, "access_token is required")
		return
	}
	// Reject a token TAPD does not accept before storing it.
	if err := newTapdClient(accessToken).Verify(r.Context()); err != nil {
		msg := "TAPD rejected the access token"
		if !tapd.IsUnauthorized(err) {
			msg = "failed to verify the TAPD access token: " + err.Error()
			if len(msg) > tapdVerifyErrorMaxLen {
				msg = msg[:tapdVerifyErrorMaxLen]
			}
		}
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	sealed, err := h.TapdSecretBox.Seal([]byte(accessToken))
	if err != nil {
		slog.Error("tapd: seal token failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to store TAPD credentials")
		return
	}
	row, err := h.Queries.UpsertTapdIntegration(r.Context(), db.UpsertTapdIntegrationParams{
		WorkspaceID:          wsID,
		AccessTokenEncrypted: sealed,
		CreatedByUserID:      parseUUID(userID),
	})
	if err != nil {
		slog.Warn("tapd: save integration failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to store TAPD credentials")
		return
	}
	// The token was just accepted by TAPD, so record the row as verified.
	row, err = h.Queries.UpdateTapdIntegrationVerified(r.Context(), db.UpdateTapdIntegrationVerifiedParams{
		WorkspaceID: wsID,
		Status:      tapdStatusConnected,
	})
	if err != nil {
		slog.Warn("tapd: save verification failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to save TAPD verification result")
		return
	}
	writeJSON(w, http.StatusOK, h.tapdIntegrationResponse(r.Context(), row))
}

// DeleteTapdIntegration removes the credentials and every TAPD workspace
// link, and pauses the sync autopilot. Imported issues and the autopilot's
// run history stay.
func (h *Handler) DeleteTapdIntegration(w http.ResponseWriter, r *http.Request) {
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	links, err := h.Queries.ListTapdProjectLinks(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to disconnect TAPD")
		return
	}
	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to disconnect TAPD")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.Queries.WithTx(tx)
	for _, l := range links {
		if err := qtx.DeleteTapdProjectLink(r.Context(), db.DeleteTapdProjectLinkParams{WorkspaceID: wsID, TapdWorkspaceID: l.TapdWorkspaceID}); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to disconnect TAPD")
			return
		}
	}
	if err := qtx.DeleteTapdIntegration(r.Context(), wsID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to disconnect TAPD")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to disconnect TAPD")
		return
	}
	h.pauseTapdSyncAutopilot(r.Context(), wsID, parseUUID(userID))
	writeJSON(w, http.StatusOK, TapdIntegrationResponse{Status: tapdStatusNotConfigured})
}

func (h *Handler) PostTapdIntegrationVerify(w http.ResponseWriter, r *http.Request) {
	wsID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "workspace_id")
	if !ok {
		return
	}
	client, _, ok := h.tapdClientFor(w, r, wsID)
	if !ok {
		return
	}
	params := db.UpdateTapdIntegrationVerifiedParams{WorkspaceID: wsID, Status: tapdStatusConnected}
	if err := client.Verify(r.Context()); err != nil {
		msg := err.Error()
		if tapd.IsUnauthorized(err) {
			msg = "TAPD rejected the access token"
		}
		if len(msg) > tapdVerifyErrorMaxLen {
			msg = msg[:tapdVerifyErrorMaxLen]
		}
		params.Status = tapdStatusError
		params.LastError = pgtype.Text{String: msg, Valid: true}
	}
	row, err := h.Queries.UpdateTapdIntegrationVerified(r.Context(), params)
	if err != nil {
		slog.Warn("tapd: save verification failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to save TAPD verification result")
		return
	}
	writeJSON(w, http.StatusOK, h.tapdIntegrationResponse(r.Context(), row))
}
