-- name: GetTapdIntegration :one
SELECT * FROM tapd_integration WHERE workspace_id = $1;

-- name: UpsertTapdIntegration :one
-- Saving credentials always resets verification: the new token has not been
-- checked against TAPD yet.
INSERT INTO tapd_integration (workspace_id, access_token_encrypted, status, created_by_user_id)
VALUES ($1, $2, 'unverified', sqlc.narg('created_by_user_id'))
ON CONFLICT (workspace_id) DO UPDATE SET
    access_token_encrypted = EXCLUDED.access_token_encrypted,
    status = 'unverified',
    last_verified_at = NULL,
    last_error = NULL,
    updated_at = now()
RETURNING *;

-- name: UpdateTapdIntegrationVerified :one
UPDATE tapd_integration
SET status = $2, last_verified_at = now(), last_error = sqlc.narg('last_error'), updated_at = now()
WHERE workspace_id = $1
RETURNING *;

-- name: DeleteTapdIntegration :exec
DELETE FROM tapd_integration WHERE workspace_id = $1;
