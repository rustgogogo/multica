package service

import (
	"context"
	"testing"

	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestEnsureTapdLinkAddsOneBackLink(t *testing.T) {
	pool := sharedTestPool(t)
	ctx := context.Background()
	q := db.New(pool)
	_, userID, _, issueID := seedAttributionFixture(t, pool)
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM issue_link WHERE issue_id = $1`, issueID) })
	issue, err := q.GetIssue(ctx, util.MustParseUUID(issueID))
	if err != nil {
		t.Fatalf("load issue: %v", err)
	}

	svc := &TapdSyncService{Queries: q}
	sc := &tapdSyncContext{creatorType: "member", creatorID: util.MustParseUUID(userID)}
	item := tapd.Item{Kind: tapd.KindBug, ID: "1100000001000000001", WorkspaceID: "10000001"}
	svc.ensureTapdLink(ctx, sc, issue, item)
	svc.ensureTapdLink(ctx, sc, issue, item)

	links, err := q.ListIssueLinks(ctx, db.ListIssueLinksParams{WorkspaceID: issue.WorkspaceID, IssueID: issue.ID})
	if err != nil {
		t.Fatalf("list links: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("links = %d, want 1", len(links))
	}
	if links[0].Title != "tapd" || links[0].Url != item.URL() {
		t.Fatalf("link = %q %q, want tapd %q", links[0].Title, links[0].Url, item.URL())
	}
}
