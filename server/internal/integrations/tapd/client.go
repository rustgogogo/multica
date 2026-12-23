// Package tapd is a minimal client for the TAPD Open API
// (https://open.tapd.cn). Requests authenticate with an access token sent as
// "Authorization: Bearer <token>". Every endpoint answers with the envelope
// {"status": 1, "data": ..., "info": "success"}; any other status is an error.
package tapd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://api.tapd.cn"
	// WebBaseURL is where TAPD renders stories and bugs for people.
	WebBaseURL = "https://www.tapd.cn"
	// MaxPageSize is the largest page TAPD list endpoints accept.
	MaxPageSize = 200
)

// Location is the zone TAPD reports and filters timestamps in. A fixed offset
// avoids depending on the host's tzdata.
var Location = time.FixedZone("Asia/Shanghai", 8*60*60)

const timeLayout = "2006-01-02 15:04:05"

type Config struct {
	AccessToken string
	BaseURL     string
	// HTTPClient overrides the default client (30s timeout). Tests use it.
	HTTPClient *http.Client
}

type Client struct {
	baseURL     string
	accessToken string
	httpClient  *http.Client
}

func NewClient(cfg Config) *Client {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{baseURL: base, accessToken: cfg.AccessToken, httpClient: hc}
}

// APIError is a non-success TAPD response. Body is truncated and never
// contains the request credentials.
type APIError struct {
	StatusCode int
	Info       string
}

func (e *APIError) Error() string {
	if e.Info != "" {
		return fmt.Sprintf("tapd api error (http %d): %s", e.StatusCode, e.Info)
	}
	return fmt.Sprintf("tapd api error (http %d)", e.StatusCode)
}

// IsUnauthorized reports whether TAPD rejected the credentials.
func IsUnauthorized(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden)
}

type envelope struct {
	Status json.Number     `json:"status"`
	Data   json.RawMessage `json:"data"`
	Info   string          `json:"info"`
}

func (c *Client) get(ctx context.Context, path string, params url.Values) (json.RawMessage, error) {
	u := c.baseURL + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tapd request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read tapd response: %w", err)
	}
	var env envelope
	decodeErr := json.Unmarshal(body, &env)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		info := env.Info
		if decodeErr != nil || info == "" {
			info = truncate(strings.TrimSpace(string(body)), 200)
		}
		return nil, &APIError{StatusCode: resp.StatusCode, Info: info}
	}
	if decodeErr != nil {
		return nil, fmt.Errorf("decode tapd response: %w", decodeErr)
	}
	if env.Status.String() != "1" {
		return nil, &APIError{StatusCode: resp.StatusCode, Info: env.Info}
	}
	return env.Data, nil
}

// Verify checks that the API account can authenticate.
func (c *Client) Verify(ctx context.Context) error {
	_, err := c.get(ctx, "/quickstart/testauth", nil)
	return err
}

type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GetWorkspace loads one TAPD workspace (project). It also proves the API
// account has access to it.
func (c *Client) GetWorkspace(ctx context.Context, workspaceID string) (Workspace, error) {
	data, err := c.get(ctx, "/workspaces/get_workspace_info", url.Values{"workspace_id": {workspaceID}})
	if err != nil {
		return Workspace{}, err
	}
	obj, err := unwrapObject(data, "Workspace")
	if err != nil {
		return Workspace{}, fmt.Errorf("decode tapd workspace: %w", err)
	}
	ws := Workspace{ID: obj.str("id"), Name: obj.str("name")}
	if ws.ID == "" {
		ws.ID = workspaceID
	}
	return ws, nil
}

// CurrentUserNick returns the nick of the TAPD user the access token acts as.
func (c *Client) CurrentUserNick(ctx context.Context) (string, error) {
	data, err := c.get(ctx, "/users/info", nil)
	if err != nil {
		return "", err
	}
	obj, err := unwrapObject(data, "UserInfo")
	if err != nil {
		return "", fmt.Errorf("decode tapd user: %w", err)
	}
	nick := obj.str("nick")
	if nick == "" {
		return "", errors.New("tapd user info has no nick")
	}
	return nick, nil
}

// ListWorkspaces lists the TAPD projects the token's user participates in.
// Company-level entries (category "organization") are not projects and are
// dropped.
func (c *Client) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	nick, err := c.CurrentUserNick(ctx)
	if err != nil {
		return nil, err
	}
	data, err := c.get(ctx, "/workspaces/user_participant_projects", url.Values{"nick": {nick}})
	if err != nil {
		return nil, err
	}
	objs, err := unwrapList(data, "Workspace")
	if err != nil {
		return nil, fmt.Errorf("decode tapd workspaces: %w", err)
	}
	out := make([]Workspace, 0, len(objs))
	for _, o := range objs {
		id := o.str("id")
		if id == "" || o.str("category") == "organization" {
			continue
		}
		out = append(out, Workspace{ID: id, Name: o.str("name")})
	}
	return out, nil
}

