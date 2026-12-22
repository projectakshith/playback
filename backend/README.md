# Playback Backend (Go + Chi)

Modular API server for **images**, **catalog metadata**, **ranked feed rails**, and the **playback engine** (provider adapters, health circuits, signed stream proxy).

## Structure

```text
backend/
├── cmd/server/main.go               # Server entrypoint & graceful shutdown
├── internal/
│   ├── config/config.go             # Env-based runtime configuration
│   ├── model/media.go               # Shared API & image-slot structs
│   ├── images/
│   │   ├── resolver.go              # TMDB/AniList slot URL builder & validation
│   │   ├── proxy.go                 # Privacy-safe SSRF-guarded image proxy
│   │   └── images_test.go
│   ├── catalog/
│   │   ├── seed.go                  # Local fallback catalog
│   │   └── filter.go                # Shared query/kind/genre filtering
│   ├── tmdb/
│   │   └── client.go                # Optional server-side TMDB client + TTL cache
│   ├── feed/
│   │   ├── score.go                 # Bayesian + popularity + recency ranking
│   │   ├── shuffle.go               # Deterministic daily-seeded shuffle
│   │   ├── shelves.go               # Home, paginated feed & related builders
│   │   └── rank_test.go
│   ├── playback/
│   │   ├── request.go               # ParseTitleID (movie-<tmdb>/tv-<tmdb>, hints)
│   │   ├── service.go               # Fan-out, priority merge, shared subs, live plan cache, progress events
│   │   └── health.go                # Circuit breaker + EWMA latency
│   ├── providers/
│   │   ├── client.go                # Shared HTTP client/JSON guards
│   │   ├── cyneva.go, punkflix.go, playapi.go, movenerds.go, novahd.go,
│   │   ├── vuflix.go, movix.go, rivo.go, yenime.go
│   ├── streamproxy/
│   │   ├── proxy.go                 # Signed token relay, upstream headers, manifest/PNG handling
│   │   ├── rewrite.go               # Recursive HLS URI/line rewriting
│   │   ├── unwrap.go                # PNG tsDa/TSDA → MPEG-TS
│   │   └── proxy_test.go
│   └── httpapi/
│       ├── server.go                # Router wiring & catalog loading
│       ├── middleware.go            # CORS; timeout/compress skipped for /api/playback/proxy
│       ├── respond.go               # JSON helper
│       ├── handlers_home.go         # /health, /api/app/home, /api/feed
│       ├── handlers_catalog.go      # /api/titles, /api/titles/{id}, /api/search
│       ├── handlers_images.go       # /api/images/tmdb & /api/images/anilist
│       ├── handlers_playback.go     # plan, NDJSON events, provider health, proxy route
│       └── server_test.go
├── .env.example
├── go.mod
└── go.sum
```

## Run locally

```sh
cd backend
go run ./cmd/server
```

Listens on `http://localhost:8080` by default. Copy `.env.example` and set `TMDB_READ_TOKEN` (or `TMDB_API_KEY`) to pull live TMDB trending metadata server-side; without a key, it automatically serves the curated local Playback catalog.

## Tests

```sh
cd backend
go test ./...
```


## Playback API

```text
GET /api/playback/{id}?title=&year=&season=&episode=   # PlaybackPlan JSON
GET /api/playback/events/{id}?…                       # NDJSON provider progress + done plan
GET /api/playback/providers                           # provider health / circuit snapshot
GET|HEAD /api/playback/proxy?t=<signed>               # header-aware media relay
```

Full architecture, provider matrix, proxy mechanics, frontend behavior, and
limitations: [`../docs/PLAYBACK.md`](../docs/PLAYBACK.md).
