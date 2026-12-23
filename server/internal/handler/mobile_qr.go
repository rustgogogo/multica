package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/auth"
	"github.com/multica-ai/multica/server/internal/logger"
	"github.com/multica-ai/multica/server/internal/middleware"
	"github.com/multica-ai/multica/server/internal/util"
)

type MobileQRSessionResponse struct {
	Code      string   `json:"code"`
	ExpiresAt string   `json:"expires_at"`
	PublicURL string   `json:"public_url"`
	LANURLs   []string `json:"lan_urls"`
}

type ExchangeMobileQRRequest struct {
	Code string `json:"code"`
}

func (h *Handler) mobileQRStore() MobileQRStore {
	if h.MobileQRStore != nil {
		return h.MobileQRStore
	}
	h.mobileQRStoreOnce.Do(func() {
		h.defaultMobileQRStore = NewMemoryMobileQRStore()
	})
	return h.defaultMobileQRStore
}

// CreateMobileQRSession mints a short-lived, single-use pairing code that the
// mobile app can redeem for a fresh session JWT via POST /auth/mobile-qr/exchange.
//
// Machine credentials (mat_ task tokens, mcp) and workspace-scoped PATs are
// refused here as well as at the router (MUL-8154), matching IssueCliToken.
func (h *Handler) CreateMobileQRSession(w http.ResponseWriter, r *http.Request) {
	if isMachineCredentialActor(r) {
		writeError(w, http.StatusForbidden, humanActorOnlyMessage)
		return
	}
	if pat, ok := middleware.PersonalAccessTokenFromContext(r.Context()); ok && pat.WorkspaceID != "" {
		writeError(w, http.StatusForbidden, "workspace-scoped tokens cannot issue session tokens")
		return
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}

	user, err := h.Queries.GetUser(r.Context(), parseUUID(userID))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if user.DeletedAt.Valid {
		writeError(w, http.StatusUnauthorized, "account has been deleted")
		return
	}
	if auth.IsTemporarilyDisabledUser(userID, user.Email) {
		writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
		return
	}
	if !auth.IsEmailAccessAllowed(user.Email) {
		writeError(w, http.StatusForbidden, ErrEmailNotAllowed.Error())
		return
	}

	code, expiresAt, err := h.mobileQRStore().Create(r.Context(), userID, MobileQRCodeTTL)
	if err != nil {
		slog.Warn("mobile-qr: failed to create pairing code", append(logger.RequestAttrs(r), "error", err, "user_id", userID)...)
		writeError(w, http.StatusInternalServerError, "failed to create QR code")
		return
	}

	publicURL := normalizeMobilePublicURL(h.cfg.PublicURL)
	lanURLs := []string{}
	if publicURL == "" {
		lanURLs = detectServerLANURLs(serverListenPort())
	}

	// Prepend the user's Tailscale IP (100.x.x.x) when an embedded tsnet
	// node is running for them — the mobile device on the same tailnet can
	// reach the backend directly through this address.
	tailscaleURLs := h.tailscaleConnectURLs(parseUUID(userID), serverListenPort())
	lanURLs = append(tailscaleURLs, lanURLs...)

	writeJSON(w, http.StatusOK, MobileQRSessionResponse{
		Code:      code,
		ExpiresAt: expiresAt.UTC().Format(time.RFC3339),
		PublicURL: publicURL,
		LANURLs:   lanURLs,
	})
}

// ExchangeMobileQR redeems a single-use pairing code for a fresh bearer JWT
// and user profile. Intentionally does not set browser cookies.
func (h *Handler) ExchangeMobileQR(w http.ResponseWriter, r *http.Request) {
	var req ExchangeMobileQRRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" || len(code) > 256 {
		writeError(w, http.StatusBadRequest, "code is required")
		return
	}

	userID, err := h.mobileQRStore().Consume(r.Context(), code)
	if err != nil {
		if errors.Is(err, ErrInvalidMobileQRCode) {
			writeError(w, http.StatusUnauthorized, "invalid or expired QR code")
			return
		}
		slog.Warn("mobile-qr: failed to consume pairing code", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to verify QR code")
		return
	}

	userUUID, err := util.ParseUUID(userID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired QR code")
		return
	}

	user, err := h.Queries.GetUser(r.Context(), userUUID)
	if err != nil || user.DeletedAt.Valid {
		writeError(w, http.StatusUnauthorized, "invalid or expired QR code")
		return
	}
	if auth.IsTemporarilyDisabledUser(uuidToString(user.ID), user.Email) {
		writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
		return
	}
	if !auth.IsEmailAccessAllowed(user.Email) {
		writeError(w, http.StatusForbidden, ErrEmailNotAllowed.Error())
		return
	}

	tokenString, err := h.issueJWT(user)
	if err != nil {
		if errors.Is(err, auth.ErrTemporarilyDisabledUser) {
			writeError(w, http.StatusForbidden, auth.TemporarilyDisabledUserError)
			return
		}
		slog.Warn("mobile-qr: failed to issue JWT", append(logger.RequestAttrs(r), "error", err, "user_id", userID)...)
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}

	slog.Info("user logged in via mobile qr", append(logger.RequestAttrs(r), "user_id", uuidToString(user.ID), "email", user.Email)...)
	writeJSON(w, http.StatusOK, LoginResponse{
		Token: tokenString,
		User:  h.userToResponse(user),
	})
}

func normalizeMobilePublicURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	p := strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(p, "/api") {
		u.Path = strings.TrimSuffix(p, "/api")
	}
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

func serverListenPort() string {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		return "8080"
	}
	return strings.TrimPrefix(port, ":")
}

// detectServerLANURLs enumerates local non-loopback IPv4 addresses so a
// developer opening the web UI on localhost gets reachable LAN/Tailscale URLs
// without trusting request Host headers.
func detectServerLANURLs(port string) []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return []string{}
	}
	ips := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok || ipNet.IP == nil {
			continue
		}
		addr, ok := netip.AddrFromSlice(ipNet.IP)
		if !ok {
			continue
		}
		addr = addr.Unmap()
		if !addr.Is4() {
			continue
		}
		ips = append(ips, addr)
	}
	return formatAndSortLANURLs(ips, port)
}

var tailscaleCGNATPrefix = netip.MustParsePrefix("100.64.0.0/10")

func lanIPPriority(addr netip.Addr) (int, bool) {
	if !addr.Is4() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return 0, false
	}
	b := addr.As4()
	switch {
	case b[0] == 192 && b[1] == 168:
		return 0, true
	case b[0] == 10:
		return 1, true
	case tailscaleCGNATPrefix.Contains(addr):
		return 2, true
	case b[0] == 172 && b[1] >= 16 && b[1] <= 31:
		// 172.16-31 often includes Docker/WSL virtual bridges; keep available
		// as candidates after primary LAN/Tailscale interfaces.
		return 3, true
	default:
		return 4, true
	}
}

func formatAndSortLANURLs(ips []netip.Addr, port string) []string {
	type candidate struct {
		addr     netip.Addr
		priority int
	}
	seen := make(map[netip.Addr]struct{}, len(ips))
	candidates := make([]candidate, 0, len(ips))
	for _, ip := range ips {
		ip = ip.Unmap()
		if _, dup := seen[ip]; dup {
			continue
		}
		prio, ok := lanIPPriority(ip)
		if !ok {
			continue
		}
		seen[ip] = struct{}{}
		candidates = append(candidates, candidate{addr: ip, priority: prio})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority < candidates[j].priority
		}
		return candidates[i].addr.Compare(candidates[j].addr) < 0
	})

	urls := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if port == "" || port == "80" {
			urls = append(urls, fmt.Sprintf("http://%s", c.addr.String()))
		} else {
			urls = append(urls, fmt.Sprintf("http://%s:%s", c.addr.String(), port))
		}
	}
	return urls
}

// tailscaleConnectURLs returns http://IP:port URLs for the user's running
// tsnet node, so the mobile connect QR can offer a Tailscale address. Returns
// nil when tsnet is disabled or the user has no running node.
func (h *Handler) tailscaleConnectURLs(uid pgtype.UUID, port string) []string {
	if h.TsnetManager == nil {
		return nil
	}
	ips := h.TsnetManager.UserIPs(uuid.UUID(uid.Bytes))
	if len(ips) == 0 {
		return nil
	}
	urls := make([]string, 0, len(ips))
	for _, ip := range ips {
		if !ip.IsValid() {
			continue
		}
		if port == "" || port == "80" {
			urls = append(urls, fmt.Sprintf("http://%s", ip.String()))
		} else {
			urls = append(urls, fmt.Sprintf("http://%s:%s", ip.String(), port))
		}
	}
	return urls
}
