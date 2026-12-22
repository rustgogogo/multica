CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_tapd_project_link_project_id
    ON tapd_project_link (project_id);
