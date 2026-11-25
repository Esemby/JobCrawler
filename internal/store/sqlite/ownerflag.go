package sqlite

import (
	"context"
	"fmt"

	"github.com/Esemby/JobCrawler/internal/store"
)

// SetOwnerFlag upserts one owner's Seen flag by fingerprint (migration 0005).
// ADR-0004 keeps flags per user even while the UI has one implied owner.
func (s *Store) SetOwnerFlag(ctx context.Context, owner, fingerprint, state string) error {
	if owner == "" {
		return fmt.Errorf("set owner flag %s: empty owner", fingerprint)
	}
	if !store.ValidOwnerState(state) {
		return fmt.Errorf("set owner flag %s: state %q must be new, seen, applied or hidden", fingerprint, state)
	}
	// Two plain statements instead of engine-specific upsert SQL (ADR-0002).
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM job_owner_flags WHERE owner = ? AND fingerprint = ?`,
		owner, fingerprint).Scan(&n); err != nil {
		return fmt.Errorf("lookup owner flag %s: %w", fingerprint, err)
	}
	stmt := `UPDATE job_owner_flags SET state = ? WHERE owner = ? AND fingerprint = ?`
	if n == 0 {
		stmt = `INSERT INTO job_owner_flags (state, owner, fingerprint) VALUES (?, ?, ?)`
	}
	if _, err := s.db.ExecContext(ctx, stmt, state, owner, fingerprint); err != nil {
		return fmt.Errorf("set owner flag %s: %w", fingerprint, err)
	}
	return nil
}

// ListOwnerFlags returns one owner's flags keyed by fingerprint.
func (s *Store) ListOwnerFlags(ctx context.Context, owner string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT fingerprint, state FROM job_owner_flags WHERE owner = ?`, owner)
	if err != nil {
		return nil, fmt.Errorf("list owner flags: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var fp, state string
		if err := rows.Scan(&fp, &state); err != nil {
			return nil, fmt.Errorf("scan owner flag: %w", err)
		}
		out[fp] = state
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owner flags: %w", err)
	}
	return out, nil
}
