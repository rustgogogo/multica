CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS idx_autopilot_workspace_system_type
    ON autopilot (workspace_id, system_type)
    WHERE system_type IS NOT NULL;
