# Remux & Torrent Streaming — Research and Implementation Plan

Snapshot 2026-12-22. This is the engineering reference for adding **remux-quality**
playback (4K UHD Blu-ray remux, HEVC/HDR10/Dolby Vision, TrueHD/DTS-HD/Atmos) to
Playback via debrid and/or local P2P streaming. It covers how the ecosystem
actually works (Stremio addons, TorBox, Real-Debrid, libtorrent/anacrolix),
what breaks in browsers, and the concrete path to implement it in this repo.

> Playback notes: **free torrent streaming is now wired end to end**:
> `GET /api/torrents/search` ranks releases from Torrentio/Comet/StremThru, TPB,
> EZTV, YTS and Knaben without any
> debrid key; `backend/cmd/torrentd` is the local disk-backed streaming daemon
> (piece priorities, HTTP Range, ffmpeg HLS remux); `apps/web/src/features/player/local-torrent.ts`
> + Settings → **Torrent** in the player detect the daemon, list releases and
> play a selected torrent (direct MP4 or local remux HLS). **Phase 1 debrid is also wired** as the optional `debrid` provider
> (`internal/debrid`, TorBox + Real-Debrid) alongside the scraped providers.
> It stays disabled unless `TORBOX_API_KEY` / `REALDEBRID_TOKEN` are set in
> `backend/.env`; see §4. Phase 2 (local P2P daemon) and Phase 3 (ffmpeg remux
> service for MKV/HEVC in the browser) remain plans.

---

## 1. What “remux” means technically

A remux is the **original encoded streams repackaged into a new container**,
never re-encoded:

| Property | Typical remux |
|---|---|
| Container | MKV (Matroska), sometimes MP4/fMP4 after server remux |
| Video | HEVC/H.265 10-bit (sometimes AVC or AV1), 4K 3840x2160, 40–100 Mbps |
| HDR | HDR10, HDR10+, Dolby Vision Profile 5 (streaming only) / Profile 7 (UHD BD, HDR10 base + EL) / Profile 8.1 (HDR10-compatible) |
| Audio | TrueHD Atmos 7.1, DTS-HD MA 7.1, DTS:X, E-AC-3 5.1, FLAC/Opus on some releases |
| Subtitles | PGS/SUP image subs, ASS/SRT text subs, often 10–30 language tracks |
| Size | 40–90 GB per film; ~3–8 GB per hour for TV |

Release-name tokens matter when ranking torrents:
`2160p/4K/UHD`, `REMUX`, `BluRay`, `WEB-DL`, `HDR10+`, `DV/DoVi`, `HEVC/H265/x265`,
`TrueHD`, `Atmos`, `DTS-HD MA`, `10bit`, `Hybrid`, `MULTI`.

---

## 2. The three ways to stream a torrent’s remux

### Route A — Debrid cached torrent (fast, seekable, recommended for the backend)

A debrid provider (TorBox, Real-Debrid, AllDebrid, Premiumize) already has the
torrent cached on its CDN. You send the infohash/magnet, it returns an
authenticated HTTPS URL to the file. No BitTorrent client runs in your app or
on your backend; the player does plain HTTP Range requests.

#### A1. Find candidate releases (Stremio addon JSON)

Stremio addons expose a simple JSON stream list keyed by IMDb id (and season/episode
for series). Live probes on 2026-12-22:

```text
GET https://torrentio.strem.fun/stream/movie/tt15239678.json
GET https://torrentio.strem.fun/stream/series/tt0903747:1:1.json
GET https://comet.feels.legal/stream/movie/tt15239678.json
```

Torrentio response (trimmed):

```json
{"streams":[{
  "name":"Torrentio\n4320p HDR",
  "title":"Dune: Part Two (2024) 4320p HDR Ai Upscale 7.1 Atmos+5.1 MultiDub/Sub MKV -Mesc\n... 💾 47.05 GB ⚙️ EXT",
  "infoHash":"00ea04ed2103da30ca83db62dbe5a3f5e6e5281c",
  "fileIdx":2,
  "behaviorHints":{"bingeGroup":"torrentio|4320p|HDR","filename":"Dune- Part Two (2024) ... mkv"}
}]}
```

Comet response is richer (it parses codecs/HDR/size for you):

