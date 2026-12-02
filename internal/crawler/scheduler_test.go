package crawler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// boardServer serves the saved ProPublica fixture and counts job fetches, so a
// test can prove whether a source was polled.
func boardServer(t *testing.T, hits *int32) *httptest.Server {
	t.Helper()
	fx := greenhouseFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "robots.txt"):
			w.Write([]byte("User-agent: *\nDisallow: /embed/\n"))
		case strings.HasSuffix(r.URL.Path, "/jobs"):
			atomic.AddInt32(hits, 1)
			w.Write(fx)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSchedulerCrawlsDueSourcesOnly(t *testing.T) {
	var goodHits, disabledHits int32
	good := boardServer(t, &goodHits)
	disabled := boardServer(t, &disabledHits)

	st := newTestStore(t)
	ctx := context.Background()
	goodURL := good.URL + "/v1/boards/propublica/jobs"
	disabledURL := disabled.URL + "/v1/boards/propublica/jobs"
	if _, err := st.AddSource(ctx, "zzz-good", "greenhouse", goodURL); err != nil {
		t.Fatalf("AddSource good: %v", err)
	}
	if _, err := st.AddSource(ctx, "mmm-disabled", "greenhouse", disabledURL); err != nil {
		t.Fatalf("AddSource disabled: %v", err)
	}
	if err := st.SetSourceEnabled(ctx, "mmm-disabled", false); err != nil {
		t.Fatalf("disable source: %v", err)
	}
	// An invalid board token fails before any request; it must not stop the
	// other sources in the same tick.
	if _, err := st.AddSource(ctx, "aaa-bad", "greenhouse", "not a valid token!"); err != nil {
		t.Fatalf("AddSource bad: %v", err)
	}

	s := &Scheduler{
		Store: st,
		Tick:  5 * time.Millisecond,
		Resolve: func(context.Context) (time.Duration, map[string]time.Duration) {
			return time.Millisecond, nil
		},
	}
	runCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(runCtx)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if jobs, err := st.ListJobs(ctx, "*"); err == nil && len(jobs) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	jobs, err := st.ListJobs(ctx, "*")
	if err != nil {
		t.Fatalf("ListJobs: %v", err)
	}
	if len(jobs) == 0 {
		t.Fatal("scheduler never stored a job from the good source")
	}
	if got := atomic.LoadInt32(&disabledHits); got != 0 {
		t.Errorf("disabled source fetched %d times, want 0", got)
	}
	if got := atomic.LoadInt32(&goodHits); got == 0 {
		t.Error("enabled source was never fetched")
	}

	// SIGTERM path: cancel and require Run to return promptly.
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Scheduler.Run did not stop within 1s of cancellation")
	}
}

func TestSchedulerIntervalOverride(t *testing.T) {
	// crawl.intervals style overrides are honored: a short override makes a
	// source due while the global interval would not.
	var hits int32
	good := boardServer(t, &hits)
	st := newTestStore(t)
	ctx := context.Background()
	if _, err := st.AddSource(ctx, "fast", "greenhouse", good.URL+"/v1/boards/propublica/jobs"); err != nil {
		t.Fatalf("AddSource: %v", err)
	}
	s := &Scheduler{
		Store: st,
		Tick:  5 * time.Millisecond,
		Now:   time.Now,
		Resolve: func(context.Context) (time.Duration, map[string]time.Duration) {
			return time.Hour, map[string]time.Duration{"fast": time.Millisecond}
		},
	}
	runCtx, cancel := context.WithCancel(context.Background())
	go s.Run(runCtx)
	t.Cleanup(cancel)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(&hits) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("source with a per-source override was never fetched")
}
