# Playback player implementation log

The web and macOS players share the Go playback-plan contract and maintain their own native controls. The UI uses Playback's existing surfaces, typography, and settings menus.

## Current capabilities

| Control | Web | macOS |
| --- | --- | --- |
| Quality | HLS adaptive/manual levels and network presets | AVFoundation adaptive HLS resolution cap; libmpv uses the selected source |
| Speed | Presets and custom 0.25–3× | Presets and custom 0.25–3× |
| Picture | Exposure and Original/Cinema/Vivid contrast and saturation presets | Exposure and the same presets; video properties in libmpv, display effects in AVFoundation |
| Zoom | Fit or fill the available viewport | Fit/fill via AVPlayerView or libmpv panscan |
| Ambient | Small, throttled video colour samples | Cached artwork-derived glow, avoiding per-frame GPU readback |
| Sleep | Off, 15m, 30m, 1h, end of title, custom minutes | Matching controls and custom minutes |
| Loop | Restarts VOD, including a fresh remux session if necessary | AVFoundation and libmpv loop; end-of-title sleep takes priority |
| Volume boost | User-gesture Web Audio gain, doubling the base volume | libmpv volume up to 200%; switches engines when needed |
| Screenshot | PNG at native video resolution when the media permits frame extraction | PNG from the active engine; chooses a save location |
| Stats | Dimensions, media bitrate, buffered seconds, frame drops, source and speed | Engine, dimensions, media/transfer bitrate, buffer, drops, FPS/decoder where reported |
| Shortcuts | Dedicated shortcut panel, including `Z` fill and `S` screenshot | Dedicated shortcut panel, including `Z`, `S`, seek, volume, subtitles |
| Source health | Quality-aware reliability ranking, cooldowns, per-title/series source memory and non-blocking preflight probes | Recent starts/failures and watchdog stalls; ranked source selection |
| HDR output | Browser-managed Auto or SDR limit where supported | Auto or libmpv BT.2390 SDR tone mapping |
| Auto next | Cancelable eight-second countdown to a confirmed next episode | Matching countdown and next-season handling |
| Seek previews | Cached playback frames and on-demand progressive MP4 previews | AVFoundation frame generation and local FFmpeg thumbnails |

## Implementation history

- **Initial web player:** HLS.js playback, quality and network controls, audio and subtitle tracks, seek shortcuts, fullscreen/PiP, exposure, source fallback, and resume history.
- **Local remux:** bounded media cache, logical full-title timeline, remux-aware seeking and progress, and subtitle offsets.
- **Native engine:** Swift AVFoundation plus dynamically loaded libmpv. Hardware-decoded generated 1080p and 4K HEVC MKV fixtures, including AC-3/TrueHD and an external SRT, played successfully. A backward-seek false stall was reproduced and fixed.
- **Shared player controls:** added picture presets, ambient glow, fit/fill, loops, custom timers and rates, volume boost, screenshots, diagnostics, and shortcut access. Live-only streams omit end-of-title timers and loop controls. Settings remain consistent with their platform's player design.
- **Streaming speed tuning:** hls.js profiles cap the forward buffer in bytes (`maxBufferSize`), tune `abrBandWidthUpFactor` per connection mode so ABR climbs quickly when bandwidth allows, and let High quality start at the ABR-estimated rung (`testBandwidth: false`). Server-side subtitle track/WebVTT caches, stream-proxy manifest caching, and bounded provider/subtitle waits shorten time to first frame.
- **Picture details and bar-aware zoom:** Settings → Picture shows the live frame resolution, aspect ratio and any baked-in black bars detected from sampled frames; Settings → Stats adds aspect ratio, black-bar shape and Fit/Zoom state. When Zoom to fill (`Z`) is on, detected baked-in letterbox/pillarbox bars are cropped with an extra scale and center correction so 2.39:1 content inside a 16:9 frame fills the screen too, while the default Fit mode preserves the source framing.
- **Stable stream selection:** quality is compared by the highest reachable rung under the current network cap, reliability evidence gates flaky sources, memory remembers the working provider/quality profile for a title and its series, and failover preserves position and fullscreen. Background preflight checks top candidates and warms only the likely pick before Play is clicked.
- **Reliable anime and clean subtitles:** Anikoto (AniList → Anikoto → MegaPlay HLS + VTT, with Sub/Dub mirror dedupe) joins AniLight and AniDap, and Punkflix is prioritized ahead of Cyneva. Provider and external subtitle tracks are normalized, deduplicated and ordered English-first (default before Signs/Honorifics/Forced/SDH variants, regional variants preserved) before being shared across every source.
- **High-resolution torrents and matching subtitles:** YTS (2160p/1080p movies) and Knaben (4K remux/WEB-DL title search) join Torrentio, Comet, StremThru, TPB and EZTV. SubSense now covers 15 languages in three parallel groups; external subtitle candidates are scored by release match (2160p/WEB-DL/BluRay/REMUX over HDTS/CAM/forced) and episode marker, with English and the best matching English alternatives on top.

