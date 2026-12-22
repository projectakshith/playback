package torrentd

import (
	"context"
	"sort"
	"time"

	"github.com/anacrolix/torrent"
)

func (m *Manager) sampleLoop() {
	defer m.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case now := <-ticker.C:
			m.mu.Lock()
			for _, s := range m.sessions {
				stats := s.t.Stats()
				d, u := stats.BytesReadData.Int64(), stats.BytesWrittenData.Int64()
				if seconds := now.Sub(s.lastSample).Seconds(); seconds > 0 {
					s.downloadRate = int64(float64(max(0, d-s.lastDown)) / seconds)
					s.uploadRate = int64(float64(max(0, u-s.lastUp)) / seconds)
				}
				s.lastSample, s.lastDown, s.lastUp = now, d, u
				if !m.cfg.Seed && s.selected >= 0 && !s.uploadStopped && m.residentBytesLocked(s) >= s.files[s.selected].Length() {
					s.t.DisallowDataUpload()
					s.uploadStopped = true
				}
			}
			m.mu.Unlock()
		}
	}
}

func (m *Manager) snapshotLocked(s *session) TorrentInfo {
	stats := s.t.Stats()
	name := s.title
	if name == "" {
		name = s.t.Name()
	}
	out := TorrentInfo{ID: s.id, InfoHash: s.t.InfoHash().HexString(), Name: name, SelectedFile: s.selected,
		Files: append([]FileInfo{}, s.fileInfo...), Status: Status{State: "metadata", Peers: stats.TotalPeers,
			ConnectedPeers: stats.ActivePeers, Seeds: stats.ConnectedSeeders, DownloadRate: s.downloadRate, UploadRate: s.uploadRate}}
	if s.selected >= 0 {
		file := s.files[s.selected]
		out.Status.TotalBytes = file.Length()
		out.Status.BytesCompleted = m.residentBytesLocked(s)
		if file.Length() > 0 {
			out.Status.Progress = float64(out.Status.BytesCompleted) / float64(file.Length())
		}
		out.Status.State = "streaming"
		if out.Status.BytesCompleted == out.Status.TotalBytes {
			out.Status.State = "complete"
		}
	}
	return out
}

func (m *Manager) List() []TorrentInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]TorrentInfo, 0, len(m.sessions))
	for _, s := range m.sessions {
		result = append(result, m.snapshotLocked(s))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (m *Manager) Get(id string) (TorrentInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return TorrentInfo{}, ErrNotFound
	}
	return m.snapshotLocked(s), nil
}

func (m *Manager) Select(id string, index int) (TorrentInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return TorrentInfo{}, ErrNotFound
	}
	if s.selected < 0 {
		return TorrentInfo{}, ErrConflict
	}
	if _, err := SelectVideo(s.fileInfo, &index); err != nil {
		return TorrentInfo{}, err
	}
	if index != s.selected {
		m.selectLocked(s, index)
	}
	return m.snapshotLocked(s), nil
}

func (m *Manager) selectLocked(s *session, index int) {
	// Old Range readers stop when the client switches files. Their independent
	// reader priorities are released when the handlers close the readers.
	s.cancelReads()
	s.readCtx, s.cancelReads = context.WithCancel(s.ctx)
	for piece := range s.priorities {
		s.t.Piece(piece).SetPriority(torrent.PiecePriorityNone)
	}
	clear(s.priorities)
	s.selected = index
	file := s.files[index]
	s.residentPieces = residentV1Pieces(s.t.Info(), file.Offset(), file.Length())
	pieceLength := s.t.Info().PieceLength
	header := min(headerBytes, max(pieceLength, m.cfg.PieceCacheBytes()/8))
	windows := []PieceWindow{
		PiecesForRange(file.Offset(), file.Length(), 0, header, pieceLength),
		PiecesForRange(file.Offset(), file.Length(), max(0, file.Length()-header), header, pieceLength),
	}
	for _, window := range windows {
		for i := window.Begin; i < min(window.End, s.t.NumPieces()); i++ {
			if _, exists := s.priorities[i]; !exists {
				s.t.Piece(i).SetPriority(torrent.PiecePriorityHigh)
				s.priorities[i] = struct{}{}
			}
		}
	}
	if s.uploadStopped {
		s.t.AllowDataUpload()
		s.uploadStopped = false
	}
}

func (m *Manager) File(id string, index *int) (FileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return selectedFile(m.sessions[id], index)
}

func selectedFile(s *session, index *int) (FileInfo, error) {
	if s == nil {
		return FileInfo{}, ErrNotFound
	}
	if s.selected < 0 {
		return FileInfo{}, ErrConflict
	}
	if index != nil {
		if *index < 0 || *index >= len(s.fileInfo) {
			return FileInfo{}, ErrNotFound
		}
		if *index != s.selected {
			return FileInfo{}, ErrConflict
		}
	}
	return s.fileInfo[s.selected], nil
}
