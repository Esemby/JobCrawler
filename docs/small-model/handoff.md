# Handoff

OVERWRITE this file at the end of every session (see `how-to-work.md` step 10).
No history here. Newest state only.

## Session

- Date: 2026-12-03 (Gitea ticket #41, "Job Crawler update")
- Model: Big Pickle (online model, direct session; PM harness not used)
- HEAD: 7a016d3 (background scheduler); previous 500896e
- `make check`: green (go vet, gofmt, all tests)

## Project state

- Phases 0-3 done earlier; Phase 4 stage 1+2 complete; Phase 5 scheduler landed.
- `internal/crawler/cycle.go` now owns the shared cycle: `RunCycle` (all
  enabled sources + filter pass) and `EvaluateVerdicts`. The UI button and the
  scheduler both call these, so the two paths cannot drift.
- `internal/crawler/scheduler.go`: `Scheduler.Run(ctx)` polls enabled sources
  on their own timers. Global `crawl.interval_minutes` (default 60, 5-1440);
  per-source `crawl.intervals` overrides (`name@minutes`, owner answer 1.1).
  Disabled sources are skipped, per-source errors are logged and isolated,
  settings are re-read every tick (live), and SIGTERM cancels within 1s.
- Scheduler wiring is one goroutine in `cmd/jobcrawler/main.go`, started with
  the signal context; `main` waits up to 1s for it at shutdown.
- `crawl.concurrency` is still a placeholder (the loop is sequential).
  `crawl.rate_per_host_ms` and `crawl.user_agent` are still constants in
  `internal/crawler/fetcher.go`; docs now say "next scheduler follow-up", not
  "this phase".

## Blockers / owner input needed

- None. Live deployment waits for the scheduler + settings to stabilize
  (owner answer 5.1); nothing was deployed this session.

## Next task (ONE)

```
TASK: Turn the crawler's rate limit and User-Agent into runtime settings
Phase: 5 follow-up (finish the settings migration started by the scheduler)
Playbook: docs/playbooks/add-a-setting.md
Goal: the fetcher reads crawl.rate_per_host_ms and crawl.user_agent from the
  effective runtime settings on each cycle instead of package constants.
Files to touch: internal/config/settings.go, internal/crawler/fetcher.go,
  internal/crawler/cycle.go, internal/crawler/scheduler.go, docs/config.md,
  tests for fetch pacing and UA selection
Done when:
  1. `crawl.rate_per_host_ms` (default 2000, 250-60000) and `crawl.user_agent`
     (default DefaultUA(), must contain "/") are validated runtime settings.
  2. NewFetcher takes the effective values, jitter scales with the floor, and
     the UA actually reaches the request (httptest assertion).
  3. `make check` green; docs/config.md loses its "constant until Phase 5"
     notes; handoff updated.
STOP if: making UA/rate live needs a new dependency or changes the politeness
  contract in docs/sources.md -> ask the owner first.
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
go test ./internal/crawler ./internal/config -count=1
```
