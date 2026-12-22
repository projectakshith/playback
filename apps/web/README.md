# Playback web

Next.js App Router frontend powered by the Go + Chi backend in `../../backend`.

## Local development

Start the Go backend (`http://localhost:8080`) with `TMDB_READ_TOKEN` configured in `backend/.env`, then run from the monorepo root:

```sh
pnpm install
pnpm dev
pnpm lint
pnpm typecheck
pnpm build
```

All catalog metadata, title logos, posters, backdrops, cast, and person profiles are served and proxied through the Go backend so client browsers never call TMDB directly.

## Motion

- Shared easing curves live in `src/components/motion/tokens.ts` (`cubic-bezier(0.65, 0, 0.35, 1)` and sine crossfade).
- The featured hero pairs a Steadicam depth-push transition with continuous Ken Burns drift, smoothed cursor parallax, and scrubbed scroll parallax.
- Opening a featured title uses a React shared-element `<ViewTransition>` to morph the title logo into the detail view.
- Reduced-motion preferences disable transitions and ambient motion automatically.


## Player

- `src/features/player/player-view.tsx` — asks the backend NDJSON progress
  endpoint, shows a live provider grid while resolving, then mounts the player.
- `src/features/player/use-hls-player.ts` — hls.js with bandwidth-aware ABR
  (data saver / auto / high quality), stall and startup watchdog, native MP4
  fallback, retries, resume position.
- `src/features/player/custom-player.tsx` — source chip + source picker with
  quality and `CC N`, auto-fallback preserving position, captions menu (shared
  provider VTT tracks + local upload), toast/banner errors.
- `src/features/player/bandwidth.ts` — persisted network mode + `navigator.connection`
  profiles.
- `src/features/player/continue-watching-store.ts` — localStorage progress with
  episode keys; resume on reopen and across source switches.

See [`../../docs/PLAYBACK.md`](../../docs/PLAYBACK.md) for the full playback
engine documentation.
