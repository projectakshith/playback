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
| Source health | Recent startup/failure and buffering history; ranked source selection | Recent starts/failures and watchdog stalls; ranked source selection |
| HDR output | Browser-managed Auto or SDR limit where supported | Auto or libmpv BT.2390 SDR tone mapping |
| Auto next | Cancelable eight-second countdown to a confirmed next episode | Matching countdown and next-season handling |
| Seek previews | Cached playback frames and on-demand progressive MP4 previews | AVFoundation frame generation and local FFmpeg thumbnails |

## Implementation history

- **Initial web player:** HLS.js playback, quality and network controls, audio and subtitle tracks, seek shortcuts, fullscreen/PiP, exposure, source fallback, and resume history.
- **Local remux:** bounded media cache, logical full-title timeline, remux-aware seeking and progress, and subtitle offsets.
- **Native engine:** Swift AVFoundation plus dynamically loaded libmpv. Hardware-decoded generated 1080p and 4K HEVC MKV fixtures, including AC-3/TrueHD and an external SRT, played successfully. A backward-seek false stall was reproduced and fixed.
- **Shared player controls:** added picture presets, ambient glow, fit/fill, loops, custom timers and rates, volume boost, screenshots, diagnostics, and shortcut access. Live-only streams omit end-of-title timers and loop controls. Settings remain consistent with their platform's player design.
- **Streaming speed tuning:** hls.js profiles cap the forward buffer in bytes (`maxBufferSize`), tune `abrBandWidthUpFactor` per connection mode so ABR climbs quickly when bandwidth allows, and let High quality start at the ABR-estimated rung (`testBandwidth: false`). Server-side subtitle track/WebVTT caches, stream-proxy manifest caching, and bounded provider/subtitle waits shorten time to first frame.

## Implementation details and validation

- `apps/web/src/features/player/player-tools.ts` owns image capture, the opt-in audio gain graph, picture filters, and low-frequency ambient sampling. `player-stats.tsx` samples diagnostics only while the panel is visible. `custom-player.tsx` integrates the controls with existing source and remux lifecycle.
- Web screenshot and video colour extraction depend on the browser's media frame access. Restricted frames gracefully leave capture unavailable or use the theme's ambient tint. Picture presets adjust colour and contrast, not AI upscaling.
- Verified `npm run typecheck` and `npm run lint -- --quiet` from `apps/web`. The native player is built and tested in the separate `playback-macos` repo, whose `docs/PLAYER_FEATURES.md` records the native platform details. Long-duration network playback, browser-specific media capture, and live frame pacing are still open verification items.

## Source health, HDR, auto-next and seek previews

- `source-health.ts` records observed startup latency, failed playback and stalls longer than two seconds. The local history is capped at 64 provider/transport entries and expires after seven days. Source ordering uses recent observations with a neutral starting score for unfamiliar sources. Demo and dynamically created torrent sessions are excluded. No separate availability requests are issued by the health feature.
- `next-episode.ts` uses the season catalog and release dates, including the first available episode of the following season. `NextEpisodePrompt` gives eight seconds to cancel or advance immediately. Loop and end-of-title sleep take priority. The automatic-next preference persists across episodes. Anime titles without a confirmed episode catalog cannot auto-advance.
- `seek-preview.ts` samples frames every four seconds during ordinary playback, with a 72-frame cache. A stationary hover can request a progressive MP4 frame after 280 ms, with one secondary media element and a five-second timeout. Unvisited HLS ranges and browser-restricted frames retain the time label. The preview toggle persists.
- HDR output uses the standard CSS `dynamic-range-limit: standard` option when supported by the browser. Auto delegates video output to the browser. Safari/WebKit and other compatible browser implementations manage the SDR rendering; actual HDR presentation is display- and browser-dependent.
- TypeScript and ESLint validation pass. Real-world HDR output, full-range HLS previews and end-to-end episode handoff with a live catalog remain verification items.
