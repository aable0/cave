package db

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Demo is a musical idea; its audio lives in versions.
type Demo struct {
	ID             string
	Title          string
	BPM            *int64
	MusicalKey     *string
	Lyrics         string
	Notes          string
	CoverFilename  *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	AudioUpdatedAt time.Time
}

// DemoListItem is a demo with the extras the library list needs.
type DemoListItem struct {
	Demo
	Tags         []string
	VersionCount int
	Latest       *Version // nil only if the demo somehow has no versions
}

// ListParams filters and orders ListDemos.
type ListParams struct {
	Tags  []string // demo must carry every tag (AND)
	Query string   // substring match on title and general notes
	Sort  string   // "audio_updated_at" (default) or "created_at"
	Asc   bool
}

// DemoPatch describes a partial update; nil / unset fields are left alone.
type DemoPatch struct {
	Title         *string
	SetBPM        bool
	BPM           *int64 // nil clears when SetBPM
	SetMusicalKey bool
	MusicalKey    *string // nil clears when SetMusicalKey
	Lyrics        *string
	Notes         *string
	Tags          *[]string
}

// sortColumns is the whitelist for ORDER BY; user input never reaches SQL text.
var sortColumns = map[string]string{
	"audio_updated_at": "d.audio_updated_at",
	"created_at":       "d.created_at",
}

// ValidSort reports whether name is an accepted sort key.
func ValidSort(name string) bool {
	_, ok := sortColumns[name]
	return ok
}

const demoColumns = `d.id, d.title, d.bpm, d.musical_key, d.lyrics, d.notes, d.cover_filename,
	d.created_at, d.updated_at, d.audio_updated_at`

func demoDest(d *Demo) []any {
	return []any{&d.ID, &d.Title, &d.BPM, &d.MusicalKey, &d.Lyrics, &d.Notes, &d.CoverFilename,
		scanTime(&d.CreatedAt), scanTime(&d.UpdatedAt), scanTime(&d.AudioUpdatedAt)}
}

// CreateDemo inserts a demo, its first version and its tags atomically.
func (d *DB) CreateDemo(ctx context.Context, demo Demo, v1 Version, tags []string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO demos (id, title, bpm, musical_key, lyrics, notes, cover_filename,
			                   created_at, updated_at, audio_updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			demo.ID, demo.Title, demo.BPM, demo.MusicalKey, demo.Lyrics, demo.Notes, demo.CoverFilename,
			formatTime(demo.CreatedAt), formatTime(demo.UpdatedAt), formatTime(demo.AudioUpdatedAt))
		if err != nil {
			return err
		}
		v1.DemoID = demo.ID
		v1.VersionNumber = 1
		if err := insertVersion(ctx, tx, v1); err != nil {
			return err
		}
		return setDemoTags(ctx, tx, demo.ID, tags)
	})
}

// GetDemo returns one demo by ID.
func (d *DB) GetDemo(ctx context.Context, id string) (Demo, error) {
	var demo Demo
	err := d.sql.QueryRowContext(ctx,
		`SELECT `+demoColumns+` FROM demos d WHERE d.id = ?`, id).Scan(demoDest(&demo)...)
	return demo, notFound(err)
}

