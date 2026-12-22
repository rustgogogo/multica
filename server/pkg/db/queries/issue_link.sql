-- name: ListIssueLinks :many
SELECT * FROM issue_link
WHERE workspace_id = $1 AND issue_id = $2
ORDER BY created_at, id;

-- name: CountIssueLinks :one
SELECT count(*) FROM issue_link
WHERE workspace_id = $1 AND issue_id = $2;

-- name: CreateIssueLink :one
INSERT INTO issue_link (workspace_id, issue_id, url, title, created_by_type, created_by_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: DeleteIssueLink :execrows
DELETE FROM issue_link
WHERE id = $1 AND issue_id = $2 AND workspace_id = $3;

-- name: IssueLinkURLExists :one
SELECT EXISTS (
    SELECT 1 FROM issue_link
    WHERE workspace_id = $1 AND issue_id = $2 AND url = $3
);
