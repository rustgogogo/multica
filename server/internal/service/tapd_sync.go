package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	"github.com/multica-ai/multica/server/internal/util"
	"github.com/multica-ai/multica/server/internal/util/secretbox"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// TapdSyncSystemType is autopilot.system_type for the per-workspace TAPD
// sync autopilot.
const TapdSyncSystemType = "tapd_sync"

// tapdSyncMaxPages bounds one sync run per item kind and TAPD workspace. A
// backlog larger than this is picked up by the next run, because the cursor
// only advances past items that were actually imported.
const tapdSyncMaxPages = 10

// tapdSyncCursorOverlap re-reads a short window before the cursor so items
// modified in the same second as the previous run's last item are not lost.
// Re-read items are skipped by the external-ref dedupe.
const tapdSyncCursorOverlap = time.Minute

var ErrTapdNotConfigured = errors.New("TAPD integration is not configured")

// TapdItemLister is the slice of the TAPD client that sync needs.
type TapdItemLister interface {
	CurrentUserNick(ctx context.Context) (string, error)
	ListItems(ctx context.Context, kind tapd.ItemKind, p tapd.ListParams) ([]tapd.Item, error)
	RelatedBugIDs(ctx context.Context, workspaceID, storyID string) ([]string, error)
	StatusMap(ctx context.Context, workspaceID string, kind tapd.ItemKind, workitemTypeID string) (map[string]string, error)
	CustomFieldNames(ctx context.Context, workspaceID string, kind tapd.ItemKind) (map[string]string, error)
	IterationName(ctx context.Context, workspaceID, iterationID string) (string, error)
}

// TapdSyncService imports TAPD stories and bugs of every linked TAPD
// workspace as issues of the linked Multica project. It is the runner of the
// tapd_sync system autopilot, so every sync is recorded as an autopilot run.
type TapdSyncService struct {
	Queries   *db.Queries
	Issues    *IssueService
	SecretBox *secretbox.Box
	// NewLister builds the TAPD client from the stored credentials. Tests
	// replace it with a fake.
	NewLister func(accessToken string) TapdItemLister
}

func NewTapdSyncService(q *db.Queries, issues *IssueService, box *secretbox.Box) *TapdSyncService {
	return &TapdSyncService{
		Queries:   q,
		Issues:    issues,
		SecretBox: box,
		NewLister: func(accessToken string) TapdItemLister {
			return tapd.NewClient(tapd.Config{AccessToken: accessToken})
		},
	}
}

type TapdSyncWorkspaceResult struct {
	TapdWorkspaceID   string `json:"tapd_workspace_id"`
	TapdWorkspaceName string `json:"tapd_workspace_name"`
	ProjectID         string `json:"project_id"`
	Created           int    `json:"created"`
	// Updated counts existing issues whose status followed a TAPD change.
	Updated int    `json:"updated"`
	Skipped int    `json:"skipped"`
	Error   string `json:"error,omitempty"`
}

type TapdSyncResult struct {
	// Owner is the TAPD nick whose stories and bugs were synced.
	Owner      string                    `json:"owner"`
	Created    int                       `json:"created"`
	Updated    int                       `json:"updated"`
	Skipped    int                       `json:"skipped"`
	Workspaces []TapdSyncWorkspaceResult `json:"workspaces"`
}

// RunSystemAutopilot implements SystemAutopilotRunner. Issues are created by
// the member who pressed "run now", or by the member who set up the
// integration (the autopilot's creator) for scheduled runs.
func (s *TapdSyncService) RunSystemAutopilot(ctx context.Context, ap db.Autopilot, actorUserID pgtype.UUID) (any, error) {
	creatorType, creatorID := ap.CreatedByType, ap.CreatedByID
	if actorUserID.Valid {
		creatorType, creatorID = "member", actorUserID
	}
	res, err := s.Sync(ctx, ap.WorkspaceID, creatorType, creatorID)
	if ctxErr := ctx.Err(); ctxErr != nil {
		// Stopped or timed out: keep the partial counts on the run.
		return res, ctxErr
	}
	if err != nil {
		return nil, err
	}
	failed := 0
	for _, w := range res.Workspaces {
		if w.Error != "" {
			failed++
		}
	}
	if failed > 0 && failed == len(res.Workspaces) {
		return res, fmt.Errorf("TAPD sync failed for every linked workspace: %s", res.Workspaces[0].Error)
	}
	return res, nil
}

