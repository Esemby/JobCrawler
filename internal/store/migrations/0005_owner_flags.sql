-- 0005: per-user Seen flags (ADR-0004, docs/glossary.md).
-- Flags live in their own row keyed by owner + fingerprint: jobs stay shared,
-- flags do not. One implied owner today; Phase 8 adds real accounts without
-- a schema retrofit. Plain SQL, no triggers, runs on SQLite and MariaDB.

CREATE TABLE IF NOT EXISTS job_owner_flags (
    owner       TEXT NOT NULL DEFAULT 'owner',
    fingerprint TEXT NOT NULL,
    state       TEXT NOT NULL CHECK (state IN ('new', 'seen', 'applied', 'hidden')),
    PRIMARY KEY (owner, fingerprint)
);
