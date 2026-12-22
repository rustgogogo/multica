-- External reference for issues imported from another tracker (for example
-- external_source = 'tapd_story'). The unique index lives in its own
-- migration so it can be built CONCURRENTLY.
ALTER TABLE issue ADD COLUMN IF NOT EXISTS external_source TEXT;
ALTER TABLE issue ADD COLUMN IF NOT EXISTS external_id TEXT;
