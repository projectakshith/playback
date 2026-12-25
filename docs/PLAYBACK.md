# Playback — Playback Engine Documentation

Maintained in this repository. Covers provider resolution, the signed stream proxy,
frontend player behavior (bandwidth adaptation, captions, resume, fallback), API
contracts, configuration, verification, and known limitations.

> External reverse-engineering research for the wider streaming ecosystem lives
> separately under `~/Documents/pstream-re/`; this file is the source of truth for
> how the Playback app itself works.

---

## 1. Architecture

```text
apps/web (Next.js / React / hls.js)
  PlayerView ──NDJSON progress──► GET /api/playback/events/{id}
      │                          GET /api/playback/{id}
      │                          GET /api/playback/providers
      ▼
backend (Go + chi)
  internal/httpapi
      ├─ playback.Service ──► internal/providers/*
      │     parallel fan-out, priority merge, dedupe, health circuits,
      │     soft grace window, 5-min live-only plan cache, async IMDb id
      ├─ subtitles.Service ──► OpenSubtitles v3 + SubSense
      │     track-list + converted WebVTT caches, signed VTT proxy
      ├─ streamproxy.Proxy ──► upstream CDNs
      │     HMAC-signed tokens, per-source headers, HLS rewrite + cache,
      │     Range pass-through, PNG tsDa → MPEG-TS unwrapping
      └─ tmdb / anilist / images / feed / catalog (metadata + home)
```

- The browser **never receives raw upstream stream URLs or provider headers**.
  Every source and subtitle URL in a plan is wrapped through
  `http://<PUBLIC_BASE_URL>/api/playback/proxy?t=<payload>.<hmac>`.
- The stream proxy carries the provider's required `Origin`/`Referer`/`User-Agent`
  inside the signed payload and applies them on every manifest, segment, and
  subtitle request. This bypasses CORS and player-header restrictions without
  leaking tokens in URLs.
- Provider priority (source order in plans):
  VOD: `debrid (optional, when keys configured) → punkflix → cyneva → kaizoku → playapi → movenerds → novahd → movix → rivo → yenime → flikhub`.
  Anime (`anime-<anilistId>`): `anilight → anikoto → anidap` (other adapters are skipped for anime
  and anime-only adapters are skipped for movie/TV). Punkflix moved ahead of the
  multi-provider aggregators because its direct JSON/CDN path is the most consistent
  verified 1080p/4K source for movies and episodes.
- External subtitle lookup (`internal/subtitles`: keyless OpenSubtitles v3 + SubSense) runs in
  parallel with providers (its TMDB IMDb lookup runs concurrently instead of blocking the
  request) and is merged into every source; signed subtitle URLs are converted to WebVTT and
  cached by the backend.
- Sports (`internal/sports`) aggregates CDNLiveTV fixtures, Nuvio Live Sports live events and
  24/7 networks, Famelack sports channels and IPTV-org's sports playlist; Nuvio streams are
  resolved on demand and all streams are wrapped by the stream proxy.

---

## 2. Backend layout

```text
backend/
├── cmd/server/main.go                    # HTTP server; WriteTimeout disabled for streaming
└── internal/
    ├── playback/
    │   ├── request.go                    # ParseTitleID (movie-<tmdb>/tv-<tmdb>, title/year/season/episode)
    │   ├── service.go                    # fan-out, merge, dedupe, shared subtitles, live plan cache
    │   ├── subtitles.go                  # shared subtitle library: language/label normalization, dedupe, ordering
    │   ├── health.go                     # circuit breaker + EWMA latency + health snapshot
    │   └── (Service.Plan / PlanWithProgress)
    ├── providers/
    │   ├── client.go                     # shared HTTP client, JSON/HTML guards, header helpers
    │   ├── cyneva.go                     # Cyneva aggregator API
    │   ├── punkflix.go                   # Punkflix JSON (movie + episode)
    │   ├── kaizoku.go                     # Kaizoku per-lane JSON (Polaris/Asteria/Rigel/...)
    │   ├── playapi.go                    # PlayAPI CastleTV + OneTouchTV (parallel)
    │   ├── movenerds.go                  # Movenerds relay aggregator
    │   ├── novahd.go                     # NovaHD Falcon HLS
    │   ├── movix.go                      # Movix (movie only)
    │   ├── rivo.go                       # Rivo (session-gated, fails gracefully)
    │   ├── yenime.go                     # YeniMe + FlikHub (DASH filtered; 4s timeouts)
    │   ├── anilight.go                   # Anime only: AniList id → slug → Sub/Dub MP4 + VTT captions
    │   ├── anikoto.go                    # Anime only: AniList id → Anikoto → MegaPlay HLS + VTT (AES-CBC enc)
    │   └── anidap.go                     # Anime only: AniList id → GraphQL slug → sub/dub HLS servers + VTT tracks
    ├── subtitles/
    │   ├── service.go                    # External subtitle sources (OpenSubtitles v3 + SubSense) + signed VTT proxy
    │   ├── ranking.go                    # Release-match scoring (2160p/WEB-DL/BluRay vs HDTS/forced) + episode checks
    │   └── vtt.go                        # SRT → WebVTT conversion
    ├── streamproxy/
    │   ├── proxy.go                      # signed wrap/open, upstream forward, manifest/PNG handling
    │   ├── rewrite.go                    # recursive HLS playlist rewriting
    │   ├── unwrap.go                     # PNG tsDa/TSDA chunk → raw MPEG-TS
    │   └── proxy_test.go
    ├── debrid/
    │   ├── client.go                     # Optional TorBox/Real-Debrid resolver (Enabled only with credentials)
    │   ├── indexer.go                    # Torrentio/Comet/StremThru addon fetch, release parser + remux ranking
    │   ├── direct_sources.go             # Direct indexers: ThePirateBay (movies) + EZTV (TV episodes)
    │   ├── extra_sources.go              # Direct high-res indexers: YTS (4K/1080p movies) + Knaben (title search)
    │   ├── torbox.go                     # checkcached, createtorrent, mylist, requestdl, createstream
    │   ├── realdebrid.go                 # instantAvailability, addMagnet, selectFiles, unrestrict
    │   └── indexer_test.go
    ├── torrentd/                          # local BitTorrent streaming daemon (127.0.0.1:9091)
    │   ├── manager.go/session.go/reader.go # anacrolix/torrent piece windows + Range readers
    │   ├── http.go/range.go/types.go       # API + byte ranges + CORS/token
    │   └── remux.go                        # ffmpeg HLS fMP4 remux sessions
    ├── sports/
    │   ├── client.go                     # Snapshot cache, merge, CDNLiveTV fixtures + Famelack channels
    │   ├── nuvio.go                      # Nuvio Live Sports events/networks + on-demand stream resolver
    │   └── iptv.go                       # IPTV-org sports category M3U parser
    ├── httpapi/
    │   ├── server.go                     # router + wiring
    │   ├── handlers_playback.go          # plan, NDJSON events, providers health, proxy route
    │   ├── handlers_sports.go            # /api/sports + /api/sports/streams (wrapped channel/event streams)
    │   ├── middleware.go                 # CORS; timeout+compress skipped for proxy path
    │   └── (catalog/home/anime/images handlers; handleTitleSeason)
    ├── tmdb/, anilist/, images/, feed/, catalog/, model/, config/
```

