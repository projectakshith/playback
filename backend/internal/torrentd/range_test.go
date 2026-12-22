package torrentd

import (
	"errors"
	"math"
	"testing"
)

func TestParseRange(t *testing.T) {
	for _, tc := range []struct {
		name, header string
		size         int64
		want         ByteRange
		bad          bool
	}{
		{"full", "", 100, ByteRange{Length: 100}, false},
		{"first byte", "bytes=0-0", 100, ByteRange{Start: 0, Length: 1, Partial: true}, false},
		{"closed", "bytes=10-19", 100, ByteRange{Start: 10, Length: 10, Partial: true}, false},
		{"open ended", "bytes=90-", 100, ByteRange{Start: 90, Length: 10, Partial: true}, false},
		{"suffix", "bytes=-12", 100, ByteRange{Start: 88, Length: 12, Partial: true}, false},
		{"oversized suffix", "bytes=-200", 100, ByteRange{Length: 100, Partial: true}, false},
		{"clamp", "bytes=95-500", 100, ByteRange{Start: 95, Length: 5, Partial: true}, false},
		{"empty", "", 0, ByteRange{}, false},
		{"out of bounds", "bytes=100-", 100, ByteRange{}, true},
		{"reverse", "bytes=4-3", 100, ByteRange{}, true},
		{"multiple", "bytes=0-1,4-5", 100, ByteRange{}, true},
		{"zero suffix", "bytes=-0", 100, ByteRange{}, true},
		{"bad unit", "items=0-1", 100, ByteRange{}, true},
		{"missing dash", "bytes=0", 100, ByteRange{}, true},
		{"invalid sign", "bytes=+1-2", 100, ByteRange{}, true},
		{"overflow", "bytes=9223372036854775808-", math.MaxInt64, ByteRange{}, true},
		{"empty range", "bytes=0-", 0, ByteRange{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseRange(tc.header, tc.size)
			if tc.bad {
				if !errors.Is(err, ErrRange) {
					t.Fatalf("expected ErrRange, got %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestPiecesForRange(t *testing.T) {
	for _, tc := range []struct {
		name                                                string
		fileOffset, fileLength, offset, length, pieceLength int64
		want                                                PieceWindow
	}{
		{"aligned", 0, 100, 20, 20, 10, PieceWindow{2, 4}},
		{"crosses boundaries", 7, 100, 6, 10, 10, PieceWindow{1, 3}},
		{"last byte", 13, 9, 8, 40, 10, PieceWindow{2, 3}},
		{"whole partial piece", 1, 2, 0, 20, 10, PieceWindow{0, 1}},
		{"zero length", 0, 20, 0, 0, 10, PieceWindow{}},
		{"past end", 0, 20, 20, 10, 10, PieceWindow{}},
		{"overflow", math.MaxInt64 - 2, 10, 0, 10, 10, PieceWindow{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PiecesForRange(tc.fileOffset, tc.fileLength, tc.offset, tc.length, tc.pieceLength); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSelectVideoAndMIME(t *testing.T) {
	files := []FileInfo{{0, "doc.txt", 10000, false}, {1, "episode.MKV", 120, true}, {2, "movie.mp4", 150, true}, {3, "empty.webm", 0, true}}
	if i, err := SelectVideo(files, nil); err != nil || i != 2 {
		t.Fatalf("largest: %d %v", i, err)
	}
	i := 1
	if got, err := SelectVideo(files, &i); err != nil || got != 1 {
		t.Fatalf("explicit: %d %v", got, err)
	}
	i = 0
	if _, err := SelectVideo(files, &i); !errors.Is(err, ErrInvalid) {
		t.Fatal("nonvideo selected")
	}
	if _, err := SelectVideo(files[:1], nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("no video selected")
	}
	for _, tc := range []struct {
		name, mime string
		video      bool
	}{{"film.MKV", "video/x-matroska", true}, {"film.mp4", "video/mp4", true}, {"film.ts", "application/octet-stream", true}, {"film.mov", "video/quicktime", true}, {"readme.txt", "application/octet-stream", false}} {
		if IsVideo(tc.name) != tc.video || VideoMIME(tc.name) != tc.mime {
			t.Fatalf("classification: %s", tc.name)
		}
	}
}
