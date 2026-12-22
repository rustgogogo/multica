package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestListIssuesAwaitingReply(t *testing.T) {
	ctx := context.Background()
	agentID := createHandlerTestAgent(t, fmt.Sprintf("reply-agent-%d", time.Now().UnixNano()), nil)

	insert := func(status, assigneeType, assigneeID string) string {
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
			INSERT INTO issue (workspace_id, title, status, priority, creator_type, creator_id, position, number, assignee_type, assignee_id)
			VALUES ($1, 'reply', $2, 'none', 'member', $3, 0, $4, NULLIF($5, ''), NULLIF($6, '')::uuid) RETURNING id
		`, testWorkspaceID, status, testUserID, number, assigneeType, assigneeID).Scan(&id); err != nil {
			t.Fatalf("create issue: %v", err)
		}
		t.Cleanup(func() {
			testPool.Exec(context.Background(), `DELETE FROM comment WHERE issue_id = $1`, id)
			testPool.Exec(context.Background(), `DELETE FROM issue WHERE id = $1`, id)
		})
		return id
	}
	comment := func(issueID, authorType, authorID string, at time.Time) {
		if _, err := testPool.Exec(ctx, `
			INSERT INTO comment (workspace_id, issue_id, author_type, author_id, content, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'hi', $5, $5)
		`, testWorkspaceID, issueID, authorType, authorID, at); err != nil {
			t.Fatalf("insert comment: %v", err)
		}
	}

	now := time.Now()
	agentLast := insert("todo", "agent", agentID)
	comment(agentLast, "member", testUserID, now.Add(-2*time.Minute))
	comment(agentLast, "agent", agentID, now.Add(-time.Minute))

	memberLast := insert("todo", "agent", agentID)
	comment(memberLast, "agent", agentID, now.Add(-2*time.Minute))
	comment(memberLast, "member", testUserID, now.Add(-time.Minute))

	doneIssue := insert("done", "agent", agentID)
	comment(doneIssue, "agent", agentID, now)

	unassigned := insert("todo", "", "")
	comment(unassigned, "agent", agentID, now)

	w := httptest.NewRecorder()
	testHandler.ListIssuesAwaitingReply(w, newRequest("GET", "/api/issues/awaiting-reply", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		IssueIDs []string `json:"issue_ids"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !slices.Contains(resp.IssueIDs, agentLast) {
		t.Fatalf("issue where the agent spoke last should be listed: %v", resp.IssueIDs)
	}
	for _, id := range []string{memberLast, doneIssue, unassigned} {
		if slices.Contains(resp.IssueIDs, id) {
			t.Fatalf("issue %s should not be listed", id)
		}
	}
}