---

## 3. Provider adapters

Each adapter implements `playback.SourceResolver`:

```go
type SourceResolver interface {
	Name() string
	Resolve(ctx context.Context, req ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error)
}
```

`ErrNoSources` denotes a normal "nothing for this title" miss (does not trip the
circuit breaker). Hard errors (HTTP non-2xx, timeouts, HTML challenge pages,
decode errors) count toward circuit opening.

| Provider | Endpoints | Required upstream headers | Notes / verified behavior (2026-12-22) |
|---|---|---|---|
| **Cyneva** | `GET https://api.cyneva.space/api/v1/streams/movie/{tmdb}` · `/tv/{tmdb}?season=&episode=` | `Origin: https://cyneva.space`, `Referer: https://cyneva.space/` | Aggregator: VidRock, VidPrime, Hexa, CineJoy, KKPhim, FlixHQ 4K. Relative `/api/v1/proxy/hls/...` URLs absolutized. 10 s adapter timeout. Subtitle endpoint was 502 → subtitles dropped here. Some entries (CineJoy Light 2160p, KKPhim) upstream 502/404. |
| **Punkflix** | `https://punkflix.net/movie/{tmdb}.json` · `/tv/{tmdb}/{s}/{e}.json` | `Origin/Referer: https://player.cinezo.live` (also required by media CDN) | Genuine 4K H.264 (e.g. Dune 3840x2160, Spider-Man 3840x2024); VTT subtitles (English verified 200). fMP4 segments disguised as `.jpg`. 6 s timeout. |
| **Kaizoku** | `GET https://api.kaizoku.site/api/streams/movies/sources/{tmdb}?type=movie\|tv&provider=<lane>` (+ `&season=&episode=` for TV) | `Origin: https://kaizoku.site`, `Referer: https://kaizoku.site/` | P-Stream native "Kaya". Queries Polaris, Asteria, Rigel, Enceladus, Apollo, Spica in parallel; streams are RailDock HLS proxy tokens (`oppai.raildock.dev/<opaque>`) that play headerless with 4K HEVC, 1080p, 720p and 480p variants. Embedded VTT subtitles are passed through. 10 s timeout. |
| **PlayAPI** | `https://tmdb-embed-api.stayawayx.workers.dev/api/streams/{castletv\|onetouchtv}/movie/{tmdb}` · `/{provider}/tv/{tmdb}?s=&e=` | UA (streams carry their own headers) | Both providers queried in parallel, 12 s timeout each. CastleTV HLS index playlists on `img1.fcxmb.com`/`img1.hscow.com`; OneTouchTV. Multi-language streams; VTT subtitles (verified 200). |
| **Movenerds** | `https://api.movenerds.space/api/stream?tmdbId=&type=movie\|tv&title=&language=en&year=&season=&episode=` | `Origin: https://movenerds.space`, `Referer: https://movenerds.space/` | Relay URLs `https://api.movenerds.space/api/proxy/master.m3u8?url=…&headers=…`; variants/segments stay on the relay. 1.7 MB variant playlist supported (proxy cap 8 MiB). 8 s timeout. Subtitle proxy returned 502 → dropped. |
| **NovaHD** | `https://novahd.cc/api/sources?type=movie\|show&tmdbId=[&season=&episode=]` | none | Falcon 1080p `novahd.cc/api/hls/index.m3u8?e=` → MPEG-TS. 6 s timeout. |
| **Movix** | `https://api.movix.tokyo/api/purstream/movie/{tmdb}/stream` | none | Movies only; TV returns `ErrNoSources`. 6 s timeout. pulse 1080p m3u8 → TS. |
| **Rivo** | `https://f.rivo.st/api/source/movie/{tmdb}?server=1..3` | `Origin/Referer: https://f.rivo.st` | Browser-session gated; currently 403 → circuit opens after 2 failures; kept for recovery. 5 s timeout. |
| **YeniMe** | `https://proxy.yenime.net/movie?id=&mode=json&sources=zendaya&hevc=1` · `/tv?...` | `Origin/Referer: https://player.cinezo.live` | Origin currently hangs/522. Filters unsupported DASH; 4 s timeout. |
| **FlikHub** | `https://proxy1.flikhub.net/movie?id=&mode=json&sources=berlin&hevc=1` · `/tv?...` | `Origin/Referer: https://player.cinezo.live` | Origin currently times out; 4 s timeout. |
| **Debrid (optional)** | Torrentio `https://torrentio.strem.fun/stream/...json` + Comet `https://comet.feels.legal/stream/...json` + StremThru Torz (`https://stremthru.13377001.xyz/stremio/torz/<b64>/stream/...json`), plus direct ThePirateBay (`apibay.org`, movies), EZTV (`eztvx.to`, TV episodes), YTS (`movies-api.accel.li/api/v2/list_movies.json`, movies by IMDb, 2160p/1080p x264/x265) and Knaben (`api.knaben.org/v1`, title + year or SxxEyy search across 4K remux/WEB-DL releases) indexers; then TorBox `https://api.torbox.app/v1/api/*` or Real-Debrid `https://api.real-debrid.com/rest/1.0/*` | Provider API key (`TORBOX_API_KEY` or `REALDEBRID_TOKEN`) only needed for debrid playback; TMDB→IMDb lookup via backend; Knaben also needs the title hint (the player sends it; the API falls back to cached TMDB details) | Debrid resolver only active when configured; `Enabled()` false otherwise and skipped silently. Free torrent search (`/api/torrents/search`) always queries the configured Stremio addons + TPB/EZTV/YTS/Knaben without any key. Ranks releases by quality, remux, seeders, then size; the 2026-12-25 probe returned a 4K remux Knaben result at the top for Dune and a 2160p episode for Breaking Bad. Direct MP4 when browser-safe, TorBox `stream/createstream` HLS for remux/HEVC/TrueHD (Pro plan), RD direct MP4. See [`REMUX_STREAMING.md`](REMUX_STREAMING.md). |
| **AniLight** | `GET https://api.anilight.live/api/anime/check-exists?anilistId=<id>` → `POST /sources/session` → `GET /sources?slug=&episode=&language=sub\|dub` (fallback `/search?q=`) | `Origin/Referer: https://anilight.live` + `x-source-session` | **Anime only**. Returns 1080/720/480/360 MP4 variants per audio mode (Sub preferred, Dub next), VTT caption tracks (`/api/proxy/captions?token=`), direct `media.satella.online/e/<token>` with Range/CORS. Verified Dandadan + 2026 season titles. |
| **AniDap** | `POST https://graphql.anidap.lol/graphql` (`anime(anilistId:)` → slug) · `GET https://chad.anidap.lol/rest/api/servers?id=&epNum=` · `/sources?id=&epNum=&type=sub\|dub&providerId=<nero\|yuki\|sora…>` | `Origin/Referer: https://anidap.lol/` (API) + per-slot headers (e.g. `Referer: https://animex.one/` for nero) | **Anime only**. Multiple sub/dub server slots per episode; sources can be HLS manifests or progressive; per-track VTT captions. URL transforms ported for shiro/vivibebe/playeng/mochi/beep. Verified DAN DA DAN S2 E1: 5 playable slots (nero/yuki/sora), streams + captions through proxy. |
| **Anikoto** | `POST https://graphql.anilist.co` (titles + `idMal`) → `GET https://anikototv.bz/ajax/anime/search?keyword=` → watch page `data-id` → `/ajax/episode/list/<animeId>` → `/ajax/server/list?servers=` → `/ajax/server?get=` → MegaPlay page `data-id` → `/stream/getSources?id=` | `X-Requested-With` + `Referer: https://anikototv.bz/` for AJAX; `Origin/Referer: https://megaplay.buzz` for getSources and media | **Anime only**. Verifies the episode list's `data-mal` against AniList `idMal`, resolves Sub/Dub mirrors, decrypts MegaPlay's base64url AES-CBC `enc` payload (fixed key/IV, NUL padded) to the HLS master, and carries VTT tracks (`kind != thumbnails`) plus intro/outro skip segments. Dedupes mirrors by media id/final URL and skips VidPlay/vidtube. 12 s adapter timeout; short show/episode cache to avoid repeating search. Verified 2026-12-24: Dandadan (`171018`), Solo Leveling (`151807`), One Piece (`21`, 1180 episodes), Attack on Titan (`16498`), Your Name. (`21519`) through the signed proxy (manifest, segment, VTT). |

