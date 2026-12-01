package store

import (
	"strings"
	"unicode"
)

// Job is one parsed job offer, the domain record shared by sources, crawler
// and web (docs/glossary.md). Timestamps are RFC3339 strings so both engines
// store them identically. State: 'active' or 'disappeared'; empty means active.
type Job struct {
	SourceID   int64
	SourceName string
	Title      string
	Company    string
	Location   string
	URL        string
	// PublishedAt is the source's first_published timestamp (the recency
	// input); UpdatedAt is the source's own last-edit timestamp, kept as
	// metadata so a re-edited old job does not look new. Neither is the
	// crawler's LastSeen.
	PublishedAt string
	UpdatedAt   string
	Fingerprint string
	FirstSeen   string
	LastSeen    string
	State       string
	// OwnerState is this owner's Seen flag; empty means the stored default
	// 'new' (migration 0005). It is per-user, never part of the job itself.
	OwnerState string
}

// Source is one configured crawler input (docs/sources.md register).
type Source struct {
	ID       int64
	Name     string
	Kind     string
	Endpoint string
	Enabled  bool
}

// Result values for store.Verdict (uptime constraint: migration 0003 CHECKs
// these exact strings).
const (
	Accepted = "accepted"
	Rejected = "rejected"
)

// Seen flags are per-user rows (ADR-0004, migration 0005). OwnerImplied is the
// single implied user until Phase 8 adds accounts; the schema is already keyed
// by owner so no retrofit is needed then.
const (
	OwnerImplied = "owner"
	OwnerNew     = "new"
	OwnerSeen    = "seen"
	OwnerApplied = "applied"
	OwnerHidden  = "hidden"
)

// ValidOwnerState reports whether s is one of the four Seen flag values.
// Both the store and the web layer validate before writing (docs/glossary.md).
func ValidOwnerState(s string) bool {
	switch s {
	case OwnerNew, OwnerSeen, OwnerApplied, OwnerHidden:
		return true
	}
	return false
}

// Verdict is the stage-2 filter result stored per fingerprint
// (docs/glossary.md: Verdict, Reason). Reasons is the human-readable chain;
// it is stored newline-joined and split on read. Score is the stage-2
// weighted-tag result (informational in v1); ScoreReasons the breakdown.
type Verdict struct {
	Fingerprint string
	Result      string // accepted | rejected
	Reasons     []string
	// EvaluatedAt is the RFC3339 timestamp of the last SaveVerdicts write.
	EvaluatedAt string
	// Score is the stage-2 weighted-tag result (0 when no tag rules are
	// configured; purely informational in v1); ScoreReasons is the
	// breakdown, newline-joined next to Reasons on read.
	Score        int
	ScoreReasons []string
}

// Fingerprint builds the stable dedupe key: normalized company + title +
// location + canonical URL (docs/sources.md politeness contract). Changing
// the formula requires migrate-everything; treat it as frozen.
func Fingerprint(j Job) string {
	return strings.Join([]string{
		normalize(j.Company),
		normalize(j.Title),
		normalize(j.Location),
		CanonicalURL(j.URL),
	}, "|")
}

// normalize lowercases, collapses whitespace to single spaces, and trims.
// Punctuation stays: "C++ developer" keeps the language visible.
func normalize(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(s) {
		lr := unicode.ToLower(r)
		if unicode.IsSpace(lr) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(lr)
	}
	return b.String()
}

// CanonicalURL strips empty query pairs and a fixed set of tracking
// parameters (utm_*, gh_src, ref, refsrc) then trailing slashes, so the same
// job survives dedupe across differently tagged links. Everything else is
// kept byte-for-byte.
func CanonicalURL(u string) string {
	qi := strings.IndexByte(u, '?')
	if qi < 0 {
		return strings.TrimRight(u, "/")
	}
	base := strings.TrimRight(u[:qi], "/")
	var kept []string
	for _, p := range strings.Split(u[qi+1:], "&") {
		if p == "" || isTracking(p) {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return base
	}
	return base + "?" + strings.Join(kept, "&")
}

func isTracking(pair string) bool {
	key := pair
	if eq := strings.IndexByte(pair, '='); eq >= 0 {
		key = pair[:eq]
	}
	switch strings.ToLower(key) {
	case "utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "gh_src", "ref", "refsrc":
		return true
	}
	return false
}
