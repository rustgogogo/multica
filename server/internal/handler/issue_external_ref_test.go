package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetIssueByExternalRef(t *testing.T) {
	ctx := context.Background()
	var number int
	if err := testPool.QueryRow(ctx, `
		UPDATE workspace
		SET issue_counter = GREATEST(issue_counter, (SELECT COALESCE(MAX(number), 0) FROM issue WHERE workspace_id = $1)) + 1
		WHERE id = $1 RETURNING issue_counter
	`, testWorkspaceID).Scan(&number); err != nil {
		t.Fatalf("next issue number: %v", err)
	}
	var id string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO issue (workspace_id, title, status, priority, creator_type, creator_id, position, number, external_source, external_id)
		VALUES ($1, 'ext', 'todo', 'none', 'member', $2, 0, $3, 'tapd_story', '1100000001000000777') RETURNING id
	`, testWorkspaceID, testUserID, number).Scan(&id); err != nil {
		t.Fatalf("create issue: %v", err)
	}
	t.Cleanup(func() { testPool.Exec(context.Background(), `DELETE FROM issue WHERE id = $1`, id) })

	get := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		testHandler.GetIssueByExternalRef(w, newRequest("GET", "/api/issues/external-ref?"+query, nil))
		return w
	}

	w := get("source=tapd_story&external_id=1100000001000000777")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp IssueExternalRefResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.ID != id || !strings.HasSuffix(resp.Identifier, fmt.Sprintf("-%d", number)) {
		t.Fatalf("resp = %+v, want id %s number %d", resp, id, number)
	}

	if w := get("source=tapd_bug&external_id=1100000001000000777"); w.Code != http.StatusNotFound {
		t.Fatalf("other source: expected 404, got %d", w.Code)
	}
	if w := get("source=tapd_story"); w.Code != http.StatusBadRequest {
		t.Fatalf("missing id: expected 400, got %d", w.Code)
	}
}
