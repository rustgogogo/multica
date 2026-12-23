package tapd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewClient(Config{AccessToken: "access-token", BaseURL: srv.URL})
}

func TestVerifySendsBearerToken(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
			t.Errorf("Authorization = %q", got)
		}
		if r.URL.Path != "/quickstart/testauth" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":1,"data":{},"info":"success"}`))
	})
	if err := c.Verify(context.Background()); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

func TestVerifyUnauthorized(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":401,"data":"","info":"Unauthorized"}`))
	})
	err := c.Verify(context.Background())
	if !IsUnauthorized(err) {
		t.Fatalf("want unauthorized error, got %v", err)
	}
}

func TestNonSuccessEnvelopeIsError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":0,"data":"","info":"workspace not found"}`))
	})
	_, err := c.GetWorkspace(context.Background(), "123")
	if err == nil || IsUnauthorized(err) {
		t.Fatalf("want a non-auth api error, got %v", err)
	}
}

func TestGetWorkspaceUnwrapsWrapper(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("workspace_id"); got != "20001" {
			t.Errorf("workspace_id = %q", got)
		}
		_, _ = w.Write([]byte(`{"status":1,"data":{"Workspace":{"id":"20001","name":"Demo"}},"info":"success"}`))
	})
	ws, err := c.GetWorkspace(context.Background(), "20001")
	if err != nil {
		t.Fatalf("GetWorkspace: %v", err)
	}
	if ws.ID != "20001" || ws.Name != "Demo" {
		t.Fatalf("workspace = %+v", ws)
	}
}

func TestListWorkspacesUsesCurrentUser(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/info":
			_, _ = w.Write([]byte(`{"status":1,"data":{"id":"1","nick":"alice","name":"Alice"},"info":"success"}`))
		case "/workspaces/user_participant_projects":
			if got := r.URL.Query().Get("nick"); got != "alice" {
				t.Errorf("nick = %q", got)
			}
			_, _ = w.Write([]byte(`{"status":1,"data":[
				{"Workspace":{"id":"20001","name":"Demo","category":"project"}},
				{"Workspace":{"id":"20002","name":"Acme","category":"organization"}},
				{"Workspace":{"id":20003,"name":"Mini","category":"mini_project"}}
			],"info":"success"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	got, err := c.ListWorkspaces(context.Background())
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	if len(got) != 2 || got[0].ID != "20001" || got[1].ID != "20003" {
		t.Fatalf("workspaces = %+v", got)
	}
}

func TestListWorkspacesWithoutNick(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":1,"data":{},"info":"success"}`))
	})
	if _, err := c.ListWorkspaces(context.Background()); err == nil {
		t.Fatal("want error when user info has no nick")
	}
}

func TestListItemsOwnerFilter(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path == "/bugs" && q.Get("current_owner") != "alice" {
			t.Errorf("bug owner filter = %q", q.Get("current_owner"))
		}
		if r.URL.Path == "/stories" && q.Get("owner") != "alice" {
			t.Errorf("story owner filter = %q", q.Get("owner"))
		}
		_, _ = w.Write([]byte(`{"status":1,"data":[
			{"Bug":{"id":"1","current_owner":"alice;bob;"}},
			{"Bug":{"id":"2","current_owner":"alice2;"}}
		],"info":"success"}`))
	})
	items, err := c.ListItems(context.Background(), KindBug, ListParams{WorkspaceID: "20001", Owner: "alice"})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if !items[0].HasOwner("alice") || items[1].HasOwner("alice") {
		t.Fatalf("owners = %+v / %+v", items[0].Owners, items[1].Owners)
	}
	if _, err := c.ListItems(context.Background(), KindStory, ListParams{WorkspaceID: "20001", Owner: "alice"}); err != nil {
		t.Fatalf("ListItems stories: %v", err)
	}
}

