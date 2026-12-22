CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS idx_issue_workspace_external_ref
    ON issue (workspace_id, external_source, external_id)
    WHERE external_source IS NOT NULL AND external_id IS NOT NULL;
