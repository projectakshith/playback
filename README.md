# Playback

A cross-platform streaming application that brings multiple media sources into a single experience.

## Project layout

| Directory | Planned stack |
| --- | --- |
| `apps/web` | React, TypeScript, Vite, TanStack Router and HLS.js |
| `apps/macos` | SwiftUI and AVPlayer |
| `apps/desktop` | Rust, GPUI and libmpv for Windows |
| `apps/android-tv` | Kotlin, Compose for TV and Media3 |
| `backend` | Hono, TypeScript, Cloudflare Workers and D1 |
| `packages/api-contract` | Shared OpenAPI specification |
| `packages/sdk-*` | API clients for each supported language |
| `packages/design-tokens` | Shared visual design values |

The backend aggregates supported providers, manages shared user data and resolves playback sources. Clients can also integrate providers directly when supported, and playback uses direct streams wherever possible.