// ItemKind selects the TAPD work item type.
type ItemKind string

const (
	KindStory ItemKind = "story"
	KindBug   ItemKind = "bug"
)

// Item is the subset of a TAPD story or bug that sync imports.
type Item struct {
	Kind        ItemKind
	ID          string
	WorkspaceID string
	Title       string
	Status      string
	Priority    string
	// Owners are the item's handlers: a story's owner, a bug's current_owner.
	Owners []string
	// WorkitemTypeID is the story category, which selects its workflow.
	// Empty for bugs.
	WorkitemTypeID string
	Modified       time.Time
	// Description is the item's rich-text body as TAPD stores it (HTML).
	Description string
	// Fields holds every scalar field TAPD returned, keyed by its API name
	// (e.g. "developer", "iteration_id", "custom_field_one").
	Fields map[string]string
}

// HasOwner reports whether nick is one of the item's handlers.
func (it Item) HasOwner(nick string) bool {
	for _, o := range it.Owners {
		if o == nick {
			return true
		}
	}
	return false
}

// splitOwners parses TAPD's "alice;bob;" handler lists.
func splitOwners(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == ',' || r == '|' }) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// systemFor is the TAPD workflow "system" name of an item kind.
func systemFor(kind ItemKind) string {
	if kind == KindBug {
		return "bug"
	}
	return "story"
}

// StatusMap returns the status keys of one workflow mapped to their display
// names, e.g. {"status_3": "开发中", "resolved": "已解决"}. Story workflows
// differ per story category, so stories pass their workitem_type_id.
func (c *Client) StatusMap(ctx context.Context, workspaceID string, kind ItemKind, workitemTypeID string) (map[string]string, error) {
	params := url.Values{
		"workspace_id": {workspaceID},
		"system":       {systemFor(kind)},
	}
	if workitemTypeID != "" {
		params.Set("workitem_type_id", workitemTypeID)
	}
	data, err := c.get(ctx, "/workflows/status_map", params)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" || trimmed == "[]" || trimmed == `""` {
		return map[string]string{}, nil
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode tapd status map: %w", err)
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if name, ok := v.(string); ok {
			out[k] = strings.TrimSpace(name)
		}
	}
	return out, nil
}

// URL is the TAPD web page for the item.
func (it Item) URL() string {
	if it.Kind == KindBug {
		return fmt.Sprintf("%s/%s/bugtrace/bugs/view/%s", WebBaseURL, it.WorkspaceID, it.ID)
	}
	return fmt.Sprintf("%s/%s/prong/stories/view/%s", WebBaseURL, it.WorkspaceID, it.ID)
}

type ListParams struct {
	WorkspaceID string
	// Owner, when set, limits the page to items handled by this TAPD nick.
	// TAPD matches it fuzzily; callers re-check with Item.HasOwner.
	Owner string
	// ModifiedSince, when set, limits the page to items modified after it.
	ModifiedSince time.Time
	// ID, when set, limits the page to the item with this long ID.
	ID    string
	Page  int
	Limit int
}

