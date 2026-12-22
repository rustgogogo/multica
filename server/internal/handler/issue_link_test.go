package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIssueLinksCreateListDelete(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	issueID := dbfx.Issue(t, "issue with links")

	w := httptest.NewRecorder()
	testHandler.CreateIssueLinks(w, withURLParam(newRequest(http.MethodPost, "/api/issues/"+issueID+"/links", map[string]any{
		"links": []map[string]string{
			{"url": " https://example.com/spec ", "title": " Spec "},
			{"url": "http://example.com/no-title"},
		},
	}), "id", issueID))
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	var created IssueLinksResponse
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if len(created.Links) != 2 || created.Links[0].URL != "https://example.com/spec" || created.Links[0].Title != "Spec" {
		t.Fatalf("created = %+v", created.Links)
	}

	w = httptest.NewRecorder()
	testHandler.ListIssueLinks(w, withURLParam(newRequest(http.MethodGet, "/api/issues/"+issueID+"/links", nil), "id", issueID))
	var listed IssueLinksResponse
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil || len(listed.Links) != 2 {
		t.Fatalf("list = %d %s", w.Code, w.Body.String())
	}

	req := withURLParams(newRequest(http.MethodDelete, "/api/issues/"+issueID+"/links/"+created.Links[0].ID, nil),
		"id", issueID, "linkId", created.Links[0].ID)
	w = httptest.NewRecorder()
	testHandler.DeleteIssueLink(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", w.Code, w.Body.String())
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM issue_link WHERE issue_id = $1`, issueID); n != 1 {
		t.Fatalf("issue has %d links after delete, want 1", n)
	}
}

func TestIssueLinksRejectUnsafeURLs(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	issueID := dbfx.Issue(t, "issue with bad links")
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "example.com/no-scheme", ""} {
		w := httptest.NewRecorder()
		testHandler.CreateIssueLinks(w, withURLParam(newRequest(http.MethodPost, "/api/issues/"+issueID+"/links", map[string]any{
			"links": []map[string]string{{"url": "https://ok.example.com"}, {"url": bad}},
		}), "id", issueID))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("url %q: status = %d, want 400", bad, w.Code)
		}
	}
	// The valid link in each rejected batch was not stored either.
	if n := dbfx.Count(t, `SELECT count(*) FROM issue_link WHERE issue_id = $1`, issueID); n != 0 {
		t.Fatalf("issue has %d links, want 0", n)
	}
}

func TestDeleteIssueRemovesLinks(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	issueID := dbfx.Issue(t, "issue deleted with links")
	w := httptest.NewRecorder()
	testHandler.CreateIssueLinks(w, withURLParam(newRequest(http.MethodPost, "/api/issues/"+issueID+"/links", map[string]any{
		"links": []map[string]string{{"url": "https://example.com"}},
	}), "id", issueID))
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	testHandler.DeleteIssue(w, withURLParam(newRequest(http.MethodDelete, "/api/issues/"+issueID, nil), "id", issueID))
	if w.Code != http.StatusNoContent && w.Code != http.StatusOK {
		t.Fatalf("delete issue = %d %s", w.Code, w.Body.String())
	}
	if n := dbfx.Count(t, `SELECT count(*) FROM issue_link WHERE issue_id = $1`, issueID); n != 0 {
		t.Fatalf("%d links survived the issue delete", n)
	}
}
