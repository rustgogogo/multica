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

func TestGetProjectStatusTrendReconstructsDailyStatus(t *testing.T) {
	ctx := context.Background()
	suffix := time.Now().UnixNano()

	var projectID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO project (workspace_id, title) VALUES ($1, $2) RETURNING id
	`, testWorkspaceID, fmt.Sprintf("Status Trend %d", suffix)).Scan(&projectID); err != nil {
		t.Fatalf("create project: %v", err)
	}
	t.Cleanup(func() { testPool.Exec(context.Background(), `DELETE FROM project WHERE id = $1`, projectID) })

	insert := func(status string, createdAt time.Time) string {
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
			INSERT INTO issue (workspace_id, title, status, priority, creator_type, creator_id, position, number, project_id, created_at)
			VALUES ($1, 'trend', $2, 'none', 'member', $3, 0, $4, $5, $6) RETURNING id
		`, testWorkspaceID, status, testUserID, number, projectID, createdAt).Scan(&id); err != nil {
			t.Fatalf("create issue: %v", err)
		}
		t.Cleanup(func() {
			testPool.Exec(context.Background(), `DELETE FROM activity_log WHERE issue_id = $1`, id)
			testPool.Exec(context.Background(), `DELETE FROM issue WHERE id = $1`, id)
		})
		return id
	}
	statusChange := func(issueID, from, to string, at time.Time) {
		if _, err := testPool.Exec(ctx, `
			INSERT INTO activity_log (workspace_id, issue_id, actor_type, action, details, created_at)
			VALUES ($1, $2, 'system', 'status_changed', jsonb_build_object('from', $3::text, 'to', $4::text), $5)
		`, testWorkspaceID, issueID, from, to, at); err != nil {
			t.Fatalf("insert activity: %v", err)
		}
	}

	now := time.Now().UTC()
	day := func(back int) time.Time { // noon UTC, `back` days ago
		d := now.AddDate(0, 0, -back)
		return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, time.UTC)
	}
	// Created 3 days ago as todo, moved to done 1 day ago.
	moved := insert("done", day(3))
	statusChange(moved, "todo", "done", day(1))
	// Created 2 days ago, never changed.
	insert("in_progress", day(2))

	w := httptest.NewRecorder()
	req := newRequest("GET", "/api/projects/"+projectID+"/status-trend?days=5&tz=UTC", nil)
	req = withURLParam(req, "id", projectID)
	testHandler.GetProjectStatusTrend(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp ProjectStatusTrendResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Days) != 5 {
		t.Fatalf("days = %d, want 5", len(resp.Days))
	}
	want := []map[string]int64{
		{},                            // 4 days ago
		{"todo": 1},                   // 3 days ago
		{"todo": 1, "in_progress": 1}, // 2 days ago
		{"done": 1, "in_progress": 1}, // 1 day ago
		{"done": 1, "in_progress": 1}, // today
	}
	for i, d := range resp.Days {
		if d.Date != now.AddDate(0, 0, i-4).Format(time.DateOnly) {
			t.Fatalf("day %d date = %s", i, d.Date)
		}
		if fmt.Sprint(d.Counts) != fmt.Sprint(want[i]) {
			t.Fatalf("day %s counts = %v, want %v", d.Date, d.Counts, want[i])
		}
	}
}

func TestGetProjectStatusTrendRejectsBadZone(t *testing.T) {
	var projectID string
	if err := testPool.QueryRow(context.Background(), `
		INSERT INTO project (workspace_id, title) VALUES ($1, 'Status Trend tz') RETURNING id
	`, testWorkspaceID).Scan(&projectID); err != nil {
		t.Fatalf("create project: %v", err)
	}
	t.Cleanup(func() { testPool.Exec(context.Background(), `DELETE FROM project WHERE id = $1`, projectID) })

	w := httptest.NewRecorder()
	req := withURLParam(newRequest("GET", "/api/projects/"+projectID+"/status-trend?tz=Not/AZone", nil), "id", projectID)
	testHandler.GetProjectStatusTrend(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