## Implementation details and validation

- `apps/web/src/features/player/player-tools.ts` owns image capture, the opt-in audio gain graph, picture filters, and low-frequency ambient sampling. `player-stats.tsx` samples diagnostics only while the panel is visible. `custom-player.tsx` integrates the controls with existing source and remux lifecycle.
- Web screenshot and video colour extraction depend on the browser's media frame access. Restricted frames gracefully leave capture unavailable or use the theme's ambient tint. Picture presets adjust colour and contrast, not AI upscaling.
- Verified `npm run typecheck` and `npm run lint -- --quiet` from `apps/web`. The native player is built and tested in the separate `playback-macos` repo, whose `docs/PLAYER_FEATURES.md` records the native platform details. Long-duration network playback, browser-specific media capture, and live frame pacing are still open verification items.

## Source health, memory, preflight, HDR, auto-next and seek previews

- `source-quality.ts` normalizes labels such as `3840x2160 H264`, `4K`, `1080p Full HD (2.9 Mbps)` and `Auto H264` into height/tier/bitrate fingerprints. Unknown quality is treated as unproven, not as top quality.
- `stream-memory.ts` (localStorage `playback:stream-memory:v1`, 30-day TTL) remembers the source profile that actually reached playback per title/episode and a series profile for next episode. URLs are never stored; new plans are matched by provider, transport and normalized quality/release lane. Resume entries also include the last played source profile.
- `source-health.ts` (localStorage `playback:source-health:v2`, 7-day TTL, 64 providers / 160 source profiles) records observed starts, startup latency, hard failures, stalls longer than two seconds and the observed ladder from probes or hls.js `MANIFEST_PARSED`. Scores decay over time and smooth toward the provider prior. Hard failures start a 10-minute per-source cooldown that doubles on repeated failures up to 6 hours; an explicit manual selection clears it. Demo and torrent sessions are excluded, and runtime-mismatch content rejections do not poison reliability.
- `source-preflight.ts` runs after a plan resolves (or is read from cache): it probes 2–6 top candidates with concurrency 1–3 depending on connection mode, records manifest/media-playlist readiness, latency and ladder in memory (10-minute TTL), and warms only the currently best candidate's init segment + first media segment (or first 1.5 MiB of an MP4) into the browser HTTP cache. It skips live, demo, torrent, save-data and 2g/slow-2g cases and reruns at most every 2 minutes per target. Playback never waits for it.
- Ranking prefers the highest reachable rung under the active network cap; reliability can veto sources with negative evidence, cooldowns defer failed sources, and a remembered working profile wins ties. Once a source produces its first frame it is pinned by source id so plan refreshes, profile changes or new candidates cannot switch it mid-playback.
- Failover records the failure/stall, tries an in-place HLS reload or stall recovery first, waits for connectivity instead of blaming sources when offline, and caps automatic switches at 3 per 10 minutes. The logical playback position is carried across switches even if the failed source never produced a frame, and fullscreen is restored on the stable player container if the browser drops it while replacing media. Background-tab time is ignored by stall detection.
- `next-episode.ts` uses the season catalog and release dates, including the first available episode of the following season. `NextEpisodePrompt` gives eight seconds to cancel or advance immediately. Loop and end-of-title sleep take priority. The automatic-next preference persists across episodes. Anime titles without a confirmed episode catalog cannot auto-advance.
- `seek-preview.ts` samples frames every four seconds during ordinary playback, with a 72-frame cache. A stationary hover can request a progressive MP4 frame after 280 ms, with one secondary media element and a five-second timeout. Unvisited HLS ranges and browser-restricted frames retain the time label. The preview toggle persists.
- HDR output uses the standard CSS `dynamic-range-limit: standard` option when supported by the browser. Auto delegates video output to the browser. Safari/WebKit and other compatible browser implementations manage the SDR rendering; actual HDR presentation is display- and browser-dependent.
- TypeScript, ESLint and the production Next.js build pass. Pure selection/memory/cooldown checks were also run against the compiled modules. Real-world HDR output, full-range HLS previews, Safari fullscreen failover and end-to-end episode handoff with a live catalog remain verification items.
