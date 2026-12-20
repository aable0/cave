# SPEC.md — Cave

Single-user, self-hosted web application (PWA) for organizing, listening to, versioning, and annotating music demos (bounces from a DAW such as Ableton Live).

## 1. Core Concepts

- **Demo:** A musical idea or track. Creating a demo requires only a **title** and an **initial audio file** (which becomes `v1`). All other fields (BPM, musical key, cover art, lyrics, general notes, tags) are optional and editable anytime.
- **Version:** An audio upload belonging to a demo (`v1`, `v2`, `v3`, ...). All previous versions remain playable and downloadable. Each version supports an optional short **label** (e.g., `"louder snare, cut intro"`).
- **Timestamped Note:** A short text note tied to a **specific version** and a **timestamp in seconds** so mix feedback never drifts when a newer bounce changes the arrangement.
- **Tag:** Lightweight labels (e.g., `house`, `sketch`, `needs-mix`) attached to demos for filtering.

## 2. Environment Variables

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `PORT` | No | `8080` | HTTP listen port inside container |
| `DATA_DIR` | No | `/data` | Persistent root directory for SQLite DB and media files |
| `APP_PASSWORD` | Yes | — | Single-user login password (or bcrypt hash if prefixed with `$2`) |
| `SESSION_SECRET` | Yes | — | Random 32+ byte secret used to sign/verify session cookies |
| `MAX_UPLOAD_MB` | No | `100` | Maximum allowed audio upload size in megabytes |
| `COOKIE_SECURE` | No | `true` | Set `Secure` flag on session cookie (set `false` only for local HTTP dev) |

The server validates all variables at startup and exits with status 1, listing every problem, if `APP_PASSWORD` or `SESSION_SECRET` is missing, `SESSION_SECRET` is shorter than 32 bytes, or `PORT` / `MAX_UPLOAD_MB` / `COOKIE_SECURE` cannot be parsed. `.env.example` documents the variables.

`cave healthcheck` (the same binary with one argument) is the container's health probe: it reads only `PORT`, requests `/api/health` on `127.0.0.1`, and exits `0` for a `200` and `1` otherwise.

Under Docker, `docker-compose.yml` passes the `.env` next to it to the container and fixes `PORT=8080` and `DATA_DIR=/data` itself, whatever `.env` says. It also reads these from the same `.env`; the server ignores them:

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `CAVE_BIND_IP` | Yes | — | The one host address the port is published on: `127.0.0.1` when the reverse proxy is on the same machine, otherwise a private address it can reach |
| `CAVE_HOST_PORT` | No | `8080` | Host port on that address (the container still listens on `8080`) |
| `CAVE_UID` / `CAVE_GID` | No | `1000` / `1000` | User and group the container runs as; must own `./data` on the host |

In a compose `.env`, a bcrypt `APP_PASSWORD` must be wrapped in single quotes, or Compose expands its `$` signs.

## 3. On-Disk Storage Layout

Everything persistent lives under `DATA_DIR` so backups and Docker mounts require only one volume:

```text
/data/
├── demovault.db
├── audio/
│   └── {demo_id}/
│       └── {version_id}.{ext}    # .mp3 or .wav
├── covers/
│   └── {demo_id}.{ext}           # .jpg, .png, or .webp
└── tmp/                          # in-flight uploads; emptied at startup
```

- Names on disk are built only from server-generated UUIDs. The uploaded filename is kept as metadata in `versions.original_name` and is never used as a path.
- Uploads are streamed to `tmp/` and moved into place with an atomic rename (same filesystem). On create, files are moved first and removed again if the database write fails; on delete, the database row is removed first and the files after.
- A `.jpeg` cover is stored as `.jpg`. Replacing a cover with a different extension removes the old file.

## 4. SQLite Database Schema

SQLite connection pragmas on startup:
- `PRAGMA journal_mode = WAL;`
- `PRAGMA foreign_keys = ON;`
- `PRAGMA busy_timeout = 5000;`
- `PRAGMA temp_store = MEMORY;` (the container image has no `/tmp`)

```sql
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
```

Implementation notes:

