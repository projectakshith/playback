package torrentd

import (
	"fmt"
	"net/url"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
)

func requestSpec(req OpenRequest) (*torrent.TorrentSpec, error) {
	if len(req.Title) > 512 || len(req.Magnet) > 16*1024 || len(req.Trackers) > 64 || (req.FileIdx != nil && *req.FileIdx < 0) || (req.Magnet == "" && req.InfoHash == "") {
		return nil, fmt.Errorf("%w: expected a magnet or a 40-character infohash", ErrInvalid)
	}
	var hash metainfo.Hash
	if req.InfoHash != "" {
		if err := hash.FromHexString(req.InfoHash); err != nil || hash.IsZero() {
			return nil, fmt.Errorf("%w: invalid infohash", ErrInvalid)
		}
	}
	magnet := req.Magnet
	if magnet == "" {
		magnet = "magnet:?xt=urn:btih:" + hash.HexString()
	}
	spec, err := torrent.TorrentSpecFromMagnetUri(magnet)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid magnet", ErrInvalid)
	}
	if req.InfoHash != "" && spec.InfoHash != hash {
		return nil, fmt.Errorf("%w: magnet and infohash disagree", ErrInvalid)
	}
	// The interface accepts magnets and tracker URLs, not local paths or extra
	// metainfo source URLs. Peer discovery uses the torrent protocol.
	spec.Sources = nil
	spec.Webseeds = nil
	spec.PeerAddrs = nil
	for _, tracker := range req.Trackers {
		spec.Trackers = append(spec.Trackers, []string{tracker})
	}
	var trackerCount int
	for _, tier := range spec.Trackers {
		for _, raw := range tier {
			trackerCount++
			u, err := url.Parse(raw)
			if trackerCount > 64 || len(raw) > 2048 || err != nil || u.Host == "" || (u.Scheme != "udp" && u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "ws" && u.Scheme != "wss") {
				return nil, fmt.Errorf("%w: invalid tracker URL", ErrInvalid)
			}
		}
	}
	spec.DeferStorageOpen = true
	return spec, nil
}
