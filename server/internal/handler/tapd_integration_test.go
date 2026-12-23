package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/internal/util/secretbox"
)

func newTapdTestWorkspace(t *testing.T) string {
	t.Helper()
	suffix := uuid.NewString()[:8]
	wsID := dbfx.Workspace(t, "TAPD "+suffix, "tapd-"+suffix, testutil.Cols{})
	dbfx.Cleanup(t, `DELETE FROM tapd_integration WHERE workspace_id = $1`, wsID)
	return wsID
}

func useTapdTestClient(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	original := newTapdClient
	newTapdClient = func(token string) *tapd.Client {
		return tapd.NewClient(tapd.Config{BaseURL: srv.URL, AccessToken: token})
	}
	t.Cleanup(func() {
		newTapdClient = original
		srv.Close()
	})
}

func withTapdSecretBox(t *testing.T, fill byte) *secretbox.Box {
	t.Helper()
	box, err := secretbox.New(bytes.Repeat([]byte{fill}, secretbox.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	previous := testHandler.TapdSecretBox
	testHandler.TapdSecretBox = box
	t.Cleanup(func() { testHandler.TapdSecretBox = previous })
	return box
}

func putTapdToken(t *testing.T, wsID, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := newRequest(http.MethodPut, "/api/workspaces/"+wsID+"/tapd-integration", map[string]string{
		"access_token": token,
	})
	req = withURLParam(req, "id", wsID)
	rec := httptest.NewRecorder()
	testHandler.PutTapdIntegration(rec, req)
	return rec
}

func tapdUUID(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("parse uuid %q: %v", s, err)
	}
	return id
}

// Saving an access token that TAPD rejects must fail without storing it.
func TestPutTapdIntegrationRejectsInvalidToken(t *testing.T) {
	if testHandler == nil {
		t.Skip("handler test database not configured")
	}
	withTapdSecretBox(t, 1)
	wsID := newTapdTestWorkspace(t)
	useTapdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":"0","data":null,"info":"invalid token"}`))
	})

	rec := putTapdToken(t, wsID, "bad-token")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	if _, err := testHandler.Queries.GetTapdIntegration(context.Background(), tapdUUID(t, wsID)); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("invalid token was stored: err = %v, want ErrNoRows", err)
	}
}

// A token TAPD accepts is sealed and stored as connected right away.
func TestPutTapdIntegrationValidatesAndStoresToken(t *testing.T) {
	if testHandler == nil {
		t.Skip("handler test database not configured")
	}
	box := withTapdSecretBox(t, 2)
	wsID := newTapdTestWorkspace(t)
	useTapdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer good-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":"0","info":"invalid token"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"1","data":{},"info":""}`))
	})

	rec := putTapdToken(t, wsID, "good-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	row, err := testHandler.Queries.GetTapdIntegration(context.Background(), tapdUUID(t, wsID))
	if err != nil {
		t.Fatalf("load stored integration: %v", err)
	}
	if row.Status != tapdStatusConnected {
		t.Errorf("status = %q, want %q", row.Status, tapdStatusConnected)
	}
	token, err := box.Open(row.AccessTokenEncrypted)
	if err != nil {
		t.Fatalf("open stored token: %v", err)
	}
	if string(token) != "good-token" {
		t.Errorf("stored token = %q, want good-token", token)
	}
}
