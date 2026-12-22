CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_issue_link_issue
    ON issue_link (issue_id, created_at);
