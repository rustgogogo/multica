-- System autopilots (for example system_type = 'tapd_sync') are created by an
-- integration, run in-process instead of dispatching to an agent, and cannot
-- be deleted by members. NULL for every member-created autopilot.
ALTER TABLE autopilot ADD COLUMN IF NOT EXISTS system_type TEXT;
