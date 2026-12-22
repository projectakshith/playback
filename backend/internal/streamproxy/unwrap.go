package streamproxy

import (
	"bytes"
	"encoding/binary"
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// unwrapPNGTS extracts MPEG-TS data embedded in a PNG "tsDa"/"TSDA" chunk.
// Some upstream CDNs (VidRock via Cyneva, DaddyLive-style sources) disguise
// transport-stream segments as 1x1 PNG images to survive image-CDNs; hls.js
// cannot demux a PNG container, so the proxy strips the wrapper and serves
// the raw MPEG-TS bytes instead.
func unwrapPNGTS(body []byte) ([]byte, bool) {
	if len(body) < len(pngSignature)+12 || !bytes.Equal(body[:len(pngSignature)], pngSignature) {
		return nil, false
	}
	var out []byte
	pos := len(pngSignature)
	for pos+12 <= len(body) {
		length := int(binary.BigEndian.Uint32(body[pos : pos+4]))
		if length < 0 || pos+12+length > len(body) {
			return nil, false
		}
		chunkType := body[pos+4 : pos+8]
		payload := body[pos+8 : pos+8+length]
		if bytes.Equal(chunkType, []byte("tsDa")) || bytes.Equal(chunkType, []byte("TSDA")) {
			out = append(out, payload...)
		}
		pos += 12 + length
		if bytes.Equal(chunkType, []byte("IEND")) {
			break
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	// MPEG-TS packets always start with sync byte 0x47 and are 188 bytes. Some
	// wrappers lead with a 4-byte marker; accept either as long as sync bytes
	// appear at the expected stride.
	if out[0] == 0x47 {
		return out, true
	}
	if len(out) > 188 && out[4] == 0x47 {
		return out[4:], true
	}
	return nil, false
}