```json
{"streams":[{
  "name":"[TORRENT🧲] Comet 2160p",
  "description":"📄 Dune Part Two 2024 Hybrid 2160p UHD Blu-ray Remux DoVi HDR10+ HEVC TrueHD 7.1 Atmos.mkv\n📹 hevc • DV • HDR10+ • 10bit | 🔊 Atmos • TrueHD • 7.1\n⭐ BluRay REMUX\n💾 64.3 GB 🔎 StremThru",
  "behaviorHints":{"filename":"Dune Part Two ... mkv","videoSize":69054203359},
  "infoHash":"e3be973683959813767e5a914a89c4d34dd564eb",
  "fileIdx":0,
  "sources":["dht:e3be973..."]
}]}
```

Follow-ups: Torrentio can be configured per provider/language via base64
config path; Comet/StremThru accept config segments; `stremthru.13377001.xyz`
wraps stores. In practice a resolver should:

1. Map TMDB title → IMDb id (`external_ids`), then fetch all indexers in parallel,
   capped to ~2 MiB and ~1600 streams each.
2. Parse `name` + `title`/`description` + `behaviorHints.filename`.
3. Extract resolution (`2160p`, `1440p`, `1080p`, `4k/uhd` → 2160), codec, HDR,
   audio, `REMUX`/`BluRay`, size.
4. Drop trailers/samples (`\b(trailer|sample)\b`), wrong season/episode names.
5. Deduplicate by `infoHash` (keep best release per hash), score and rank:

   P-Stream’s observed ranking (from `utils/torbox.ts`):

   ```text
   quality term:   q <= target ? q : target/2 - (q - target)/10
   score = qualityTerm + (q>0 && q<=target ? 10000 : 0)
         + 100000 if requested language matches
         + 1500 if raw + AVC (browser safe)
         + 50  if raw + AAC
         + 20  if WEB-DL/Blu-ray
         - 2000 if DV/3D
   ```

   For a remux-first mode, invert the preference: reward `REMUX`/`BluRay`/
   `TrueHD`/`Atmos`, penalize low-res, and prefer client-compatible codecs only
   for direct-play HTTP; otherwise route through TorBox `createstream` or a
   local ffmpeg remux.

#### A2. TorBox flow (endpoints from P-Stream’s `utils/torbox.ts`)

Base: `https://api.torbox.app/v1/api/` — auth header `Authorization: Bearer <API key>`.
Device OAuth: `https://torbox.app/oauth/device?app=...&code=...` (P-Stream does
`action:"start"`/`"poll"` through backend `/torbox`; API key can also be pasted).

1. **Cache probe** (batches of 60 hashes):

   ```http
   GET /torrents/checkcached?hash=<hash1,hash2,...>&format=list&list_files=true
   ```

   Returns cached torrents with file lists; match the wanted episode/title and
   resolution from filenames.

2. **Add uncached magnet** (only if you accept downloading it to TorBox):

   ```http
   POST /torrents/createtorrent
   Content-Type: multipart/form-data
   magnet=<magnet>&seed=1&allow_zip=false
   ```

   Poll `GET /torrents/mylist` (or torrent info) until downloaded.

3. **Get a direct original file URL** (raw remux):

   ```http
   POST /torrents/requestdl?token=<key>&torrent_id=<id>&file_id=<file_id>&zip_link=false
   → { "data": "https://<cdn>/<file>" }
   ```

   The CDN link supports Range requests. Check the MP4/MKV header if you need
   browser compatibility (H.264+AAC direct; HEVC/DV/AV1/VP9 need native player
   or fallback).

4. **Get TorBox-transcoded stream** (browser-friendly ladder 144→2160):

   ```http
   POST /stream/createstream?token=<key>&id=<torrent_id>&type=torrent&file_id=<file_id>&chosen_resolution_index=<idx>&chosen_audio_index=<idx>
   ```

   `chosen_resolution_index = [144,240,360,480,720,1080,1440,2160].filter(v<=targetQuality).length - 1`.
   Returns an HLS/MP4 delivery URL (P-Stream wraps it in signed `/torbox?play=<token>&part=0.mp4|m3u8`).

5. P-Stream’s resolve endpoint aggregates: `library` (40 ms), `listing` (48),
   `cache` (58), `filename` (66), `attachment` (72), `item` (78), `stream` (84),
   `direct` (90), 32 s resolve timeout, 180 hints in batches; rate limits
   128 concurrent / 3 per connection.

#### A3. Real-Debrid flow

Base: `https://api.real-debrid.com/rest/1.0/`, header `Authorization: Bearer <token>`.

