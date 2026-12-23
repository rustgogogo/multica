package tsnet

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestNewManager(t *testing.T) {
	m := NewManager(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), t.TempDir())
	if m == nil {
		t.Fatal("NewManager returned nil")
	}
	if len(m.nodes) != 0 {
		t.Fatalf("expected 0 nodes, got %d", len(m.nodes))
	}
}

func TestStopUserNoOp(t *testing.T) {
	m := NewManager(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), t.TempDir())
	uid := uuid.New()
	if err := m.StopUser(uid); err != nil {
		t.Fatalf("StopUser on non-existent node should not error: %v", err)
	}
}

func TestUserIPsNilWhenNotStarted(t *testing.T) {
	m := NewManager(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), t.TempDir())
	uid := uuid.New()
	if ips := m.UserIPs(uid); ips != nil {
		t.Fatalf("expected nil IPs for unstarted user, got %v", ips)
	}
}

func TestCloseAllNoOp(t *testing.T) {
	m := NewManager(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), t.TempDir())
	m.CloseAll() // should not panic with zero nodes
}

func TestNilManagerSafe(t *testing.T) {
	var m *Manager
	uid := uuid.New()
	if err := m.StopUser(uid); err != nil {
		t.Fatalf("nil StopUser should not error: %v", err)
	}
	if ips := m.UserIPs(uid); ips != nil {
		t.Fatalf("nil UserIPs should return nil, got %v", ips)
	}
	m.CloseAll() // should not panic
}
