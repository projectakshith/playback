# Playback

A cross-platform streaming application that brings multiple media sources into a single experience.

## Setup

### Prerequisites

- **Go** `1.27+` (for the backend)
- **Node.js** `22+` and **pnpm** `11` (for the web app)
- **Optional:**
  - **ffmpeg** (for local torrent remuxing on web)
  - **mpv** (`brew install mpv`) on macOS (for MKV playback, negative audio sync, and volume boost in the native app)

### 1. Start the backend

```bash
cd backend
cp .env.example .env
```

Edit `backend/.env` and set **one** TMDB credential to serve live catalogs, hubs, logos, cast, and person pages:

- `TMDB_READ_TOKEN=` *(recommended — v4 Read Access Token from TMDB Settings → API)*
- `TMDB_API_KEY=` *(optional alternative — v3 API key)*

Optional keys in `backend/.env`:
- `PORT` (default `8080`)
- `PUBLIC_BASE_URL` (default `http://localhost:8080`)
- `ALLOWED_ORIGINS` (default `http://localhost:3000,http://127.0.0.1:3000`)
- `PROXY_IMAGES` (default `true` — proxies TMDB/AniList images through the Go server)
- `TORBOX_API_KEY` / `REALDEBRID_TOKEN` (optional debrid/remux providers)

Start the API server:

```bash
go run ./cmd/server
```

Health check: `http://localhost:8080/health`

*(Optional)* Start the local torrent streaming daemon in a second terminal if you want local P2P/remux torrent playback on web:

```bash
cd backend
go run ./cmd/torrentd
```

### 2. Start the web app

From the repository root:

```bash
pnpm install
pnpm dev
```

Open `http://localhost:3000`.

Optional web environment overrides (default to `http://localhost:8080`):
- `BACKEND_URL` — server-side Go backend URL
- `NEXT_PUBLIC_API_URL` — client-side Go backend URL
- `NEXT_PUBLIC_TORRENTD_URL` — optional local `torrentd` URL

### 3. Native macOS app *(optional)*

The native SwiftUI macOS client lives in the companion `playback-macos` repository and requires macOS `15+` and Swift `6`.

```bash
brew install mpv
./Scripts/build-app.sh release
open Dist/Playback.app
```

By default it connects to `http://localhost:8080`. To point it at another backend URL, open **Playback → Settings… (`⌘,`)**.

When sharing a built `Playback.app` (ad-hoc signed, Apple Silicon `arm64`):

```bash
ditto -c -k --keepParent Dist/Playback.app ~/Desktop/Playback.zip
```

On the receiving Mac, after moving `Playback.app` to `/Applications`:

```bash
xattr -dr com.apple.quarantine /Applications/Playback.app
```

## Common commands

```bash
# Backend
cd backend && go test ./...
cd backend && go build ./...

# Web (from repo root)
pnpm lint
pnpm typecheck
pnpm build
```

## Project layout

| Directory | Stack |
| --- | --- |
| `apps/web` | Next.js, React and TypeScript |
| `apps/macos` | SwiftUI and AVPlayer |
| `apps/desktop` | Rust, GPUI and libmpv for Windows |
| `apps/android-tv` | Kotlin, Compose for TV and Media3 |
| `backend` | Go + chi (providers, playback engine, signed stream proxy, TMDB/AniList feeds) |
| `packages/api-contract` | Shared OpenAPI specification |
| `packages/sdk-*` | API clients for each supported language |
| `packages/design-tokens` | Shared visual design values |

The backend aggregates supported providers, manages shared user data and resolves playback sources. Clients can also integrate providers directly when supported, and playback uses direct streams wherever possible.

## Documentation

- [`docs/PLAYBACK.md`](docs/PLAYBACK.md) — playback engine docs: provider adapters, health/circuit breaker, signed stream proxy (HLS rewrite + PNG→TS unwrapping), HTTP/NDJSON API, player bandwidth adaptation, captions, resume, auto-fallback, run/verify commands, limitations.
- [`docs/PERFORMANCE.md`](docs/PERFORMANCE.md) — performance & low-bandwidth architecture: LRU image proxy cache, smart Retina sizing, ordered `/title/[id]` loading, shared SSE prefetch & initial segment warmup, `<Suspense>` streaming SSR, `content-visibility`, animation guidelines, and roadmap.
- [`docs/REMUX_STREAMING.md`](docs/REMUX_STREAMING.md) — remux/torrent research: Stremio addon indexers, TorBox/Real-Debrid flows, libtorrent/anacrolix local P2P streaming, ffmpeg remux/transcode recipes, codec/HDR/DV matrix, implementation plan.
- [`backend/README.md`](backend/README.md) — backend structure and running locally.
- [`apps/web/README.md`](apps/web/README.md) — web app and player features.
