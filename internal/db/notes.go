package db

import (
	"context"
	"time"
)

// Note is a timestamped comment bound to one version.
type Note struct {
	ID           string
	VersionID    string
	TimestampSec float64
	Body         string
	CreatedAt    time.Time
}

const noteSelect = `SELECT id, version_id, timestamp_sec, body, created_at FROM version_notes`

func scanNote(row scanner) (Note, error) {
	var n Note
	err := row.Scan(&n.ID, &n.VersionID, &n.TimestampSec, &n.Body, scanTime(&n.CreatedAt))
	return n, err
}

// GetNote returns one note by ID.
func (d *DB) GetNote(ctx context.Context, id string) (Note, error) {
	n, err := scanNote(d.sql.QueryRowContext(ctx, noteSelect+` WHERE id = ?`, id))
	return n, notFound(err)
}

// ListNotes returns a version's notes ordered by timestamp.
func (d *DB) ListNotes(ctx context.Context, versionID string) ([]Note, error) {
	rows, err := d.sql.QueryContext(ctx,
		noteSelect+` WHERE version_id = ? ORDER BY timestamp_sec ASC, created_at ASC, id ASC`, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Note{}
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CreateNote inserts a note. The caller has already checked the version exists.
func (d *DB) CreateNote(ctx context.Context, n Note) (Note, error) {
	_, err := d.sql.ExecContext(ctx, `
		INSERT INTO version_notes (id, version_id, timestamp_sec, body, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		n.ID, n.VersionID, n.TimestampSec, n.Body, formatTime(n.CreatedAt))
	if err != nil {
		return Note{}, err
	}
	return d.GetNote(ctx, n.ID)
}

// UpdateNote changes the body and/or timestamp; nil leaves a field as is.
func (d *DB) UpdateNote(ctx context.Context, id string, body *string, timestampSec *float64) (Note, error) {
	res, err := d.sql.ExecContext(ctx, `
		UPDATE version_notes
		SET body = COALESCE(?, body), timestamp_sec = COALESCE(?, timestamp_sec)
		WHERE id = ?`, body, timestampSec, id)
	if err != nil {
		return Note{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Note{}, ErrNotFound
	}
	return d.GetNote(ctx, id)
}

// DeleteNote removes a note.
func (d *DB) DeleteNote(ctx context.Context, id string) error {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM version_notes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