- The pragmas are set through the connection string, so every pooled connection gets them. Write transactions start with `BEGIN IMMEDIATE`.
- Migrations are embedded SQL files (`internal/db/migrations/NNNN_name.sql`) applied in order at startup. The applied version is stored in `PRAGMA user_version`; there is no migrations table.
- `DATETIME` columns hold fixed-width UTC text with millisecond precision (`2026-12-06T10:15:30.000Z`), so they sort lexically.
- `version_number` is `MAX(version_number) + 1` for the demo. Deleting the newest version frees its number for the next upload.
- `audio_updated_at` is set to the upload time when a version is added. When a version is deleted it becomes the newest remaining version's `created_at` (deleting an older version leaves it unchanged).
- `updated_at` also changes on a version label edit and on cover upload/removal. Timestamped notes do not change it.
- Tags are stored trimmed and lowercased. A tag row is deleted once no demo uses it.

## 5. Authentication

- Single-user password login via `POST /api/auth/login`.
- On success, server sets an `HttpOnly`, `SameSite=Lax`, signed session cookie (`demovault_session`, 30-day expiry).
- All `/api/*` endpoints except `/api/auth/login` and `/api/health` require a valid session cookie and return `401 Unauthorized` otherwise.
- Because the app is served same-origin behind an HTTPS reverse proxy, native HTML `<audio src="/api/versions/{id}/stream">` requests automatically include the session cookie.
- `APP_PASSWORD` is compared in constant time. A value starting with `$2` is treated as a bcrypt hash.
- The cookie value is `v1.<expiry unix seconds>.<base64url HMAC-SHA256 of "v1.<expiry>">`, signed with `SESSION_SECRET`. Sessions are stateless: logout clears the browser's cookie, and changing `SESSION_SECRET` invalidates every session.
- The cookie's `Secure` flag follows `COOKIE_SECURE`.

## 6. REST API Contract

### Conventions

- Every error is JSON: `{"error": "human readable message"}`.
- Status codes: `400` invalid input, `401` no valid session, `404` unknown record or route, `409` deleting a demo's last version, `413` body or file too large, `415` file type not allowed, `500` server failure (details are logged, not returned).
- An unknown path or method under `/api/` returns `401` without a session and a JSON `404` with one. There is no `405`. The one exception is a non-canonical path (an empty segment such as `/api/versions//notes`, or `.` / `..`): Go's router answers those with its own `307` redirect to the cleaned path before any handler runs.
- JSON request bodies are limited to 1MB and reject unknown fields.
- Timestamps are RFC 3339 UTC strings. Empty lists are `[]`, unset optional values are `null`.
- `DELETE` endpoints return `204` with no body.
- Every path outside `/api/` is answered by the embedded frontend (section 8, "Serving the frontend"), never by the API.

### Health & Auth
- `GET /api/health` — returns `200 {"status":"ok"}` (unauthenticated, for container healthchecks).
- `POST /api/auth/login` — body `{"password": "..."}`, sets session cookie.
- `POST /api/auth/logout` — clears session cookie.
- `GET /api/auth/me` — returns `200 {"authenticated": true}` or `401`.
- Login returns `200 {"authenticated": true}`, or `401 {"error": "invalid password"}`. Logout requires a session and returns `200 {"authenticated": false}`.

### Demos
- `GET /api/demos` — list demos with latest version summary and tags.
  - Query params:
    - `tag`: comma-separated tag names (AND filter)
    - `sort`: `audio_updated_at` (default) or `created_at`
    - `order`: `desc` (default) or `asc`
    - `q`: optional case-insensitive search against title and general notes
- `POST /api/demos` — `multipart/form-data` creating a demo + its `v1` audio file.
  - Required fields: `title`, `audio` (file, `.mp3` or `.wav`, max `MAX_UPLOAD_MB`).
  - Optional fields: `version_label`, `bpm`, `musical_key`, `lyrics`, `notes`, `tags` (comma-separated or JSON array), `duration_sec`, `peaks_json`, `cover` (image file).
