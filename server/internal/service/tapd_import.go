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

var (
	// ErrTapdItemNotLinked means no linked TAPD workspace owns the item.
	ErrTapdItemNotLinked = errors.New("the TAPD workspace of this item is not linked to a project")
	// ErrTapdItemNotFound means TAPD has no item with that ID.
	ErrTapdItemNotFound = errors.New("TAPD item not found")
)

// tapdShortIDDigits is the zero-padded short-ID suffix of a TAPD long ID,
// which is "11" + TAPD workspace ID + 9 digits.
const tapdShortIDDigits = 9

// tapdLinkForItem returns the link whose TAPD workspace issued the long ID.
func tapdLinkForItem(links []db.TapdProjectLink, itemID string) (db.TapdProjectLink, bool) {
	for _, link := range links {
		ws := link.TapdWorkspaceID
		if ws != "" && len(itemID) == 2+len(ws)+tapdShortIDDigits && strings.HasPrefix(itemID, "11"+ws) {
			return link, true
		}
	}
	return db.TapdProjectLink{}, false
}

// ImportItem imports one TAPD story or bug on request, e.g. when someone
// opens it from TAPD before a sync picked it up. Unlike Sync it does not
// require the item to be handled by the token's user and imports parked
// items too, because a person asked for this item explicitly. An item that is
// already imported is returned as is, with its status following TAPD.
func (s *TapdSyncService) ImportItem(ctx context.Context, workspaceID pgtype.UUID, kind tapd.ItemKind, itemID, creatorType string, creatorID pgtype.UUID) (db.Issue, error) {
	env, err := s.loadTapdEnv(ctx, workspaceID)
	if err != nil {
		return db.Issue{}, err
	}
	link, ok := tapdLinkForItem(env.links, itemID)
	if !ok {
		return db.Issue{}, ErrTapdItemNotLinked
	}
	items, err := env.lister.ListItems(ctx, kind, tapd.ListParams{
		WorkspaceID: link.TapdWorkspaceID,
		ID:          itemID,
		Limit:       1,
	})
	if err != nil {
		return db.Issue{}, fmt.Errorf("load tapd %s: %w", kind, err)
	}
	var item tapd.Item
	for _, it := range items {
		if it.ID == itemID {
			item = it
			break
		}
	}
	if item.ID == "" {
		return db.Issue{}, ErrTapdItemNotFound
	}
	sc := &tapdSyncContext{
		lister:      env.lister,
		link:        link,
		creatorType: creatorType,
		creatorID:   creatorID,
		prefix:      env.prefix,
		statusMaps:  map[string]map[string]string{},
		customNames: map[tapd.ItemKind]map[string]string{},
		iterations:  map[string]string{},
	}
	_, issue, err := s.upsertItem(ctx, sc, item, sc.statusName(ctx, item))
	if err != nil {
		return db.Issue{}, err
	}
	if !issue.ID.Valid {
		// A concurrent import created it first.
		issue, err = s.Queries.GetIssueByExternalRef(ctx, db.GetIssueByExternalRefParams{
			WorkspaceID:    link.WorkspaceID,
			ExternalSource: pgtype.Text{String: "tapd_" + string(kind), Valid: true},
			ExternalID:     pgtype.Text{String: itemID, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return db.Issue{}, ErrTapdItemNotFound
		}
		if err != nil {
			return db.Issue{}, fmt.Errorf("look up imported issue: %w", err)
		}
	}
	return issue, nil
}
