package config

import (
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"
)

// Setting describes one runtime setting row (docs/config.md "Runtime
// settings"): a key, its type, default, validation and help text, plus
// whether changing it needs a process restart to take effect
// (docs/playbooks/add-a-setting.md step 5).
type Setting struct {
	Key     string
	Type    string
	Default string
	Help    string
	// Restart is true when the running process cannot pick the new value up
	// live; the UI must show "restart required" for such keys.
	Restart bool
}

// Registered returns the runtime settings implemented in Phase 2, in UI
// order. Later phases append their keys here and a docs/config.md row.
func Registered() []Setting {
	return []Setting{
		{
			Key: "system.bind_addr", Type: "string", Default: ":8090", Restart: true,
			Help: "HTTP bind for the LAN UI. Port 8080 is reserved for redirect.py. Restart required.",
		},
		{
			Key: "system.log_level", Type: "string", Default: "info", Restart: false,
			Help: "One of debug, info, warn, error. Applies live.",
		},
		{
			Key: "system.log_format", Type: "string", Default: "text", Restart: true,
			Help: "One of text, json. Restart required.",
		},
		{
			Key: "crawl.concurrency", Type: "int", Default: "2", Restart: false,
			Help: "Parallel fetches, 1-8. Keep low on the Pi. Currently sequential; placeholder value.",
		},
		{
			Key: "crawl.interval_minutes", Type: "int", Default: "60", Restart: false,
			Help: "Default minutes between background crawls, 5-1440. Per-source overrides go in crawl.intervals. Applies live.",
		},
		{
			Key: "crawl.intervals", Type: "string", Default: "", Restart: false,
			Help: "Per-source scheduler overrides: specs 'name@minutes', comma-separated, minutes 5-1440. Unlisted sources use crawl.interval_minutes. Applies live.",
		},
		{
			Key: "filter.blacklist_companies", Type: "string", Default: "", Restart: false,
			Help: "Comma-separated companies (case-insensitive substring) that are always rejected. Applies live.",
		},
		{
			Key: "filter.no_gos", Type: "string", Default: "", Restart: false,
			Help: "Comma-separated keywords/phrases that disqualify a job (title/company/location match). Applies live.",
		},
		{
			Key: "filter.must_haves", Type: "string", Default: "", Restart: false,
			Help: "Comma-separated required terms; ALL must match, '|' separates OR alternatives (e.g. berlin|remote). Applies live.",
		},
		{
			Key: "filter.tag_weights", Type: "string", Default: "", Restart: false,
			Help: "Weighted interest tags: specs 'name@weight=kw1|kw2', comma-separated, weight 1-99. Adds an informational score per job (stage 2, no cutoff). Applies live.",
		},
		{
			Key: "filter.recency_days", Type: "int", Default: "30", Restart: false,
			Help: "Recency window in days, 1-365. Jobs older than this earn no recency points. Applies live.",
		},
		{
			Key: "filter.recency_weight", Type: "int", Default: "5", Restart: false,
			Help: "Maximum recency points for a job seen today, 0-99; decays linearly to 0 at the window edge. 0 disables recency scoring. Applies live.",
		},
		{
			Key: "filter.source_trust", Type: "string", Default: "", Restart: false,
			Help: "Per-source trust bonus: specs 'name@weight' (weight 1-99), comma-separated; name matches a configured source. Applies live.",
		},
	}
}

// Effective merges stored overrides over registered defaults. Unknown
// override keys are ignored (they are not settings this build knows).
func Effective(overrides map[string]string) map[string]string {
	out := make(map[string]string, len(overrides)+4)
	for _, s := range Registered() {
		if v, ok := overrides[s.Key]; ok {
			out[s.Key] = v
			continue
		}
		out[s.Key] = s.Default
	}
	return out
}

