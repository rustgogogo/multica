-- name: ListTapdProjectLinks :many
SELECT * FROM tapd_project_link
WHERE workspace_id = $1
ORDER BY tapd_workspace_name ASC, tapd_workspace_id ASC;

-- name: GetTapdProjectLinkByTapdWorkspace :one
SELECT * FROM tapd_project_link
WHERE workspace_id = $1 AND tapd_workspace_id = $2;

-- name: UpsertTapdProjectLink :one
-- Re-binding a TAPD workspace to a different project restarts its sync
-- cursor so the new project receives the full backlog.
INSERT INTO tapd_project_link (workspace_id, tapd_workspace_id, tapd_workspace_name, project_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (workspace_id, tapd_workspace_id) DO UPDATE SET
    tapd_workspace_name = EXCLUDED.tapd_workspace_name,
    project_id = EXCLUDED.project_id,
    last_synced_at = CASE
        WHEN tapd_project_link.project_id = EXCLUDED.project_id THEN tapd_project_link.last_synced_at
        ELSE NULL
    END,
    updated_at = now()
RETURNING *;

-- name: DeleteTapdProjectLink :exec
DELETE FROM tapd_project_link
WHERE workspace_id = $1 AND tapd_workspace_id = $2;

-- name: SetTapdProjectLinkSyncedAt :exec
UPDATE tapd_project_link
SET last_synced_at = $3, updated_at = now()
WHERE workspace_id = $1 AND tapd_workspace_id = $2;