// Sync imports the TAPD stories and bugs handled by the token's TAPD user for
// every linked TAPD workspace, and moves already-imported issues to the
// status their TAPD item now maps to. A failure in one TAPD workspace is
// reported in its result and does not stop the others.
func (s *TapdSyncService) Sync(ctx context.Context, workspaceID pgtype.UUID, creatorType string, creatorID pgtype.UUID) (TapdSyncResult, error) {
	res := TapdSyncResult{Workspaces: []TapdSyncWorkspaceResult{}}
	env, err := s.loadTapdEnv(ctx, workspaceID)
	if err != nil {
		return res, err
	}
	lister, links, prefix := env.lister, env.links, env.prefix
	nick, err := lister.CurrentUserNick(ctx)
	if err != nil {
		return res, fmt.Errorf("look up the TAPD user of the access token: %w", err)
	}
	res.Owner = nick
	for _, link := range links {
		if ctx.Err() != nil {
			break
		}
		sc := &tapdSyncContext{
			lister:      lister,
			link:        link,
			owner:       nick,
			creatorType: creatorType,
			creatorID:   creatorID,
			prefix:      prefix,
			statusMaps:  map[string]map[string]string{},
			customNames: map[tapd.ItemKind]map[string]string{},
			iterations:  map[string]string{},
		}
		wr := s.syncLink(ctx, sc)
		res.Created += wr.Created
		res.Updated += wr.Updated
		res.Skipped += wr.Skipped
		res.Workspaces = append(res.Workspaces, wr)
	}
	return res, nil
}

// tapdEnv is what every TAPD run needs: the client built from the stored
// token, the workspace's TAPD links and its issue prefix.
type tapdEnv struct {
	lister TapdItemLister
	links  []db.TapdProjectLink
	prefix string
}

func (s *TapdSyncService) loadTapdEnv(ctx context.Context, workspaceID pgtype.UUID) (tapdEnv, error) {
	if s.SecretBox == nil {
		return tapdEnv{}, ErrTapdNotConfigured
	}
	integ, err := s.Queries.GetTapdIntegration(ctx, workspaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return tapdEnv{}, ErrTapdNotConfigured
	}
	if err != nil {
		return tapdEnv{}, fmt.Errorf("load tapd integration: %w", err)
	}
	token, err := s.SecretBox.Open(integ.AccessTokenEncrypted)
	if err != nil {
		return tapdEnv{}, errors.New("failed to decrypt the stored TAPD token; save the access token again")
	}
	links, err := s.Queries.ListTapdProjectLinks(ctx, workspaceID)
	if err != nil {
		return tapdEnv{}, fmt.Errorf("list tapd project links: %w", err)
	}
	env := tapdEnv{lister: s.NewLister(string(token)), links: links}
	if ws, err := s.Queries.GetWorkspace(ctx, workspaceID); err == nil {
		env.prefix = ws.IssuePrefix
	}
	return env, nil
}

// tapdSyncContext carries per-link state through one sync run.
type tapdSyncContext struct {
	lister      TapdItemLister
	link        db.TapdProjectLink
	owner       string
	creatorType string
	creatorID   pgtype.UUID
	prefix      string
	// parentIssueID, when valid, creates new items as sub-issues of this issue.
	parentIssueID pgtype.UUID
	// projectID, when valid, overrides link.ProjectID for newly created items.
	projectID pgtype.UUID
	// statusMaps caches status display names per workflow.
	statusMaps map[string]map[string]string
	// customNames caches custom field display names per item kind.
	customNames map[tapd.ItemKind]map[string]string
	// iterations caches iteration names by id.
	iterations map[string]string
}

