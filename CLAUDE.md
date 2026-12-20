# CLAUDE.md

Single-user, self-hosted library and player for music demos (bounces from a DAW such as Ableton Live). Runs as one Docker container on any Linux server (`linux/amd64` or `linux/arm64`, including low-power single-board computers) behind an HTTPS reverse proxy, and is used from desktop browsers and iOS Safari (PWA).

Read `SPEC.md` for the complete data model, API contract, and UI requirements, and, when it exists, the local `docs/decisions.md` (untracked, never published) for architectural rationale before making structural changes.

## Tech Stack & Hard Constraints

- **Backend:** Go 1.26+ (the floor set by `modernc.org/sqlite`) using standard library `net/http` routing (no heavy frameworks).
- **Database:** SQLite via pure-Go `modernc.org/sqlite`. **`CGO_ENABLED=0` is mandatory** so cross-compilation to `linux/amd64` and `linux/arm64` requires zero C toolchains.
- **Frontend:** React + Vite + TypeScript + Tailwind CSS. Built into static assets (`frontend/dist`) and embedded into the Go binary via `//go:embed`.
- **Audio Engine:** Must use a standard HTML `<audio>` element for playback (never Web Audio API playback) to preserve iOS background/lock-screen compatibility. Render waveform scrubbing with a lightweight `<canvas>` overlay fed by precomputed peaks.
- **No Transcoding:** Store and serve uploaded MP3/WAV files as-is up to 100MB. Always serve audio via `http.ServeContent` so HTTP `Range` requests work reliably on iOS Safari.
- **Target Runtime:** Any Linux host with Docker, `linux/amd64` or `linux/arm64`, down to low-power single-board computers: one container with one persistent volume mounted at `/data`. No image build step may run under emulation: build stages stay on the build machine's architecture and Go cross-compiles.

## Repository Structure

```text
.
├── CLAUDE.md
├── README.md                # for visitors: what it is, start here, run it yourself
├── LICENSE                  # MIT
├── SPEC.md
├── Makefile
├── .env.example             # documented environment variables (server and compose-only)
├── Dockerfile               # multi-stage, build stages on $BUILDPLATFORM, FROM scratch runtime
├── .dockerignore
├── docker-compose.yml       # `docker compose up -d --build`; port published on CAVE_BIND_IP only
├── local.mk                 # untracked, optional: DEPLOY_HOST / DEPLOY_DIR for `make deploy`
├── assets/
│   └── screenshot.png       # README screenshot (made-up demos, no real data)
├── docs/                    # untracked, local only: decisions.md (decision log), private deploy notes
├── cmd/
│   └── server/
│       ├── main.go          # entrypoint; wires the API and the embedded frontend
│       └── healthcheck.go   # `cave healthcheck`: the container's health probe
├── internal/
│   ├── auth/                # password check, signed HttpOnly session cookies
│   ├── config/              # env var parsing and defaults
│   ├── db/                  # sqlite connection, pragmas, embedded SQL migrations, all SQL queries
│   ├── handlers/            # route table, thin HTTP handlers grouped by domain, SPA file server (spa.go)
│   └── storage/             # atomic file writes/deletes under DATA_DIR, file type checks
└── frontend/
    ├── embed.go             # Go package `frontend`: //go:embed all:dist, exposes Dist()
    ├── dist/                # Vite build output; only .gitkeep is tracked
    ├── index.html
    ├── vite.config.ts       # /api dev proxy to localhost:8080
    ├── public/              # copied into dist as-is: favicon, manifest.webmanifest, icons/ (committed PNGs), .gitkeep
    ├── scripts/             # make-icons.sh: regenerates public/icons with rsvg-convert (run by hand)
    └── src/
        ├── api/             # typed fetch client (client.ts) and API shapes (types.ts)
        ├── components/      # persistent AudioPlayer, Modal, UploadModal, NewVersionModal, Waveform, VersionList, NotesPanel, LibraryFilters, DemoEditor, TagInput, TextSection, CoverArt, icons
        ├── context/         # AuthContext (session state), PlayerContext (the single <audio> element)
        ├── lib/             # useLibrary (demo list + filters), mediaSession.ts, waveform.ts (peak extraction), useAudioUpload, useVersionNotes, audioFile/coverFile checks, format/timestamp helpers
        └── pages/           # Login, Library, DemoDetail
```

## Build & Development Commands

