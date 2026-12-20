package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

var ctx = context.Background()

func openTest(t *testing.T) *DB {
	t.Helper()
	d, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func seedDemo(t *testing.T, d *DB, title string, at time.Time, tags ...string) (Demo, Version) {
	t.Helper()
	demo := Demo{ID: NewID(), Title: title, CreatedAt: at, UpdatedAt: at, AudioUpdatedAt: at}
	v := Version{ID: NewID(), Filename: "f.mp3", OriginalName: "f.mp3", MimeType: "audio/mpeg", SizeBytes: 3, CreatedAt: at}
	if err := d.CreateDemo(ctx, demo, v, tags); err != nil {
		t.Fatal(err)
	}
	return demo, v
}

func TestTimestampRoundTrip(t *testing.T) {
	d := openTest(t)
	at := time.Date(2026, 3, 4, 5, 6, 7, 891_000_000, time.FixedZone("TRT", 3*3600))
	demo, v := seedDemo(t, d, "round trip", at)

	got, err := d.GetDemo(ctx, demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	for name, ts := range map[string]time.Time{
		"created_at": got.CreatedAt, "updated_at": got.UpdatedAt, "audio_updated_at": got.AudioUpdatedAt,
	} {
		if !ts.Equal(at) {
			t.Errorf("%s = %v, want %v", name, ts, at)
		}
		if ts.Location() != time.UTC {
			t.Errorf("%s not in UTC: %v", name, ts)
		}
	}

	// Stored text is fixed-width UTC so it sorts lexically.
	var raw string
	if err := d.SQL().QueryRow(`SELECT CAST(created_at AS TEXT) FROM demos WHERE id = ?`, demo.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != "2026-03-04T02:06:07.891Z" {
		t.Errorf("stored text = %q", raw)
	}

	gv, err := d.GetVersion(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !gv.CreatedAt.Equal(at) || gv.VersionNumber != 1 {
		t.Errorf("version = %+v", gv)
	}
	list, err := d.ListDemos(ctx, ListParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Latest == nil || !list[0].Latest.CreatedAt.Equal(at) {
		t.Errorf("list latest version timestamp wrong: %+v", list)
	}
}

func TestPragmasOnEveryConnection(t *testing.T) {
	d := openTest(t)
	// Hold several connections at once so the pool must open new ones.
	var conns []*sql.Conn
	for i := 0; i < 3; i++ {
		c, err := d.SQL().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	for i, c := range conns {
		var fk, busy, tempStore int
		var mode string
		if err := c.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if err := c.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busy); err != nil {
			t.Fatal(err)
		}
		if err := c.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if err := c.QueryRowContext(ctx, "PRAGMA temp_store").Scan(&tempStore); err != nil {
			t.Fatal(err)
		}
		// temp_store: 2 is MEMORY.
		if fk != 1 || busy != 5000 || mode != "wal" || tempStore != 2 {
			t.Errorf("conn %d: foreign_keys=%d busy_timeout=%d journal_mode=%s temp_store=%d", i, fk, busy, mode, tempStore)
		}
		c.Close()
	}
}

func TestMigrationsCreateSchemaAndAreIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for i := 0; i < 2; i++ { // second Open must be a no-op
		d, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		var version int
		if err := d.SQL().QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			t.Fatal(err)
		}
		if version != 1 {
			t.Errorf("user_version = %d", version)
		}
		want := []string{
			"demo_tags", "demos", "tags", "version_notes", "versions",
			"idx_demos_audio_updated_at", "idx_demos_created_at",
			"idx_version_notes_version_id", "idx_versions_demo_id",
		}
		for _, name := range want {
			var n int
			if err := d.SQL().QueryRow(
				`SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, name).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Errorf("schema object %q missing", name)
			}
		}
		d.Close()
	}
}

func TestCascadeDelete(t *testing.T) {
	d := openTest(t)
	demo, v := seedDemo(t, d, "cascade", time.Now(), "house")
	if _, err := d.CreateNote(ctx, Note{ID: NewID(), VersionID: v.ID, TimestampSec: 1, Body: "x", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.DeleteDemo(ctx, demo.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"demos", "versions", "version_notes", "demo_tags", "tags"} {
		var n int
		if err := d.SQL().QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s still has %d rows", table, n)
		}
	}
	if _, err := d.GetDemo(ctx, demo.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetDemo after delete: %v", err)
	}
}

func TestVersionNumberingAndLastVersionGuard(t *testing.T) {
	d := openTest(t)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	demo, v1 := seedDemo(t, d, "versions", t0)

	if _, err := d.DeleteVersion(ctx, v1.ID, t0); !errors.Is(err, ErrLastVersion) {
		t.Fatalf("deleting the only version: %v", err)
	}

	t1 := t0.Add(time.Hour)
	v2, err := d.AddVersion(ctx, Version{ID: NewID(), DemoID: demo.ID, Filename: "b.wav", OriginalName: "b.wav", MimeType: "audio/wav", SizeBytes: 1, CreatedAt: t1})
	if err != nil {
		t.Fatal(err)
	}
	if v2.VersionNumber != 2 {
		t.Errorf("version number = %d", v2.VersionNumber)
	}
	got, _ := d.GetDemo(ctx, demo.ID)
	if !got.AudioUpdatedAt.Equal(t1) || !got.UpdatedAt.Equal(t1) || !got.CreatedAt.Equal(t0) {
		t.Errorf("after v2: %+v", got)
	}

	// Deleting the newest version moves audio_updated_at back to v1's upload.
	t2 := t1.Add(time.Hour)
	if _, err := d.DeleteVersion(ctx, v2.ID, t2); err != nil {
		t.Fatal(err)
	}
	got, _ = d.GetDemo(ctx, demo.ID)
	if !got.AudioUpdatedAt.Equal(t0) || !got.UpdatedAt.Equal(t2) {
		t.Errorf("after deleting v2: audio_updated_at=%v updated_at=%v", got.AudioUpdatedAt, got.UpdatedAt)
	}

	if _, err := d.AddVersion(ctx, Version{ID: NewID(), DemoID: "missing", Filename: "x", OriginalName: "x", MimeType: "audio/wav", CreatedAt: t2}); !errors.Is(err, ErrNotFound) {
		t.Errorf("AddVersion on missing demo: %v", err)
	}
}

func TestListSearchEscapesWildcards(t *testing.T) {
	d := openTest(t)
	now := time.Now()
	seedDemo(t, d, "100% wet", now)
	seedDemo(t, d, "snake_case", now.Add(time.Second))
	seedDemo(t, d, "plain", now.Add(2*time.Second))

	for query, want := range map[string]int{"%": 1, "_": 1, "PLAIN": 1, "": 3, "zzz": 0} {
		items, err := d.ListDemos(ctx, ListParams{Query: query})
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != want {
			t.Errorf("q=%q matched %d demos, want %d", query, len(items), want)
		}
	}
}

func TestNewIDIsUUIDv4(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := NewID()
		if len(id) != 36 || id[14] != '4' || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
			t.Fatalf("not a UUIDv4: %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = true
	}
}
