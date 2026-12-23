// Package tsnet manages per-user embedded Tailscale nodes within the Multica
// backend process. Each user who saves a Tailscale auth key gets an independent
// tsnet.Server that joins the Tailnet with a userspace networking stack (no TUN
// device or container privilege required). The same chi.Router is served on
// every tsnet listener, so all routes, middleware, and WebSocket upgrades are
// automatically available over the Tailnet.
package tsnet

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"tailscale.com/tsnet"
)

// startupTimeout is the maximum time to wait for a tsnet node to join the
// Tailnet and receive an IP. A misconfigured or revoked auth key will hang
// indefinitely without this guard.
const startupTimeout = 30 * time.Second

// Manager owns zero or more per-user tsnet nodes. It is safe for concurrent
// use. A nil Manager (or nil handler) means the feature is disabled.
type Manager struct {
	handler  http.Handler
	stateDir string
	mu       sync.Mutex
	nodes    map[uuid.UUID]*userNode
}

type userNode struct {
	srv     *tsnet.Server
	httpSrv *http.Server
	ln      net.Listener
	ip4     netip.Addr
	ip6     netip.Addr
}

// NewManager creates a Manager that serves the given http.Handler (typically the
// chi.Router) on every tsnet listener. stateDir is the base directory under
// which per-user tsnet state (machine keys, WireGuard keys) is persisted.
func NewManager(handler http.Handler, stateDir string) *Manager {
	return &Manager{
		handler:  handler,
		stateDir: stateDir,
		nodes:    make(map[uuid.UUID]*userNode),
	}
}

// StartUser joins the Tailnet with the given auth key and starts serving the
// shared HTTP handler on a tsnet listener. If a node for this user already
// exists it is stopped first (key rotation). Returns the assigned Tailscale
// IPs on success.
func (m *Manager) StartUser(ctx context.Context, userID uuid.UUID, authKey string) ([]netip.Addr, error) {
	if m == nil || m.handler == nil {
		return nil, fmt.Errorf("tsnet: manager not initialized")
	}
	if authKey == "" {
		return nil, fmt.Errorf("tsnet: auth key is empty")
	}

	// Stop any existing node for this user before starting a new one.
	_ = m.StopUser(userID)

	userDir := filepath.Join(m.stateDir, userID.String())
	hostname := "multica-" + userID.String()[:8]

	srv := &tsnet.Server{
		AuthKey:  authKey,
		Hostname: hostname,
		Dir:      userDir,
		Logf: func(format string, args ...any) {
			slog.Info("tsnet: "+fmt.Sprintf(format, args...), "user_id", userID)
		},
		// Ephemeral is intentionally false: we want the node to persist
		// across restarts so it can reconnect using its saved machine key
		// without burning a new auth key. StopUser calls srv.Close() which
		// disconnects but does not log out — the node reappears on next
		// StartUser. When the user deletes their key, StopUser + Close is
		// sufficient to remove the listener; the node will age out of the
		// tailnet naturally if it never reconnects.
	}

	slog.Info("tsnet: joining tailnet", "user_id", userID, "hostname", hostname)

	ln, err := srv.Listen("tcp", ":0")
	if err != nil {
		_ = srv.Close()
		return nil, fmt.Errorf("tsnet: listen failed: %w", err)
	}

	// Start the HTTP server immediately so the listener is live. We'll poll
	// for IPs concurrently — the node may need more than 30s to reach the
	// Tailscale coordination server (DERP relay, key exchange, etc), and we
	// must not close it just because the initial poll timed out.
	httpSrv := &http.Server{
		Handler:           m.handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Error("tsnet: HTTP server error", "user_id", userID, "error", err)
		}
	}()

	node := &userNode{
		srv:     srv,
		httpSrv: httpSrv,
		ln:      ln,
	}

	// Try to get IPs within the startup timeout. If the node hasn't joined
	// yet, register it anyway and keep polling in the background.
	ipCtx, ipCancel := context.WithTimeout(ctx, startupTimeout)
	defer ipCancel()

	ip4, ip6 := waitForIPs(ipCtx, srv)
	if ip4.IsValid() || ip6.IsValid() {
		node.ip4 = ip4
		node.ip6 = ip6
		slog.Info("tsnet: joined tailnet", "user_id", userID, "ip4", ip4, "ip6", ip6)
	} else {
		slog.Warn("tsnet: startup timeout, continuing in background",
			"user_id", userID, "hostname", hostname)
		go m.pollIPsInBackground(userID, node)
	}

	m.mu.Lock()
	m.nodes[userID] = node
	m.mu.Unlock()

	var ips []netip.Addr
	m.mu.Lock()
	if node.ip4.IsValid() {
		ips = append(ips, node.ip4)
	}
	if node.ip6.IsValid() {
		ips = append(ips, node.ip6)
	}
	m.mu.Unlock()

	return ips, nil
}

