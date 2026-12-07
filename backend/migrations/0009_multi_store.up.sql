-- KPOP-MULTI-001: several stores per account, exactly one primary.
-- Resuming a conversation stays single per user through an advisory lock in
-- the repository; an explicit "new store" creates another live session.
DROP INDEX IF EXISTS agent_sessions_one_live_per_user;
CREATE INDEX agent_sessions_user_live_idx ON agent_sessions (user_id, created_at DESC)
    WHERE status IN ('collecting', 'building', 'ready');

ALTER TABLE stores ADD COLUMN is_primary boolean NOT NULL DEFAULT false;
-- Archived drafts (never published) leave lists and counts; nothing is deleted.
ALTER TABLE stores ADD COLUMN archived_at timestamptz;

-- Each existing owner's primary: their published store first, else the oldest.
UPDATE stores s SET is_primary = true
FROM (SELECT DISTINCT ON (owner_user_id) id FROM stores
      WHERE owner_user_id IS NOT NULL
      ORDER BY owner_user_id, (status = 'published') DESC, created_at ASC) f
WHERE s.id = f.id;

CREATE UNIQUE INDEX stores_one_primary_per_owner ON stores (owner_user_id) WHERE is_primary;