// escapeLike escapes LIKE wildcards so user text matches literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListDemos returns demos with their latest version, version count and tags.
func (d *DB) ListDemos(ctx context.Context, p ListParams) ([]DemoListItem, error) {
	var (
		where []string
		args  []any
	)
	if q := strings.TrimSpace(p.Query); q != "" {
		pattern := "%" + escapeLike(q) + "%"
		where = append(where, `(d.title LIKE ? ESCAPE '\' OR d.notes LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	}
	if tags := NormalizeTags(p.Tags); len(tags) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(tags)), ",")
		where = append(where, `d.id IN (
			SELECT dt.demo_id
			FROM demo_tags dt
			JOIN tags t ON t.id = dt.tag_id
			WHERE t.name IN (`+placeholders+`)
			GROUP BY dt.demo_id
			HAVING COUNT(DISTINCT t.id) = ?)`)
		for _, t := range tags {
			args = append(args, t)
		}
		args = append(args, len(tags))
	}

	column, ok := sortColumns[p.Sort]
	if !ok {
		column = sortColumns["audio_updated_at"]
	}
	direction := "DESC"
	if p.Asc {
		direction = "ASC"
	}

	query := `
		SELECT ` + demoColumns + `,
		       (SELECT COUNT(*) FROM versions vc WHERE vc.demo_id = d.id),
		       v.id, v.version_number, v.label, v.filename, v.original_name,
		       v.mime_type, v.size_bytes, v.duration_sec, v.created_at
		FROM demos d
		LEFT JOIN versions v
		       ON v.demo_id = d.id
		      AND v.version_number = (SELECT MAX(version_number) FROM versions WHERE demo_id = d.id)`
	if len(where) > 0 {
		query += "\n\t\tWHERE " + strings.Join(where, " AND ")
	}
	// column and direction come from the fixed values above, not from input.
	query += "\n\t\tORDER BY " + column + " " + direction + ", d.id " + direction

	rows, err := d.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []DemoListItem{}
	for rows.Next() {
		var (
			item      DemoListItem
			vID       *string
			vNumber   *int
			vLabel    *string
			vFilename *string
			vOriginal *string
			vMime     *string
			vSize     *int64
			vDuration *float64
			vCreated  time.Time
		)
		dest := append(demoDest(&item.Demo), &item.VersionCount,
			&vID, &vNumber, &vLabel, &vFilename, &vOriginal, &vMime, &vSize, &vDuration, scanTime(&vCreated))
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if vID != nil {
			item.Latest = &Version{
				ID: *vID, DemoID: item.ID, VersionNumber: *vNumber, Label: *vLabel,
				Filename: *vFilename, OriginalName: *vOriginal, MimeType: *vMime,
				SizeBytes: *vSize, DurationSec: vDuration, CreatedAt: vCreated,
			}
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tagsByDemo, err := d.allDemoTags(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Tags = tagsByDemo[out[i].ID]
		if out[i].Tags == nil {
			out[i].Tags = []string{}
		}
	}
	return out, nil
}

// UpdateDemo applies a partial metadata update and bumps updated_at.
func (d *DB) UpdateDemo(ctx context.Context, id string, p DemoPatch, now time.Time) error {
	sets := []string{"updated_at = ?"}
	args := []any{formatTime(now)}
	if p.Title != nil {
		sets = append(sets, "title = ?")
		args = append(args, *p.Title)
	}
	if p.SetBPM {
		sets = append(sets, "bpm = ?")
		args = append(args, p.BPM)
	}
	if p.SetMusicalKey {
		sets = append(sets, "musical_key = ?")
		args = append(args, p.MusicalKey)
	}
	if p.Lyrics != nil {
		sets = append(sets, "lyrics = ?")
		args = append(args, *p.Lyrics)
	}
	if p.Notes != nil {
		sets = append(sets, "notes = ?")
		args = append(args, *p.Notes)
	}
	args = append(args, id)

	return d.inTx(ctx, func(tx *sql.Tx) error {
		// sets holds only the fixed fragments above.
		res, err := tx.ExecContext(ctx,
			`UPDATE demos SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if p.Tags != nil {
			return setDemoTags(ctx, tx, id, *p.Tags)
		}
		return nil
	})
}

// SetCover stores a new cover filename (nil clears it) and returns the
// previous one so the caller can remove the old file.
func (d *DB) SetCover(ctx context.Context, id string, filename *string, now time.Time) (*string, error) {
	var old *string
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx,
			`SELECT cover_filename FROM demos WHERE id = ?`, id).Scan(&old); err != nil {
			return notFound(err)
		}
		_, err := tx.ExecContext(ctx,
			`UPDATE demos SET cover_filename = ?, updated_at = ? WHERE id = ?`,
			filename, formatTime(now), id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return old, nil
}

// DeleteDemo removes a demo; versions, notes and tag links go by cascade.
// The cover filename is returned so the caller can remove files on disk.
func (d *DB) DeleteDemo(ctx context.Context, id string) (*string, error) {
	var cover *string
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx,
			`SELECT cover_filename FROM demos WHERE id = ?`, id).Scan(&cover); err != nil {
			return notFound(err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM demos WHERE id = ?`, id); err != nil {
			return err
		}
		return pruneTags(ctx, tx)
	})
	if err != nil {
		return nil, err
	}
	return cover, nil
}
