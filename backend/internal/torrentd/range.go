package torrentd

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

var ErrRange = errors.New("unsatisfiable or invalid byte range")

type ByteRange struct {
	Start, Length int64
	Partial       bool
}

// ParseRange supports one HTTP byte range, with inclusive endpoints on the wire.
// Multiple ranges are deliberately rejected rather than buffering multipart data.
func ParseRange(header string, size int64) (ByteRange, error) {
	if size < 0 {
		return ByteRange{}, ErrRange
	}
	if header == "" {
		return ByteRange{Length: size}, nil
	}
	if size == 0 || !strings.HasPrefix(header, "bytes=") || strings.Contains(header, ",") {
		return ByteRange{}, ErrRange
	}
	left, right, ok := strings.Cut(strings.TrimPrefix(header, "bytes="), "-")
	if !ok {
		return ByteRange{}, ErrRange
	}
	parse := func(s string) (int64, bool) {
		if s == "" {
			return 0, false
		}
		for _, c := range s {
			if c < '0' || c > '9' {
				return 0, false
			}
		}
		n, err := strconv.ParseInt(s, 10, 64)
		return n, err == nil
	}
	if left == "" {
		n, valid := parse(right)
		if !valid || n == 0 {
			return ByteRange{}, ErrRange
		}
		n = min(n, size)
		return ByteRange{Start: size - n, Length: n, Partial: true}, nil
	}
	start, valid := parse(left)
	if !valid || start >= size {
		return ByteRange{}, ErrRange
	}
	end := size - 1
	if right != "" {
		n, valid := parse(right)
		if !valid || n < start {
			return ByteRange{}, ErrRange
		}
		end = min(end, n)
	}
	return ByteRange{Start: start, Length: end - start + 1, Partial: true}, nil
}

type PieceWindow struct{ Begin, End int }

// PiecesForRange returns a half-open piece interval in torrent coordinates for a
// file-relative byte window. Boundary pieces may also contain a neighboring file.
func PiecesForRange(fileOffset, fileLength, offset, length, pieceLength int64) PieceWindow {
	if fileOffset < 0 || fileLength <= 0 || offset < 0 || offset >= fileLength || length <= 0 || pieceLength <= 0 || fileOffset > math.MaxInt64-fileLength {
		return PieceWindow{}
	}
	length = min(length, fileLength-offset)
	start := fileOffset + offset
	end := start + length
	return PieceWindow{Begin: int(start / pieceLength), End: int((end-1)/pieceLength + 1)}
}
