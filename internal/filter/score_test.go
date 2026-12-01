package filter

import (
	"strings"
	"testing"
	"time"

	"github.com/Esemby/JobCrawler/internal/store"
)

func TestScoringFromSettings(t *testing.T) {
	got := ScoringFromSettings(map[string]string{
		"filter.tag_weights":         "rust@5=rust",
		"filter.recency_days":        "60",
		"filter.recency_weight":      "7",
		"filter.source_trust":        "ProPublica@4, boards @2",
		"filter.blacklist_companies": "ignored",
	})
	if len(got.Tags) != 1 || got.Tags[0].Name != "rust" {
		t.Errorf("tags = %+v", got.Tags)
	}
	if got.RecencyDays != 60 || got.RecencyWeight != 7 {
		t.Errorf("recency = %d/%d, want 60/7", got.RecencyDays, got.RecencyWeight)
	}
	if len(got.SourceTrust) != 2 || got.SourceTrust[0].Name != "propublica" ||
		got.SourceTrust[0].Weight != 4 || got.SourceTrust[1].Name != "boards" ||
		got.SourceTrust[1].Weight != 2 {
		t.Errorf("source trust = %+v", got.SourceTrust)
	}
}

func TestSourceTrustRules(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []SourceTrustRule
	}{
		{"empty", "", nil},
		{"weighted", "a@3,b@7", []SourceTrustRule{{"a", 3}, {"b", 7}}},
		{"missing weight falls back to 1", "a,b@2", []SourceTrustRule{{"a", 1}, {"b", 2}}},
		{"name lowercased and trimmed", " Acme @5 ", []SourceTrustRule{{"acme", 5}}},
		{"empty name dropped", "@5,ok@1", []SourceTrustRule{{"ok", 1}}},
		{"junk weight falls back to 1", "a@many", []SourceTrustRule{{"a", 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SourceTrustRules(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("rules = %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("rule %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestScoreRecency(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	stamp := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	tests := []struct {
		name   string
		job    store.Job
		days   int
		weight int
		want   int
	}{
		{"fresh earns full weight", store.Job{PublishedAt: stamp(0)}, 30, 5, 5},
		{"half window still earns over half", store.Job{PublishedAt: stamp(15 * 24 * time.Hour)}, 30, 5, 3},
		{"at window earns nothing", store.Job{PublishedAt: stamp(30 * 24 * time.Hour)}, 30, 5, 0},
		{"older than window earns nothing", store.Job{PublishedAt: stamp(90 * 24 * time.Hour)}, 30, 5, 0},
		{"inside window earns at least one", store.Job{PublishedAt: stamp(29*24*time.Hour + 23*time.Hour)}, 30, 5, 1},
		{"future timestamp treated as fresh", store.Job{PublishedAt: stamp(-time.Hour)}, 30, 5, 5},
		{"last seen is the fallback", store.Job{LastSeen: stamp(1 * 24 * time.Hour)}, 30, 5, 5},
		{"published beats last seen", store.Job{PublishedAt: stamp(90 * 24 * time.Hour), LastSeen: stamp(0)}, 30, 5, 0},
		{"unparsable timestamp scores nothing", store.Job{PublishedAt: "yesterday"}, 30, 5, 0},
		{"no timestamp scores nothing", store.Job{}, 30, 5, 0},
		{"weight zero disables", store.Job{PublishedAt: stamp(0)}, 30, 0, 0},
		{"window zero disables", store.Job{PublishedAt: stamp(0)}, 0, 5, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := scoreRecency(tt.job, now, tt.days, tt.weight)
			if got != tt.want {
				t.Errorf("scoreRecency = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestScoreSourceTrust(t *testing.T) {
	rules := SourceTrustRules("ProPublica@4,boards@2")
	tests := []struct {
		name   string
		source string
		want   int
	}{
		{"exact match", "propublica", 4},
		{"case insensitive", "PROPUBLICA", 4},
		{"second rule", "boards", 2},
		{"no match", "unknown", 0},
		{"empty source", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := scoreSourceTrust(tt.source, rules)
			if got != tt.want {
				t.Errorf("scoreSourceTrust(%q) = %d, want %d", tt.source, got, tt.want)
			}
		})
	}
}

func TestScoreJobBreakdownOrderIsDeterministic(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	j := store.Job{
		Title:       "Senior Rust Engineer",
		Company:     "Acme",
		Location:    "Remote",
		SourceName:  "propublica",
		PublishedAt: now.Add(-24 * time.Hour).Format(time.RFC3339),
	}
	scoring := Scoring{
		Tags:          TagRules("rust@5=rust"),
		RecencyDays:   30,
		RecencyWeight: 5,
		SourceTrust:   SourceTrustRules("propublica@3"),
	}
	for i := 0; i < 5; i++ {
		score, breakdown := ScoreJob(j, now, scoring)
		if score != 5+5+3 {
			t.Fatalf("round %d score = %d, want 13", i, score)
		}
		if len(breakdown) != 3 ||
			!strings.HasPrefix(breakdown[0], "tag rust matched") ||
			!strings.HasPrefix(breakdown[1], "recency 5/5") ||
			!strings.HasPrefix(breakdown[2], "source trust propublica") {
			t.Fatalf("round %d breakdown = %v, want tags, recency, trust", i, breakdown)
		}
	}
}

func TestScoreJobWithoutScoringIsZero(t *testing.T) {
	score, breakdown := ScoreJob(store.Job{Title: "Anything"}, time.Now(), Scoring{})
	if score != 0 || len(breakdown) != 0 {
		t.Errorf("empty scoring = %d %v, want 0 and no breakdown", score, breakdown)
	}
}