- `GET /api/demos/{id}` — full demo detail including tags and ordered `versions` list (with note counts).
- `PATCH /api/demos/{id}` — update JSON metadata (`title`, `bpm`, `musical_key`, `lyrics`, `notes`, `tags`).
- `DELETE /api/demos/{id}` — deletes demo, DB cascade records, and all audio/cover files on disk.
- `PUT /api/demos/{id}/cover` — `multipart/form-data` (`cover` image, max 10MB). Replaces existing cover.
- `DELETE /api/demos/{id}/cover` — removes cover art.
- `GET /api/demos/{id}/cover` — serves cover image with `Cache-Control` headers.

Behavior details:

- `GET /api/demos` returns an array of demo summaries. `sort` or `order` values outside the list above return `400`. `tag` may also be repeated (`?tag=a&tag=b`); matching is case-insensitive. `q` is a literal substring match (`%` and `_` are not wildcards) and is case-insensitive for ASCII letters only.
- `POST /api/demos` returns `201` with the demo detail. `PATCH /api/demos/{id}` and `PUT /api/demos/{id}/cover` return `200` with the demo detail.
- `PATCH /api/demos/{id}`: only fields present in the body change. `bpm` and `musical_key` accept `null` to clear. `tags` is an array of strings and replaces the whole set.
- Field limits: `title` 1–200 characters, `bpm` whole number 1–999, `musical_key` up to 32 characters, `lyrics` and `notes` up to 100,000 characters, at most 30 tags of up to 50 characters each.
- `peaks_json` must be a JSON array of at most 4096 numbers between 0 and 1; `duration_sec` must be a non-negative number. Invalid values return `400`.
- Cover serving: a request carrying the `?v=` stamp from `cover_url` gets `Cache-Control: private, max-age=31536000, immutable`; without it, `private, no-cache`.

Demo summary (list item):

```json
{
  "id": "057154c3-2c0f-4dd0-8309-b37ab569774f",
  "title": "Night Drive",
  "bpm": 124,
  "musical_key": "F# minor",
  "tags": ["house", "sketch"],
  "cover_url": "/api/demos/057154c3-2c0f-4dd0-8309-b37ab569774f/cover?v=1796507539640",
  "created_at": "2026-12-05T21:52:18.298Z",
  "updated_at": "2026-12-05T21:52:19.640Z",
  "audio_updated_at": "2026-12-05T21:52:19.567Z",
  "version_count": 2,
  "latest_version": {
    "id": "e06b1757-adb7-4a82-8e3e-5e19b99f6384",
    "demo_id": "057154c3-2c0f-4dd0-8309-b37ab569774f",
    "version_number": 2,
    "label": "louder snare",
    "original_name": "v2.wav",
    "mime_type": "audio/wav",
    "size_bytes": 16044,
    "duration_sec": null,
    "created_at": "2026-12-05T21:52:19.567Z"
  }
}
```

Demo detail is the summary plus:

```json
{
  "lyrics": "",
  "notes": "",
  "versions": [
    {
      "...": "all latest_version fields",
      "peaks": [0.1, 0.8, 1],
      "note_count": 3
    }
  ]
}
```

`versions` is ordered newest first. `peaks` is the stored `peaks_json` as an array, or `null`. `cover_url` is `null` when the demo has no cover.

### Upload rules

- Uploads are `multipart/form-data`, streamed to disk. Parts may arrive in any order.
- Size: the audio file may be at most `MAX_UPLOAD_MB`; a cover at most 10MB; each text field at most 256KB. The whole request body is capped with `http.MaxBytesReader` at the sum of the allowed files plus 1MB. Exceeding any limit returns `413`.
- Type: a file must pass three checks or the request returns `415`:
  1. Extension is allowed (`.mp3`, `.wav`; `.jpg`, `.jpeg`, `.png`, `.webp`).
  2. The part's declared `Content-Type` matches the extension, or is absent or `application/octet-stream`.
  3. The leading bytes match the extension (MP3: ID3 tag or MPEG frame sync; WAV: `RIFF`…`WAVE`; images: JPEG/PNG/WebP signatures).
- The stored `mime_type` is always `audio/mpeg` or `audio/wav`, regardless of what the client declared.
- A rejected or failed upload leaves no file behind.

