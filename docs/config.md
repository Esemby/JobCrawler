# Config reference

*When to read this:* before adding, changing, or validating any setting, or when a
user asks what a setting does.
*Result you should have:* the table you add here is already updated for your change.

## Rules

- Every setting has: key, type, default, validation, help text, and a row below.
- Settings live in two layers:
  1. **Bootstrap** (`config.bootstrap.toml` + env overrides): storage engine choice
     and credentials, because this cannot live inside the DB it describes.
  2. **Runtime** (rows in the active store): everything else, editable in the UI,
     hot-reloaded where practical; if hot reload is impossible the UI shows
     "restart required".

## Bootstrap settings

Loaded in `internal/config`: defaults first, then `config.bootstrap.toml`,
then environment overrides. The file may be absent on a fresh install
(sqlite defaults apply); an explicitly configured missing path is an error.

| Env key | Type | Default | Validation | Help |
|---|---|---|---|---|
| JOBCRAWLER_BIND_ADDR | string | `:8090` | host:port; port 8080 FORBIDDEN | HTTP bind for the web UI. LAN interface only. Port 8080 is reserved for redirect.py on the Heart. |
| JOBCRAWLER_LOG_LEVEL | string | `info` | debug, info, warn, error | Log verbosity. |
| JOBCRAWLER_LOG_FORMAT | string | `text` | text, json | slog output format (stdout only; no chatty disk logs). |
| JOBCRAWLER_CONFIG | string | `config.bootstrap.toml` | file must exist | Path of the bootstrap file; adapter, not a setting in the file itself. |
| JOBCRAWLER_DB_ENGINE | string | `sqlite` | sqlite, mariadb | Overrides the engine from the bootstrap file (ADR-0002). MariaDB not implemented until Phase 6. |
| JOBCRAWLER_DB_DSN | string | `jobcrawler.db` (sqlite) | non-empty | Overrides the DSN from the bootstrap file. Never logged, never shown clear. |

Bootstrap-file settings (`config.bootstrap.toml`, keys live under `[db]`;
ADR-0002, loaded in `internal/config`):

| Key | Type | Default | Validation | Help |
|---|---|---|---|---|
| db.engine | string | `sqlite` | sqlite, mariadb | Which Store implementation to open. |
| db.dsn | string | `jobcrawler.db` (sqlite) | non-empty; non-empty required for mariadb | Connection string for the chosen engine. Passwords go here; never logged, never shown clear, never committed. |

## Runtime settings

| Key | Type | Default | Validation | Help |
|---|---|---|---|---|
| system.bind_addr | string | `:8090` | valid host:port | HTTP bind for the web UI. LAN interface only. Port 8080 is FORBIDDEN (redirect.py lives there). |
| system.log_level | string | `info` | debug, info, warn, error | Applies live via the web SavedHook (no restart). |
| system.log_format | string | `text` | text, json | slog output format. Restart required. |
| crawl.concurrency | int | `2` | 1-8 | Parallel fetches. Placeholder until the scheduler phase lands (Phase 5+). Applies live. |
| crawl.interval_minutes | int | `60` | 5-1440 | Default minutes between background crawls (Phase 5 scheduler). Applies live; the scheduler re-reads it on every tick. |
| crawl.intervals | string | *(empty)* | single line, ≤ 2000 chars; specs `name@minutes`, minutes 5-1440 | Per-source scheduler overrides, comma-separated; `name` matches a configured source (case-insensitive). Sources not listed use `crawl.interval_minutes`. Applies live. |
| crawl.rate_per_host_ms | int | `2000` | ≥ 250ms | Min delay between requests to one host, plus jitter. Currently a build-time constant in `internal/crawler/fetcher.go` (minHostDelay, Phase 3); becomes a real setting with the scheduler phase. |
| crawl.user_agent | string | `jobcrawler/<version> (+https://github.com/Esemby/JobCrawler/issues; contact: open an issue)` | must contain "/" | UA string; the contact field names a PUBLIC channel: the repo's issue tracker (owner decision 1.3, 2026-11-09). Implemented as a build-time constant (`crawler.DefaultUA`) since Phase 3; the row becomes a real runtime setting with the scheduler phase. NOTE: GitHub relays NO mail to noreply-style addresses (silently dropped) — issues are the only channel, and they need a GitHub account. If a direct mail channel is ever wanted, revisit this row with a dedicated alias mailbox. |
| filter.blacklist_companies | string | *(empty)* | single line, ≤ 2000 chars | Comma-separated companies (case-insensitive substring) always rejected. Applies live (read each crawl run). |
| filter.no_gos | string | *(empty)* | single line, ≤ 2000 chars | Comma-separated keywords/phrases that disqualify (matched in title, company, location; description matching arrives with source content fetch). Applies live. |
| filter.must_haves | string | *(empty)* | single line, ≤ 2000 chars | Comma-separated required terms; ALL must match; `\|` separates OR alternatives (e.g. `berlin\|remote`). Stage-1 only; interest weights live in `filter.tag_weights`. Applies live. |
| filter.tag_weights | string | *(empty)* | single line, ≤ 2000 chars | Weighted interest tags as `name@weight=kw1\|kw2`, comma-separated; weight 1-99 (missing/invalid weight = 1). Adds stage-2 score points; no cutoff in v1. Applies live. |
| filter.recency_days | int | `30` | 1-365 | Recency window in days. A job's freshness is its publish time (`published_at`; Greenhouse `first_published`, falling back to `updated_at` when a board omits it) or, when absent, its last-seen time. Older than the window = 0 recency points. Applies live. |
| filter.recency_weight | int | `5` | 0-99 | Maximum recency points for a job seen today; decays linearly to 1 at the window edge. 0 disables recency scoring. Applies live. |
| filter.source_trust | string | *(empty)* | single line, ≤ 2000 chars; specs `name@weight` | Per-source trust bonus, comma-separated; `name` matches a configured source (case-insensitive), weight 1-99 (missing/invalid = 1). Adds stage-2 score points. Applies live. |
| sources.* | list | - | per-source | One entry per configured source; see `sources.md`. |
| filters.* | lists | empty | see filter playbook | Blacklist, no-gos, must-haves, tags, location rules. |
| review.enabled | bool | `false` | - | Stage 3 gate. System must work fully with this off. |
| review.endpoint | string | Flagship Ollama URL (http://<flagship-ip>:11434) | URL | Ollama runs on the Flagship (ADR-0004); Heart reaches it by IP, never localhost. |
| review.model | string | (gpt-oss:20b) | - | Model name at the endpoint. |
| review.daily_cap | int | `50` | ≥ 0 | Max AI review calls per day. 0 = unlimited. |

Placeholder note: until Phase 2 lands, values above are targets, not implemented
behaviour. Do not quote this file as fact in commit messages before then.