### Source normalization

- `model.StreamSource`: `{id, label, type:"hls"|"mp4"|"dash", url, quality, headers?, subtitles?, demo?}`.
  Non-HLS/MP4/DASH types are normalized by URL; DASH is filtered out where the
  player can't play it.
- `model.SubtitleTrack`: `{id,label,language,url,format,headers?}` — `Headers` is
  internal until the proxy wraps the URL, then cleared.
- Sources keep provider ranking order (within-provider order preserved). The
  service dedupes by stream URL.

### Health + circuit breaker (`internal/playback/health.go`)

- Tracks per provider: successes, failures, empty (`ErrNoSources`), consecutive
  failures, EWMA latency, last error/time.
- Circuit opens after **2 consecutive hard failures** → skipped for **60 s**,
  doubling per consecutive failure up to **10 min**. After cooldown a single
  half-open probe is allowed; success resets.
- `GET /api/playback/providers` returns `{providers:[{name,priority,available,circuit,cooldownUntilMs,cooldownRemainingS,consecutiveFailures,successes,failures,empty,ewmaLatencyMs,lastError,lastSuccessAtMs}]}`.

### Caching and concurrency

- Plans cached in memory for **5 minutes** keyed by `movie:<tmdb>` or
  `tv:<tmdb>:<season>:<episode>`.
- Unavailable/empty plans are never cached; only live plans with ≥1 source are.
- Cached plans are cloned deeply (source headers, subtitle headers, slices) so
  handler-side proxy wrapping never mutates cache entries.
- The IMDb external-ID lookup (TMDB, cached 24 h) now runs inside the subtitle goroutine
  concurrently with providers (`Service.SetIMDbResolver`); provider fan-out starts immediately.
- Fan-out is parallel; each adapter derives a shorter context timeout (4–12 s).
  The service's own resolver timeout is 15 s.
- Resolution tail is bounded: once `softMinProviders` (2) have returned sources, remaining
  stragglers get a `softGrace` window (2.5 s), and `softDeadline` (4 s from launch) caps the
  whole wait. Providers canceled by either budget are skipped without a health penalty or
  error event. Plans therefore return as soon as all providers finish or the grace window
  expires, whichever is first.
- External subtitles start at `t=0` (6 s timeout) and are awaited for at most 2.5 s
  (`subtitleGrace`) after providers finish; late results are dropped and never block playback.

### Shared subtitles + external subtitle sources

