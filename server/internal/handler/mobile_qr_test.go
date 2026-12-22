package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"testing"
	"time"
)

func TestMemoryMobileQRStore_Lifecycle(t *testing.T) {
	now := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	store := NewMemoryMobileQRStore()
	store.now = func() time.Time { return now }

	code1, expiresAt, err := store.Create(context.Background(), "user-1", 2*time.Minute)
	if err != nil {
		t.Fatalf("Create code1: %v", err)
	}
	if code1 == "" {
		t.Fatal("expected non-empty code")
	}
	if !expiresAt.Equal(now.Add(2 * time.Minute)) {
		t.Fatalf("expiresAt = %v, want %v", expiresAt, now.Add(2*time.Minute))
	}

	// Issuing a fresh code for the same user invalidates the previous code.
	code2, _, err := store.Create(context.Background(), "user-1", 2*time.Minute)
	if err != nil {
		t.Fatalf("Create code2: %v", err)
	}
	if _, err := store.Consume(context.Background(), code1); err != ErrInvalidMobileQRCode {
		t.Fatalf("Consume superseded code1 err = %v, want ErrInvalidMobileQRCode", err)
	}

	// First consumption succeeds; second replay fails.
	userID, err := store.Consume(context.Background(), code2)
	if err != nil || userID != "user-1" {
		t.Fatalf("Consume code2 = (%q, %v), want (user-1, nil)", userID, err)
	}
	if _, err := store.Consume(context.Background(), code2); err != ErrInvalidMobileQRCode {
		t.Fatalf("Replay code2 err = %v, want ErrInvalidMobileQRCode", err)
	}

	// Expired codes are rejected.
	code3, _, err := store.Create(context.Background(), "user-2", 2*time.Minute)
	if err != nil {
		t.Fatalf("Create code3: %v", err)
	}
	now = now.Add(2*time.Minute + time.Second)
	if _, err := store.Consume(context.Background(), code3); err != ErrInvalidMobileQRCode {
		t.Fatalf("Consume expired code3 err = %v, want ErrInvalidMobileQRCode", err)
	}
}

func TestFormatAndSortLANURLs(t *testing.T) {
	ips := []netip.Addr{
		netip.MustParseAddr("127.0.0.1"),
		netip.MustParseAddr("169.254.10.2"),
		netip.MustParseAddr("172.21.0.1"),
		netip.MustParseAddr("100.100.1.5"),
		netip.MustParseAddr("10.0.0.12"),
		netip.MustParseAddr("192.168.2.89"),
		netip.MustParseAddr("192.168.1.31"),
		netip.MustParseAddr("192.168.1.31"),
		netip.MustParseAddr("::1"),
	}
	got := formatAndSortLANURLs(ips, "8080")
	want := []string{
		"http://192.168.1.31:8080",
		"http://192.168.2.89:8080",
		"http://10.0.0.12:8080",
		"http://100.100.1.5:8080",
		"http://172.21.0.1:8080",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("formatAndSortLANURLs = %v, want %v", got, want)
	}
}

func TestMobileQR_CreateAndExchange(t *testing.T) {
	if testHandler == nil {
		t.Skip("no database connection")
	}

	createReq := newRequest(http.MethodPost, "/api/auth/mobile-qr", nil)
	createW := httptest.NewRecorder()
	testHandler.CreateMobileQRSession(createW, createReq)
	if createW.Code != http.StatusOK {
		t.Fatalf("CreateMobileQRSession status = %d, want 200 (body: %s)", createW.Code, createW.Body.String())
	}

	var session MobileQRSessionResponse
	if err := json.Unmarshal(createW.Body.Bytes(), &session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if session.Code == "" || session.ExpiresAt == "" {
		t.Fatalf("expected non-empty code and expires_at, got %+v", session)
	}

	// Exchange once -> returns bearer token and user, no auth cookies.
	exchangeReq := newRequest(http.MethodPost, "/auth/mobile-qr/exchange", map[string]string{"code": session.Code})
	exchangeW := httptest.NewRecorder()
	testHandler.ExchangeMobileQR(exchangeW, exchangeReq)
	if exchangeW.Code != http.StatusOK {
		t.Fatalf("ExchangeMobileQR status = %d, want 200 (body: %s)", exchangeW.Code, exchangeW.Body.String())
	}
	if len(exchangeW.Result().Cookies()) > 0 {
		t.Fatalf("ExchangeMobileQR must not set browser cookies, got %d", len(exchangeW.Result().Cookies()))
	}

	var loginResp LoginResponse
	if err := json.Unmarshal(exchangeW.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if loginResp.Token == "" || loginResp.User.ID != testUserID {
		t.Fatalf("unexpected login response: token_len=%d user_id=%q want=%q", len(loginResp.Token), loginResp.User.ID, testUserID)
	}

	// Replay fails with 401.
	replayReq := newRequest(http.MethodPost, "/auth/mobile-qr/exchange", map[string]string{"code": session.Code})
	replayW := httptest.NewRecorder()
	testHandler.ExchangeMobileQR(replayW, replayReq)
	if replayW.Code != http.StatusUnauthorized {
		t.Fatalf("replay ExchangeMobileQR status = %d, want 401 (body: %s)", replayW.Code, replayW.Body.String())
	}
}
