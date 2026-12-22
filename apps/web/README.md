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
