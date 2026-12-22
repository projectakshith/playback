package streamproxy

import (
	"bytes"
	"encoding/binary"
	"net/url"
	"strings"
	"testing"
)

func pngChunk(chunkType string, payload []byte) []byte {
	var buf bytes.Buffer
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(payload)))
	buf.Write(length[:])
	buf.WriteString(chunkType)
	buf.Write(payload)
	buf.Write([]byte{0, 0, 0, 0}) // CRC is ignored by the unwrapper.
	return buf.Bytes()
}

func TestUnwrapPNGTS(t *testing.T) {
	ts := bytes.Repeat([]byte{0x47, 0x40, 0x00, 0x10}, 47)
	var body bytes.Buffer
	body.Write(pngSignature)
	body.Write(pngChunk("IHDR", make([]byte, 13)))
	body.Write(pngChunk("IDAT", make([]byte, 11)))
	body.Write(pngChunk("tsDa", ts))
	body.Write(pngChunk("IEND", nil))

	got, ok := unwrapPNGTS(body.Bytes())
	if !ok {
		t.Fatal("expected PNG tsDa payload to be unwrapped")
	}
	if !bytes.Equal(got, ts) {
		t.Fatalf("unwrapped payload mismatch: got %d bytes, want %d", len(got), len(ts))
	}

	if _, ok := unwrapPNGTS([]byte("not a png")); ok {
		t.Fatal("random bytes must not unwrap")
	}
	plain := bytes.Repeat([]byte{0x47}, 188)
	plain = append(pngSignature, pngChunk("IDAT", plain)...)
	if _, ok := unwrapPNGTS(append([]byte{}, plain...)); ok {
		t.Fatal("PNG without tsDa/TSDA must not unwrap")
	}
}

func TestRewritePlaylistRoutesEveryReference(t *testing.T) {
	base, err := url.Parse("https://cdn.example/hls/master.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		"#EXTM3U",
		"#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=\"English\",URI=\"audio/en.m3u8\"",
		"#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080",
		"1080p/index.m3u8",
		"#EXT-X-MAP:URI=\"init.mp4\"",
		"",
	}, "\n")

	output := RewritePlaylist(base, []byte(input), func(abs string) string {
		return "PROXY(" + abs + ")"
	})
	text := string(output)
	for _, want := range []string{
		`URI="PROXY(https://cdn.example/hls/audio/en.m3u8)"`,
		"PROXY(https://cdn.example/hls/1080p/index.m3u8)",
		`URI="PROXY(https://cdn.example/hls/init.mp4)"`,
		"#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rewritten playlist missing %q\n%s", want, text)
		}
	}
}
