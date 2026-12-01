package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Esemby/JobCrawler/internal/store"
	"github.com/Esemby/JobCrawler/internal/store/sqlite"
)

// jobsFixture bundles the server plus its store so tests can seed rows via
// the documented store seam (full-URL endpoints are a crawler test feature,
// never produced by UI validation).
type jobsFixture struct {
	http  *httptest.Server
	store store.Store
}

func setupJobs(t *testing.T) jobsFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "webtest.db")
	st, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv, err := New(StatusPage{}, Deps{Store: st})
	if err != nil {
		t.Fatalf("New(): %v", err)
	}
	return jobsFixture{http: httptest.NewServer(srv.Handler()), store: st}
}

// postJobs sends a form; returns status + body (redirects followed).
func postJobs(t *testing.T, client *http.Client, urlStr, form string) (int, string) {
	t.Helper()
	resp, err := client.Post(urlStr, "application/x-www-form-urlencoded", strings.NewReader(form))
	if err != nil {
		t.Fatalf("POST %s: %v", urlStr, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func getJobs(t *testing.T, client *http.Client, urlStr string) (int, string) {
	t.Helper()
	resp, err := client.Get(urlStr)
	if err != nil {
		t.Fatalf("GET %s: %v", urlStr, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestJobsPageEmpty(t *testing.T) {
	fx := setupJobs(t)
	code, body := getJobs(t, fx.http.Client(), fx.http.URL+"/jobs")
	if code != 200 {
		t.Fatalf("status = %d, want 200", code)
	}
	for _, want := range []string{"No jobs stored yet", "No sources configured yet", "Jobs"} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
}

func TestSourceAddValidateToggle(t *testing.T) {
	fx := setupJobs(t)
	c := fx.http.Client()

	// Bad names/tokens rejected before touching the store.
	if code, _ := postJobs(t, c, fx.http.URL+"/sources/add", "name=A B&token=x"); code != 400 {
		t.Errorf("bad name status = %d, want 400", code)
	}
	if code, _ := postJobs(t, c, fx.http.URL+"/sources/add", "name=greenhouse-acme&token="); code != 400 {
		t.Errorf("bad token status = %d, want 400", code)
	}

	if code, body := postJobs(t, c, fx.http.URL+"/sources/add", "name=greenhouse-acme&token=acme"); code != 200 || !strings.Contains(body, "added source greenhouse-acme") {
		t.Errorf("valid add code=%d body=%.200s, want 200 + flash", code, body)
	}
	if code, _ := postJobs(t, c, fx.http.URL+"/sources/add", "name=greenhouse-acme&token=acme"); code != 400 {
		t.Errorf("duplicate status = %d, want 400", code)
	}

	code, body := getJobs(t, c, fx.http.URL+"/jobs")
	if code != 200 || !strings.Contains(body, "greenhouse-acme") || !strings.Contains(body, "enabled") {
		t.Errorf("page should list the enabled added source (code=%d)", code)
	}

	if code, body := postJobs(t, c, fx.http.URL+"/sources/toggle", "name=greenhouse-acme&enabled=off"); code != 200 || !strings.Contains(body, "greenhouse-acme disabled") {
		t.Errorf("disable code=%d body=%.200s, want 200 + flash", code, body)
	}
	_, body = getJobs(t, c, fx.http.URL+"/jobs")
	if !strings.Contains(body, "disabled") {
		t.Errorf("page should show disabled badge")
	}

	if code, _ := postJobs(t, c, fx.http.URL+"/sources/toggle", "name=ghost&enabled=on"); code != 400 {
		t.Errorf("unknown toggle status = %d, want 400", code)
	}
}

// greenhouseFixture reads the real saved board response.
func greenhouseFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "greenhouse", "board-propublica.json"))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return b
}

// TestCrawlRunEndToEnd pushes jobs through the FULL UI loop: seed one
// full-URL source row (crawler test seam), run /crawl/run, then read the
// rendered list — politeness, robots, parse, dedupe and template in one go.
func TestCrawlRunEndToEnd(t *testing.T) {
	board := greenhouseFixture(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "robots.txt"):
			w.Write([]byte("User-agent: *\nDisallow: /embed/\n"))
		case strings.HasSuffix(r.URL.Path, "/jobs"):
			w.Write(board)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(origin.Close)

	f := setupJobs(t)
	c := f.http.Client()
	ctx := context.Background()
	id, err := f.store.AddSource(ctx, "greenhouse-test", "greenhouse", origin.URL+"/v1/boards/propublica/jobs")
	if err != nil {
		t.Fatalf("seed source: %v", err)
	}
	_ = id

	code, body := postJobs(t, c, f.http.URL+"/crawl/run", "")
	if code != 200 {
		t.Fatalf("run status = %d, body: %s", code, body)
	}
	if !strings.Contains(body, "greenhouse-test: 4 new") {
		t.Errorf("flash missing \"greenhouse-test: 4 new\"; body: %.300s", body)
	}

	code, body = getJobs(t, c, f.http.URL+"/jobs")
	if code != 200 || !strings.Contains(body, "Freelance Pitch Form") {
		t.Fatalf("jobs page should list the crawled job (code=%d)", code)
	}
	if strings.Count(body, "job-boards.greenhouse.io") == 0 {
		t.Errorf("jobs rows missing")
	}

	// Second run dedupes: flash must say 0 new.
	code, body = postJobs(t, c, f.http.URL+"/crawl/run", "")
	if code != 200 || !strings.Contains(body, "greenhouse-test: 0 new") {
		t.Errorf("second run flash = %.200s (want 0 new), code=%d", body, code)
	}
}

func TestCrawlRunAppliesFilters(t *testing.T) {
	board := greenhouseFixture(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "robots.txt"):
			w.Write([]byte("User-agent: *\nDisallow: /embed/\n"))
		case strings.HasSuffix(r.URL.Path, "/jobs"):
			w.Write(board)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(origin.Close)

	f := setupJobs(t)
	c := f.http.Client()
	ctx := context.Background()
	if _, err := f.store.AddSource(ctx, "greenhouse-test", "greenhouse",
		origin.URL+"/v1/boards/propublica/jobs"); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	// Owner-configured no-go: the fixture contains a "Video Editor..." job.
	if err := f.store.SetSetting(ctx, "filter.no_gos", "video editor"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	code, body := postJobs(t, c, f.http.URL+"/crawl/run", "")
	if code != 200 {
		t.Fatalf("run status = %d, body: %s", code, body)
	}
	if !strings.Contains(body, "3 accepted, 1 rejected") {
		t.Errorf("flash missing filter summary; body: %.400s", body)
	}

	code, body = getJobs(t, c, f.http.URL+"/jobs")
	if code != 200 {
		t.Fatalf("jobs page status = %d", code)
	}
	if !strings.Contains(body, "no-go match: video editor") {
		t.Errorf("page missing the why for the rejected job; body: %.200s", body)
	}
	if !strings.Contains(body, ">rejected</span>") {
		t.Errorf("page missing rejected badge")
	}
}

func TestVerdictSurvivesSettingsChange(t *testing.T) {
	// Re-running the crawl with changed filter settings must OVERWRITE the
	// stored verdict (truthfulness over history).
	board := greenhouseFixture(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "robots.txt") {
			w.Write([]byte("User-agent: *\nDisallow: /embed/\n"))
			return
		}
		w.Write(board)
	}))
	t.Cleanup(origin.Close)

	f := setupJobs(t)
	c := f.http.Client()
	ctx := context.Background()
	if _, err := f.store.AddSource(ctx, "greenhouse-test", "greenhouse",
		origin.URL+"/v1/boards/propublica/jobs"); err != nil {
		t.Fatalf("seed source: %v", err)
	}

	// No filters: everything accepted.
	if _, body := postJobs(t, c, f.http.URL+"/crawl/run", ""); !strings.Contains(body, "4 accepted, 0 rejected") {
		t.Fatalf("first run flash wrong")
	}
	// Tighten and re-run: 3 Remote jobs flip to rejected, the New York one
	// stays accepted, and the verdict rows are overwritten in place.
	if err := f.store.SetSetting(ctx, "filter.no_gos", "remote"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if _, body := postJobs(t, c, f.http.URL+"/crawl/run", ""); !strings.Contains(body, "1 accepted, 3 rejected") {
		t.Fatalf("second run flash wrong after settings change")
	}
	vs, err := f.store.ListVerdicts(ctx)
	if err != nil {
		t.Fatalf("ListVerdicts: %v", err)
	}
	if len(vs) != 4 {
		t.Fatalf("verdict rows = %d, want 4", len(vs))
	}
	rejected, accepted := 0, 0
	for fp, v := range vs {
		if v.Result == store.Rejected {
			rejected++
			if v.Reasons[0] != "no-go match: remote" {
				t.Errorf("verdict %s reason wrong: %+v", fp[:8], v)
			}
			continue
		}
		accepted++
	}
	if rejected != 3 || accepted != 1 {
		t.Errorf("verdict spread = %d rejected / %d accepted, want 3/1", rejected, accepted)
	}
}

func TestCrawlRunScoresTags(t *testing.T) {
	board := greenhouseFixture(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "robots.txt") {
			w.Write([]byte("User-agent: *\nDisallow: /embed/\n"))
			return
		}
		w.Write(board)
	}))
	t.Cleanup(origin.Close)

	f := setupJobs(t)
	c := f.http.Client()
	ctx := context.Background()
	if _, err := f.store.AddSource(ctx, "greenhouse-test", "greenhouse",
		origin.URL+"/v1/boards/propublica/jobs"); err != nil {
		t.Fatalf("seed source: %v", err)
	}
	// The fixture is full of "Remote, United States": weight 4 for remote.
	// Recency is disabled so the assertion does not depend on the wall clock.
	for key, value := range map[string]string{
		"filter.tag_weights":    "remote@4=remote",
		"filter.recency_weight": "0",
		"filter.source_trust":   "greenhouse-test@7",
	} {
		if err := f.store.SetSetting(ctx, key, value); err != nil {
			t.Fatalf("SetSetting %s: %v", key, err)
		}
	}

	code, body := postJobs(t, c, f.http.URL+"/crawl/run", "")
	if code != 200 || !strings.Contains(body, "4 accepted, 0 rejected") {
		t.Fatalf("run wrong (no no-gos set, all accepted): %.200s", body)
	}
	code, body = getJobs(t, c, f.http.URL+"/jobs")
	if code != 200 {
		t.Fatalf("page status %d", code)
	}
	// Three remote jobs: tag 4 + source trust 7 = 11.
	if strings.Count(body, ">score 11<") != 3 {
		t.Errorf("expected three 'score 11' badges (3 remote jobs), body: %.400s", body)
	}
	// The one non-remote job keeps only the source-trust points.
	if strings.Count(body, ">score 7<") != 1 {
		t.Errorf("expected one 'score 7' badge (non-remote job), body: %.400s", body)
	}
	if !strings.Contains(body, "tag remote matched") {
		t.Errorf("breakdown text missing")
	}
	if !strings.Contains(body, "(weight 4)") {
		t.Errorf("weight text missing")
	}
	if !strings.Contains(body, "source trust greenhouse-test") {
		t.Errorf("source-trust breakdown text missing, body: %.3000s", body)
	}
	// No threshold was configured: nothing new is rejected by score alone.
	if strings.Contains(body, `>score 0<`) {
		t.Errorf("score badge must stay suppressed at 0")
	}
}

