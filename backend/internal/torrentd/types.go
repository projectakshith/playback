package torrentd

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
)

const Version = "0.1.0"

var (
	ErrInvalid         = errors.New("invalid request")
	ErrNotFound        = errors.New("torrent or file not found")
	ErrConflict        = errors.New("file is not selected or metadata is pending")
	ErrMetadataTimeout = errors.New("metadata timed out")
	ErrBusy            = errors.New("daemon is busy")
	ErrUnavailable     = errors.New("torrent is unavailable")
)

type OpenRequest struct {
	Magnet   string   `json:"magnet"`
	InfoHash string   `json:"infohash"`
	FileIdx  *int     `json:"fileIdx"`
	Title    string   `json:"title"`
	Trackers []string `json:"trackers"`
}

type FileInfo struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Length  int64  `json:"length"`
	IsVideo bool   `json:"isVideo"`
}

type Status struct {
	Progress       float64 `json:"progress"`
	BytesCompleted int64   `json:"bytesCompleted"`
	TotalBytes     int64   `json:"totalBytes"`
	DownloadRate   int64   `json:"downloadRate"`
	UploadRate     int64   `json:"uploadRate"`
	Peers          int     `json:"peers"`
	Seeds          int     `json:"seeds"`
	ConnectedPeers int     `json:"connectedPeers"`
	State          string  `json:"state"`
}

type TorrentInfo struct {
	ID           string     `json:"id"`
	InfoHash     string     `json:"infoHash"`
	Name         string     `json:"name"`
	Files        []FileInfo `json:"files"`
	SelectedFile int        `json:"selectedFile"`
	Status       Status     `json:"status"`
}

// Engine separates HTTP handling from torrent-library state and makes the API
// independently testable with in-memory fixtures.
type Engine interface {
	Open(context.Context, OpenRequest) (TorrentInfo, error)
	List() []TorrentInfo
	Get(string) (TorrentInfo, error)
	Select(string, int) (TorrentInfo, error)
	Delete(string) error
	File(string, *int) (FileInfo, error)
	Reader(context.Context, string, int, int64, int64) (io.ReadCloser, error)
}

func IsVideo(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mkv", ".mp4", ".m4v", ".avi", ".ts", ".mov", ".webm":
		return true
	default:
		return false
	}
}

func SelectVideo(files []FileInfo, index *int) (int, error) {
	if index != nil {
		for _, f := range files {
			if f.Index == *index && f.IsVideo && f.Length > 0 {
				return f.Index, nil
			}
		}
		return -1, ErrInvalid
	}
	best := -1
	var length int64
	for _, f := range files {
		if f.IsVideo && f.Length > length {
			best, length = f.Index, f.Length
		}
	}
	if best == -1 {
		return -1, ErrInvalid
	}
	return best, nil
}

func VideoMIME(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mkv":
		return "video/x-matroska"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".avi":
		return "video/x-msvideo"
	case ".webm":
		return "video/webm"
	default:
		return "application/octet-stream"
	}
}
