# torrentd — local BitTorrent streaming daemon

Runs on the user's machine (`127.0.0.1:9091` by default), streams selected
torrent files through HTTP Range with piece priorities, and can remux
MKV/HEVC/TrueHD releases into HLS fMP4 via local `ffmpeg`.

## Run

```bash
cd backend
go run ./cmd/torrentd
# optional
go run ./cmd/torrentd -addr 127.0.0.1:9091 -data-dir ~/.cache/playback-torrentd \
  -readahead-mb 64 -cache-bytes 8589934592 -max-connections 80
```

The Playback web player detects `/health` automatically and shows a **Torrent**
entry in Settings for movies/TV.

## API

- `GET /health` → `{ok,version,vpnBound,activeTorrents}`
- `POST /open` `{infohash|magnet, fileIdx?, title?, trackers?}` → torrent session
- `GET /torrents`, `GET /torrents/{id}`
- `POST /torrents/{id}/select` `{fileIdx}`
- `DELETE /torrents/{id}`
- `GET /stream/{id}/{fileIdx}` HTTP Range (206), `HEAD` supported
- `POST /remux` `{torrentId, fileIdx?, hevc?, startSeconds?}` → `{remux:{id,url,startSeconds,retainedStart,generatedEnd,finished,bytes}}` (ffmpeg HLS fMP4: video copy, audio AAC; requires ffmpeg on PATH)
- `GET /remux/{session}/status` → current retained and generated time ranges
- `GET /remux/{session}/{file}` playlist/segments (`master.m3u8`, `init.mp4`, `seg_*.m4s`)
- `DELETE /remux/{session}`

Security: HTTP binds loopback only; CORS restricted to configured origins
(`TORRENTD_ALLOWED_ORIGIN`); optional token (`TORRENTD_TOKEN`, header or query).
`TORRENTD_SEED=false` stops uploading once the selected file completes.

## Disk cache and seeking

| Setting | Default |
| --- | --- |
| `TORRENTD_CACHE_BYTES` | 4 GiB total for the piece and remux caches |
| `TORRENTD_REMUX_CACHE_BYTES` | One third of the total (maximum 2 GiB) |
| `TORRENTD_REMUX_RETENTION_SECONDS` | 120 seconds |
| `TORRENTD_READAHEAD_MB` | 64 MiB |

The daemon reduces the requested budget at startup when the cache volume has less than the requested space plus a 1 GiB free-space reserve. Restart the daemon after freeing space to increase the effective budget.

The piece cache uses LRU eviction during active downloads. Completion reports
resident verified bytes rather than the cumulative amount downloaded. The
remux cache retains a suffix of the EVENT playlist, bounded by both age in
media time and its shared byte budget. Temporary segment writes may briefly
exceed the byte budget; the cache is checked every 200 ms and the session is
stopped if even the newest segment cannot fit.

`startSeconds` is title-relative; `retainedStart` and `generatedEnd` are
session-relative. A seek outside that interval starts a fresh remux with its
own time zero. Evicted segments return HTTP 404. Idle remux sessions are
removed after ten minutes without access.

Remux output uses 2-second fMP4 segments (`-hls_time 2`, EVENT playlist).
Because ffmpeg is paced with `-re`, the first playable segment is ready in
about 2 seconds instead of 4, which also shortens the wait for seek restarts.

## VPN note

`TORRENTD_INTERFACE` socket binding is not implemented yet: peers currently see
the machine's normal public IP. The health endpoint reports `vpnBound:false`
and the player UI shows a warning. Bind the client to a VPN interface with a
kill switch until socket-level binding lands.