// ListItems returns one page of stories or bugs ordered by modification time
// (oldest first), so a caller can advance a cursor page by page.
func (c *Client) ListItems(ctx context.Context, kind ItemKind, p ListParams) ([]Item, error) {
	path, wrapper, titleField, ownerField := "/stories", "Story", "name", "owner"
	if kind == KindBug {
		path, wrapper, titleField, ownerField = "/bugs", "Bug", "title", "current_owner"
	}
	limit := p.Limit
	if limit <= 0 || limit > MaxPageSize {
		limit = MaxPageSize
	}
	page := p.Page
	if page <= 0 {
		page = 1
	}
	params := url.Values{
		"workspace_id": {p.WorkspaceID},
		"limit":        {strconv.Itoa(limit)},
		"page":         {strconv.Itoa(page)},
		"order":        {"modified asc"},
		// No "fields": TAPD then returns every field, custom ones included.
	}
	if p.Owner != "" {
		params.Set(ownerField, p.Owner)
	}
	if p.ID != "" {
		params.Set("id", p.ID)
	}
	if !p.ModifiedSince.IsZero() {
		params.Set("modified", ">"+p.ModifiedSince.In(Location).Format(timeLayout))
	}
	data, err := c.get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	objs, err := unwrapList(data, wrapper)
	if err != nil {
		return nil, fmt.Errorf("decode tapd %s list: %w", kind, err)
	}
	out := make([]Item, 0, len(objs))
	for _, o := range objs {
		id := o.str("id")
		if id == "" {
			continue
		}
		it := Item{
			Kind:           kind,
			ID:             id,
			WorkspaceID:    o.str("workspace_id"),
			Title:          o.str(titleField),
			Status:         o.str("status"),
			Priority:       o.str("priority"),
			Owners:         splitOwners(o.str(ownerField)),
			WorkitemTypeID: o.str("workitem_type_id"),
			Description:    o.str("description"),
			Fields:         o.scalars(),
		}
		if it.WorkspaceID == "" {
			it.WorkspaceID = p.WorkspaceID
		}
		if m := o.str("modified"); m != "" {
			if t, err := time.ParseInLocation(timeLayout, m, Location); err == nil {
				it.Modified = t
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// RelatedBugIDs returns the bug IDs linked to one story via
// /stories/get_related_bugs. TAPD may return either relation rows
// ({"bug_id": ...}) or wrapped Bug objects ({"Bug": {"id": ...}}); this
// handles both and deduplicates the IDs while preserving order.
func (c *Client) RelatedBugIDs(ctx context.Context, workspaceID, storyID string) ([]string, error) {
	data, err := c.get(ctx, "/stories/get_related_bugs", url.Values{
		"workspace_id": {workspaceID},
		"story_id":     {storyID},
	})
	if err != nil {
		return nil, err
	}
	objs, err := unwrapList(data, "Bug")
	if err != nil {
		return nil, fmt.Errorf("decode tapd related bugs: %w", err)
	}
	seen := make(map[string]struct{}, len(objs))
	out := make([]string, 0, len(objs))
	for _, o := range objs {
		id := o.str("bug_id")
		if id == "" {
			id = o.str("id")
		}
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

// CustomFieldNames maps the item kind's custom field keys to their display
// names, e.g. {"custom_field_one": "测试人员"}.
func (c *Client) CustomFieldNames(ctx context.Context, workspaceID string, kind ItemKind) (map[string]string, error) {
	path := "/stories/custom_fields_settings"
	if kind == KindBug {
		path = "/bugs/custom_fields_settings"
	}
	data, err := c.get(ctx, path, url.Values{"workspace_id": {workspaceID}})
	if err != nil {
		return nil, err
	}
	objs, err := unwrapList(data, "CustomFieldConfig")
	if err != nil {
		return nil, fmt.Errorf("decode tapd custom fields: %w", err)
	}
	out := make(map[string]string, len(objs))
	for _, o := range objs {
		if key, name := o.str("custom_field"), o.str("name"); key != "" && name != "" {
			out[key] = name
		}
	}
	return out, nil
}

// IterationName returns the name of one iteration, or "" when TAPD has none
// with that id.
func (c *Client) IterationName(ctx context.Context, workspaceID, iterationID string) (string, error) {
	data, err := c.get(ctx, "/iterations", url.Values{"workspace_id": {workspaceID}, "id": {iterationID}})
	if err != nil {
		return "", err
	}
	objs, err := unwrapList(data, "Iteration")
	if err != nil {
		return "", fmt.Errorf("decode tapd iteration: %w", err)
	}
	for _, o := range objs {
		if o.str("id") == iterationID {
			return o.str("name"), nil
		}
	}
	return "", nil
}

// object is a decoded TAPD record whose scalar values may be strings or
// numbers depending on the endpoint.
type object map[string]any

func (o object) str(key string) string {
	switch v := o[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	default:
		return ""
	}
}

// scalars returns every non-empty string or number field.
func (o object) scalars() map[string]string {
	out := make(map[string]string, len(o))
	for k := range o {
		if v := o.str(k); v != "" {
			out[k] = v
		}
	}
	return out
}

// unwrapObject decodes {"Wrapper": {...}} or a bare object.
func unwrapObject(raw json.RawMessage, wrapper string) (object, error) {
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if inner, ok := m[wrapper].(map[string]any); ok {
		return object(inner), nil
	}
	return object(m), nil
}

// unwrapList decodes [{"Wrapper": {...}}, ...] (or bare objects). TAPD
// returns an empty object or null instead of [] when nothing matches.
func unwrapList(raw json.RawMessage, wrapper string) ([]object, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "{}" || trimmed == `""` {
		return nil, nil
	}
	var arr []map[string]any
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&arr); err != nil {
		return nil, err
	}
	out := make([]object, 0, len(arr))
	for _, m := range arr {
		if inner, ok := m[wrapper].(map[string]any); ok {
			out = append(out, object(inner))
			continue
		}
		out = append(out, object(m))
	}
	return out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