After all providers resolve (in parallel with external subtitle lookups keyed by
the title's IMDb id), the service:
1. Collects unique provider subtitle tracks by URL, preserving each track's own upstream
   headers (for example MegaPlay's `Referer`/`Origin`) so the proxy can fetch them.
2. Adds external tracks from `internal/subtitles`: keyless OpenSubtitles v3
   (`https://opensubtitles-v3.strem.io/subtitles/{movie/<imdb>|series/<imdb>:<s>:<e>}.json`),
   keeping the best release-matched track per language (2160p/WEB-DL/BluRay/REMUX beats
   1080p/720p; HDTS/CAM/forced-only tracks are demoted; mismatched SxxEyy/episode rows are
   skipped), plus SubSense in three parallel five-language groups (15 languages; trusted
   sources only: `yts-subs`, `subdl`, `gestdown`, `betaseries`, `subtitlecat`), fetched
   in parallel with its own 6 s timeout and merged after OpenSubtitles. Selection keeps
   every language represented, places English first and fills the remaining 64-track budget
   with the best matching English/other-language alternatives (English comes first each
   round). External URLs point at the local signed proxy `/api/subtitles/proxy?t=…`, which
   downloads the SRT/VTT, converts SubRip to WebVTT (`internal/subtitles/vtt.go`), and
   serves `text/vtt` with CORS + `Cache-Control: public, max-age=86400`.
   Track lists are cached per service instance (30 min non-empty, 2 min empty, max 256
   entries, deep-cloned on read) and concurrent identical lookups share one upstream fan-out.
   Converted WebVTT bodies are cached 6 h in a 32 MiB / 512-entry bounded cache; responses
   carry `X-Subtitle-Cache: HIT|MISS` and concurrent identical body fetches are coalesced.
3. Builds one normalized subtitle library (`internal/playback/subtitles.go`) and attaches it
   to **every** source (not just sources with zero subtitles):
   - Canonicalizes languages from provider codes/names/native scripts (`eng`/`en`/`English` →
     `en`, `Português` → `pt`, `spl`/Latin America → `es-419`, `zht`/`繁體中文` → `zh-Hant`,
     `fil`/Filipino → `fil`, and the other language names/codes used by OpenSubtitles,
     SubSense, Kaizoku and PlayAPI); unknown labels stay untouched.
   - Dedupes equivalent tracks (including Sub/Dub/server mirrors such as the same English or
     Portuguese (Brazil) track returned by Anikoto, AniLight and AniDap) while keeping distinct
     variants such as `English`, `English (Honorifics)`, `English (Signs & Songs)`,
     `English (SDH)`, `Spanish (Latin America)` and external sources (`OpenSubtitles · English`,
     `YTS Subs · English`).
   - Orders the picker predictably: English first, then a curated language order (Spanish,
     French, German, Italian, Portuguese and Brazilian Portuguese, Russian, Arabic, Hindi,
     Japanese, Korean, Chinese variants, Indonesian, Malay, Filipino, Thai, Vietnamese,
     Turkish, Polish, Dutch, then other languages). Complete/default tracks sort before
     Signs/Honorifics/Forced/SDH variants, and provider-embedded tracks come before external
     alternatives of the same language/variant. Every track keeps a unique ID and its own
     upstream headers.
   Switching source or Sub/Dub keeps the whole caption library, and IDs are de-duplicated.
   `apps/web` displays the normalized labels directly (for example `English`,
   `English (Signs & Songs)`, `OpenSubtitles · English`) without appending raw language
   codes again; auto-captions still pick the first default English track.

Broken provider subtitle endpoints (Cyneva/Movenerds at probe time) are excluded at the
adapter level. External lookup failures are ignored and never block playback; anime titles
keep their AniLight/Anikoto/AniDap caption tracks (no IMDb lookup path). Anime plans with 8
sources dropped from 54 repeated tracks per source to 12–20 clean tracks (Dandadan: 20,
Solo Leveling: 12, Attack on Titan: 3, One Piece: 1); movie/TV plans keep provider languages
plus external `OpenSubtitles`/SubSense alternatives.

---

## 4. Stream proxy (`internal/streamproxy`)

- `Wrap(rawURL, headers)` creates
  `<PUBLIC_BASE_URL>/api/playback/proxy?t=<base64url(json{u,h})>.<hmac>`.
  Deterministic for the same URL+headers. Random process secret generated at
  startup; restarting the backend invalidates previously issued proxy URLs
  (plans are re-fetched on page reload).
- `GET|HEAD /api/playback/proxy?t=…`:
  - Verifies token/signature and scheme (`http`/`https`).
  - Copies stored headers, sets default browser UA if absent, forces
    `Accept-Encoding: identity`, forwards `Range`/`If-Range`.
  - Non-2xx upstream => `502` to client; logs host.
  - Manifests (`content-type` mpegurl/m3u8 or URL ending `.m3u8`/`.m3u`):
    reads up to 8 MiB, checks `#EXTM3U` prefix; if it's an HTML challenge it
    passes through as octet-stream; otherwise rewrites **every** URI: all
    `URI="…"` attributes (`EXT-X-MEDIA`, `EXT-X-MAP`, `EXT-X-KEY`, `I-FRAME-STREAM-INF`, …)
    and every non-comment line, resolving relative references against the
    playlist's upstream base URL, wrapping each into a new proxy URL with the
    same headers. Served as `application/vnd.apple.mpegurl`.
  - Manifest cache: completed master playlists (`#EXT-X-STREAM-INF`) are cached 60 s and
    VOD playlists containing `#EXT-X-ENDLIST` are cached 30 s (rewritten body; 4 MiB per
    entry, 32 MiB / 256 entries total, expired-first eviction). Identical concurrent
    manifest requests are coalesced into one upstream fetch. Hits carry
    `Cache-Control: private, max-age=<ttl>` and `X-Stream-Proxy-Cache: HIT`; misses report
    `MISS`. Live, EVENT, and LL-HLS playlists (`#EXT-X-PART`, `#EXT-X-PRELOAD-HINT`) are
    never cached and stay `no-store`.
  - PNG segments: if Content-Type image/png or path `.png`, reads up to 64 MiB
    and extracts `tsDa`/`TSDA` chunks into raw MPEG-TS (`video/mp2t`), or passes
    the original PNG through. Used for VidRock/Cyneva and DaddyLive-style
    disguised TS segments.
  - Other media: streams body with upstream Content-Type/Length/Content-Range,
    status (206 preserved), `Accept-Ranges: bytes`, CORS `*`, `Cache-Control:
    private, max-age=600`.
- Proxy path is excluded from the API timeout (20 s) and gzip compression
  middleware; `http.Server.WriteTimeout` is 0 so large progressive MP4 ranges
  are not cut off.

---

## 5. HTTP API

| Method | Path | Description |
|---|---|---|
| GET | `/api/playback/{id}?title=&year=&season=&episode=` | Resolve and return `PlaybackPlan`. `id` = `movie-<tmdb>` / `tv-<tmdb>`. TV defaults season/episode to 1/1; hints improve provider lookups (Movenerds title/year). |
| GET | `/api/playback/events/{id}?…` | Same request, streamed as `application/x-ndjson`: one line per provider state change `{type:"provider",provider,status,sources,latencyMs,error}` (`querying`, `ok`, `empty`, `error`, `skipped`), then `{type:"done",plan:{…}}`. |
| GET | `/api/playback/providers` | Provider health/circuit snapshot. |
| GET | `/api/titles/{id}/seasons/{season}` | TV season episodes from TMDB (`{season, episodes:[…]}`); used by detail page. |
| GET | `/api/sports?refresh=1` | Merged sports snapshot: channels from Famelack (inline streams), Nuvio 24/7 networks (`source:"nuvio", resolvable:true`, artwork in `poster`) and IPTV-org sports M3U (`source:"iptv-org"`, `poster` from `tvg-logo`); events from CDNLiveTV fixtures + Nuvio live events (`source:"nuvio"`, `poster`/`background`, resolved wrapped `streams`; zero-stream events filtered out). Snapshot cached 3 min, warmed at startup, served stale-while-revalidate unless `refresh=1`. |
| GET | `/api/sports/streams?id=<nuvioId>` | Resolve direct HLS mirrors for one Nuvio live event/network on demand (`{id, streams:[wrapped…]}`); validates `nuvio_sport_*` ids, cached 60 s server-side, capped at 14 mirrors. |
| GET/HEAD | `/api/playback/proxy?t=…` | Signed media relay. |
| GET | `/api/subtitles/proxy?t=…` | Signed external-subtitle relay: fetches upstream SRT/VTT, converts to WebVTT, serves `text/vtt`. |
| GET | `/api/torrents/search?id=movie-<tmdb>\|tv-<tmdb>[&title=&year=&season=&episode=&limit=&quality=]` | Free torrent release search: Torrentio + Comet + StremThru + ThePirateBay (movies) + EZTV (TV episodes) + YTS (movies) + Knaben (title search). No debrid key needed. |
| GET | `/health` | Service health. |

`PlaybackPlan`:

```json
{
  "titleId": "movie-693134",
  "mode": "live",
  "sources": [
    {
      "id": "cyneva-vidrock-Nova-1080p",
      "label": "Cyneva · VidRock HLS · VidRock Nova (1080p)",
      "type": "hls",
      "url": "http://localhost:8080/api/playback/proxy?t=…",
      "quality": "1080p",
      "subtitles": [
        { "id": "english", "label": "English", "language": "eng", "url": "http://localhost:8080/api/playback/proxy?t=…", "format": "vtt" }
      ]
    }
  ],
  "skipSegments": []
}
```

`skipSegments` is always an array (`[]` when none). `mode` is `"live"` when at
least one provider returned a source, otherwise `"unavailable"` with an empty
`sources: []` (no demo/Big Buck Bunny fallback anywhere). The player shows a
“No sources found” state in that case.

---

## 6. Frontend player (`apps/web/src/features/player`)

### Files

| File | Role |
|---|---|
| `player-view.tsx` | Query hints (title/year/TV season+episode from `/watch/[id]?season=&episode=`), NDJSON progress stream, passes live provider progress to the player immediately (no separate loading page), JSON fallback, unavailable fallback, remount per title/episode. |
| `providers.ts` | Provider ids/labels, progress types, status label helper. |
| `bandwidth.ts` | `NetworkMode` persisted in `localStorage["playback.networkMode"]`; `navigator.connection` (`effectiveType`, `downlink`, `saveData`, change events) via `useSyncExternalStore`. Profiles: Auto / Data saver / High quality + constrained tier. |
| `use-hls-player.ts` | hls.js setup, ABR cap, buffer config, retry limits, stall/start watchdog with in-place recovery, offline wait/recover, hidden-tab exclusion, observed ladder callback, native MP4/native HLS fallback, resume position, level/bitrate reporting, audio tracks. |
| `custom-player.tsx` + `.module.css` | Full player UI: source chip/picker, data-saver chip, quality/speed/audio/sleep/source/network/subtitles settings pages, captions, auto-fallback toast, exposure slider, keyboard shortcuts, PiP/fullscreen (restored across failover), `backHref` override (sports). |
| `continue-watching-store.ts` | localStorage-backed resume store (`playback:continue-watching`), episode-key aware `getWatchProgress`/`saveWatchProgress`, optional source fingerprint. |
| `source-quality.ts` | Quality label normalization (height/tier/bitrate), provider/quality lane fingerprints, preference match strength. |
| `stream-memory.ts` | Per-title/episode and series source-profile memory (`playback:stream-memory:v1`, 30-day TTL, no URLs). |
| `source-health.ts` | Provider/source playback health (`playback:source-health:v2`), observed ladder, decayed reliability scoring, cooldowns, quality/reliability ranking, probe cache. |
| `source-preflight.ts` | Non-blocking background source probes and single-candidate media warmup after a plan resolves or loads from cache. |
| `video-fit.ts` | Samples frames for baked-in black bars (RGBA edge detection, dark-scene guard, min-across-samples merge), computes bar-aware zoom-to-fill transforms, and formats aspect/bar details for Settings → Picture and Stats. |
| `types.ts` | `StreamSource`, `SubtitleTrack`, `PlaybackPlan`, `QualityOption`, `AudioOption`. |

### Bandwidth modes

| Mode | Max height | Buffer (max / maxMax / back) | Forward byte cap (`maxBufferSize`) | ABR estimate | Up factor |
|---|---|---|---|---|---|
| Data saver / Auto (connection weak: 3g, saveData, downlink <2 Mbps) | 480p (360p on 2g/saveData/<0.5 Mbps) | 12 s / 30 s / 20 s | 20 MiB very slow, else 30 MiB | clamped 0.35–1.5 Mbps | 0.6 |
| Auto (downlink <5 Mbps) | 720p | 20 s / 45 s / 45 s | 60 MiB | 1.2–3.5 Mbps | 0.75 |
| Auto (normal/unknown connection) | 1080p | 30 s / 60 s / 90 s | 120 MiB | 5 Mbps | 0.8 |
| High quality | 2160p | 30 s / 90 s / 120 s | 240 MiB | 8 Mbps | 0.9 (`testBandwidth: false`) |

Labels: “Low bandwidth”, “Constrained”, “Auto”, “High quality”. Data saver is always on
regardless of connection. `applyNetworkProfile(hls, profile)` sets `capLevelToPlayerSize`,
mutates buffer/ABR config live (`maxBufferLength`, `maxMaxBufferLength`, `maxBufferSize`,
`backBufferLength`, `abrEwmaDefaultEstimate`, `abrBandWidthUpFactor`), and maps `maxHeight`
to `autoLevelCapping` (highest level with `height <= cap`; if all levels exceed cap, caps to
the lowest level). Initial construction also applies `testBandwidth: profile.testBandwidth`
(High quality starts at the ABR-estimated rung instead of probing the lowest level). Mode
changes and `navigator.connection` change events re-apply without recreating the player.

### Playback reliability

- HLS config: worker enabled, `capLevelToPlayerSize`, profile buffers including
  `maxBufferSize`, `maxMaxBufferLength`, and `abrBandWidthUpFactor`; High quality
  disables `testBandwidth` so the first fragment starts at the ABR-estimated rung;
  `startFragPrefetch` is disabled only in low-bandwidth mode.
- Autoplay: tries unmuted `play()` only; never forces mute. If the browser
  blocks autoplay, the video stays paused on the poster with the center play
  button (clicking plays unmuted). All `play()` calls catch rejections (source
  switch aborts cannot surface as unhandled `AbortError`).
- Fatal error handling: network errors retry `startLoad()` up to 2 times;
  media errors call `recoverMediaError()` once; then `onSourceFailed(reason)`.
  If the browser reports offline, the hook waits for the `online` event and
  retries the same source instead of blaming and switching away from it.
- **Watchdog**: every 2 s checks playback progress. If not started within 12 s
  → fail `"timed out starting"`; if playing but no timeupdate progress for 10 s,
  it first attempts one in-place recovery (`hls.startLoad()` / `video.load()`)
  and only reports `"playback stalled"` on sustained stall. Hidden-tab time is
  excluded from progress watchdogs. Cleaned up on unmount/source change.
- **Observed ladder**: `MANIFEST_PARSED` reports max height/bitrate to
  `source-health.ts` so real stream ladders refine reachable quality even when
  background preflight did not run.
- Native MP4/native HLS: one network reload retry, one in-place recovery for
  stalls, then fail with reason.
- `streamError` spinner cleared on `onPlaying` and `onCanPlay`.

### Source selection & auto-fallback

- Top-bar source chip: `index/total · source label · current height (or declared quality) · live bitrate`
  — click opens the source picker (settings page "Source").
- Ranking is quality-first with a reliability veto:
  - quality is the highest rung reachable under the active network cap from the
    observed/probed ladder or normalized declared label (`Auto`/unknown is not
    treated as top quality);
  - sources with a cooling cooldown or failed probe drop behind clean candidates;
  - sources with negative health evidence that score far below the best option
    are gated out; untested clean sources are not vetoed just for being untested;
  - ties break by remembered source profile, reliability, bitrate, startup
    latency and original plan order. Provider order from backend priority
    (Cyneva, Punkflix, PlayAPI, Movenerds, NovaHD, Movix, Rivo, YeniMe, FlikHub)
    is the final tie-breaker only.
- **Memory**: after a source reaches playback, `stream-memory.ts` stores its
  provider/transport/quality-lane fingerprint for the title/episode and for the
  series. Returning or auto-advancing prefers the matching profile if the new
  plan contains it; fresh URLs are always resolved from the new plan.
- **Pinning**: once a source produces its first frame its source id is pinned,
  so later plan/profile re-rankings or newly arriving candidates do not switch
  it. Changing source is explicit user action or failure evidence only.
- **Preflight**: after a plan resolves or loads from cache,
  `source-preflight.ts` probes up to 2–6 candidate manifests (or MP4 range) with
  bounded concurrency, caches results for 10 minutes, and warms only the
  currently best candidate's init + first segment (or 1.5 MiB MP4 range).
  Live, demo, torrent and save-data/slow connections are skipped; playback
  never waits for probes.
- **Failover**: on `onSourceFailed`, the failed source id is marked, current
  logical position is kept, and the next source is chosen from live-ranked
  remaining sources (never a cooling cooldown). Stalls get one in-place recovery
  attempt first; offline network faults do not poison health. Automatic
  switches are capped at 3 per 10 minutes; then an all-failed banner is shown.
  Toast shows `"<old>" failed (<reason>). Trying "<new>"…`.
  Runtime mismatch/stream-too-short are content rejections: they switch source
  without recording a reliability failure. The failed source's cooldown starts
  at 10 minutes and doubles on repeated failures up to 6 hours.
- **Manual choice**: selecting a source in the picker preserves the current
  position, clears that source's cooldown, resets the automatic switch budget,
  and pins it. If the player was fullscreen, the source switch window tries to
  restore fullscreen on the stable player container if the browser exits it
  while replacing media.
- Source picker lists all plan sources with quality, `CC N` caption count,
  health label (`Ready 0.4s · 1080p`, `Untested`, `Cooling 10m`, percentage
  starts, etc.) and a “Last used” marker for the remembered profile.

### Captions

- `<track kind="subtitles">` elements are rendered for the active source's
  embedded tracks plus an optional local file; track order is
  `[...embedded, custom]`. The video element sets `crossOrigin="anonymous"`
  (both subtitle proxies send `Access-Control-Allow-Origin`) so track fetches
  from the API origin always load.
- Captions menu (Settings → Subtitles) lists Off, every embedded track
  (`label · LANGUAGE`), local upload option; drag-drop `.vtt`/`.srt` still
  converts SRT to VTT client-side.
- Caption dock button toggles captions; when turning on it prefers the last
  used track, then the first default English track (normalized label `English`
  or language `en`), otherwise the first. Source picker shows `CC N`.
- Until the user touches captions, the player defaults to the first English
  track (provider, OpenSubtitles or anime captions) whenever the source has
  one; the selection is derived (`auto` state), so it never needs a
  set-state effect and follows source switches. Explicit Off stays Off.
- textTracks are kept in sync with the selected option (`showing` for selected,
  `disabled` for others); switching source with a stale selection remaps by
  stored language/label, else falls back to off (derived effective selection).
- Torrent sources (direct MP4 and ffmpeg remux) inherit the plan's shared
  provider + OpenSubtitles tracks, so captions work in torrent mode too. For a
  remux that starts at `timelineOffset`, cue times are shifted by that offset
  on track load so captions stay in sync with the full-title timeline.
- Working subtitle sources at probe: Punkflix, PlayAPI, AniLight, Anikoto and AniDap,
  plus OpenSubtitles v3/SubSense external lookup. The normalized shared subtitle list
  is attached to every source by the backend (see §3).

### Resume / continue watching

- `useWatchProgress(title.id, episodeKey)` reads saved progress client-side
  (`episodeKey = s<season>e<episode>` for series, `""` for movies). While sources
  are still resolving, the player shell opens immediately over the poster with
  the saved timestamp/progress bar and a “Continuing from m:ss” badge; sources
  load in the background and the first playable source seeks to that position
  on `loadedmetadata`.
- `resumeAt` state is updated before any source switch (manual or failover) and
  applied on the new source's `loadedmetadata` (clamped to duration - 1 s). If
  the failed source never produced playback (startup error, runtime mismatch),
  the target resume position is kept instead of falling back to zero, so
  failover restarts at the same timing.
- Progress is persisted at most once per 5-second bucket while playing
  (`currentTime >= 10`), including season/episode/episodeKey and the active
  source fingerprint; entries >95% complete are removed from the
  continue-watching shelf. Store is localStorage key `playback:continue-watching`.

### Keyboard & controls

Space/K play-pause, J/← back 10 s, L/→ forward 10 s, M mute, F fullscreen,
C toggle captions, Esc close panels. Settings pages: Quality (Auto shows live
height · bitrate), Speed, Audio (hls.js audio tracks), Sleep timer, Source,
Data saver, Subtitles, Exposure.

---

## 7. Configuration

- Backend `.env`: `PORT` (default 8080), `PUBLIC_BASE_URL` (used to build proxy
  URLs), `ALLOWED_ORIGINS` (CORS), `TMDB_READ_TOKEN`/`TMDB_API_KEY`,
  `PROXY_IMAGES`. `PORT`/`PUBLIC_BASE_URL` default `8080`/`http://localhost:<port>`.
  Proxy signing secret is generated per process (not persisted).
- Free local torrent path: run `go run ./cmd/torrentd` on the user's machine;
  player Settings → Torrent auto-detects `http://127.0.0.1:9091/health`. Free
  search endpoint `GET /api/torrents/search?id=movie-<tmdb>|tv-<tmdb>` returns
  Torrentio/Comet/StremThru/TPB/EZTV/YTS/Knaben releases (high-resolution remuxes first);
  the daemon handles streaming + local ffmpeg HLS remux.
- Optional debrid: `TORBOX_API_KEY`, `REALDEBRID_TOKEN`,
  `DEBRID_TARGET_QUALITY` (default 2160), `DEBRID_PREFER_REMUX` (default true),
  `DEBRID_INDEXERS` (`Name=URLPrefix,...`; defaults Torrentio + Comet + StremThru;
  ThePirateBay, EZTV, YTS and Knaben direct indexers are always queried by the free torrent
  search). With no keys the `debrid` resolver is skipped and the provider ledger
  does not show it. External subtitles need no key (OpenSubtitles v3 mirror).
- Frontend: `NEXT_PUBLIC_API_URL` (default `http://localhost:8080`).

---

## 8. Run & verify

```bash
# backend
cd backend
go test ./...
go run ./cmd/server

# web
cd apps/web
npx next dev          # http://localhost:3000
npx tsc --noEmit
npm run lint -- --quiet
npx next build

# open watch pages
http://localhost:3000/watch/movie-693134
http://localhost:3000/watch/tv-1396?season=1&episode=1
```

API checks:

```bash
curl 'http://localhost:8080/api/playback/movie-693134?title=Dune%3A+Part+Two&year=2024' | jq '{mode, n:(.sources|length), skipSegments, first:.sources[0]}'
curl -N 'http://localhost:8080/api/playback/events/movie-693134?title=Dune%3A+Part+Two&year=2024'
curl 'http://localhost:8080/api/playback/providers' | jq '.providers'
```

Latest verified snapshot (2026-12-22): Dune: Part Two → 21–27 live sources
depending on provider health; Breaking Bad S01E01 → 12–17 sources; NDJSON
emitted querying/ok/error lines for all 10 providers and a done plan in ~4–6 s
cold (cached thereafter). Verified through the local proxy: Cyneva Hexa Alpha
fMP4 (206 init/segment), Cyneva VidRock Nova PNG tsDa → 154 KB–1.68 MB
`video/mp2t`, Punkflix fMP4 disguised as `.jpg` (206), Movenerds relay variant
→ fMP4, NovaHD MPEG-TS, Movix MPEG-TS, PlayAPI TS, plus Punkflix/PlayAPI VTT
subtitles 200 `text/vtt` with CORS.

Latest verified snapshot (2026-12-23, cold in-memory caches): NDJSON first event
at 0.00–0.01 s; done in 2.83 s for Interstellar (21 sources / 51 subs, 48
external), 3.08 s for Breaking Bad S01E01 (22 sources), 2.10 s for Dune: Part
Two (39 sources / 74 subs), 2.85 s for Stranger Things S01E01 (21 sources / 149
subs). Stream proxy playlists: master 3.4 KB MISS 370–630 ms → HIT 0.6–0.8 ms
(`private, max-age=60`); Punkflix VOD variant 747 KB MISS 320 ms → HIT 0.5 ms
(`private, max-age=30`). External OpenSubtitles WebVTT 71 KB MISS 72–81 ms →
HIT 0.6 ms (`X-Subtitle-Cache`). Cached `/api/playback/{id}` responses return
in 9–15 ms.

---

### 8.1 Seasons, episodes, audio and captions

- **Title detail seasons**: `TitleDetails.seasonList` comes from TMDB TV details; the detail
  page renders a `SeasonEpisodes` section with season pills and an episode grid fetched from
  `/api/titles/{id}/seasons/{season}`. Each episode links to
  `/watch/{id}?season=<n>&episode=<n>`; stills use proxied TMDB w780 images.
- **Episode resume**: continue-watching entries store `season`/`episode`/`episodeKey` and link
  back to the exact episode; player eyebrow shows series year.
- **HLS audio**: hls.js audio renditions (`#EXT-X-MEDIA:TYPE=AUDIO`) are exposed in Settings →
  Audio with friendly language names; selection persists by language across source switches.
- **Anime audio**: AniLight returns separate Sub and Dub sources (Sub sorted first at equal
  quality) plus per-language subtitle tracks; pick Dub/Sub in the Source picker.
- **Subtitles**: all embedded tracks from the active source plus optional local VTT/SRT upload;
  caption toggle prefers English; selection is remembered by language/label and remapped when
  switching sources (e.g. AniLight Sub → Dub) instead of turning off.
- **Subtitles (multi-source)**: provider embedded subtitles from every working source plus
  OpenSubtitles v3 and SubSense external tracks are normalized (language/label cleanup,
  duplicate removal, English-first ordering, regional variants preserved) into one library
  shared by every source; external tracks are converted SRT→WebVTT by the backend proxy.
  Local `.vtt`/`.srt` upload still overrides as the custom track.
- **Anime sources**: AniLight (MP4 variants), Anikoto (MegaPlay HLS masters with decrypted
  sources and VTT captions, deduped Sub/Dub mirrors) and AniDap (multi-server sub/dub HLS with
  VTT captions) run in parallel for `anime-*` titles; normalized captions from all three are
  shared across every Sub/Dub source. Anikoto is prioritized after AniLight and before AniDap,
  and is the highest-scrape-success external anime adapter in the research sample (ok ≈ 0.89,
  play ≈ 0.77, 1080p AVC/AAC).
- **Sports data research (2026-12-22)**: ESPN's keyless scoreboard endpoints
  (`site.api.espn.com/apis/site/v2/sports/<sport>/<league>/scoreboard`) are used for a
  proper scores/fixtures feed (team logos, league names, live state/clock, scores) across
  Premier League, LaLiga, Serie A, Bundesliga, Ligue 1, UCL/UEL, ISL, NBA, NCAA Basketball,
  NFL, NCAA Football, NHL, MLB, F1, UFC and Big Bash cricket. Events are filtered to a
  -36h/+48h window, live games sorted first, and duplicate matchups are collapsed in favour
  of playable Nuvio streams. TheSportsDB's free key (`123`) works but is rate-limited and
  returns few events; WatchFooty's docs domain no longer resolves; StreamFree exposes a
  public keyless API with thumbnails/team logos (`streamfree.top/api/v1/streams?category=`)
  but only iframe embeds and intermittent resets; `yowmamasita/live-sports-public` is a
  self-hosted aggregator requiring a Turnstile solver for DaddyLive. Nuvio Live Sports is
  kept as the playable live-event source (Kaizu/Vavoo/DaddyLive/StreamFree/etc. mirrors);
  per-mirror probe on 49 streams found 28 playable and 19/25 events with at least one
  working mirror in the first two sources. Live-event resolution now probes the top 4
  mirrors (manifest → variant → first live segment) during the background warm/refresh
  and only publishes events with verified streams (cold cache serves immediately and
  warms verified results in the background). Channels resolve lazily without probes so
  opening a network stays responsive; the player fails over across its labelled mirrors.
  DamiTV (`damitv.st/papi/api/streams`) exposes an excellent public event/poster API with
  channel feeds, but its token-authenticated `messi.damitv.st` edge returned 403 from this
  network, so it is not used as a stream source; TimStreams embeds are XOR-obfuscated and
  Streamic/PPV.st were intermittent. Free ad-supported sports channels were added from
  public FAST playlists (IPTV-Scraper-Zilla): **Xumo** (42 sports entries), **Pluto TV**
  (194) and **Samsung TV Plus** (225) are filtered to `group-title` containing sport,
  deduped by name and merged (extra mirrors + artwork) with Famelack/IPTV channels. Sample
  probe: Pluto 8/8, Xumo 7/8 and Samsung 5/8 streams played; Tubi returned 403 from this
  network and was excluded. Opening a FAST channel whose upstream is a redirector
  (`jmp2.uk/...`) now works because the stream proxy resolves relative manifest URLs
  against the final redirected URL rather than the redirecting host. The sports page has a
  **Free sports TV** shelf (Xumo/Pluto/Samsung plus matching merged channels).
- **Sports page** (`apps/web/src/features/sports`): redesigned like the home page —
  a cinematic hero carousel of live events (auto-advancing, arrows/dots, Watch live),
  then shelves: **Live now** (playable events with artwork), **Top sports** channels
  (curated Sky/ESPN/DAZN/Eurosport/… priority), **Indian sports** (India-region/cricket/
  Kabaddi channels + live India/cricket events), **F1 & motorsport** (F1/racing channels +
  motorsport events), an **All sports channels** poster-card grid with search/country
  filters and Load more, and a **Scores & fixtures** section with sport category pills,
  ESPN scores/team badges and a full-bleed event backdrop behind the hero copy. Channel cards
  prefer Nuvio/IPTV artwork and fall back to monogram tiles. Nuvio live events carry
  resolved streams in `/api/sports` (wrapped by the proxy, zero-stream events filtered
  out); Nuvio channels resolve lazily via `GET /api/sports/streams?id=…`. Nuvio mirror
  labels (provider · channel · language · quality) are returned alongside URLs and shown
  in the player Source picker; English feeds are preferred and duplicate labels dropped.
  Per-mirror `behaviorHints.proxyHeaders` (UA/Referer/Origin) are carried into the signed
  stream proxy (DaddyLive/Willow segments need them). The snapshot cache is warmed at
  server startup and served stale-while-revalidate, so the page opens instantly while
  refresh happens in the background. Sports sources set `live: true` in the plan, so the
  player swaps the VOD seekbar and 10s skip buttons for a live rail with LIVE badge,
  behind-live indicator and Go live button; hls.js uses a 4s live sync window.

## 9. Known limitations / notes

- Rivo is 403 (session-gated); YeniMe/FlikHub origins hang/time out → circuit
  breaker opens and skips them.
- Movix has no verified TV endpoint (soft empty); CineJoy Light 2160p and some
  KKPhim/Cyneva entries return upstream 502/404; fallback handles.
- YeniMe returns DASH; current web player only plays HLS/MP4, so unsupported
  DASH sources are filtered.
- Provider subtitle endpoints from Cyneva/Movenerds returned 502 at probe and are
  excluded; working provider tracks (e.g. Punkflix/PlayAPI/AniLight/Anikoto/AniDap) plus
  OpenSubtitles v3 and SubSense external tracks are normalized and shared across sources.
  External candidates are ranked by release match (high-resolution/WEB-DL/BluRay above
  camera/HDTS/forced tracks) with English first and the best matching English alternatives
  immediately after; timing can still vary slightly by release, so pick another track or
  upload a local corrected subtitle if needed.
- Vuflix/CinePro (`chillflix.pw/api/cinepro`) and Vidout (`hdplay4u.net`) were probed on
  2026-12-24 but not added: Vuflix responses took 12–20 s and its health `play` rate is 0 in
  the research sample, while Vidout depends on obfuscated JS and low play reliability. Anikoto
  (Anikoto → MegaPlay) was selected instead as the reliable anime addition alongside
  Punkflix/AniLight/AniDap and the existing movie/TV providers.
- Some Nuvio mirrors return `503 {"error":"playback-unavailable","reason":"profile-capacity"}`
  when the free upstream profile is saturated; the player fails over across the
  other resolved mirrors. Nuvio stream ids validate `nuvio_sport_*`; metadata/catalog
  calls are cached 3 min and resolved stream lists 60 s.
- IPTV-org/Famelack channels can be geo-blocked or offline without server-side
  probing; failures fall back within a channel's stream list.
- Proxy token secret is per-process; backend restart invalidates issued proxy
  URLs (reload page to get a fresh plan). Plans cached 5 min per process.
- Local torrent streaming is opt-in via the loopback-only `torrentd` daemon on the
  user's machine (not the cloud backend); see [`REMUX_STREAMING.md`](REMUX_STREAMING.md).
- The default demo/preview player streams were removed; titles with no provider sources show
  an unavailable state instead of playing placeholder content.
- **Wrong-content guard**: the watch page passes the TMDB runtime hint (`runtime=` query) and
  the player validates `loadedmetadata` duration before accepting a source. Movies allow
  `max(6 min, 8%)` drift; series episodes allow `max(10 min, 20%)`. Sources whose runtime
  clearly differs are skipped with `runtime mismatch (X min vs Y min)` and auto-fallback
  continues; if every source fails the player shows “No playable sources” instead of random
  video. Verified with Manichitrathazhu (expected 169 min; PlayAPI/NovaHD served 37/10 min)
  and Cosmic Samson (expected 123 min; PlayAPI served 109 min).
- Vuflix (`chillflix.pw`) was removed from the resolver list: it returned identical placeholder
  `cinemeta`/advertise streams (4 s target-duration loop) for arbitrary/fake TMDB ids, which is
  exactly the class of mislabeled content the runtime guard is meant to prevent.
- CDNLiveTV fixture endpoint occasionally resets connections; the sports client retries three
  times and serves the last successful schedule from cache when possible.
- Remux/torrent streaming research (TorBox/Real-Debrid, Stremio addons, local
  libtorrent servers, ffmpeg remux, HDR/DV) is in [`REMUX_STREAMING.md`](REMUX_STREAMING.md);
  Phase 1 (optional TorBox/Real-Debrid `debrid` provider) is wired in
  `internal/debrid` and enabled via env keys.
- Catflix (`catflix.mov`) was researched (SvelteKit; Cap proof-of-work gated
  `edge.catflix.mov` API; Remux/HEVC Main 10 quality UI) but is not wired in
  because its source API requires solving Cap verification. Research notes are
  in `~/Documents/pstream-re/docs/34-catflix.md`.
- Plan JSON repeats the merged subtitle library on every source (340 KB–1 MB
  uncompressed, roughly 75% smaller with gzip); a plan-level shared subtitle list
  would shrink transfers but is not implemented yet.
- Web HLS tuning (`abrBandWidthUpFactor`, `maxBufferSize`, High quality
  `testBandwidth: false`) is verified by TypeScript and lint only; browser-side
  playback checks of the ABR profiles are still pending.
- `torrentd` remux uses 2 s fMP4 EVENT segments (unit-tested). A fresh live
  remux was not run on 2026-12-23 because free disk was below the daemon's 1 GiB
  startup reserve; run `df -h` and retry when space is available.
- VPN socket binding (`TORRENTD_INTERFACE`) is still unimplemented: `torrentd`
  listens on loopback only and `/health` reports `vpnBound:false`. Keep the OS
  VPN/kill switch active while torrenting.
