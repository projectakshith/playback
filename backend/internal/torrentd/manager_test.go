package torrentd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

// Exercise the actual library's verified Range reader with fixture data already
// on disk. Metadata is injected locally; no listeners, trackers, DHT, or seeds
// are used by this test.
func TestManagerOfflineRange(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "fixture")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	video := bytes.Repeat([]byte("0123456789abcdef"), int(10*MiB)/16)
	for name, data := range map[string][]byte{"big.mp4": video, "small.mkv": []byte("small video fixture"), "note.txt": []byte("not a video")} {
		if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	info := metainfo.Info{PieceLength: MiB}
	if err := info.BuildFromFilePath(source); err != nil {
		t.Fatal(err)
	}
	encoded, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	meta := metainfo.MetaInfo{InfoBytes: encoded}
	spec, err := torrent.TorrentSpecFromMetaInfoErr(&meta)
	if err != nil {
		t.Fatal(err)
	}
	spec.DeferStorageOpen = true
	cfg := Config{Addr: "127.0.0.1:0", DataDir: filepath.Join(root, "cache"), MaxConnections: 4, CacheBytes: 64 * MiB, ReadaheadBytes: MiB, DisableDHT: true}
	m, err := newManager(cfg, nil, offlineClient)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	fixture, err := storage.NewClient(m.storage).OpenTorrent(context.Background(), &info, spec.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	combined := append(append(append([]byte{}, video...), []byte("not a video")...), []byte("small video fixture")...)
	for i := 0; i < info.NumPieces(); i++ {
		p := info.Piece(i)
		piece := fixture.Piece(p)
		if _, err := piece.WriteAt(combined[p.Offset():p.Offset()+p.Length()], 0); err != nil {
			t.Fatal(err)
		}
		if err := piece.MarkComplete(); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opened, err := m.openSpec(ctx, OpenRequest{}, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(opened.Files) != 3 || opened.Files[opened.SelectedFile].Length != int64(len(video)) {
		t.Fatalf("unexpected selection %+v", opened)
	}
	m.mu.Lock()
	s := m.sessions[opened.ID]
	prios := len(s.priorities)
	filePriority := s.files[opened.SelectedFile].Priority()
	m.mu.Unlock()
	if prios != 8 || filePriority != torrent.PiecePriorityNone {
		t.Fatalf("selected %d pieces, file priority %v", prios, filePriority)
	}
	// Reads are independent, and a near-end seek does not need earlier bytes.
	for _, start := range []int64{5, 9*MiB + 7} {
		r, err := m.Reader(ctx, opened.ID, opened.SelectedFile, start, 32)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil || !bytes.Equal(got, video[start:start+32]) {
			t.Fatalf("range %d = %q, %v", start, got, err)
		}
	}
	var small int
	for _, f := range opened.Files {
		if f.IsVideo && f.Index != opened.SelectedFile {
			small = f.Index
		}
	}
	if _, err := m.Select(opened.ID, small); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Reader(ctx, opened.ID, opened.SelectedFile, 0, 1); err != ErrConflict {
		t.Fatalf("old selection not rejected: %v", err)
	}
	if err := m.Delete(opened.ID); err != nil {
		t.Fatal(err)
	}
	if len(m.List()) != 0 {
		t.Fatal("session not dropped")
	}
}

func offlineClient(c *torrent.ClientConfig) {
	c.DisableTCP = true
	c.DisableUTP = true
	c.NoDHT = true
	c.DisableTrackers = true
	c.DisableWebtorrent = true
	c.DisableWebseeds = true
	c.DialForPeerConns = false
	c.AcceptPeerConnections = false
}

func TestManagerCancelMissingPiece(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "movie.mp4")
	if err := os.WriteFile(source, make([]byte, 2*MiB), 0600); err != nil {
		t.Fatal(err)
	}
	info := metainfo.Info{PieceLength: MiB}
	if err := info.BuildFromFilePath(source); err != nil {
		t.Fatal(err)
	}
	encoded, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := torrent.TorrentSpecFromMetaInfoErr(&metainfo.MetaInfo{InfoBytes: encoded})
	if err != nil {
		t.Fatal(err)
	}
	spec.DeferStorageOpen = true
	cfg := Config{Addr: "127.0.0.1:0", DataDir: filepath.Join(root, "cache"), MaxConnections: 4, CacheBytes: 8 * MiB, ReadaheadBytes: MiB, DisableDHT: true}
	m, err := newManager(cfg, nil, offlineClient)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opened, err := m.openSpec(ctx, OpenRequest{}, spec)
	if err != nil {
		t.Fatal(err)
	}
	readCtx, stop := context.WithCancel(ctx)
	defer stop()
	r, err := m.Reader(readCtx, opened.ID, opened.SelectedFile, 0, 16)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	result := make(chan error, 1)
	go func() { _, err := io.ReadAll(r); result <- err }()
	select {
	case err := <-result:
		t.Fatalf("missing piece returned prematurely: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	stop()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled reader remained blocked")
	}
}

func TestBoundedCacheRangeAndProgress(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "video.mp4")
	data := make([]byte, 6*MiB)
	for i := int64(0); i < 6; i++ {
		copy(data[i*MiB:(i+1)*MiB], bytes.Repeat([]byte{byte(i + 1)}, int(MiB)))
	}
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	info := metainfo.Info{PieceLength: MiB}
	if err := info.BuildFromFilePath(source); err != nil {
		t.Fatal(err)
	}
	raw, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := torrent.TorrentSpecFromMetaInfoErr(&metainfo.MetaInfo{InfoBytes: raw})
	if err != nil {
		t.Fatal(err)
	}
	spec.DeferStorageOpen = true
	cfg := Config{Addr: "127.0.0.1:0", DataDir: filepath.Join(root, "cache"), CacheBytes: 5 * MiB, RemuxCacheBytes: MiB, ReadaheadBytes: MiB, MaxConnections: 4, DisableDHT: true}
	m, err := newManager(cfg, nil, offlineClient)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	fixture, err := storage.NewClient(m.storage).OpenTorrent(context.Background(), &info, spec.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < info.NumPieces(); i++ {
		p := info.Piece(i)
		piece := fixture.Piece(p)
		if _, err := piece.WriteAt(data[p.Offset():p.Offset()+p.Length()], 0); err != nil {
			t.Fatal(err)
		}
		if err := piece.MarkComplete(); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.Close(); err != nil {
		t.Fatal(err)
	}
	if m.cache.Info().Filled > cfg.PieceCacheBytes() {
		t.Fatal("piece cache exceeded its budget")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	opened, err := m.openSpec(ctx, OpenRequest{}, spec)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Status.BytesCompleted >= int64(len(data)) || opened.Status.BytesCompleted <= 0 {
		t.Fatalf("incorrect resident progress %+v", opened.Status)
	}
	r, err := m.Reader(ctx, opened.ID, opened.SelectedFile, 5*MiB+7, 64)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil || !bytes.Equal(got, data[5*MiB+7:5*MiB+71]) {
		t.Fatalf("read=%x err=%v", got, err)
	}
}