Maintain a `Makefile` with these standard targets:

- `make dev-backend` — run Go server locally against `./tmp/data` (`PORT=8080`, `COOKIE_SECURE=false`, password `dev` unless `APP_PASSWORD` is set).
- `make dev-frontend` — run the Vite dev server (`http://localhost:5173`) with `/api` proxied to `localhost:8080`; run `make dev-backend` alongside it.
- `make build-frontend` — typecheck and build the frontend into `frontend/dist`. The next `go build` / `go run` (including `make dev-backend`) embeds it.
- `make test` — run `go test ./...` and the frontend typecheck (`npm run typecheck`). The Go tests do not need a frontend build.
- `make build-check` — build the frontend, then verify `CGO_ENABLED=0 GOOS=linux go build ./cmd/server` compiles for `amd64` and `arm64` (no binary is written).
- `make image` — build the `cave:latest` Docker image with `docker buildx` for this machine, or for `PLATFORM` (e.g. `PLATFORM=linux/arm64`). No build stage runs under QEMU.
- `make deploy` — ask the Docker daemon on `DEPLOY_HOST` for its architecture, `make image` for it, pipe the image over SSH, and run `docker compose up -d` in `DEPLOY_DIR` (default `cave`, relative to the SSH user's home). Set `DEPLOY_HOST` (and `DEPLOY_DIR` if it differs) on the command line or in an untracked `local.mk`. It changes a real machine: run it only when the user asks; use `make -n deploy` to read the commands.

The frontend targets install `frontend/node_modules` with `npm ci` when `package.json` or `package-lock.json` changed. `frontend/package-lock.json` is committed.

## Coding Conventions

- **Keep handlers thin:** Validate input, call db/storage helpers, return JSON. Use a consistent JSON error format: `{"error": "human readable message"}`. SQL belongs in `internal/db`, never in handlers.
- **Tests:** Handler tests go through the real router (`Server.Handler`) with `httptest`, a real SQLite file in `t.TempDir()`, and the injected clock (`Server.Now`); assert on files on disk for anything that stores or deletes media.
- **SQL hygiene:** Write explicit SQL queries (no ORM). Always use parameterized queries, enable `PRAGMA foreign_keys = ON` and `PRAGMA journal_mode = WAL` (set in the DSN so every pooled connection gets them), add schema changes as a new `internal/db/migrations/NNNN_name.sql` file, and update `demos.audio_updated_at` inside the same transaction whenever a new audio version is uploaded.
- **Safe file handling:** Never trust uploaded filenames on disk. Store audio and cover files using UUIDs/IDs under `/data`, validate MIME/extension allowlists (`.mp3`, `.wav` for audio; `.jpg`, `.jpeg`, `.png`, `.webp` for covers), and clean up files on DB failure or record deletion.
- **Frontend simplicity:** Keep dependencies minimal (runtime: `react`, `react-dom`, `react-router-dom`; icons are inline SVG). Use React Context for the persistent bottom audio player so playback never interrupts while navigating between Library and Demo Detail views.
- **Frontend API access:** Every request goes through `frontend/src/api/client.ts` (`api.*`, `streamUrl`, `downloadUrl`); components never call `fetch` themselves. Failures are thrown as `ApiError` (status + the server's `{"error"}` message). A 401 resets the app to the login screen through the handler `AuthContext` registers. When the API contract changes, update `types.ts` and `client.ts` together with `SPEC.md`.
- **Frontend playback:** `PlayerProvider` owns the only `<audio>` element. Start playback with `playTrack()` / `toggle()` synchronously inside a click or tap handler (iOS blocks `play()` anywhere else). Read `usePlayer()` for the track and status, and `usePlayerProgress()` only in components that show the position: it re-renders several times a second. Inside an event handler, read the position with `usePlayer().getCurrentTime()` instead.
- **Frontend uploads:** Every audio upload goes through `useAudioUpload().run(file, send)`: it runs `analyzeAudio` (`lib/waveform.ts`), then calls `send` with the analysis or `null`. Analysis must never block or fail an upload. `AudioContext` is used for decoding only (never resumed, closed in `finally`); it must never play audio.
- **Frontend versions and notes:** Identify a version by its `id`, never by `version_number` (numbers are reused after the newest version is deleted). On Demo Detail the *viewed* version (component state) and the version *in the player* (`usePlayer().track`) are separate; selecting a version must not change playback. Notes are loaded per viewed version through `useVersionNotes`. To play from a point, call `playTrack(trackFor(demo, version), { seconds })` (or `{ fraction }` when the duration is unknown): it loads the version if needed, seeks, and plays.
- **Waveform:** `Waveform` only draws and reports: it takes `peaks`, `duration`, `position` and `markers`, and calls `onSeek(fraction)` once per click or finished drag and `onMarkerSelect(marker)`. It never touches the `<audio>` element. `peaks === null` renders the flat-bar fallback.
- **Frontend layout and style:** Colors and the font are Tailwind theme tokens in `frontend/src/index.css`; lamp yellow is reserved for the playing state and the primary action. Controls are at least 44px tall and text inputs at least 16px (iOS zooms smaller ones). Page content reserves room for the docked player with the `--player-height` CSS variable that `AudioPlayer` publishes. Use the in-app `Modal` (native `<dialog>`), never `window.confirm` / `alert`.
- **Frontend serving:** `handlers.SPA` serves the embedded build: real files as themselves, any other extension-less path as `index.html`. It is mounted on `/` only; `/api/` is never routed to it. Handler tests use `testing/fstest.MapFS`, not the real build.
- **Frontend library and editing:** The demo list, search text, selected tags and order live in `useLibrary` above the routes; filtering is done by the server (`q`, `tag`, `sort`), never in the client. Edit forms send only the fields that changed. After any edit that changes what the player shows (demo title, cover, version label), call `usePlayer().updateTrack()`; it never touches the `<audio>` source.
- **Media Session:** Only `PlayerProvider` talks to `lib/mediaSession.ts`. Lock-screen handlers must call the provider's own `play` / `pause` / `seek`, so there is one playback path.
- **Safe areas and PWA:** Use the `--safe-top/right/bottom/left` variables (or the `page-x` utility for horizontal page padding), not `env(safe-area-inset-*)` directly. There is no service worker and none should be added without a recorded decision. Icons are committed; rerun `frontend/scripts/make-icons.sh` only when the artwork changes.
- **Container image:** The runtime stage is `FROM scratch` with `COPY` only: no `RUN`, no shell, no `/tmp`. Anything the server needs at run time must be in the binary. Build stages stay on `$BUILDPLATFORM`. `PORT` and `DATA_DIR` are fixed by the image and `docker-compose.yml`.

## Git Workflow

This is a solo project. Commit directly to the default branch (`master`). Do not create feature branches or pull requests unless explicitly asked. Commit only when asked.

The repository is public. Keep machine-specific details out of tracked files and commit messages: hostnames, IP addresses, users, deploy paths, ports already taken on a host, and the shape of the private network. They belong in `local.mk` and the server's `.env`. Docs and examples use placeholders (`user@host`, `127.0.0.1`, `cave.example.com`) and the repository defaults. Write public docs for any self-hoster on any server, never around one particular setup.

## Recommended Implementation Phases

All four phases are built; together they are v1. They are kept here as the map of what belongs to what:

1. **Phase 1 — Backend Core:** Config, SQLite + migrations, single-user cookie auth, demo/version CRUD, multipart upload (100MB limit), `http.ServeContent` streaming & download endpoints, unit tests.
2. **Phase 2 — Frontend Shell & Player:** Vite + React + Tailwind setup, login flow, library list, quick upload modal (title + audio), persistent docked `<audio>` player, Go `//go:embed` integration.
3. **Phase 3 — Versioning, Waveforms & Notes:** Upload new versions with optional labels, version switcher, client-side waveform peak extraction on upload, interactive `<canvas>` waveform scrubber, version-bound timestamped notes with clickable markers.
4. **Phase 4 — Metadata, Organization, PWA & Deploy:** Optional metadata editor (BPM, key, lyrics, general notes, cover art), tags & filtering, sorting (created vs. last audio update), PWA manifest + Media Session API, multi-stage Dockerfile and `docker-compose.yml`.

## Documentation Maintenance Rule (Mandatory)

Before finishing any task that changes the database schema, API routes, environment variables, build commands, or architecture, you MUST:

1. Update `SPEC.md` so it reflects the exact current state of the code.
2. Append a brief entry to the local `docs/decisions.md` (untracked) whenever a non-obvious technical trade-off or dependency is introduced or changed.
3. Update `CLAUDE.md` if folder structure, conventions, or commands change.
