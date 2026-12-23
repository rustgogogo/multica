package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/multica-ai/multica/server/internal/logger"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// TailscaleKeyResponse is returned by GET/PUT /api/me/tailscale-key. The auth
// key is the user's own Tailscale credential; only the authenticated user can
// read it. TailscaleIPs is populated when the server has successfully started
// an embedded tsnet node for this user.
type TailscaleKeyResponse struct {
	AuthKey      string   `json:"auth_key"`
	TailscaleIPs []string `json:"tailscale_ips,omitempty"`
}

type putTailscaleKeyRequest struct {
	AuthKey string `json:"auth_key"`
}

// requireTailscaleEnabled answers 503 when the server has no Tailscale secret
// key configured, mirroring the requireTapdSecretBox guard.
func (h *Handler) requireTailscaleEnabled(w http.ResponseWriter) bool {
	if h.TailscaleSecretBox == nil {
		writeError(w, http.StatusServiceUnavailable,
			"Tailscale integration is not enabled on this server")
		return false
	}
	return true
}

// GetMyTailscaleKey returns the decrypted Tailscale auth key for the
// authenticated user.
func (h *Handler) GetMyTailscaleKey(w http.ResponseWriter, r *http.Request) {
	if !h.requireTailscaleEnabled(w) {
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	uid := parseUUID(userID)

	sealed, err := h.Queries.GetUserTailscaleKey(r.Context(), uid)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "no Tailscale key configured")
		return
	}
	if err != nil {
		slog.Warn("tailscale: load key failed",
			append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to load Tailscale key")
		return
	}
	if len(sealed) == 0 {
		writeError(w, http.StatusNotFound, "no Tailscale key configured")
		return
	}

	plaintext, err := h.TailscaleSecretBox.OpenWithAAD(sealed, uid.Bytes[:])
	if err != nil {
		slog.Warn("tailscale: decrypt key failed",
			append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusConflict,
			"the stored Tailscale key cannot be decrypted; save the key again")
		return
	}
	writeJSON(w, http.StatusOK, TailscaleKeyResponse{
		AuthKey:      string(plaintext),
		TailscaleIPs: h.tsnetIPStrings(uuid.UUID(uid.Bytes)),
	})
}

// PutMyTailscaleKey saves (or replaces) the Tailscale auth key.
func (h *Handler) PutMyTailscaleKey(w http.ResponseWriter, r *http.Request) {
	if !h.requireTailscaleEnabled(w) {
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	uid := parseUUID(userID)

	var req putTailscaleKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	authKey := strings.TrimSpace(req.AuthKey)
	if authKey == "" {
		writeError(w, http.StatusBadRequest, "auth_key is required")
		return
	}

	sealed, err := h.TailscaleSecretBox.SealWithAAD([]byte(authKey), uid.Bytes[:])
	if err != nil {
		slog.Error("tailscale: seal key failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to store Tailscale key")
		return
	}
	if err := h.Queries.SetUserTailscaleKey(r.Context(),
		db.SetUserTailscaleKeyParams{ID: uid, TailscaleKeyEncrypted: sealed}); err != nil {
		slog.Warn("tailscale: save key failed",
			append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to store Tailscale key")
		return
	}

	// Start an embedded tsnet node for this user so the backend becomes
	// reachable on the Tailnet at 100.x.x.x. Failure is non-fatal: the key
	// is stored and the user can retry by re-saving.
	var tailscaleIPs []string
	if h.TsnetManager != nil {
		ips, err := h.TsnetManager.StartUser(r.Context(), uuid.UUID(uid.Bytes), authKey)
		if err != nil {
			slog.Warn("tailscale: tsnet start failed, key saved but node not running",
				append(logger.RequestAttrs(r), "error", err, "user_id", userID)...)
		} else {
			tailscaleIPs = ipAddrsToStrings(ips)
		}
	}

	writeJSON(w, http.StatusOK, TailscaleKeyResponse{
		AuthKey:      authKey,
		TailscaleIPs: tailscaleIPs,
	})
}

// DeleteMyTailscaleKey removes the Tailscale auth key.
func (h *Handler) DeleteMyTailscaleKey(w http.ResponseWriter, r *http.Request) {
	if !h.requireTailscaleEnabled(w) {
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	uid := parseUUID(userID)

	if err := h.Queries.ClearUserTailscaleKey(r.Context(), uid); err != nil {
		slog.Warn("tailscale: clear key failed",
			append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to remove Tailscale key")
		return
	}

	if h.TsnetManager != nil {
		if err := h.TsnetManager.StopUser(uuid.UUID(uid.Bytes)); err != nil {
			slog.Warn("tailscale: tsnet stop failed",
				append(logger.RequestAttrs(r), "error", err, "user_id", userID)...)
		}
		// Purge persisted state so the node can't auto-reconnect after
		// the user intentionally removed their key.
		h.TsnetManager.PurgeUserState(uuid.UUID(uid.Bytes))
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Tailscale key removed"})
}

// tsnetIPStrings returns the current Tailscale IPs for the given user as
// strings, or nil when tsnet is not running for that user.
func (h *Handler) tsnetIPStrings(uid uuid.UUID) []string {
	if h.TsnetManager == nil {
		return nil
	}
	return ipAddrsToStrings(h.TsnetManager.UserIPs(uid))
}

// ipAddrsToStrings converts a slice of netip.Addr to strings, returning nil
// for an empty slice.
func ipAddrsToStrings(ips []netip.Addr) []string {
	if len(ips) == 0 {
		return nil
	}
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, ip.String())
	}
	return out
}
