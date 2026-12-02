package crawler

import (
	"context"
	"fmt"
	"time"

	"github.com/Esemby/JobCrawler/internal/config"
	"github.com/Esemby/JobCrawler/internal/filter"
	"github.com/Esemby/JobCrawler/internal/store"
)

// SourceOutcome is one source's result inside a crawl cycle. Err is non-nil
// when that source failed; a failure never stops the other sources.
type SourceOutcome struct {
	Name string
	New  int
	Err  error
}

// CycleResult is one complete crawl+filter pass: per-source outcomes plus the
// stage-1 verdict counts over every active job. Shared by the UI button and
// the background scheduler so both run the exact same cycle.
type CycleResult struct {
	Sources  []SourceOutcome
	Rejected int
	Accepted int
}

// RunCycle crawls every ENABLED source sequentially, each with its own
// politeness budget, then re-runs the stage-1 filter over all active jobs and
// saves the verdicts. Errors from a single source are recorded per source and
// do not abort the cycle; only listing sources or saving verdicts can fail the
// whole run. A fresh Fetcher keeps politeness state scoped and predictable.
func RunCycle(ctx context.Context, st store.Store) (CycleResult, error) {
	var result CycleResult
	sources, err := st.ListSources(ctx)
	if err != nil {
		return result, fmt.Errorf("list sources: %w", err)
	}
	f := NewFetcher(DefaultUA())
	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		n, err := CrawlSource(ctx, f, st, src)
		result.Sources = append(result.Sources, SourceOutcome{Name: src.Name, New: n, Err: err})
	}
	rejected, accepted, err := EvaluateVerdicts(ctx, st)
	if err != nil {
		return result, err
	}
	result.Rejected = rejected
	result.Accepted = accepted
	return result, nil
}

// EvaluateVerdicts re-runs stage 1 over every active job and upserts the
// results (migration 0003). Re-evaluating everything each run is idempotent
// by fingerprint and keeps verdicts truthful when filter settings change.
// Returns (rejected, accepted) counts.
func EvaluateVerdicts(ctx context.Context, st store.Store) (int, int, error) {
	overrides, err := st.ListSettings(ctx)
	if err != nil {
		return 0, 0, err
	}
	effective := config.Effective(overrides)
	cfg := filter.ConfigFromSettings(effective)
	scoring := filter.ScoringFromSettings(effective)
	jobs, err := st.ListJobs(ctx, "active")
	if err != nil {
		return 0, 0, err
	}
	verdicts := filter.EvaluateAll(jobs, cfg, scoring, time.Now().UTC())
	rejected, accepted := 0, 0
	for _, v := range verdicts {
		if v.Result == store.Rejected {
			rejected++
		} else {
			accepted++
		}
	}
	if err := st.SaveVerdicts(ctx, verdicts); err != nil {
		return 0, 0, err
	}
	return rejected, accepted, nil
}