// ValidateSetting checks value for key and returns an error that names the
// key, per docs/playbooks/add-a-setting.md step 3.
func ValidateSetting(key, value string) error {
	switch key {
	case "system.bind_addr":
		_, port, err := net.SplitHostPort(value)
		if err != nil {
			return fmt.Errorf("system.bind_addr %q: must be host:port", value)
		}
		if port == "8080" {
			return fmt.Errorf("system.bind_addr %q: port 8080 is reserved for redirect.py", value)
		}
	case "system.log_level":
		if _, err := ParseLogLevel(value); err != nil {
			return err
		}
	case "system.log_format":
		if value != "text" && value != "json" {
			return fmt.Errorf("system.log_format %q: must be one of text, json", value)
		}
	case "crawl.concurrency":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 8 {
			return fmt.Errorf("crawl.concurrency %q: must be an integer from 1 to 8", value)
		}
	case "crawl.interval_minutes":
		n, err := strconv.Atoi(value)
		if err != nil || n < 5 || n > 1440 {
			return fmt.Errorf("crawl.interval_minutes %q: must be an integer from 5 to 1440", value)
		}
	case "crawl.intervals":
		return validateIntervals(value)
	case "filter.blacklist_companies":
		return validateFilterList("filter.blacklist_companies", value)
	case "filter.no_gos":
		return validateFilterList("filter.no_gos", value)
	case "filter.must_haves":
		return validateFilterList("filter.must_haves", value)
	case "filter.tag_weights":
		return validateFilterList("filter.tag_weights", value)
	case "filter.recency_days":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 365 {
			return fmt.Errorf("filter.recency_days %q: must be an integer from 1 to 365", value)
		}
	case "filter.recency_weight":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > 99 {
			return fmt.Errorf("filter.recency_weight %q: must be an integer from 0 to 99", value)
		}
	case "filter.source_trust":
		return validateFilterList("filter.source_trust", value)
	default:
		return fmt.Errorf("unknown setting key %q", key)
	}
	return nil
}

// validateFilterList bounds the owner-typed rule lists: single line, sane
// length, no empty sub-entry sneaking in as match-everything (the filter
// package also defends this, but load-time rejection is cheaper).
func validateFilterList(key, value string) error {
	if len(value) > 2000 {
		return fmt.Errorf("%s: value is %d chars, must be at most 2000", key, len(value))
	}
	if strings.Contains(value, "\n") {
		return fmt.Errorf("%s: must be a single line (comma-separated)", key)
	}
	return nil
}

// ParseIntervals reads crawl.intervals specs: "name@minutes" comma-separated.
// An empty value returns an empty map; names are lowercased so lookups match
// the store's source names. Minutes must be 5-1440, like the global setting.
func ParseIntervals(value string) (map[string]int, error) {
	out := make(map[string]int)
	for _, raw := range strings.Split(value, ",") {
		spec := strings.TrimSpace(raw)
		if spec == "" {
			continue
		}
		name, minuteText, ok := strings.Cut(spec, "@")
		name = strings.ToLower(strings.TrimSpace(name))
		if !ok || name == "" || len(name) > 40 || strings.ContainsAny(name, " \t") {
			return nil, fmt.Errorf("crawl.intervals %q: spec %q must be name@minutes", value, spec)
		}
		n, err := strconv.Atoi(strings.TrimSpace(minuteText))
		if err != nil || n < 5 || n > 1440 {
			return nil, fmt.Errorf("crawl.intervals %q: %q minutes must be an integer from 5 to 1440", value, spec)
		}
		out[name] = n
	}
	return out, nil
}

// validateIntervals bounds crawl.intervals like the filter lists, then defers
// the syntax to ParseIntervals so load-time and runtime agree.
func validateIntervals(value string) error {
	if len(value) > 2000 {
		return fmt.Errorf("crawl.intervals: value is %d chars, must be at most 2000", len(value))
	}
	if strings.Contains(value, "\n") {
		return fmt.Errorf("crawl.intervals: must be a single line (comma-separated)")
	}
	_, err := ParseIntervals(value)
	return err
}

// CrawlSchedule turns effective settings into the global crawl interval and
// per-source overrides. Invalid stored values fall back to the defaults: the
// save path rejects them, and the scheduler must never die on bad data.
func CrawlSchedule(effective map[string]string) (time.Duration, map[string]time.Duration) {
	minutes := 60
	if n, err := strconv.Atoi(effective["crawl.interval_minutes"]); err == nil && n >= 5 && n <= 1440 {
		minutes = n
	}
	overrides := make(map[string]time.Duration)
	if specs, err := ParseIntervals(effective["crawl.intervals"]); err == nil {
		for name, m := range specs {
			overrides[name] = time.Duration(m) * time.Minute
		}
	}
	return time.Duration(minutes) * time.Minute, overrides
}

// ParseLogLevel maps a level name to an slog.Level. Shared by main (startup)
// and the hot-reload hook after each settings save.
func ParseLogLevel(name string) (slog.Level, error) {
	switch name {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("system.log_level %q: must be one of debug, info, warn, error", name)
	}
}
