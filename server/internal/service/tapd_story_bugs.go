package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// ErrTapdNotStory is returned when pulling related bugs for an issue that was
// not imported from a TAPD story.
var ErrTapdNotStory = errors.New("issue is not imported from a TAPD story")

// tapdBugIDChunkSize caps how many bug IDs are requested in one /bugs call so
// the query string stays well under proxy limits.
const tapdBugIDChunkSize = 100

// TapdPullStoryBugsResult summarizes one manual pull of unresolved TAPD bugs
// linked to a story.
type TapdPullStoryBugsResult struct {
	// Owner is the TAPD nick of the access token's user.
	Owner        string `json:"owner"`
	TotalRelated int    `json:"total_related"`
	Matched      int    `json:"matched"`
	Created      int    `json:"created"`
	Skipped      int    `json:"skipped"`
}

// PullStoryBugs fetches all bugs linked to a TAPD story, keeps the unresolved
// ones handled by the current TAPD user, and creates unassigned Multica
// sub-issues under the parent issue. Bugs that already exist in the workspace
// (by external_source="tapd_bug" + external_id) are skipped without creating
// duplicates.
func (s *TapdSyncService) PullStoryBugs(ctx context.Context, workspaceID, issueID pgtype.UUID, creatorType string, creatorID pgtype.UUID) (TapdPullStoryBugsResult, error) {
	var res TapdPullStoryBugsResult

	parent, err := s.Queries.GetIssueInWorkspace(ctx, db.GetIssueInWorkspaceParams{
		ID:          issueID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return res, err
	}
	if !parent.ExternalSource.Valid || parent.ExternalSource.String != "tapd_story" || !parent.ExternalID.Valid || strings.TrimSpace(parent.ExternalID.String) == "" {
		return res, ErrTapdNotStory
	}
	storyID := strings.TrimSpace(parent.ExternalID.String)

	env, err := s.loadTapdEnv(ctx, workspaceID)
	if err != nil {
		return res, err
	}
	link, ok := tapdLinkForItem(env.links, storyID)
	if !ok {
		return res, ErrTapdItemNotLinked
	}
	nick, err := env.lister.CurrentUserNick(ctx)
	if err != nil {
		return res, fmt.Errorf("look up the TAPD user of the access token: %w", err)
	}
	res.Owner = nick

	bugIDs, err := env.lister.RelatedBugIDs(ctx, link.TapdWorkspaceID, storyID)
	if err != nil {
		return res, fmt.Errorf("load related bugs for story %s: %w", storyID, err)
	}
	res.TotalRelated = len(bugIDs)
	if len(bugIDs) == 0 {
		return res, nil
	}

	sc := &tapdSyncContext{
		lister:        env.lister,
		link:          link,
		owner:         nick,
		creatorType:   creatorType,
		creatorID:     creatorID,
		prefix:        env.prefix,
		parentIssueID: parent.ID,
		projectID:     parent.ProjectID,
		statusMaps:    map[string]map[string]string{},
		customNames:   map[tapd.ItemKind]map[string]string{},
		iterations:    map[string]string{},
	}

	for start := 0; start < len(bugIDs); start += tapdBugIDChunkSize {
		end := start + tapdBugIDChunkSize
		if end > len(bugIDs) {
			end = len(bugIDs)
		}
		items, err := env.lister.ListItems(ctx, tapd.KindBug, tapd.ListParams{
			WorkspaceID: link.TapdWorkspaceID,
			ID:          strings.Join(bugIDs[start:end], ","),
			Limit:       tapd.MaxPageSize,
		})
		if err != nil {
			return res, fmt.Errorf("load related bug details: %w", err)
		}
		for _, item := range items {
			if !item.HasOwner(nick) {
				continue
			}
			statusName := sc.statusName(ctx, item)
			if !isTapdBugUnresolved(item.Status, statusName) {
				continue
			}
			res.Matched++

			existing, err := s.Queries.GetIssueByExternalRef(ctx, db.GetIssueByExternalRefParams{
				WorkspaceID:    workspaceID,
				ExternalSource: pgtype.Text{String: "tapd_bug", Valid: true},
				ExternalID:     pgtype.Text{String: item.ID, Valid: true},
			})
			if err == nil {
				s.ensureTapdLink(ctx, sc, existing, item)
				res.Skipped++
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return res, fmt.Errorf("look up existing bug %s: %w", item.ID, err)
			}

			outcome, _, err := s.upsertItem(ctx, sc, item, statusName)
			if err != nil {
				return res, fmt.Errorf("create sub-issue for bug %s: %w", item.ID, err)
			}
			if outcome == tapdItemCreated {
				res.Created++
			} else {
				res.Skipped++
			}
		}
	}

	return res, nil
}
