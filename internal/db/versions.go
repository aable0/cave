package db

import (
	"context"
	"database/sql"
	"time"
)

// Version is one audio upload belonging to a demo.
type Version struct {
	ID            string
	DemoID        string
	VersionNumber int
	Label         string
	Filename      string
	OriginalName  string
	MimeType      string
	SizeBytes     int64
	DurationSec   *float64
	PeaksJSON     *string
	CreatedAt     time.Time
	NoteCount     int
}

const versionSelect = `
	SELECT v.id, v.demo_id, v.version_number, v.label, v.filename, v.original_name,
	       v.mime_type, v.size_bytes, v.duration_sec, v.peaks_json, v.created_at,
	       (SELECT COUNT(*) FROM version_notes n WHERE n.version_id = v.id)
	FROM versions v`

func scanVersion(row scanner) (Version, error) {
	var v Version
	err := row.Scan(&v.ID, &v.DemoID, &v.VersionNumber, &v.Label, &v.Filename, &v.OriginalName,
		&v.MimeType, &v.SizeBytes, &v.DurationSec, &v.PeaksJSON, scanTime(&v.CreatedAt), &v.NoteCount)
	return v, err
}

func insertVersion(ctx context.Context, tx *sql.Tx, v Version) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO versions (id, demo_id, version_number, label, filename, original_name,
		                      mime_type, size_bytes, duration_sec, peaks_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, v.DemoID, v.VersionNumber, v.Label, v.Filename, v.OriginalName,
		v.MimeType, v.SizeBytes, v.DurationSec, v.PeaksJSON, formatTime(v.CreatedAt))
	return err
}

// GetVersion returns one version by ID.
func (d *DB) GetVersion(ctx context.Context, id string) (Version, error) {
	v, err := scanVersion(d.sql.QueryRowContext(ctx, versionSelect+` WHERE v.id = ?`, id))
	return v, notFound(err)
}

// ListVersions returns a demo's versions, newest first, with note counts.
func (d *DB) ListVersions(ctx context.Context, demoID string) ([]Version, error) {
	rows, err := d.sql.QueryContext(ctx,
		versionSelect+` WHERE v.demo_id = ? ORDER BY v.version_number DESC`, demoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// AddVersion stores v as the demo's next version. The version number is
// assigned here, and demos.audio_updated_at / updated_at move to
// v.CreatedAt in the same transaction.
func (d *DB) AddVersion(ctx context.Context, v Version) (Version, error) {
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM demos WHERE id = ?`, v.DemoID).Scan(&exists); err != nil {
			return notFound(err)
		}
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(version_number), 0) + 1 FROM versions WHERE demo_id = ?`,
			v.DemoID).Scan(&v.VersionNumber); err != nil {
			return err
		}
		if err := insertVersion(ctx, tx, v); err != nil {
			return err
		}
		ts := formatTime(v.CreatedAt)
		_, err := tx.ExecContext(ctx,
			`UPDATE demos SET audio_updated_at = ?, updated_at = ? WHERE id = ?`, ts, ts, v.DemoID)
		return err
	})
	if err != nil {
		return Version{}, err
	}
	return d.GetVersion(ctx, v.ID)
}

// UpdateVersionLabel changes a version's label and touches the demo's updated_at.
func (d *DB) UpdateVersionLabel(ctx context.Context, id, label string, now time.Time) (Version, error) {
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE versions SET label = ? WHERE id = ?`, label, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE demos SET updated_at = ? WHERE id = (SELECT demo_id FROM versions WHERE id = ?)`,
			formatTime(now), id)
		return err
	})
	if err != nil {
		return Version{}, err
	}
	return d.GetVersion(ctx, id)
}

// DeleteVersion removes a version (and, by cascade, its notes) unless it is
// the demo's last one. audio_updated_at falls back to the newest remaining
// version's upload time. The deleted row is returned so the caller can
// remove its file.
func (d *DB) DeleteVersion(ctx context.Context, id string, now time.Time) (Version, error) {
	var v Version
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		v, err = scanVersion(tx.QueryRowContext(ctx, versionSelect+` WHERE v.id = ?`, id))
		if err != nil {
			return notFound(err)
		}
		var count int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM versions WHERE demo_id = ?`, v.DemoID).Scan(&count); err != nil {
			return err
		}
		if count <= 1 {
			return ErrLastVersion
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM versions WHERE id = ?`, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE demos
			SET audio_updated_at = (SELECT MAX(created_at) FROM versions WHERE demo_id = ?),
			    updated_at = ?
			WHERE id = ?`, v.DemoID, formatTime(now), v.DemoID)
		return err
	})
	if err != nil {
		return Version{}, err
	}
	return v, nil
}
