# Handoff

OVERWRITE this file at the end of every session (see `how-to-work.md` step 10).
No history here. Newest state only.

## Session

- Date: 2026-11-25 (flagship Gitea task #1: next single jobCrawler task)
- Model: flagship AI, direct session
- HEAD: f037191 (code + docs + tests); handoff commit follows
- `make check`: green (go vet, gofmt, all tests)

## Project state

- Phases 0-3 done and pushed earlier; Phase 4 stage 1 + stage 2 v1 also done
  earlier (filter rules, verdicts, weighted tag scores, jobs page badges).
- This session completed the Phase 4 leftover "Jobs page usability":
  1. Migration 0005 `job_owner_flags (owner, fingerprint, state)` with CHECK
     on the four Seen flag values. Per-user rows per ADR-0004; one implied
     owner until Phase 8, no schema retrofit later.
  2. Store contract grew `SetOwnerFlag` / `ListOwnerFlags`; SQLite impl uses
     two plain statements (ADR-0002, no engine-specific upsert SQL).
  3. `GET /jobs?q=<text>&sort=score`: case-insensitive substring over title,
     company, location and source; score sort is descending with newest-first
     tie-break; default order is unchanged.
  4. `POST /jobs/flag` sets one owner's flag; junk state is rejected with 400.
     Jobs table has an Owner select and a Set button per row.
  5. Tests: store contract roundtrip + junk rejection, UI search/sort/flag
     roundtrip. `docs/architecture.md` and `docs/lessons.md` updated.
- Two mistakes logged in `docs/lessons.md`: shadowed `state` local (vet fail)
  and a job fixture without a source (foreign key fail). Both fixed before
  commit.

## Blockers / owner input needed

- None for the next task. Live deployment to the Heart is a separate decision
  (gitea #18 covers non-interactive restart rights); this task is code-only.

## Next task (ONE)

Phase 4 leftovers, in this order:
1. Stage 2 completion: recency + source-trust score components (needs the
   scheduler to be meaningful — pair with the crawl schedule work). Update the
   `docs/testing.md` breakdown example if the Why format changes.
2. Phase 5 scheduler: poll per source, settings `crawl.interval.*`, systemd-ready
   operation on the Heart (port 8090, LAN-only).
3. Phase 8 auth groundwork: replace the implied owner with a real account id;
   migration 0005 already keys flags by owner.

## Invariants to keep

- `make check` before every commit; Conventional Commits; never force-push.
- Port 8090 default, never 8080; UI stays LAN-only (rule 6).
- filter package stays pure (no store/network/time); strings for reasons are
  human-first, escaping-safe.
- Owner flags are per-user rows, never columns on the shared jobs table.
- Every instruction file < 150 lines target (hard cap 250).