// itemInfo resolves the names an item's description shows. Lookups that fail
// are cached as empty so a run does not retry them per item; the details
// table then falls back to the raw keys.
func (sc *tapdSyncContext) itemInfo(ctx context.Context, item tapd.Item, statusName string) tapdItemInfo {
	info := tapdItemInfo{StatusName: statusName}
	names, ok := sc.customNames[item.Kind]
	if !ok {
		names, _ = sc.lister.CustomFieldNames(ctx, sc.link.TapdWorkspaceID, item.Kind)
		if names == nil {
			names = map[string]string{}
		}
		sc.customNames[item.Kind] = names
	}
	info.CustomFieldNames = names
	if id := item.Fields["iteration_id"]; id != "" && id != "0" {
		name, ok := sc.iterations[id]
		if !ok {
			name, _ = sc.lister.IterationName(ctx, sc.link.TapdWorkspaceID, id)
			sc.iterations[id] = name
		}
		info.IterationName = name
	}
	return info
}

// statusName returns the display name of the item's status, or "" when TAPD
// cannot say. A failed lookup is cached too so it is not retried per item.
func (sc *tapdSyncContext) statusName(ctx context.Context, item tapd.Item) string {
	key := string(item.Kind) + ":" + item.WorkitemTypeID
	m, ok := sc.statusMaps[key]
	if !ok {
		var err error
		m, err = sc.lister.StatusMap(ctx, sc.link.TapdWorkspaceID, item.Kind, item.WorkitemTypeID)
		if err != nil {
			m = map[string]string{}
		}
		sc.statusMaps[key] = m
	}
	return m[item.Status]
}

// kindProgress is how far one item kind got in this run. safePoint is the
// newest modification time the cursor may advance to for this kind.
type kindProgress struct {
	safePoint time.Time
	drained   bool
}

func (s *TapdSyncService) syncLink(ctx context.Context, sc *tapdSyncContext) TapdSyncWorkspaceResult {
	link := sc.link
	wr := TapdSyncWorkspaceResult{
		TapdWorkspaceID:   link.TapdWorkspaceID,
		TapdWorkspaceName: link.TapdWorkspaceName,
		ProjectID:         util.UUIDToString(link.ProjectID),
	}
	var cursor time.Time
	if link.LastSyncedAt.Valid {
		cursor = link.LastSyncedAt.Time
	}
	since := cursor
	if !since.IsZero() {
		since = since.Add(-tapdSyncCursorOverlap)
	}

	progress := make([]kindProgress, 0, 2)
	for _, kind := range []tapd.ItemKind{tapd.KindStory, tapd.KindBug} {
		p := kindProgress{}
		for page := 1; page <= tapdSyncMaxPages; page++ {
			items, err := sc.lister.ListItems(ctx, kind, tapd.ListParams{
				WorkspaceID:   link.TapdWorkspaceID,
				Owner:         sc.owner,
				ModifiedSince: since,
				Page:          page,
				Limit:         tapd.MaxPageSize,
			})
			if err != nil {
				wr.Error = fmt.Sprintf("list %s: %v", kind, err)
				return wr
			}
			for _, item := range items {
				if err := ctx.Err(); err != nil {
					wr.Error = err.Error()
					return wr
				}
				// TAPD matches the owner filter fuzzily ("bob" also matches
				// "bobby"), so check the handler list exactly. Skipped items
				// still advance the cursor.
				if item.HasOwner(sc.owner) {
					outcome, err := s.importItem(ctx, sc, item)
					if err != nil {
						wr.Error = fmt.Sprintf("import %s %s: %v", kind, item.ID, err)
						return wr
					}
					switch outcome {
					case tapdItemCreated:
						wr.Created++
					case tapdItemUpdated:
						wr.Updated++
					default:
						wr.Skipped++
					}
				}
				if item.Modified.After(p.safePoint) {
					p.safePoint = item.Modified
				}
			}
			if len(items) < tapd.MaxPageSize {
				p.drained = true
				break
			}
		}
		progress = append(progress, p)
	}

	if next := nextTapdCursor(cursor, progress); next.After(cursor) {
		if err := s.Queries.SetTapdProjectLinkSyncedAt(ctx, db.SetTapdProjectLinkSyncedAtParams{
			WorkspaceID:     link.WorkspaceID,
			TapdWorkspaceID: link.TapdWorkspaceID,
			LastSyncedAt:    pgtype.Timestamptz{Time: next, Valid: true},
		}); err != nil {
			wr.Error = fmt.Sprintf("save sync cursor: %v", err)
		}
	}
	return wr
}

