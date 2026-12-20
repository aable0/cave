# Cave

A private place for your music demos. Every bounce is kept, and notes stay pinned to the second they're about.

I make a lot of demos in Ableton, and each one gets bounced again and again. The files ended up scattered across folders and chats, and a note like "hats too bright at 0:34" never stayed with the bounce it was about. So I made this.

- **Every bounce stays.** Upload a demo once, then add each new bounce as `v2`, `v3` and so on, with a short label like "louder snare, cut intro". Old versions stay playable and downloadable.
- **Notes stay put.** A note belongs to one version and one moment in it, so it doesn't drift when the next bounce changes the arrangement.

It's a web app you host yourself, for one person: one password, one Go binary with the interface built in, and one SQLite file. It runs in one small Docker container on any Linux server, `amd64` or `arm64`. Use it in a desktop browser, or add it to your phone's home screen.

![A demo with three versions, the waveform with note pins, and the player docked at the bottom](assets/screenshot.png)

## Start here

1. Log in and press **Upload demo**. Pick an MP3 or WAV; the title is suggested from the file name.
2. Open the demo and play it. Click or drag on the waveform to jump around.
3. While it plays, start typing a note. The time fills itself in from the player, and the note shows up as a pin above the waveform.
4. When you bounce again, press **New version**. The notes stay on the version they were written for.
5. Add the rest whenever you like: BPM, key, cover, tags, lyrics and general notes.

## What's inside

| Part | What it does |
| --- | --- |
| Versions | Every bounce, newest first, with its label, length, size and number of notes. Looking at one version doesn't stop the one that's playing. |
| Waveform | Drawn from peaks the browser works out while you upload. Click, drag, touch or use the arrow keys to seek. |
| Notes | Tied to one version and a time. Click a note's time or its pin to play that version from there. |
| Details | Optional BPM, key, cover art, tags, lyrics and general notes, editable at any time. |
| Library | Search titles and general notes, filter by tags, and sort by last bounce or by date created. |
| Player | Docked at the bottom, and it keeps playing while you move between pages. It's a plain `<audio>` element, so it keeps going with the phone locked, with the title, cover and controls on the lock screen. |
| Downloads | Every version downloads in its original format, named after the demo and the version (`Night_Drive_v3.mp3`). |

## Good to know

- Files are kept exactly as you upload them, with no transcoding. MP3 and WAV, up to 100 MB each (`MAX_UPLOAD_MB`).
- If the browser can't decode a file, the upload still goes through and the waveform is a flat bar.
- Notes don't carry over to the next version. That's on purpose: 1:20 on v2 may be a different part of the song on v3.
- Deleting the newest version frees its number, so the next upload gets that number again. A demo always keeps at least one version; delete the demo to remove all of it.
- Covers can be JPG, PNG or WebP up to 10 MB. iPhone HEIC photos are refused, so export them first.
- There's one password and no limit on login attempts. Keep it on a private network or behind a VPN, not on the open internet.
- On an iPhone, open it in Safari and use Share → Add to Home Screen. There's no offline mode: it needs the server to load and to play.

## Run it yourself

You need a Linux server with [Docker](https://docs.docker.com/engine/install/) and its Compose plugin, and an HTTPS reverse proxy in front of it. On the server:

```sh
git clone https://github.com/aable0/cave.git && cd cave
cp .env.example .env       # set APP_PASSWORD, SESSION_SECRET and CAVE_BIND_IP
mkdir data                 # owned by CAVE_UID:CAVE_GID, 1000:1000 by default
docker compose up -d --build
```

The settings that matter in `.env` (the file explains every one):

| Variable | What to put there |
| --- | --- |
| `APP_PASSWORD` | Your password, or a bcrypt hash in single quotes (`'$2a$12$…'`): unquoted, Compose cuts the hash apart at each `$` |
| `SESSION_SECRET` | At least 32 random bytes: `openssl rand -base64 48` |
| `CAVE_BIND_IP` | The one address the port is published on: `127.0.0.1` when the proxy runs on the same machine, or a private LAN or VPN address it can reach |
| `CAVE_HOST_PORT` | The port on that address, `8080` by default |
| `CAVE_UID`, `CAVE_GID` | `id -u` and `id -g` of the owner of `data/` |

Then point your reverse proxy at `CAVE_BIND_IP:CAVE_HOST_PORT`. With [Caddy](https://caddyserver.com/):

```caddyfile
cave.example.com {
	encode zstd gzip
	request_body {
		max_size 110MB
	}
	reverse_proxy 127.0.0.1:8080
}
```

- It has to be HTTPS: the session cookie is `Secure`, so over plain HTTP the login never sticks. Set `COOKIE_SECURE=false` only to try it on your own machine.
- Keep the request body limit above `MAX_UPLOAD_MB` (100 MB by default), or big WAV uploads are refused by the proxy.
- There's no limit on login attempts, so only let in addresses you trust, for example your VPN's range.

To update, `git pull` and run `docker compose up -d --build` again. Everything Cave keeps is in `data/`: the database (`demovault.db` and its `-wal` and `-shm` files) and the `audio/` and `covers/` folders. Stop the container and copy that folder to back it up.

If you'd rather not build on the server (on a small board it takes a while), `make deploy DEPLOY_HOST=user@host` builds the image on your computer for the server's architecture, sends it over SSH with no registry in between, and restarts the container there. The server then only needs `docker-compose.yml`, `.env` and `data/` in `~/cave` (`DEPLOY_DIR`), plus `rsync`.

### Working on the code

You need [Go](https://go.dev/dl/) 1.26 or newer, [Node.js](https://nodejs.org/) 22 or newer (20.19 works too) and `make`.

```sh
make dev-backend     # API on :8080, data in ./tmp/data, password "dev"
make dev-frontend    # in another terminal: http://localhost:5173
```

Open http://localhost:5173 and log in with `dev`. `make test` runs the Go tests and the frontend type check.

The Go server is in `cmd/` and `internal/` (standard library `net/http`, pure-Go SQLite, no cgo), and the React, TypeScript and Tailwind interface is in `frontend/`, built into the binary with `go:embed`. [`SPEC.md`](SPEC.md) describes the data model and the API, and [`CLAUDE.md`](CLAUDE.md) the rules the code follows.

## Credits and licence

I designed Cave and use it for my own demos. Most of the code was written with [Claude Code](https://claude.com/claude-code), one phase at a time (the phases are listed in [`CLAUDE.md`](CLAUDE.md)).

It's released under the [MIT](LICENSE) licence. The interface font, Instrument Sans, is under the SIL Open Font License 1.1.
