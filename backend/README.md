# Playback Backend (Go + Chi)

Modular API server for **images**, **catalog metadata**, and **ranked feed rails**.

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
│   └── httpapi/
│       ├── server.go                # Router wiring & catalog loading
│       ├── middleware.go            # Compression, timeout, recovery, CORS
│       ├── respond.go               # JSON helper
│       ├── handlers_home.go         # /health, /api/app/home, /api/feed
│       ├── handlers_catalog.go      # /api/titles, /api/titles/{id}, /api/search
│       ├── handlers_images.go       # /api/images/tmdb & /api/images/anilist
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