// nextTapdCursor picks the newest modification time every kind has fully
// imported. A drained kind with no items places no limit; a kind cut off by
// the page cap limits the cursor to the newest item it imported. Both kinds
// share one cursor, so the result is the minimum of the limits.
func nextTapdCursor(cursor time.Time, progress []kindProgress) time.Time {
	var limit, newest time.Time
	for _, p := range progress {
		if p.safePoint.After(newest) {
			newest = p.safePoint
		}
		if !p.drained && (limit.IsZero() || p.safePoint.Before(limit)) {
			limit = p.safePoint
		}
	}
	next := newest
	if !limit.IsZero() {
		next = limit
	}
	if next.Before(cursor) {
		return cursor
	}
	return next
}

type tapdItemOutcome int

const (
	tapdItemSkipped tapdItemOutcome = iota
	tapdItemCreated
	tapdItemUpdated
)

// importItem creates the issue for a TAPD item, or moves the existing issue
// to the status the item's TAPD status maps to.
func (s *TapdSyncService) importItem(ctx context.Context, sc *tapdSyncContext, item tapd.Item) (tapdItemOutcome, error) {
	statusName := sc.statusName(ctx, item)
	if isTapdIgnoredStatus(statusName) {
		// Parked in TAPD: neither imported nor followed.
		return tapdItemSkipped, nil
	}
	outcome, _, err := s.upsertItem(ctx, sc, item, statusName)
	return outcome, err
}

// upsertItem creates the issue for a TAPD item, or moves the existing issue to
// the status the item's TAPD status maps to. It returns the issue either way,
// except when a concurrent import won the race (zero issue, skipped).
func (s *TapdSyncService) upsertItem(ctx context.Context, sc *tapdSyncContext, item tapd.Item, statusName string) (tapdItemOutcome, db.Issue, error) {
	link := sc.link
	status := mapTapdStatus(item.Status, statusName)
	source := pgtype.Text{String: "tapd_" + string(item.Kind), Valid: true}
	externalID := pgtype.Text{String: item.ID, Valid: true}
	existing, err := s.Queries.GetIssueByExternalRef(ctx, db.GetIssueByExternalRefParams{
		WorkspaceID:    link.WorkspaceID,
		ExternalSource: source,
		ExternalID:     externalID,
	})
	if err == nil {
		// Already imported: its content is left as is; only the status
		// follows TAPD.
		s.ensureTapdLink(ctx, sc, existing, item)
		outcome, err := s.applyTapdStatus(ctx, existing, status, sc.prefix)
		return outcome, existing, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return tapdItemSkipped, db.Issue{}, fmt.Errorf("look up existing issue: %w", err)
	}

	// The extra names (iteration, custom fields) are only looked up for
	// items being created.
	info := sc.itemInfo(ctx, item, statusName)
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = fmt.Sprintf("TAPD %s %s", item.Kind, item.ID)
	}
	description := tapdIssueDescription(item, info)
	prefix := sc.prefix
	projectID := link.ProjectID
	if sc.projectID.Valid {
		projectID = sc.projectID
	}
	created, err := s.Issues.Create(ctx, IssueCreateParams{
		WorkspaceID:    link.WorkspaceID,
		Title:          title,
		Description:    pgtype.Text{String: description, Valid: true},
		Status:         status,
		Priority:       tapdPriority(item.Priority),
		CreatorType:    sc.creatorType,
		CreatorID:      sc.creatorID,
		ParentIssueID:  sc.parentIssueID,
		ProjectID:      projectID,
		AllowDuplicate: true,
		ExternalSource: source,
		ExternalID:     externalID,
	}, IssueCreateOpts{
		Platform: "tapd",
		BroadcastPayload: func(issue db.Issue, _ []db.Attachment, _ []db.IssueLabel) map[string]any {
			return map[string]any{"issue": IssueToMapResolved(ctx, s.Queries, issue, prefix)}
		},
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_issue_workspace_external_ref" {
			// A concurrent run imported the same item first.
			return tapdItemSkipped, db.Issue{}, nil
		}
		return tapdItemSkipped, db.Issue{}, err
	}
	s.ensureTapdLink(ctx, sc, created.Issue, item)
	return tapdItemCreated, created.Issue, nil
}

