DROP INDEX IF EXISTS stores_one_primary_per_owner;
ALTER TABLE stores DROP COLUMN IF EXISTS archived_at;
ALTER TABLE stores DROP COLUMN IF EXISTS is_primary;
DROP INDEX IF EXISTS agent_sessions_user_live_idx;
-- Fails if a user has several live sessions: abandon the extras first.
CREATE UNIQUE INDEX agent_sessions_one_live_per_user ON agent_sessions (user_id)
    WHERE status IN ('collecting', 'building', 'ready');