```text
GET  /torrents/instantAvailability/{hash}        # cached check (may return empty)
POST /torrents/addMagnet        magnet=<magnet>  → {id}
POST /torrents/selectFiles/{id} files=all|0,1,2  # start cached download
GET  /torrents/info/{id}                         # status, files[], links[]
POST /unrestrict/link           link=<link>      → {download: "https://...", filename, filesize}
```

Then range-stream `download` directly (or through the app proxy to hide CORS/CDN
headers). Real-Debrid has account/API limits and cache varies by hash.

---

### Route B — Local P2P torrent streaming engine (no debrid)

Best when the torrent is public-domain/own/licensed and you want zero paid
provider. Architecture:

```text
Playback app ──HTTP Range──► local torrent daemon (127.0.0.1) ──BT──► swarm
                                   │ piece priorities / deadlines
                                   └─ file read from disk as pieces complete
```

**libtorrent (C++/Python):**

```python
h = ses.add_torrent(params)
h.set_sequential_download(True)
# for each file: set file priority; for seek: prioritize a window around the byte offset
# deadline is in ms from now; alert_when_available enables read_piece()
for piece in range(first_piece, first_piece + readahead_pieces):
    h.set_piece_deadline(piece, 1000 + (piece - first_piece) * 300,
                         lt.torrent_handle.alert_when_available)
```

Key details from libtorrent docs/forums:
- `sequential_download` just requests pieces in order; it is not enough for
  low-latency seeking.
- `set_piece_deadline` makes a piece time-critical; pieces in the read-ahead
  window should get deadlines (with `alert_when_available` / `read_piece_alert`).
- MP4 files with the `moov` atom at the end need the **last few MB prioritized
  first** (first 4 MiB + last 4 MiB is the Stremio server pattern).
- Always prioritize the exact byte window the HTTP `Range` request asks for;
  Stremio-style servers re-prioritize on every Range request.

**anacrolix/torrent (Go) — fits this repo’s backend language:**

```go
cl, _ := torrent.NewClient(nil)
t, _ := cl.AddMagnet(magnet)
<-t.GotInfo()                       // metadata ready
t.DownloadAll()
// pick target file; implement io.ReadSeeker over piece-completion offsets:
//   http.ServeContent(w, r, filename, modTime, reader)  // handles Range/206
// prioritize first/last metadata windows + requested Range window using
//   t.PrioritizePiece / piece priorities; block until needed pieces are complete
```

Ready-made references to study/copy:
- `anacrolix/torrent` — Go library, `NewReader` / piece priorities.
- `M0Rf30/stremio-server-go` (rivulet-engine) — Go replacement for Stremio’s
  closed `server.js`; file reader, piece-priority windows, Range handling.
- Stremio `server.js`/`stream-provider` architecture — HTTP Range server that
  re-prioritizes the torrent piece manager for exact requested bytes.
- `torrent-stream` (Node) / WebTorrent for prototypes.

**WebTorrent/browser-only P2P is not suitable for remux**: most trackers/peers
are TCP/uTP only; WebRTC peers are a small subset; MKV/HEVC/HDR cannot be
played natively in the browser anyway.

**Do not run the torrent daemon in a shared cloud backend** for copyrighted
content: the server IP is the swarm-visible peer. For legal content, run it on
the user’s machine/desktop app (localhost) and keep the cloud backend to
index/debrid orchestration.

---

### Route C — Stremio/Stremio-addon-like stack

Community stacks (r/StremioAddons, Stremio community addons) combine:
- catalog addon (TMDB/Cinemeta metadata) →
- stream addons (Torrentio, Comet, StremThru, MediaFusion) →
- player/streaming server: local P2P service or debrid (`TorBox`, `Real-Debrid`)
  and a web player.

For Playback, replicating only the stream-addon JSON lookup + debrid resolve
gives the same result without installing Stremio. Addons return JSON; cache
responses briefly (5–15 min) and never fetch 2+ MB per title synchronously
during plan resolution—do it in parallel with a short timeout and cache.

---

## 3. Playing remux files: codec/container matrix

