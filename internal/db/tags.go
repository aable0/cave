package db

import (
	"context"
	"database/sql"
	"strings"
)

// TagCount is a tag with the number of demos using it.
type TagCount struct {
	Name      string
	DemoCount int
}

// NormalizeTags trims, lowercases and de-duplicates tag names, dropping
// empty ones. Order of first appearance is kept.
func NormalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// ListTags returns the tags attached to at least one demo.
func (d *DB) ListTags(ctx context.Context) ([]TagCount, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT t.name, COUNT(dt.demo_id)
		FROM tags t
		JOIN demo_tags dt ON dt.tag_id = t.id
		GROUP BY t.id
		ORDER BY t.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Name, &tc.DemoCount); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// DemoTags returns one demo's tag names in alphabetical order.
func (d *DB) DemoTags(ctx context.Context, demoID string) ([]string, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT t.name
		FROM demo_tags dt
		JOIN tags t ON t.id = dt.tag_id
		WHERE dt.demo_id = ?
		ORDER BY t.name`, demoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// allDemoTags returns tag names grouped by demo ID.
func (d *DB) allDemoTags(ctx context.Context) (map[string][]string, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT dt.demo_id, t.name
		FROM demo_tags dt
		JOIN tags t ON t.id = dt.tag_id
		ORDER BY t.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var demoID, name string
		if err := rows.Scan(&demoID, &name); err != nil {
			return nil, err
		}
		out[demoID] = append(out[demoID], name)
	}
	return out, rows.Err()
}

// setDemoTags replaces a demo's tag set and drops tags no demo uses.
func setDemoTags(ctx context.Context, tx *sql.Tx, demoID string, tags []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM demo_tags WHERE demo_id = ?`, demoID); err != nil {
		return err
	}
	for _, name := range NormalizeTags(tags) {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO tags (name) VALUES (?) ON CONFLICT(name) DO NOTHING`, name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO demo_tags (demo_id, tag_id) SELECT ?, id FROM tags WHERE name = ?`,
			demoID, name); err != nil {
			return err
		}
	}
	return pruneTags(ctx, tx)
}

// pruneTags deletes tags that are no longer attached to any demo.
func pruneTags(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx,
		`DELETE FROM tags WHERE id NOT IN (SELECT tag_id FROM demo_tags)`)
	return err
}