func TestStatusMap(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/workflows/status_map" || q.Get("system") != "story" || q.Get("workitem_type_id") != "77" {
			t.Errorf("request = %s %v", r.URL.Path, q)
		}
		_, _ = w.Write([]byte(`{"status":1,"data":{"status_3":"开发中","resolved":"已解决"},"info":"success"}`))
	})
	m, err := c.StatusMap(context.Background(), "20001", KindStory, "77")
	if err != nil {
		t.Fatalf("StatusMap: %v", err)
	}
	if m["status_3"] != "开发中" || m["resolved"] != "已解决" {
		t.Fatalf("map = %v", m)
	}
}

func TestListItemsStories(t *testing.T) {
	since := time.Date(2026, 1, 2, 2, 4, 5, 0, time.UTC) // 10:04:05 in TAPD time
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/stories" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if q.Get("modified") != ">2026-01-02 10:04:05" {
			t.Errorf("modified = %q", q.Get("modified"))
		}
		if q.Get("order") != "modified asc" || q.Get("page") != "2" || q.Get("limit") != "200" {
			t.Errorf("paging query = %v", q)
		}
		_, _ = w.Write([]byte(`{"status":1,"data":[
			{"Story":{"id":"1120001","workspace_id":"20001","name":"Login","status":"open","priority":"High","modified":"2026-01-03 09:00:00"}},
			{"Story":{"id":1120002,"name":"Signup"}},
			{"Story":{"name":"no id"}}
		],"info":"success"}`))
	})
	items, err := c.ListItems(context.Background(), KindStory, ListParams{WorkspaceID: "20001", ModifiedSince: since, Page: 2})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	first := items[0]
	if first.ID != "1120001" || first.Title != "Login" || first.Priority != "High" {
		t.Fatalf("first = %+v", first)
	}
	wantModified := time.Date(2026, 1, 3, 1, 0, 0, 0, time.UTC)
	if !first.Modified.Equal(wantModified) {
		t.Fatalf("modified = %v, want %v", first.Modified, wantModified)
	}
	if items[1].ID != "1120002" || items[1].WorkspaceID != "20001" {
		t.Fatalf("second = %+v", items[1])
	}
	if got := first.URL(); got != "https://www.tapd.cn/20001/prong/stories/view/1120001" {
		t.Fatalf("url = %s", got)
	}
}

func TestListItemsBugsAndEmptyData(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bugs" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Has("modified") {
			t.Errorf("modified filter sent without a cursor")
		}
		_, _ = w.Write([]byte(`{"status":1,"data":{},"info":"success"}`))
	})
	items, err := c.ListItems(context.Background(), KindBug, ListParams{WorkspaceID: "20001"})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("items = %+v", items)
	}
	bug := Item{Kind: KindBug, ID: "9", WorkspaceID: "20001"}
	if got := bug.URL(); got != "https://www.tapd.cn/20001/bugtrace/bugs/view/9" {
		t.Fatalf("url = %s", got)
	}
}

func TestRelatedBugIDs(t *testing.T) {
	t.Run("relation rows deduplicated", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/stories/get_related_bugs" {
				t.Errorf("path = %s", r.URL.Path)
			}
			if r.URL.Query().Get("workspace_id") != "20001" || r.URL.Query().Get("story_id") != "1120001" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"status":1,"data":[{"workspace_id":"20001","story_id":"1120001","bug_id":"1120009"},{"bug_id":"1120010"},{"bug_id":"1120009"}],"info":"success"}`))
		})
		ids, err := c.RelatedBugIDs(context.Background(), "20001", "1120001")
		if err != nil {
			t.Fatalf("RelatedBugIDs: %v", err)
		}
		if len(ids) != 2 || ids[0] != "1120009" || ids[1] != "1120010" {
			t.Fatalf("ids = %v, want [1120009 1120010]", ids)
		}
	})

	t.Run("wrapped Bug objects", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"status":1,"data":[{"Bug":{"id":"1120009","title":"Broken"}}],"info":"success"}`))
		})
		ids, err := c.RelatedBugIDs(context.Background(), "20001", "1120001")
		if err != nil {
			t.Fatalf("RelatedBugIDs: %v", err)
		}
		if len(ids) != 1 || ids[0] != "1120009" {
			t.Fatalf("ids = %v, want [1120009]", ids)
		}
	})
}
