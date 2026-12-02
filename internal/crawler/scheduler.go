package crawler

import (
	"context"
	"log/slog"
	"time"

	"github.com/Esemby/JobCrawler/internal/config"
	"github.com/Esemby/JobCrawler/internal/store"
)

// Scheduler runs the crawl+filter cycle in the background. Each enabled source
// gets its own timer: crawl.interval_minutes is the default and crawl.intervals
// overrides it per source (owner answer 1.1, ticket #41). It deliberately runs
// the same CrawlSource + EvaluateVerdicts calls as the UI's "run now" button.
type Scheduler struct {
	Store store.Store

	// Tick is how often due sources are checked. Default 30s; tests shrink it.
	Tick time.Duration
	// Now is injectable for tests; nil means time.Now.
	Now func() time.Time
	// Resolve returns the global interval and per-source overrides. Nil reads
	// runtime settings from the store on every tick, so edits apply live.
	Resolve func(context.Context) (time.Duration, map[string]time.Duration)
}

// Run blocks until ctx is cancelled, crawling each enabled source when its
// interval has elapsed. Cancellation is observed immediately, including while
// a fetch is in flight (the fetch uses ctx); Run returns within milliseconds.
func (s *Scheduler) Run(ctx context.Context) {
	tick := s.Tick
	if tick <= 0 {
		tick = 30 * time.Second
	}
	now := s.now

	// Seed every enabled source at startup so the process does not crawl the
	// whole board set the moment it boots; the first run comes one interval in.
	last := map[string]time.Time{}
	if sources, err := s.Store.ListSources(ctx); err != nil {
		slog.Warn("scheduler: list sources", "err", err)
	} else {
		for _, src := range sources {
			if src.Enabled {
				last[src.Name] = now()
			}
		}
	}
	slog.Info("scheduler: started", "tick", tick)

	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("scheduler: stopped")
			return
		case <-t.C:
			s.runDue(ctx, last)
		}
	}
}

// runDue crawls every enabled source whose interval has elapsed, then runs the
// stage-1 filter once if at least one source succeeded. Per-source failures are
// logged and skipped so one broken board never blocks the rest.
func (s *Scheduler) runDue(ctx context.Context, last map[string]time.Time) {
	sources, err := s.Store.ListSources(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("scheduler: list sources", "err", err)
		}
		return
	}
	fallback, overrides := s.schedule(ctx)
	f := NewFetcher(DefaultUA())
	ran := false
	for _, src := range sources {
		if !src.Enabled {
			delete(last, src.Name)
			continue
		}
		interval := fallback
		if v, ok := overrides[src.Name]; ok {
			interval = v
		}
		now := s.now()
		if started, ok := last[src.Name]; ok && now.Sub(started) < interval {
			continue
		}
		last[src.Name] = now
		n, err := CrawlSource(ctx, f, s.Store, src)
		if err != nil {
			if ctx.Err() != nil {
				return // process is stopping: stay quiet, do not mark progress
			}
			slog.Warn("scheduler: crawl failed", "source", src.Name, "err", err)
			continue
		}
		ran = true
		slog.Info("scheduler: crawled", "source", src.Name, "new", n)
	}
	if !ran {
		return
	}
	rejected, accepted, err := EvaluateVerdicts(ctx, s.Store)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("scheduler: evaluate verdicts", "err", err)
		}
		return
	}
	slog.Info("scheduler: verdicts saved", "rejected", rejected, "accepted", accepted)
}

// schedule reads the current intervals. A nil Resolve means live settings.
func (s *Scheduler) schedule(ctx context.Context) (time.Duration, map[string]time.Duration) {
	if s.Resolve != nil {
		fallback, overrides := s.Resolve(ctx)
		return fallback, overrides
	}
	overrides, err := s.Store.ListSettings(ctx)
	if err != nil {
		slog.Warn("scheduler: read settings; using defaults", "err", err)
		return time.Hour, nil
	}
	return config.CrawlSchedule(config.Effective(overrides))
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
