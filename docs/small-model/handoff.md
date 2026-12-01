# Handoff

OVERWRITE this file at the end of every session (see `how-to-work.md` step 10).
No history here. Newest state only.

## Session

- Date: 2026-12-01 (Gitea ticket #41, "Job Crawler update")
- Model: Big Pickle (online model, direct session; PM harness not used)
- HEAD: 4819c55 (greenhouse timestamps); stage-2 commit 51bef0e
- `make check`: green (go vet, gofmt, all tests)

## Project state

- Phases 0-3 done earlier. Phase 4 stage 1 and stage 2 are now complete.
- Stage 2 (`filter.ScoreJob`) adds weighted tags + recency + source trust in a
  fixed order with a per-component breakdown; clock is injected, filter pure.
- Settings (no constants): `filter.tag_weights`, `filter.recency_days` (30),
  `filter.recency_weight` (5), `filter.source_trust` (empty for now, owner
  answer 2.1). Score stays informational, no cutoff (answer 4.1).
- Owner answer 3.1 implemented: Greenhouse maps `first_published` to
  `published_at` (recency input) and keeps `updated_at` in the new
  `jobs.updated_at` column (migration 0006) as metadata; publishing time
  falls back to `updated_at` only when a board omits `first_published`.
- Owner answer 1.1: scheduler uses a global default plus a per-source override
  map in settings, not a sources-table column.
- Owner answer 5.1: do not deploy to the Heart yet. Answer 6.1: push `main`.

## Blockers / owner input needed

- None. Live deployment waits for the scheduler + settings to stabilize.

## Next task (ONE)

```
TASK: Add a background crawl scheduler that polls enabled sources on a timer
Phase: 5 (scheduler; handoff numbering, not roadmap "More sources")
Playbook: docs/playbooks/add-a-setting.md (write a scheduler playbook if needed)
Goal: one process loop runs the same crawl+filter cycle the UI button runs,
  on a configurable interval, and stops cleanly on SIGTERM.
Files to touch: internal/crawler/scheduler.go (~), scheduler_test.go (~),
  internal/config/settings.go, internal/web/jobs.go (share the cycle),
  cmd/jobcrawler/main.go, docs/config.md, docs/deploy.md
Done when:
  1. `crawl.interval_minutes` (default 60, 5-1440) is a validated setting, and
     `crawl.intervals` accepts per-source overrides `name@minutes` (owner 1.1).
  2. The loop skips disabled sources, survives per-source errors, and shutdown
     cancels within 1s.
  3. `make check` green; docs rows + handoff updated.
STOP if: per-source schedules need a schema change -> ask the owner; config map
  was chosen, so do not add a migration unprompted.
```

## Invariants to keep

- `make check` before every commit; Conventional Commits; never force-push.
- Port 8090 default, never 8080; UI stays LAN-only (rule 6).
- `filter` stays pure (no store/network/time); reasons are human-first.
- Owner flags are per-user rows, never columns on the shared jobs table.
- Tunables become runtime settings, not package constants (ticket #41).
- Migrations are immutable once applied; 0006 is the latest.
- Every instruction file < 150 lines target (hard cap 250).

## Verify commands

```
cd "/home/esemby/Documents/Default Project/jobcrawler"
make check
git log --oneline -3
go test ./internal/filter ./internal/web -count=1
```