### Versions & Audio
- `POST /api/demos/{id}/versions` — `multipart/form-data` adding the next version (`v2`, `v3`, ...).
  - Required: `audio`.
  - Optional: `label`, `duration_sec`, `peaks_json`.
  - Updates `demos.audio_updated_at` and `demos.updated_at`.
- `PATCH /api/versions/{id}` — update version `label`.
- `DELETE /api/versions/{id}` — deletes a version and its audio file (disallow deleting the last remaining version, or require deleting the demo instead).
- `GET /api/versions/{id}/stream` — serves audio via `http.ServeContent` with proper `Content-Type` and `Accept-Ranges: bytes` support.
- `GET /api/versions/{id}/download` — serves audio with `Content-Disposition: attachment; filename="<sanitized_demo_title>_v<num>.<ext>"`.

Behavior details:

- `POST /api/demos/{id}/versions` returns `201` with the version object (the `versions[]` shape above). `PATCH /api/versions/{id}` takes `{"label": "..."}` (up to 500 characters) and returns the version object.
- Deleting a demo's last remaining version returns `409`; delete the demo instead.
- `/stream` and `/download` both support `Range` and conditional requests and send `Cache-Control: private, max-age=31536000, immutable` (a version's bytes never change).
- Download filename: the title is reduced to ASCII letters, digits, `-` and `_` (whitespace becomes `_`); an empty result becomes `demo`. When the title has non-ASCII letters, a `filename*=UTF-8''...` parameter carries the full name as well.

### Timestamped Notes
- `GET /api/versions/{id}/notes` — list notes for a version ordered by `timestamp_sec ASC`.
- `POST /api/versions/{id}/notes` — body `{"timestamp_sec": 42.5, "body": "duck pad on chorus"}`.
- `PATCH /api/notes/{id}` — update `body` or `timestamp_sec`.
- `DELETE /api/notes/{id}` — delete a timestamped note.

Note object: `{"id", "version_id", "timestamp_sec", "body", "created_at"}`. `POST` requires both fields and returns `201`; `PATCH` needs at least one. `timestamp_sec` must be zero or greater; `body` is trimmed, non-empty, up to 2000 characters.

### Tags
- `GET /api/tags` — list all tags currently in use (with demo counts) for filter chips and autocomplete.

Response: `[{"name": "house", "demo_count": 2}]`, ordered by name.

## 7. Audio Playback & Waveform Behavior

- **Peak Extraction on Upload:** In the browser before sending the multipart upload (Quick Upload and New Version alike), the selected file is decoded with `AudioContext.decodeAudioData`; the context is only used for decoding, is never resumed, and is closed in a `finally` block. `duration_sec` is the decoded buffer's duration. Peaks are 250 values: the file is cut into 250 equal slices, each slice's RMS over all channels is taken, and every value is divided by the loudest slice and rounded to 3 decimals, so the loudest slice is `1.0` (a silent file gives 250 zeros). Both are sent alongside the file as `duration_sec` and `peaks_json`. If decoding fails or throws for any reason, the upload proceeds with both fields omitted, the server stores `NULL` for them, and the UI falls back to a plain progress bar. The dialog shows `Analyzing audio…`, then the upload progress.
- **Waveform Scrubber:** Rendered on a `devicePixelRatio`-aware `<canvas>` (re-measured with `ResizeObserver`), with played bars in lamp yellow and unplayed bars in grey. Click, drag and touch use Pointer Events: the playhead follows the pointer during a drag and the `<audio>` element is sought once, on release; a cancelled gesture (the browser took it for a vertical scroll) seeks nothing. A mouse shows a hover line with the time under it. The arrow keys seek by 5 seconds and `Home` returns to the start. A version without peaks shows a flat bar with the same behavior.
  - **Seeking a version that is in the player** moves the position and keeps the play/pause state.
  - **Seeking a version that is not in the player** loads it, seeks to that point and starts playback. When the duration is not known yet (no `duration_sec`), the clicked fraction is held and applied once the `<audio>` element reports its metadata.
  - **Note markers:** One pin per `version_notes` row of the viewed version, in a lane above the waveform (so pressing a pin never starts a scrub), with a hairline over the waveform. Hover or keyboard focus shows the note's time and text; clicking plays that version from the note's timestamp. Pins need a duration, so a version without `duration_sec` shows them once it has been loaded into the player.
- **iOS Compatibility:**
  - Playback runs strictly through a single persistent HTML `<audio>` element.
  - Set `navigator.audioSession.type = "playback"` when supported.
  - Populate `navigator.mediaSession.metadata` (title, version label, cover artwork) and action handlers (`play`, `pause`, `seekbackward`, `seekforward`, `seekto`).
- **Media Session, as built:** While a track is loaded, the metadata is title = demo title, artist = `v2` or `v2 – <label>`, album = `Cave`, artwork = the demo's cover (`cover_url`, fetched same-origin with the session cookie) or the app icons when it has none. The five handlers call the same play, pause and seek as the on-screen controls; skip buttons move by the offset the system sends, or 10 seconds. `playbackState` follows the `<audio>` element. `setPositionState` is sent on metadata load, play, pause, seek and rate change, and never before the duration is known. Editing a demo's title or cover, or the playing version's label, updates the metadata without reloading the audio. Stopping playback, deleting the playing version or demo, and logging out clear the metadata and set the state to `none`.

## 8. Frontend Views & PWA

- **Login View:** Minimal centered password prompt.
- **Library View:**
  - Search input, sort switcher (`Last Audio Update` / `Created Date`), tag filter chips, and prominent `+ Upload Demo` button.
  - List/grid of demos showing cover thumbnail (or clean fallback), title, latest version badge (`v3`), tags, BPM/key if set, quick play button, and relative timestamp.
- **Demo Detail View:**
  - Header with cover art, title, BPM/key badges, tag pills, and edit toggle.
  - Version selector (switch between `v1`, `v2`, etc., see version label, upload new version, download current version).
  - Interactive waveform scrubber with timestamped note pins and an "Add note at current time" input (auto-fills current playback timestamp).
  - Timestamped notes list for the selected version (clicking a note's timestamp jumps playback straight there).
  - Tabs or clean sections for General Notes and Lyrics.
- **Docked Player Bar:** Always visible at the bottom when a track is loaded, showing active demo + version, play/pause, scrubbing progress, and time readout. Survives navigation between views.
- **PWA Support:** `manifest.webmanifest`, app icons, `apple-mobile-web-app-capable`, `apple-mobile-web-app-status-bar-style`, and responsive touch targets for iPhone use.

### Implementation status

The list above is the brief. This is v1 as built:

- **Session:** On load the app calls `GET /api/auth/me`; `401` shows the login view in place, at whatever URL was opened, so a deep link survives logging in. A `401` from any later API call returns to the login view and stops playback. A wrong password shows an inline error.
- **Routes:** `/` (Library) and `/demos/{id}` (Demo Detail). Any other path redirects to `/`.
- **Library:** Lists `GET /api/demos` in the default order (latest audio update first) with cover or generated fallback tile, title, latest version badge, BPM/key/tags, relative time of the last audio update, a play/pause button per demo that mirrors the player, `Upload demo`, and `Log out`.
  - **Search:** A text field sent as `q` after a 250ms pause in typing (at once on Enter or clear).
  - **Order:** `Last audio update` (default) or `Created date`, both newest first (`sort` is sent; `order` is not, so the server's default `desc` applies). Rows show the date the list is ordered by. The choice is remembered in `localStorage` (`cave.library.sort`).
  - **Tags:** One chip per tag from `GET /api/tags` with its demo count; selected chips are sent as `tag` (a demo must carry all of them). On a phone the chips are one horizontally scrolling row. A selected tag that no longer exists is dropped when the tag list reloads.
  - Search text, tags and order are held above the routes, so they survive opening a demo and coming back; search text and tags are forgotten on reload. The filter bar is hidden while the library is empty.
  - No results under a filter shows `No demos match` with `Clear filters`, distinct from the empty-library state. A finished upload clears search text and tags so the new demo is visible.
- **Quick upload:** A dialog taking a title and one `.mp3`/`.wav` file, sent as multipart `POST /api/demos` with `duration_sec` and `peaks_json` from the analysis step (section 7), a progress bar and cancel. The title is suggested from the file name. The client refuses other extensions and files over 100MB before sending (a fixed client-side copy of the `MAX_UPLOAD_MB` default; the server's limit is the one enforced) and shows the server's `400`/`413`/`415` message otherwise.
- **Demo Detail:** Header (cover, title, BPM/key/tags, time of the last bounce, `Edit details`), then:
  - **Edit details:** Replaces the header with a form for cover, title, BPM, key and tags. Saving sends one `PATCH /api/demos/{id}` holding only the changed fields (an empty BPM or key is sent as `null`), then `PUT` or `DELETE /api/demos/{id}/cover` if the cover changed. Each step that succeeds is shown at once; if the cover step fails, the form stays open with the error and saving again retries only that step. The cover picker accepts `.jpg`, `.jpeg`, `.png`, `.webp` up to 10MB and refuses anything else (HEIC, for one) before sending. Tags are typed and added with Enter or a comma, lowercased, and existing tags are offered as one-tap suggestions; at most 30 tags of 50 characters. A saved title or cover also updates the docked player when that demo is loaded.
  - **Versions:** Every version, newest first, with badge, label, duration, size, relative upload time and note count. Selecting a row changes the *viewed* version; it does not touch playback. The viewed row is marked `Viewing`; the version in the player is marked `Playing` or `Paused` in lamp yellow, and each row has its own play/pause button. The page opens on the version that is in the player when it belongs to this demo, otherwise on the latest. The viewed version is component state, not part of the URL.
  - **New version:** A dialog taking one `.mp3`/`.wav` file (same client checks as Quick Upload) and an optional label (up to 500 characters). It runs the analysis step, sends `POST /api/demos/{id}/versions`, and the new version becomes the viewed one.
  - **Viewed version:** Inline label edit (`PATCH /api/versions/{id}`; an empty label clears it), play/pause, download (`/api/versions/{id}/download`), the waveform scrubber, and file facts. `Delete version` (`DELETE /api/versions/{id}`, with an in-app confirmation) is hidden while the demo has only one version; a `409` from the server is shown in the dialog. Deleting the version that is in the player stops playback and closes the player bar.
  - **Notes on the viewed version:** `GET /api/versions/{id}/notes` is fetched whenever the viewed version changes; notes of one version are never shown under another. Each note has a timestamp pill that plays the version from that point (loading it into the player first when needed), inline edit of time and text (`PATCH /api/notes/{id}`), and delete with an inline confirmation (`DELETE /api/notes/{id}`). The add form (`POST /api/versions/{id}/notes`) has a time field accepting `83`, `1:23`, `1:23.5` or `1:02:03`. While the viewed version is in the player, a button stamps the current playback time, and the time also fills in by itself when typing starts with the field empty; captured times are whole seconds. The form refuses an empty or unreadable time, a time past the known duration, and an empty note.
  - **General notes** and **Lyrics:** Two sections, always present. Each shows its text with line breaks kept, and is edited in place in a textarea (`PATCH /api/demos/{id}` with `notes` or `lyrics`; trailing blank lines are trimmed). An empty one shows `Add general notes` / `Add lyrics`; saving an empty text clears it.
  - Delete demo with an in-app confirmation.
- **Docked player:** One `<audio>` element streams `/api/versions/{id}/stream`. The bar shows title (linking to the demo), version badge, play/pause, a seek slider that seeks once on release, elapsed/total time, and a download link. `navigator.audioSession.type = "playback"` is set when supported, and the Media Session is kept up to date (section 7).
- **PWA:** `manifest.webmanifest` (`display: standalone`, start URL `/`, theme and background `#14171c`) with committed icons under `/icons/`: 192px and 512px, a padded 512px maskable icon, and an opaque 180px `apple-touch-icon`. `index.html` sets `apple-mobile-web-app-capable`, `mobile-web-app-capable`, `apple-mobile-web-app-status-bar-style=black-translucent` and `viewport-fit=cover`. The layout keeps clear of the notch, rounded corners and home indicator on all four sides through `--safe-top/right/bottom/left` (from `env(safe-area-inset-*)`), which the page column, the player bar, dialogs and the login screen use. There is **no service worker**: nothing is cached for offline use, and the app needs the server to load and to play.

### Serving the frontend

The Vite build (`frontend/dist`) is embedded in the server binary and served for every path outside `/api/`:

| Request | Response |
| --- | --- |
| `/`, `/index.html` | `index.html`, `Cache-Control: no-cache`, with an `ETag` (conditional requests get `304`) |
| A file in the build under `/assets/` (content-hashed by Vite) | The file, `Cache-Control: public, max-age=31536000, immutable` |
| Any other file in the build (e.g. `/favicon.svg`) | The file, `Cache-Control: no-cache` |
| A path with no file extension that is not a file (e.g. `/demos/{id}`) | `index.html` (client-side route), same headers as `/` |
| A missing path under `/assets/`, or with a file extension, or a dotfile | `404` plain text |
| Any method other than `GET` / `HEAD` | `405` with `Allow: GET, HEAD` |

- `/api/*` never falls through to the frontend: unknown API paths keep the JSON `401` / `404` described in section 6.
- These responses need no session; the shell holds no data, and everything it loads comes from the authenticated API.
- A binary compiled before the frontend was built (only the tracked `frontend/dist/.gitkeep` is embedded) answers page routes with `503` and a plain-text hint to run `make build-frontend`, logs a warning at startup, and serves the API normally.
- Responses are not compressed by the server; enable compression in the reverse proxy (section 9).

## 9. Deployment Notes

The README's "Run it yourself" section has the steps. The contract:

- **Image (`Dockerfile`, `make image`):** Three stages. The frontend build (`node:24-alpine`) and the Go build (`golang:1.26-alpine`, `CGO_ENABLED=0`, `GOOS`/`GOARCH` from the target platform) both run on the build machine's own architecture, so an image for another platform needs no emulation. The final stage is `FROM scratch` and only copies: the static binary at `/cave` and an empty `/data`. It runs as `1000:1000`, exposes `8080`, sets `PORT=8080` and `DATA_DIR=/data`, and its health check is `/cave healthcheck`. The image has no shell, CA bundle, timezone data or `/tmp`; the server needs none of them. `make image` builds for this machine or for `PLATFORM`, without provenance or SBOM attestations, so the result is a single plain image.
- **Docker Compose (`docker-compose.yml`):** Runs `cave:latest`, built from the repository (`build: .`) or loaded by `make deploy`, with `pull_policy: never`, `restart: unless-stopped`, `./data:/data`, secrets from `.env` (section 2), the container user from `CAVE_UID`/`CAVE_GID`, and the port published as `CAVE_BIND_IP:CAVE_HOST_PORT → 8080`. `CAVE_BIND_IP` is required, so the app is published on one chosen address and never on every interface.
- **Deploy (`make deploy`):** Over SSH to `DEPLOY_HOST`: stops if `DEPLOY_DIR/.env` is missing, reads the server's architecture from its Docker daemon, builds the image for it locally, creates `DEPLOY_DIR/data`, copies `docker-compose.yml` with `rsync`, pipes `docker save | gzip` into `docker load`, runs `docker compose up -d` and removes the `cave:latest` image it replaced (no other images are touched). No registry is involved. `DEPLOY_HOST` and `DEPLOY_DIR` (default `cave`, relative to the SSH user's home) come from the command line or an untracked `local.mk`.
- **Reverse proxy:** Any HTTPS reverse proxy that forwards to `CAVE_BIND_IP:CAVE_HOST_PORT`. It must allow request bodies above `MAX_UPLOAD_MB` (e.g. Caddy `request_body { max_size 110MB }`) and should compress responses (e.g. Caddy `encode zstd gzip`), because the Go server sends JS and CSS uncompressed. The site must be HTTPS because the session cookie is `Secure`.
- **Exposure:** The server has no login rate limiting. It is meant to be reachable only from trusted networks: bind it to a private address and let the proxy admit only trusted clients (a LAN or VPN range).
