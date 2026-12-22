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
  -readahead-mb 64 -cache-bytes 4294967296 -max-connections 80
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
- `POST /remux` `{torrentId, fileIdx?, hevc?}` → `{remux:{id,url}}` (ffmpeg HLS fMP4: video copy, audio AAC; requires ffmpeg on PATH)
- `GET /remux/{session}/{file}` playlist/segments (`master.m3u8`, `init.mp4`, `seg_*.m4s`)
- `DELETE /remux/{session}`

Security: HTTP binds loopback only; CORS restricted to configured origins
(`TORRENTD_ALLOWED_ORIGIN`); optional token (`TORRENTD_TOKEN`, header or query).
`TORRENTD_SEED=false` stops uploading once the selected file completes.

## VPN note

`TORRENTD_INTERFACE` socket binding is not implemented yet: peers currently see
the machine's normal public IP. The health endpoint reports `vpnBound:false`
and the player UI shows a warning. Bind the client to a VPN interface with a
kill switch until socket-level binding lands.