// StopUser shuts down the tsnet node for the given user. No-op if no node
// exists.
func (m *Manager) StopUser(userID uuid.UUID) error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	node, ok := m.nodes[userID]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	delete(m.nodes, userID)
	m.mu.Unlock()

	if node.ln != nil {
		_ = node.ln.Close()
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := node.httpSrv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("tsnet: HTTP server forced shutdown", "user_id", userID, "error", err)
	}
	cancel()
	if err := node.srv.Close(); err != nil {
		slog.Warn("tsnet: server close error", "user_id", userID, "error", err)
	}

	slog.Info("tsnet: left tailnet", "user_id", userID)
	return nil
}

// PurgeUserState removes the persisted tsnet state directory for the given
// user so the node cannot auto-reconnect after restart. Call this when the
// user deletes their Tailscale auth key. StopUser should be called first.
func (m *Manager) PurgeUserState(userID uuid.UUID) {
	if m == nil {
		return
	}
	userDir := filepath.Join(m.stateDir, userID.String())
	if err := os.RemoveAll(userDir); err != nil {
		slog.Warn("tsnet: failed to purge state dir", "user_id", userID, "path", userDir, "error", err)
	} else {
		slog.Info("tsnet: purged state dir", "user_id", userID)
	}
}

// UserIPs returns the Tailscale IPs for the given user, or nil if no node is
// running.
func (m *Manager) UserIPs(userID uuid.UUID) []netip.Addr {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	node, ok := m.nodes[userID]
	if !ok {
		return nil
	}
	var ips []netip.Addr
	if node.ip4.IsValid() {
		ips = append(ips, node.ip4)
	}
	if node.ip6.IsValid() {
		ips = append(ips, node.ip6)
	}
	return ips
}

// CloseAll shuts down every active tsnet node. Called during process shutdown.
func (m *Manager) CloseAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	ids := make([]uuid.UUID, 0, len(m.nodes))
	for id := range m.nodes {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.StopUser(id)
	}
}

// pollIPsInBackground continues polling for Tailscale IPs after the startup
// timeout. Once IPs arrive, it updates the node in place so UserIPs() and
// downstream callers (mobile QR, /api/me) pick them up.
func (m *Manager) pollIPsInBackground(userID uuid.UUID, node *userNode) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	for {
		ip4, ip6 := node.srv.TailscaleIPs()
		if ip4.IsValid() || ip6.IsValid() {
			m.mu.Lock()
			node.ip4 = ip4
			node.ip6 = ip6
			m.mu.Unlock()
			slog.Info("tsnet: joined tailnet (background)", "user_id", userID, "ip4", ip4, "ip6", ip6)
			return
		}
		select {
		case <-ctx.Done():
			slog.Warn("tsnet: gave up waiting for IPs after 5m", "user_id", userID)
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// waitForIPs polls srv.TailscaleIPs until both addresses are valid or the
// context expires. tsnet's TailscaleIPs returns invalid addrs until the node
// has joined the network.
func waitForIPs(ctx context.Context, srv *tsnet.Server) (ip4, ip6 netip.Addr) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		ip4, ip6 = srv.TailscaleIPs()
		if ip4.IsValid() || ip6.IsValid() {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ResolveStateDir returns the tsnet state directory, defaulting to a "tsnet"
// subdirectory under the server's data dir when MULTICA_TAILSCALE_STATE_DIR is
// unset.
func ResolveStateDir() string {
	if dir := os.Getenv("MULTICA_TAILSCALE_STATE_DIR"); dir != "" {
		return dir
	}
	// Fall back to a sensible default; the Docker image creates /app/data/tsnet.
	return "/app/data/tsnet"
}
