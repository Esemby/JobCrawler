package filter

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Esemby/JobCrawler/internal/store"
)

// Scoring is the stage-2 configuration (docs/original-brief.md 4.2):
// weighted tags, recency and source trust. Every component is optional; an
// empty Scoring yields score 0 and an empty breakdown. All numbers come from
// runtime settings (docs/config.md), never from package constants.
type Scoring struct {
	Tags          []TagRule
	RecencyDays   int
	RecencyWeight int
	SourceTrust   []SourceTrustRule
}

// SourceTrustRule adds Weight points when a job's source name matches Name
// (case-insensitive, exact). Names come from the source table via the join in
// ListJobs; no extra trust column is needed (owner preference: settings first).
type SourceTrustRule struct {
	Name   string
	Weight int
}

// ScoringFromSettings parses the stage-2 runtime settings. Missing keys read
// as zero, which disables the component; config.Effective always supplies the
// documented defaults in the running app.
func ScoringFromSettings(effective map[string]string) Scoring {
	return Scoring{
		Tags:          TagRules(effective["filter.tag_weights"]),
		RecencyDays:   atoi(effective["filter.recency_days"]),
		RecencyWeight: atoi(effective["filter.recency_weight"]),
		SourceTrust:   SourceTrustRules(effective["filter.source_trust"]),
	}
}

// atoi is the lenient parser for settings that Effective already validated;
// junk becomes zero (component off) instead of failing a crawl.
func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

// SourceTrustRules parses the filter.source_trust setting: comma-separated
// specs "name@weight". Whitespace is trimmed and names are lowercased. A
// missing or unparsable @weight means weight 1; an empty name is dropped.
func SourceTrustRules(value string) []SourceTrustRule {
	var out []SourceTrustRule
	for _, spec := range strings.Split(value, ",") {
		spec = strings.TrimSpace(spec)
		if spec == "" {
			continue
		}
		name, weight := spec, 1
		if at := strings.LastIndexByte(spec, '@'); at >= 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(spec[at+1:])); err == nil && n > 0 {
				weight = n
			}
			name = strings.TrimSpace(spec[:at])
		}
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		out = append(out, SourceTrustRule{Name: name, Weight: weight})
	}
	return out
}

// ScoreJob returns the stage-2 score and its human-readable breakdown for one
// job. Components add in a fixed order (tags, recency, source trust) so the
// stored breakdown and UI stay deterministic. now is injected: the filter
// package stays pure (no time.Now, no store, no network).
func ScoreJob(j store.Job, now time.Time, s Scoring) (int, []string) {
	score := 0
	var breakdown []string

	tagScore, tagReasons := ScoreTagRules(jobHaystack(j), s.Tags)
	score += tagScore
	breakdown = append(breakdown, tagReasons...)

	recScore, recReason := scoreRecency(j, now, s.RecencyDays, s.RecencyWeight)
	score += recScore
	if recReason != "" {
		breakdown = append(breakdown, recReason)
	}

	trustScore, trustReason := scoreSourceTrust(j.SourceName, s.SourceTrust)
	score += trustScore
	if trustReason != "" {
		breakdown = append(breakdown, trustReason)
	}
	return score, breakdown
}

// scoreRecency gives fresh jobs up to weight points, decaying linearly to
// zero at the window edge. Freshness is the job's publish time when the source
// supplies one, otherwise the last-seen timestamp. An unparsable timestamp
// scores nothing: the breakdown never invents freshness.
func scoreRecency(j store.Job, now time.Time, days, weight int) (int, string) {
	if days <= 0 || weight <= 0 {
		return 0, ""
	}
	stamp := strings.TrimSpace(j.PublishedAt)
	if stamp == "" {
		stamp = strings.TrimSpace(j.LastSeen)
	}
	if stamp == "" {
		return 0, ""
	}
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return 0, ""
	}
	age := now.Sub(t)
	if age < 0 {
		age = 0
	}
	window := time.Duration(days) * 24 * time.Hour
	if age >= window {
		return 0, ""
	}
	points := weight - int(age*time.Duration(weight)/window)
	if points < 1 {
		points = 1
	}
	return points, fmt.Sprintf("recency %d/%d (%d days old, window %d)",
		points, weight, int(age.Hours()/24), days)
}

// scoreSourceTrust adds the configured trust bonus for the job's source.
func scoreSourceTrust(source string, rules []SourceTrustRule) (int, string) {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		return 0, ""
	}
	for _, r := range rules {
		if r.Name == source {
			return r.Weight, fmt.Sprintf("source trust %s (+%d)", r.Name, r.Weight)
		}
	}
	return 0, ""
}
