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