| Client | Direct play remux? | Notes |
|---|---|---|
| **libmpv / mpv** (desktop app) | Best | MKV, HEVC 10-bit, HDR10/HDR10+/DV (most profiles), TrueHD/DTS-HD bitstream or decode, PGS/ASS subs, audio track switch |
| **AVPlayer / tvOS / macOS** (SwiftUI app) | Good with caveats | AVPlayer natively likes MP4/MOV/fMP4; MKV needs remux to fMP4/HLS; HEVC/HDR10/DV P5/P8 supported on capable hardware; TrueHD/DTS unsupported → convert/remux audio to E-AC-3/AAC; PGS subs unsupported |
| **Android Media3/ExoPlayer** | Good | MKV/HEVC/HDR mostly; TrueHD/DTS passthrough depends on device/AVR; DV P7 depends on device |
| **Chrome/Edge/Safari web** | Partial | Safari plays HEVC/HDR/AC3/EAC3 in fMP4/HLS on Apple hardware; Chrome desktop HEVC hardware dependent; TrueHD/DTS never; DV P5 can be black/washed without DV support; DV P7 falls back to HDR10 base layer in some players; PGS subtitles not supported |

**Dolby Vision profile quick map (from community/Emby/Plex findings):**
- **P5**: streaming-only, no HDR10 base layer → unsupported players show black/green/purple; avoid for web direct.
- **P7**: UHD Blu-ray remux, HDR10 base + enhancement layer → many players fall back to HDR10; Shield/Plex/Kodi handle it best.
- **P8.1**: HDR10-compatible single layer → safest DV profile for broad compatibility.

### Web playback: ffmpeg remux pipeline

For MKV remux files on web, do **video copy** and only convert audio/container:

```bash
# HLS fMP4: video bit-exact, audio converted to AAC (TrueHD/DTS cannot go in MP4)
ffmpeg -i "input.mkv" \
  -map 0:v:0 -map 0:a:0 \
  -c:v copy -tag:v hvc1 \
  -c:a aac -b:a 640k -ac 6 \
  -f hls -hls_time 4 -hls_playlist_type vod \
  -hls_segment_type fmp4 -hls_flags independent_segments+split_by_time \
  -hls_fmp4_init_filename init.mp4 out.m3u8

# extract a text subtitle track to WebVTT
ffmpeg -i "input.mkv" -map 0:s:0 -c:s webvtt subtitles_en.vtt
```

Notes:
- `-c:v copy` costs almost no CPU; seeking works if the encoder emitted closed
  GOPs/keyframes at segment boundaries (`split_by_time` + HLS handles this for
  most remuxes, but ffmpeg fragment-boundary timestamp quirks can need
  `-avoid_negative_ts make_zero` / `-start_at_zero`).
- Multiple audio tracks: emit one HLS `#EXT-X-MEDIA:TYPE=AUDIO` rendition per
  audio stream (each with its own FFmpeg output/playlist); label by language
  and codec; mark default.
- TrueHD/DTS-HD/FLAC/Vorbis can't be copied into MP4/fMP4; transcode either to
  E-AC-3 (better surround compatibility on Safari/Apple) or AAC (360–640 kbps).
- PGS/VobSub image subtitles can't become VTT without OCR; either burn in
  (re-encode video — expensive) or leave them for native clients; text
  SRT/ASS tracks can be extracted/converted.
- Dolby Vision: fMP4 can carry DV config boxes (`dvcC/dvvC`), but playback still
  depends on the display/OS decoder; P7 base layer plays as HDR10 on many
  players; P5 needs DV.
- Avoid `-c copy` to plain `.mp4` if audio is TrueHD/DTS or subs are PGS; use
  MKV directly with native players, or ffmpeg HLS remux.

**Direct H.264/AAC remux→MP4** (for browsers with H.264 hardware decode only):

```bash
ffmpeg -i input.mkv -map 0:v:0 -map 0:a:0 -c:v copy -c:a aac -b:a 384k \
  -movflags +faststart output.mp4
```

---

## 3.1 Free torrent search + local client contract (ready for torrentd)

- Backend `GET /api/torrents/search?id=movie-<tmdb>|tv-<tmdb>[&title=&year=&season=&episode=]&quality=2160&limit=40`
  (or `imdb=tt...&type=movie|tv[&title=&year=]`) resolves TMDB → IMDb, queries Torrentio/Comet/StremThru,
  direct TPB/EZTV, YTS (`movies-api.accel.li` for 4K/1080p movie torrents) and Knaben
  (`api.knaben.org/v1` title search for 4K remux/WEB-DL movies and episodes),
  and returns ranked JSON releases with `infoHash`, `fileIdx`, `filename`,
  `resolution`, `remux`, `bluray`, `dv`, `hdr10Plus`, `hevc`, `avc`, `truehd`,
  `atmos`, `dtshd`, `sizeGb`, `indexer`, `score`. Live: Dune: Part Two gives
  1,213 releases; top is 2160p UHD BluRay REMUX HEVC DoVi/TrueHD 66.4 GB.
