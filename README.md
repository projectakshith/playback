# Playback

A cross-platform streaming application that brings multiple media sources into a single experience.

## Project layout

| Directory | Planned stack |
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
