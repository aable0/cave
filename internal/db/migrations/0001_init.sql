CREATE TABLE demos (
    id               TEXT PRIMARY KEY,          -- UUIDv4
    title            TEXT NOT NULL,
    bpm              INTEGER,                   -- nullable
    musical_key      TEXT,                      -- nullable (e.g., "F# minor")
    lyrics           TEXT NOT NULL DEFAULT '',
    notes            TEXT NOT NULL DEFAULT '',  -- general demo notes
    cover_filename   TEXT,                      -- nullable, stored under /data/covers/
    created_at       DATETIME NOT NULL,
    updated_at       DATETIME NOT NULL,         -- any metadata or audio change
    audio_updated_at DATETIME NOT NULL          -- updated only when a version is uploaded/deleted
);

CREATE TABLE versions (
    id             TEXT PRIMARY KEY,            -- UUIDv4
    demo_id        TEXT NOT NULL REFERENCES demos(id) ON DELETE CASCADE,
    version_number INTEGER NOT NULL,            -- 1, 2, 3... monotonically increasing per demo
    label          TEXT NOT NULL DEFAULT '',    -- optional version note/changelog
    filename       TEXT NOT NULL,               -- stored file name on disk
    original_name  TEXT NOT NULL,               -- original uploaded filename (for downloads)
    mime_type      TEXT NOT NULL,               -- audio/mpeg or audio/wav
    size_bytes     INTEGER NOT NULL,
    duration_sec   REAL,                        -- nullable float, supplied by client on upload
    peaks_json     TEXT,                        -- nullable JSON array of ~250 floats (0.0-1.0)
    created_at     DATETIME NOT NULL,
    UNIQUE(demo_id, version_number)
);

CREATE TABLE version_notes (
    id            TEXT PRIMARY KEY,             -- UUIDv4
    version_id    TEXT NOT NULL REFERENCES versions(id) ON DELETE CASCADE,
    timestamp_sec REAL NOT NULL,
    body          TEXT NOT NULL,
    created_at    DATETIME NOT NULL
);

CREATE TABLE tags (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE
);

CREATE TABLE demo_tags (
    demo_id TEXT NOT NULL REFERENCES demos(id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (demo_id, tag_id)
);

CREATE INDEX idx_demos_created_at ON demos(created_at DESC);
CREATE INDEX idx_demos_audio_updated_at ON demos(audio_updated_at DESC);
CREATE INDEX idx_versions_demo_id ON versions(demo_id, version_number DESC);
CREATE INDEX idx_version_notes_version_id ON version_notes(version_id, timestamp_sec ASC);
