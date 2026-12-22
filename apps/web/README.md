# Playback web

Next.js App Router frontend. The catalog currently uses local sample metadata and artwork while provider integrations are developed.

From the monorepo root:

```sh
pnpm install
pnpm dev
pnpm lint
pnpm typecheck
pnpm build
```

## Demo artwork

Publicly available promotional images are used for the initial local design prototype. Artwork remains the property of its respective rights holders.

- Dune: Part Two — [HDQWalls](https://hdqwalls.com/dune-part-2-2024-wallpaper)
- Spider-Man: Brand New Day — [official Spider-Man Movie account](https://x.com/SpiderManMovie)
- The Batman — [UNILAD](https://www.unilad.com/film-and-tv/the-batmans-post-credit-scene-explained-20220307)
- Interstellar — [Production Service Network](https://www.productionservicenetwork.com/interstellar/)
- Severance — [Journal du Geek](https://www.journaldugeek.com/dossier/severance-pourquoi-faut-il-vous-replonger-dans-ce-thriller-dystopique/)
- The Bear — [Le Monde](https://www.lemonde.fr/culture/article/2023/08/15/the-bear-saison-2-sur-disney-ascese-et-sensualite-en-cuisine_6185451_3246.html)

### Title treatments and poster artwork

Title logos for Dune: Part Two, Spider-Man: Brand New Day, The Batman, and Interstellar are sourced from the [TMDB image library](https://www.themoviedb.org). The demo uses locally stored artwork; a future TMDB integration can fetch localized logos, posters and backdrops using the [movie images endpoint](https://developer.themoviedb.org/reference/movie-images).

Poster sources: [Dune](https://posteritati.com/poster/58766/dune-part-two-original-2024-us-one-sheet-movie-poster), [Spider-Man](https://spidermanbrandnewday.co.nz/), [The Batman](https://www.syfy.com/syfy-wire/the-biggest-news-from-dc-fandome-2021-the-batman-the-flash-first-looks-surprise-renewals), [Interstellar](https://www.gadgets360.com/entertainment/interstellar-movie-116771). Spider-Man featured backdrop: [Bright](https://www.bright.nl/nieuws/2068052/eerste-trailer-spider-man-brand-new-day-toont-hoe-vergeten-peter-de-draad-oppakt.html).
Additional series artwork: [Severance poster](https://www.flicks.co.nz/tv/severance-season-2/) and [The Bear poster](https://www.themoviedb.org/tv/136315-the-bear/images/posters) and [logo](https://www.themoviedb.org/tv/136315-the-bear/images/logos).

## Motion

The shared symmetric ease-in-out curve is defined in `src/components/motion/tokens.ts` and used by GSAP, Lenis, and CSS transitions. The featured backdrop transitions use small, preprocessed optical textures for a directional glide with a soft-focus crossfade. Full-screen frames use only opacity and transforms; the small title logo also animates its blur. Native scrolling and immediate artwork changes remain available under reduced-motion preferences. Opening a featured title also uses a React shared-element view transition to move the logo into its details layout, with the standard route animation as a fallback.

The four `*-transition.jpg` assets are derived from the existing demo backdrops with FFmpeg:

```sh
ffmpeg -i artwork.jpg -vf 'scale=720:-2:flags=lanczos,format=gbrp,gblur=sigma=11:steps=3,rgbashift=rh=5:bh=-5,format=yuvj420p' -frames:v 1 -q:v 1 artwork-transition.jpg
```
