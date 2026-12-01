# Handoff

OVERWRITE this file at the end of every session (see `how-to-work.md` step 10).
No history here. Newest state only.

## Session

- Date: 2026-12-01 (Gitea ticket #41, "Job Crawler update")
- Model: Big Pickle (online model, direct session; PM harness not used)
- HEAD: 51bef0e (code + docs + tests); this handoff commit follows
- `make check`: green (go vet, gofmt, all tests)

## Project state

- Phases 0-3 done earlier. Phase 4 stage 1 (blacklist, no-gos, must-haves,
  verdicts) and stage 2 (weighted tags) were done before this session.
- This session finished Phase 4 stage 2: `filter.ScoreJob` now adds weighted
  tags + recency + source trust in fixed order with a per-component breakdown.
  `EvaluateAll` takes the clock as a parameter (filter stays pure).
- All stage-2 numbers are runtime settings, no constants:
  `filter.tag_weights` (row was missing from config.md, now documented),
  `filter.recency_days` (30), `filter.recency_weight` (5),
  `filter.source_trust` (`name@weight` specs). Settings page picks them up
  automatically; crawl runs read them live.
- Recency uses publish time (`published_at`; Greenhouse maps `updated_at`),
  falls back to last-seen; no timestamp or junk timestamp = 0 points.
- Tests: parser/decay/trust tables, deterministic breakdown order, end-to-end
  score badges with tag + source-trust points, settings validation/defaults.
- No schema change was needed (config-first, per the ticket).

## Blockers / owner input needed

- None for code work. Live deployment to the Heart remains a separate owner
  decision (ticket #18 covers non-interactive restart rights).
- Four open questions are in the Gitea ticket #41 update; the scheduler design
  (next task) depends mainly on question 1 (global vs per-source interval).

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
  1. `crawl.interval_minutes` (default 60, 5-1440) is a validated setting;
     the loop skips disabled sources and survives per-source errors.
  2. A test proves the cycle runs and shutdown cancels within 1s.
  3. `make check` green; docs rows + handoff updated.
STOP if: per-source schedules need a schema change -> owner picks config map
  vs source column; do not add a migration unprompted.
```

## Invariants to keep

- `make check` before every commit; Conventional Commits; never force-push.
- Port 8090 default, never 8080; UI stays LAN-only (rule 6).
- `filter` stays pure (no store/network/time); strings for reasons are
  human-first and escaping-safe.
- Owner flags are per-user rows, never columns on the shared jobs table.
- Tunables become runtime settings, not package constants (ticket #41).
- Every instruction file < 150 lines target (hard cap 250).

## Verify commands

```
cd "/home/esemby/Documents/Default Project/jobcrawler"
make check
git log --oneline -3
go test ./internal/filter ./internal/web -count=1
```
