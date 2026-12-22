package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The paged list is built from hand-written SQL, so it must select and scan
// external_source itself; sqlc regeneration does not cover it.
func TestListIssuesReturnsExternalSource(t *testing.T) {
	ctx := context.Background()
	suffix := time.Now().UnixNano()

	var projectID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO project (workspace_id, title) VALUES ($1, $2) RETURNING id
	`, testWorkspaceID, fmt.Sprintf("External Source %d", suffix)).Scan(&projectID); err != nil {
		t.Fatalf("create project: %v", err)
	}
	t.Cleanup(func() { testPool.Exec(context.Background(), `DELETE FROM project WHERE id = $1`, projectID) })

	insert := func(source *string, externalID *string) string {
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
			INSERT INTO issue (workspace_id, title, status, priority, creator_type, creator_id, position, number, project_id, external_source, external_id)
			VALUES ($1, 'external source', 'done', 'none', 'member', $2, 0, $3, $4, $5, $6) RETURNING id
		`, testWorkspaceID, testUserID, number, projectID, source, externalID).Scan(&id); err != nil {
			t.Fatalf("create issue: %v", err)
		}
		t.Cleanup(func() { testPool.Exec(context.Background(), `DELETE FROM issue WHERE id = $1`, id) })
		return id
	}
	bug, bugExternalID := "tapd_bug", fmt.Sprintf("ext-%d", suffix)
	imported := insert(&bug, &bugExternalID)
	native := insert(nil, nil)

	path := fmt.Sprintf("/api/issues?workspace_id=%s&project_id=%s&limit=50&status=done", testWorkspaceID, projectID)
	w := httptest.NewRecorder()
	testHandler.ListIssues(w, newRequest("GET", path, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListIssues: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Issues []IssueResponse `json:"issues"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	got := map[string]*string{}
	for _, iss := range resp.Issues {
		got[iss.ID] = iss.ExternalSource
	}
	if s, ok := got[imported]; !ok || s == nil || *s != "tapd_bug" {
		t.Fatalf("imported issue external_source = %v (present=%v), want tapd_bug", s, ok)
	}
	if s, ok := got[native]; !ok || s != nil {
		t.Fatalf("native issue external_source = %v (present=%v), want null", s, ok)
	}
}
