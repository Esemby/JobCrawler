-- 0006: keep the source's own updated_at next to the publish time.
-- Recency scoring uses published_at (the source's first_published, owner
-- decision 2026-12-01 in ticket #41); updated_at stays as metadata so a
-- re-edited old job does not look new. Plain ALTER TABLE for both engines.

ALTER TABLE jobs ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';
