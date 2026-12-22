package torrentd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRemuxRetentionAndBudget(t *testing.T) {
	dir := t.TempDir()
	playlist := "#EXTM3U\n#EXT-X-PLAYLIST-TYPE:EVENT\n"
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("seg_%06d.m4s", i)
		playlist += fmt.Sprintf("#EXTINF:4.0,\n%s\n", name)
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, 1024), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "master.m3u8"), []byte(playlist+"#EXT-X-ENDLIST\n"), 0600); err != nil {
		t.Fatal(err)
	}
	manager := &remuxManager{
		cfg:      Config{RemuxCacheBytes: 3500, RemuxRetentionSeconds: 16},
		sessions: map[string]*remuxSession{"fixture": {dir: dir, info: RemuxInfo{ID: "fixture", StartSeconds: 60}, lastAccess: time.Now()}},
	}
	if stop := manager.pruneRemuxLocked(time.Now()); len(stop) != 0 {
		t.Fatalf("stopped session: %v", stop)
	}
	status, err := manager.Status("fixture")
	if err != nil || status.Bytes > 3500 || status.RetainedStart != 20 || status.GeneratedEnd != 32 || !status.Finished || status.StartSeconds != 60 {
		t.Fatalf("unexpected status %+v, %v", status, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "seg_000000.m4s")); !os.IsNotExist(err) {
		t.Fatalf("old segment retained: %v", err)
	}
	w := httptest.NewRecorder()
	manager.ServeFile(w, httptest.NewRequest(http.MethodGet, "/", nil), "fixture", "seg_000000.m4s")
	if w.Code != http.StatusNotFound {
		t.Fatalf("evicted segment returned %d", w.Code)
	}
}

func TestRemuxOffsetWithLocalFixture(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe unavailable")
	}
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.mp4")
	if out, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=128x72:rate=24", "-t", "12", "-c:v", "libx264", "-g", "24", "-pix_fmt", "yuv420p", fixture).CombinedOutput(); err != nil {
		t.Fatalf("generate fixture: %v %s", err, out)
	}
	stat, err := os.Stat(fixture)
	if err != nil {
		t.Fatal(err)
	}
	engine := newStub()
	engine.t.Files[0].Length = stat.Size()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, fixture) }))
	defer server.Close()
	manager := newRemuxManager(engine, Config{DataDir: dir, RemuxCacheBytes: 8 * MiB, RemuxRetentionSeconds: 8}, nil)
	manager.baseURL = server.URL
	defer manager.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	info, err := manager.Start(ctx, engine.t.ID, nil, false, 6)
	if err != nil {
		t.Fatal(err)
	}
	if info.StartSeconds != 6 || info.GeneratedEnd <= 0 {
		t.Fatalf("unexpected remux status: %+v", info)
	}
	var combined []byte
	for _, file := range []string{"init.mp4", "seg_000000.m4s"} {
		data, err := os.ReadFile(filepath.Join(dir, "remux", info.ID, file))
		if err != nil {
			t.Fatal(err)
		}
		combined = append(combined, data...)
	}
	segment := filepath.Join(dir, "fragment.mp4")
	if err := os.WriteFile(segment, combined, 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(ffprobe, "-v", "error", "-show_entries", "format=start_time", "-of", "default=noprint_wrappers=1:nokey=1", segment).CombinedOutput()
	if err != nil {
		t.Fatalf("probe: %v %s", err, out)
	}
	start, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || start < -0.1 || start > 1 {
		t.Fatalf("fragment start=%s, %v", out, err)
	}
}
