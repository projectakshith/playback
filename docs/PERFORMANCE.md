# Playback — Performance & Low-Bandwidth Architecture

This document covers everything implemented in **Playback** to keep scrolling, animations, page loads, and video playback smooth at 60/120fps while remaining fast and resilient on slow or metered connections (2G/3G/Save-Data).

---

## 1. Image Pipeline (Zero Quality Loss + Slow-Network Safe)

### Backend Image Proxy (`backend/internal/images/`)
All TMDB and AniList images are proxied through the Go backend so browsers never leak IPs upstream and repeat loads hit local memory instead of refetching upstream.

- **64 MiB In-Memory LRU Cache** ([`cache.go`](../backend/internal/images/cache.go))
  - Stores exact upstream bytes (zero recompression / zero quality loss).
  - Caches items up to `4 MiB` each for `24h`, evicting least-recently-used entries when total size exceeds `64 MiB`.
  - Sets `X-Image-Cache: HIT` or `MISS` on every response.
- **Immutable HTTP Caching & Conditional Requests** ([`proxy.go`](../backend/internal/images/proxy.go))
  - `Cache-Control: public, max-age=31536000, immutable` (TMDB/AniList asset hashes are content-addressed).
  - Preserves upstream `ETag` or computes a SHA-1 fallback `ETag`; returns `304 Not Modified` on matching `If-None-Match`.
  - Forwards `Content-Length` and supports `HEAD` requests without streaming the body.

### Smart Retina Slot Sizes ([`resolver.go`](../backend/internal/images/resolver.go), [`logos.go`](../backend/internal/tmdb/logos.go))
| UI Slot | Default Size | Slow-Network Step-Down (`Save-Data` / `2G` / `3G`) | Rationale |
| --- | --- | --- | --- |
| Poster card | `w500` | `w342` | Crisp on 2× Retina cards without oversized payloads |
| Landscape card | `w780` | `w500` | Matches ~2× Retina for ~340px wide cards |
| Hero backdrop | `w1280` | `w780` | 5–10× smaller than multi-MB `original` assets |
| Title logo | `w500` | `w500` | Avoids multi-MB `original` PNG downloads |
| Provider logo | `w154` | `w154` | Compact squircle/chip icons |
| Person profile | `h632` / `w300` | `h632` / `w300` | Sharp portrait grids |

### Connection-Aware Sizing ([`image-url.ts`](../apps/web/src/features/catalog/image-url.ts))
- Implemented via `useSyncExternalStore` with a server snapshot of `false` (always hydration-safe — SSR and initial client render match 100%).
- Leaves full Retina quality untouched on Wi-Fi / 4G / desktop.
- Steps down one TMDB slot size only when the browser explicitly reports `navigator.connection.saveData === true` or `effectiveType` in `{"slow-2g", "2g", "3g"}`.
- Wired into `MediaCard` and `CinematicBackdrop`.

### Progressive Loading & Missing Artwork Safety
- **Homepage hero** ([`cinematic-backdrop.tsx`](../apps/web/src/features/home/cinematic-backdrop.tsx), [`title-logo.tsx`](../apps/web/src/features/catalog/components/title-logo.tsx)):
  - Only slide `0` downloads eagerly with `fetchPriority="high"`.
  - Only the **next** slide prefetches after slide `0` finishes loading (with a `2.2s` fallback timer) instead of downloading all hero slides simultaneously on hard refresh.
  - Both backdrop and title logo stay hidden (`opacity: 0`) until `onLoad` completes, then fade in smoothly — preventing progressive scanline tearing.
- **Cards** ([`media-card.tsx`](../apps/web/src/features/catalog/components/media-card.tsx)):
  - `loading="lazy"`, `decoding="async"`, shimmer placeholder while fetching, and smooth opacity fade-in once decoded.