- Frontend `local-torrent.ts` matches the torrentd prompt contract:
  `GET /health`, `POST /open`, `GET /torrents/{id}`, `POST /torrents/{id}/select`,
  `DELETE /torrents/{id}`, `GET /stream/{id}/{fileIdx}` (Range); base URL
  default `http://127.0.0.1:9091` (localStorage overrides `playback.torrentdUrl`).
- UI wiring implemented: Settings → Torrent detects torrentd health, lists top
  releases (free search endpoint), opens the selected infohash via local daemon,
  polls progress/speed/peers, plays direct MP4 when browser-compatible or calls
  local ffmpeg remux for MKV/HEVC/TrueHD, and cleans sessions on unmount. Debrid
  sources remain optional when keys are configured.
- Remux transport verified live with the CC-licensed Sintel torrent: Range 206
  from local daemon and ffmpeg HLS fMP4 (`master.m3u8` + `seg_*.m4s`) in <1s.
- Remux now emits 2 s fMP4 EVENT segments (`-hls_time 2`) to halve first-frame
  and seek-restart time under `-re` pacing. Covered by `go test ./internal/torrentd/...`;
  a fresh live remux was not run on 2026-12-23 because free disk was below the
  daemon's 1 GiB startup reserve.
- Remux failure diagnostics capture the real cause instead of always blaming
  ffmpeg: missing ffmpeg, torrent data not yet available, timeout before a
  segment, and a bounded ffmpeg stderr excerpt are reported separately. While a
  remux is starting, the Torrent panel shows buffering progress (MB downloaded,
  rate, peers) so stalls are visible instead of an unexplained spinner.
- Cache budgets were restored to the 4 GiB default (`TORRENTD_CACHE_BYTES`,
  with 4 GiB disk reserve); the remux segment budget is the default one-third
  share (about 1.43 GiB). `torrentd` was restarted on `127.0.0.1:9091` with this
  configuration.
- VPN caveat: `TORRENTD_INTERFACE` socket binding is still not implemented in
  the daemon and `/health` reports `vpnBound:false`, but the Torrent panel no
  longer shows the "VPN unbound (IP exposed)" status line. Use a VPN kill switch
  or OS-level interface binding before relying on BitTorrent privacy.

## 4. Concrete implementation plan for Playback

### Phase 1 — Debrid remux resolver (implemented as optional provider)

Implemented in `backend/internal/debrid`:
- `client.go` — optional `Resolver` (`Enabled()` only when credentials exist):
  TMDB id → IMDb (`tmdb.Client.ExternalIMDB`) → indexer search → rank → TorBox/RD.
- `indexer.go` + `direct_sources.go` + `extra_sources.go` — Torrentio/Comet/StremThru Stremio-addon JSON plus direct TPB, EZTV, YTS and Knaben indexers (fetch/parse/rank; works
  with `DEBRID_INDEXERS="Name=URLPrefix,..."` custom indexers; unit tested).
- `torbox.go` — `checkcached` → `createtorrent` → `mylist` wait → raw
  `requestdl` for browser-safe MP4 (`AVC/AAC`, no DV/HEVC/remux) or
  `stream/createstream` HLS for remux/HEVC/TrueHD releases.
- `realdebrid.go` — Real-Debrid disabled its `instantAvailability` cache probe
  in Nov 2024, so the resolver adds the magnet (`addMagnet` → `selectFiles` →
  short `torrents/info` poll → `unrestrict/link`), only for browser-safe direct
  MP4 releases, and deletes the torrent again if no links appear (uncached).
  RD’s 2026 filter gate can still reject some cached files at playback time.
- Priority: `debrid` is placed first for movies/TV when enabled; disabled
  resolvers are skipped silently (the frontend ledger shows Debrid only after
  the backend emits a query event for it).
- Env: `TORBOX_API_KEY`, `REALDEBRID_TOKEN`, `DEBRID_TARGET_QUALITY` (default
  2160), `DEBRID_PREFER_REMUX` (default true), `DEBRID_INDEXERS` (optional).
  TorBox device-code OAuth for a future settings UI: `GET /v1/api/user/auth/device/start?app=Playback`,
  then poll `POST /v1/api/user/auth/device/token` with `{"device_code": ...}`
  (code valid 10 min; free plan cannot complete; API key can also be pasted).