func TestJobsPageNeedsStore(t *testing.T) {
	// Zero deps: the jobs handlers must fail loudly, never render lies.
	srv, err := New(StatusPage{}, Deps{})
	if err != nil {
		t.Fatalf("New(): %v", err)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	for _, path := range []string{"/jobs"} {
		resp, err := hs.Client().Get(hs.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != 500 {
			t.Errorf("%s without store: status %d, want 500", path, resp.StatusCode)
		}
	}
}

// TestJobsSearchSortAndFlags exercises the Phase 4 leftover: substring search,
// score sorting and the per-user Seen flag round trip through the UI.
func TestJobsSearchSortAndFlags(t *testing.T) {
	f := setupJobs(t)
	c := f.http.Client()
	ctx := context.Background()
	id, err := f.store.AddSource(ctx, "greenhouse-acme", "greenhouse", "acme")
	if err != nil {
		t.Fatalf("seed source: %v", err)
	}
	low := store.Job{SourceID: id, Title: "Junior Designer", Company: "Beta", URL: "https://x.test/low"}
	high := store.Job{SourceID: id, Title: "Senior Rust Engineer", Company: "Alpha", URL: "https://x.test/high"}
	if _, err := f.store.UpsertJobs(ctx, []store.Job{low, high}); err != nil {
		t.Fatalf("seed jobs: %v", err)
	}
	if err := f.store.SaveVerdicts(ctx, map[string]store.Verdict{
		store.Fingerprint(low):  {Result: store.Accepted, Reasons: []string{"ok"}, Score: 0},
		store.Fingerprint(high): {Result: store.Accepted, Reasons: []string{"ok"}, Score: 9},
	}); err != nil {
		t.Fatalf("seed verdicts: %v", err)
	}

	code, body := getJobs(t, c, f.http.URL+"/jobs?q=rust")
	if code != 200 || !strings.Contains(body, "Senior Rust Engineer") || strings.Contains(body, "Junior Designer") {
		t.Fatalf("search q=rust code=%d body=%.300s", code, body)
	}
	code, body = getJobs(t, c, f.http.URL+"/jobs?sort=score")
	if code != 200 {
		t.Fatalf("sort status = %d", code)
	}
	if strings.Index(body, "Senior Rust Engineer") > strings.Index(body, "Junior Designer") {
		t.Errorf("score sort did not put the high-score job first")
	}

	fp := store.Fingerprint(high)
	code, body = postJobs(t, c, f.http.URL+"/jobs/flag", "fingerprint="+url.QueryEscape(fp)+"&state=applied")
	if code != 200 || !strings.Contains(body, "marked job applied") {
		t.Fatalf("flag code=%d body=%.200s", code, body)
	}
	flags, err := f.store.ListOwnerFlags(ctx, store.OwnerImplied)
	if err != nil || flags[fp] != store.OwnerApplied {
		t.Fatalf("flags = %v, err = %v", flags, err)
	}
	_, body = getJobs(t, c, f.http.URL+"/jobs")
	if !strings.Contains(body, "value=\"applied\" selected") {
		t.Errorf("flag not reflected in rendered page")
	}
	if code, _ := postJobs(t, c, f.http.URL+"/jobs/flag", "fingerprint="+url.QueryEscape(fp)+"&state=weird"); code != 400 {
		t.Errorf("junk flag status = %d, want 400", code)
	}
}