- **Empty `src` guards**: Every `<Image>` and `<video poster>` skips rendering when artwork URLs are empty, showing styled fallback cards instead of triggering browser re-downloads or console errors.

---

## 2. Ordered Loading Choreography (`/title/[id]`)

Implemented in [`title-scene.tsx`](../apps/web/src/features/catalog/components/title-scene.tsx) and [`title-details-sections.tsx`](../apps/web/src/features/catalog/components/title-details-sections.tsx) so critical assets never compete for bandwidth:

1. **Stage 1 (`0ms`)**: Title logo loads first (`priority`, `fetchPriority="high"`).
2. **Stage 2 (after logo `onLoad`, `450ms` safety valve)**: Hero backdrop mounts and fades in (`w1280`, `fetchPriority="high"`), then starts Ken Burns drift + cursor parallax.
3. **Stage 3 (after backdrop `onLoad`, `1400ms` safety valve)**: Below-the-fold sections (`Episodes`, `More to explore`, `Cast`, `Media`) unlock and fetch lazily with `loading="lazy" decoding="async"`.
4. **Stage 4 (`3000ms`)**: Muted looping YouTube trailer preview fades in cleanly over the hero.
5. **Parallel Background Track (`180ms`)**: Speculative playback resolve + initial video warmup runs quietly alongside the title page so **Watch now** is ready by the time the user clicks.

---

## 3. Instant Playback Preloading & Live Session Sharing

Implemented in [`playback-cache.ts`](../apps/web/src/features/player/playback-cache.ts) and [`player-view.tsx`](../apps/web/src/features/player/player-view.tsx):

- **Shared live SSE session store**:
  - Prefetch starts `/api/playback/events/{id}` (NDJSON/SSE progress stream, JSON fallback).
  - If the user navigates to `/watch/[id]` **mid-prefetch**, `PlayerView` subscribes directly to the already-running session — displaying live provider updates immediately without sending a duplicate request to backend providers.
  - Once resolved, live plans (never empty/unavailable responses) are cached in memory for `5 min`.
- **Initial media warmup (`warmInitialMedia`)**:
  - After the winning stream is selected, Playback warms only the lightweight start of the video into the browser HTTP cache:
    - **HLS**: Master `.m3u8` → first variant playlist → optional `#EXT-X-MAP` init segment → first media segment (`seg[0]`).
    - **MP4**: First `1.5 MiB` via `Range: bytes=0-1572863`.
  - Automatically skipped on `saveData`, `slow-2g`, and `2g` connections.
- **Hover intent**: Hovering **Watch now** or any **episode card** immediately triggers `prefetchPlaybackPlan` for that exact movie or episode.
- **Optimistic instant seeking** ([`custom-player.tsx`](../apps/web/src/features/player/custom-player.tsx)):
  - Pointer-capture click/drag scrubbing moves the played bar, thumb, and timestamp instantly before HLS finishes fetching the target segment.
  - Stale `onTimeUpdate` events from the previous playback position are ignored until `onSeeked` confirms the seek.
- **Adaptive bitrate & failover** ([`use-hls-player.ts`](../apps/web/src/features/player/use-hls-player.ts), [`bandwidth.ts`](../apps/web/src/features/player/bandwidth.ts)):
  - Connection-aware `hls.js` buffer limits, `abrEwmaDefaultEstimate`, `autoLevelCapping`, `capLevelToPlayerSize`, and a startup/stall watchdog that silently fails over to the next ranked source.

---

## 4. Streaming SSR, Compression & Router Caching

- **React `<Suspense>` streaming on `/`** ([`page.tsx`](../apps/web/src/app/page.tsx)):
  - Renders the hero, `Continue watching`, `Streaming in India`, `Top 10`, `From India`, and core shelves immediately once `fetchHomeFeed()` resolves.
  - Streams `DeferredRecommendations` (`Because you watched` / `More like`) and `DeferredAnimeShelf` (AniList) independently with compact `<SegmentLoader size="sm" />` fallbacks so slower upstream calls never block first paint.
