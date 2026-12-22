-- Maps one TAPD workspace to one Multica project. last_synced_at is the
-- incremental sync cursor: the next sync only fetches items TAPD reports as
-- modified at or after it.
CREATE TABLE IF NOT EXISTS tapd_project_link (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL,
    tapd_workspace_id TEXT NOT NULL,
    tapd_workspace_name TEXT NOT NULL,
    project_id UUID NOT NULL,
    last_synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, tapd_workspace_id)
);