// tapdLinkTitle is the title of the issue link that points back to TAPD.
const tapdLinkTitle = "tapd"

// ensureTapdLink adds the issue link back to the TAPD item unless the issue
// already has one with that URL. A failure only loses the link, so it is
// logged instead of failing the import; the next sync that sees the item
// adds it again.
func (s *TapdSyncService) ensureTapdLink(ctx context.Context, sc *tapdSyncContext, issue db.Issue, item tapd.Item) {
	url := item.URL()
	exists, err := s.Queries.IssueLinkURLExists(ctx, db.IssueLinkURLExistsParams{
		WorkspaceID: issue.WorkspaceID,
		IssueID:     issue.ID,
		Url:         url,
	})
	if err == nil && exists {
		return
	}
	if err == nil {
		_, err = s.Queries.CreateIssueLink(ctx, db.CreateIssueLinkParams{
			WorkspaceID:   issue.WorkspaceID,
			IssueID:       issue.ID,
			Url:           url,
			Title:         tapdLinkTitle,
			CreatedByType: sc.creatorType,
			CreatedByID:   sc.creatorID,
		})
	}
	if err != nil {
		slog.WarnContext(ctx, "tapd sync: add issue link failed",
			"issue_id", util.UUIDToString(issue.ID), "tapd_id", item.ID, "error", err)
	}
}

// applyTapdStatus moves an imported issue to status and broadcasts the
// change. Issues already in that status are left alone.
func (s *TapdSyncService) applyTapdStatus(ctx context.Context, issue db.Issue, status, prefix string) (tapdItemOutcome, error) {
	if issue.Status == status {
		return tapdItemSkipped, nil
	}
	updated, err := s.Queries.UpdateIssueStatus(ctx, db.UpdateIssueStatusParams{
		ID:          issue.ID,
		WorkspaceID: issue.WorkspaceID,
		Status:      status,
	})
	if err != nil {
		return tapdItemSkipped, fmt.Errorf("update issue status: %w", err)
	}
	// The issue:updated activity listener only reads handler payloads, so the
	// status change is recorded here; the issue timeline and the project's
	// status trend both read it.
	details, _ := json.Marshal(map[string]string{"from": issue.Status, "to": status})
	if _, err := s.Queries.CreateActivity(ctx, db.CreateActivityParams{
		ID:          dbid.NewV7(),
		WorkspaceID: issue.WorkspaceID,
		IssueID:     issue.ID,
		ActorType:   util.StrToText("system"),
		Action:      "status_changed",
		Details:     details,
	}); err != nil {
		slog.WarnContext(ctx, "tapd sync: record status change failed",
			"issue_id", util.UUIDToString(issue.ID), "error", err)
	}
	if s.Issues != nil && s.Issues.Bus != nil {
		s.Issues.Bus.Publish(events.Event{
			Type:        protocol.EventIssueUpdated,
			WorkspaceID: util.UUIDToString(updated.WorkspaceID),
			ActorType:   "system",
			Payload: map[string]any{
				"issue":          IssueToMapResolved(ctx, s.Queries, updated, prefix),
				"status_changed": true,
				"prev_status":    issue.Status,
			},
		})
	}
	return tapdItemUpdated, nil
}

// tapdPriority maps TAPD story/bug priority labels onto issue priorities.
func tapdPriority(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "urgent":
		return "urgent"
	case "high":
		return "high"
	case "middle", "medium":
		return "medium"
	case "low":
		return "low"
	default:
		return "none"
	}
}