- Source labels: `Debrid · TorBox · 2160p · Remux · DoVi · HDR10+ · HEVC ·
  TrueHD/Atmos · 64.3 GB`; Quality field `2160p Remux`.
- Output URLs are wrapped by the existing signed `streamproxy`; runtime guard
  and source fallback still apply.
- Not yet covered: TorBox `createstream` needs a Pro plan (if rejected, source
  is skipped and next provider is used); Phase 3 ffmpeg remux will let RD /
  raw MKV remux play in the web player and native clients will direct-play.

### Phase 1 design details (reference)

1. **Config**: optional `TORBOX_API_KEY` (and/or `REALDEBRID_TOKEN`), `REMUX_ENABLED=true`,
   `INDEXER_BASES` list (Torrentio/Comet/StremThru), `PREFER_REMUX=true`.
   Keys live only in backend env/DB; never shipped to browser.
2. **New `internal/debrid` package**:
   - `indexer.go`: TMDB→IMDb lookup (already in TMDB details external IDs),
     fetch addon JSON for movie/series+season+episode, parse & rank streams
     (remux-aware scoring, resolution cap from request, language filter).
   - `torbox.go`: `checkcached` batches, `createtorrent` for uncached (optional),
     `requestdl` raw links, `createstream` transcoded ladder; retry/backoff and
     circuit breaker. `realdebrid.go` similar for RD.
   - Return `model.StreamSource` entries:
     `Type: "hls"` (TorBox createstream) or `"mp4"/"mkv"`,
     `Label: "TorBox · Remux · 2160p · DV/HDR10+ · TrueHD 7.1 · 64.3 GB"`,
     `Quality: "2160p Remux"`, raw URL wrapped by existing `streamproxy` with
     `Authorization` headers if needed (CDN links usually don't need headers).
3. **Playback wiring**: register a `DebridResolver` (implements
   `playback.SourceResolver`) in `NewServer`; expose it as `debrid` provider in
   the NDJSON provider list; skip for anime unless requested (or match AniList →
   IMDb/TMDB); share VTT subtitles from torrent files when available.
4. **Frontend**: Settings → **Remux / Torrent** panel:
   - connected provider status, target quality (2160/1440/1080/auto), prefer
     remux toggle, allow DV/HEVC.
   - source labels show codec/HDR/audio/size; quality chip shows actual playing
     level; existing runtime guard + fallback applies.
   - For direct MKV/HEVC sources on web, route through the ffmpeg remux endpoint
     below instead of handing raw MKV to `<video>`.
5. **Native players**: desktop (libmpv) / macOS (AVPlayer) add a "Direct" mode
   that plays the raw TorBox/RD URL or local P2P URL directly, preserving DV/
   TrueHD/DTS. AVPlayer requires fMP4/HLS remux with audio transcode.

### Phase 2 — Local torrent streaming daemon (own/licensed/public-domain)

1. Separate binary/module `cmd/torrentd` or desktop-embedded service using
   `anacrolix/torrent` (Go) or libtorrent bindings.
2. Endpoints on `127.0.0.1` only:
   - `POST /stream/open {magnet|torrentUrl, fileIdx}` → session id
   - `GET /stream/{id}/{filename}` → Range/206 with priority windows
   - `GET /stream/{id}/status` → progress, peers, ready bytes
3. Piece scheduler: first/last 4 MiB for MP4 moov, sequential download,
   deadline read-ahead 60–180 s, re-prioritize on seeks; pause seeding after
   completion if desired.
4. Playback frontend: Source picker entry `Local torrent · <filename>` only when
   the local daemon is detected (`http://127.0.0.1:<port>/health`); never route
   through the cloud backend.

### Local daemon cache and full timeline

The local daemon shares a 4 GiB default disk budget between verified torrent
pieces (LRU eviction) and HLS remux output. `TORRENTD_CACHE_BYTES` sets the total;
`TORRENTD_REMUX_CACHE_BYTES` reserves space for HLS, defaulting to one third of
the total up to 2 GiB. The effective cache budget is reduced at startup to
reserve 1 GiB of available disk space. `TORRENTD_REMUX_RETENTION_SECONDS` defaults
to 120 and `TORRENTD_READAHEAD_MB` defaults to 64. Remux output is paced at playback speed,
retains a bounded suffix, and may briefly exceed its cap during segment writes.

Remux uses 2-second fMP4 EVENT segments (`-hls_time 2`). Because FFmpeg is paced with
`-re`, the first playable segment is ready in about 2 seconds instead of 4, and a seek
that restarts the remux also resumes sooner. `POST /remux` still waits for the first segment
before responding, and the browser can seek within generated segments using local time.

The browser uses the title runtime for the seekbar. `POST /remux` accepts
`startSeconds` and returns a session with local timestamps; `GET
/remux/{session}/status` reports `retainedStart`, `generatedEnd`, `finished`,
and `bytes`. Logical title time is `startSeconds + video.currentTime`. Seeking
outside the retained/generated interval restarts FFmpeg at the target and
replaces the HLS source. Video stream copy limits seek accuracy to keyframes.

### Phase 3 — ffmpeg remux service

1. `internal/remux` manager: per-session work dir under temp, input from local
   file or downloaded debrid stream, output HLS fMP4 (`-c:v copy`, audio
   transcode optional per selected track), cache manifest while playing, kill
   processes on idle timeout.
2. API:
   - `POST /api/remux/session {sourceUrl, audioTrack?, subtitle?}` → `{sessionId, masterUrl}`
   - `GET /api/remux/{sessionId}/{file}` via existing stream proxy/signing.
3. Web player uses HLS with existing audio/subtitle menus (already supports
   audio tracks/subtitles); native apps can skip this and direct-play remux.

---

## 5. Risks / gotchas to design around

- **Wrong file/episode**: torrent packs contain many files; must match
  `fileIdx` + season/episode/title from `behaviorHints.filename` and TorBox
  `checkcached` file list; never just take file 0.
- **Remux size/bitrate**: 60–90 GB / 60–100 Mbps will stall typical home
  connections; default to 1080p WEB-DL or lower unless user opts into remux;
  use runtime validation + throughput data saver (already in player).
- **DV P5** in browsers → black/green frames; reject for web direct or force
  native player; P7 falls back to HDR10 on many clients.
- **TrueHD/DTS** cannot be delivered in MP4/HLS without transcode; plan audio
  transcode or native direct play.
- **Debrid cache** is per-hash and changes; always check cache first and keep
  results cached ~5–10 min; debrid rate limits and plan quota.
- **Indexer response size** ~0.3–0.8 MB per title; fetch in parallel with
  short timeouts (8–10 s) and cache; Torrentio/Comet endpoints can change
  domains/config.
- **CORS/headers**: CDN direct links usually allow Range; wrap through signed
  proxy when headers/CORS needed. Spoiler: TorBox links are bearer-token-like
  URLs — keep them server-side/ephemeral, not persisted in plans longer than
  the plan cache TTL.
- **Wrong audio/Chinese dub cases** seen with scraped providers: remux/debrid
  filename labels are more trustworthy than scraped provider metadata, and the
  runtime guard + file-name season/episode matching catches mismatches.

---

## 6. References

- libtorrent streaming docs: `sequential_download`, `set_piece_deadline`,
  `read_piece_alert` (`libtorrent.org/streaming.html`).
- Stremio streaming server architecture threads and Go clones
  (`M0Rf30/stremio-server-go`, `rivulet-engine`, Stremio `server.js` clones):
  Range → piece prioritization, first/last 4 MiB priority windows.
- TorBox API docs (`api-docs.torbox.app`): `torrents/checkcached`,
  `torrents/createtorrent`, `torrents/requestdl`, `stream/createstream`.
- Real-Debrid API docs (`api.real-debrid.com/rest/1.0`): `torrents/addMagnet`,
  `torrents/selectFiles`, `torrents/info`, `unrestrict/link`.
- Live indexer probes 2026-12-22: Torrentio (`torrentio.strem.fun`) ~323 KB for
  Dune: Part Two, Comet (`comet.feels.legal`) ~778 KB with 2160p UHD Blu-ray
  Remux DoVi HDR10+ HEVC TrueHD 7.1 stream.
- P-Stream TorBox implementation analysis: `pstream-re/docs/18-quality-and-4k.md`
  §4 and `docs/20-custom-player-and-playback.md`.
- Jellyfin transcoding/direct-play docs; FFmpeg fMP4/HLS muxer docs; Dolby
  Vision profile compatibility notes (Emby/HandBrake/Plex community).
