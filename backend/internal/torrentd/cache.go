package torrentd

import (
	"os"
	"strings"

	"github.com/anacrolix/missinggo/v2/filecache"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

// All torrents use the same resource provider and capacity pointer. The torrent
// scheduler understands the shared capacity and the disk cache evicts old pieces
// during writes, even while a movie is actively playing.
type pieceCache struct {
	storage.ClientImpl
	*filecache.Cache
}

func newPieceCache(root string, capacity int64) (*pieceCache, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	cache, err := filecache.NewCache(root)
	if err != nil {
		return nil, err
	}
	cache.SetCapacity(capacity)
	cache.TrimToCapacity()
	capacityFunc := func() (int64, bool) { return capacity, true }
	return &pieceCache{ClientImpl: storage.NewResourcePiecesOpts(cache.AsResourceProvider(), storage.ResourcePiecesOpts{Capacity: &capacityFunc}), Cache: cache}, nil
}

func (c *pieceCache) Close() error { c.TrimToCapacity(); return nil }

// A hash can occur in several pieces of the same file. Count the logical
// bytes covered by each verified hash, including only the file's overlap.
func residentV1Pieces(info *metainfo.Info, offset, length int64) map[string]int64 {
	if !info.HasV1() {
		return nil
	}
	pieces := make(map[string]int64)
	window := PiecesForRange(offset, length, 0, length, info.PieceLength)
	for i := window.Begin; i < window.End; i++ {
		piece := info.Piece(i)
		hash := piece.V1Hash().Unwrap().HexString()
		begin := max(piece.Offset(), offset)
		end := min(piece.Offset()+piece.V1Length(), offset+length)
		if end > begin {
			pieces[hash] += end - begin
		}
	}
	return pieces
}

func (m *Manager) residentBytesLocked(s *session) int64 {
	file := s.files[s.selected]
	if s.residentPieces == nil {
		// The canonical hashes for pure v2 pieces are managed by the library.
		// Avoid reporting a full cached file solely on stale completion state.
		return min(file.Length(), max(0, min(file.BytesCompleted(), m.cache.Info().Filled)))
	}
	var resident int64
	m.cache.WalkItems(func(item filecache.ItemInfo) {
		hash, ok := strings.CutPrefix(string(item.Path), "completed/")
		if ok && item.Size > 0 {
			resident += s.residentPieces[hash]
		}
	})
	return min(resident, file.Length())
}