- **Go gzip compression** ([`middleware.go`](../backend/internal/httpapi/middleware.go)):
  - `chi` `middleware.Compress(5)` compresses JSON API responses (~75% smaller payloads); skipped for the binary stream proxy route.
- **Next.js router cache** ([`next.config.ts`](../apps/web/next.config.ts)):
  - `experimental.staleTimes: { dynamic: 30, static: 300 }` keeps Back/Forward navigation instant with zero refetch flash.

---

## 5. Rendering & Animation Smoothness (60/120fps)

- **Zero-flash hero intro** ([`featured-hero.module.css`](../apps/web/src/features/home/featured-hero.module.css)): Pure CSS `@keyframes` run from frame 0 before React hydrates, eliminating SSR-to-hydration opacity flashes.
- **Compositor-only motion**: Removed heavy full-viewport `filter: blur(...)` entrance animations across cards, backdrops, and route transitions (keeping the lightweight focus-pull blur only on compact elements and preserving all UI `backdrop-filter` glass surfaces as designed).
- **Fixed ambient backdrop layer** ([`globals.css`](../apps/web/src/app/globals.css)): Ambient radial glows live on `body::before` (`position: fixed`) instead of `background-attachment: fixed`, avoiding scroll repaints.
- **`content-visibility: auto`** on off-screen homepage shelves (`media-shelf`, `tabbed-shelf`, `streaming-in-india`, `because-you-watched-shelf`) so layout and paint are skipped until shelves approach the viewport.
- **Off-screen hero pause** ([`cinematic-backdrop.tsx`](../apps/web/src/features/home/cinematic-backdrop.tsx)): `IntersectionObserver` pauses the ambient Ken Burns drift tween once you scroll past the hero.
- **Shared GPU-friendly loader** ([`segment-loader.tsx`](../apps/web/src/components/ui/segment-loader.tsx)): 8 slanted parallelogram segments animated purely with CSS keyframes (`prefers-reduced-motion` safe) used consistently across route loading, player buffering/resolving, sports, watchlist, search, episodes, and recommendations.
- **Auto slideshow safety** ([`featured-hero.tsx`](../apps/web/src/features/home/featured-hero.tsx)): Advances every `7s` with a synced progress indicator, automatically pausing on hover, focus, hidden tabs (`visibilitychange`), `prefers-reduced-motion`, or while the active slide is still loading.

---

## 6. Future Roadmap (High-ROI Next Steps)

| Upgrade | Expected Impact | Notes |
| --- | --- | --- |
| **Disk-backed image cache / Cloudflare CDN** | Persists cache across Go restarts; global edge hits | Put Cloudflare free tier in front of `/api/images/*` (headers are already `immutable`). |
| **Lossless/high-quality WebP or AVIF negotiation** | ~45–65% smaller image bytes | Only convert when `Accept` supports WebP/AVIF, tuned high quality (q82–88) to avoid visible artifacts. |
| **Bundle initial recommendations in `/api/app/home`** | Removes 1 server round-trip on `/` | Backend can pre-attach the first hero item's `related` slice directly. |
| **BlurHash / `w92` inline LQIP** | Instant colored frames at `0ms` | Return compact hash or data URI per title in feed JSON. |
| **Service Worker (PWA)** | Offline-resilient shell + instant repeat opens | Cache-first static assets & immutable images; stale-while-revalidate `/api/app/home`. |
| **Persisted provider rankings** | Faster cold stream resolution | Store EWMA latency & circuit breaker state in JSON/SQLite across backend restarts. |
| **Virtualization for long lists** | Lower DOM memory on mobile | Window large `Sports` channel lists and expanded `Cast` / `Search` grids. |
| **Speculation Rules API** | Near-zero navigation time in Chromium | Prerender hovered `/title/[id]` cards on fast desktop connections. |
