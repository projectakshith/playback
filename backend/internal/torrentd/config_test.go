package torrentd

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestConfigFlagsAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{"TORRENTD_ADDR": "localhost:9191", "TORRENTD_DATA_DIR": dir, "TORRENTD_TOKEN": "secret-token", "TORRENTD_READAHEAD_MB": "8", "TORRENTD_DISABLE_DHT": "1"}
	cfg, err := ParseConfig([]string{"-addr=127.0.0.1:9091", "-max-connections=12"}, func(k string) string { return env[k] }, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:9091" || cfg.DataDir != filepath.Clean(dir) || cfg.MaxConnections != 12 || cfg.ReadaheadBytes != 8*MiB || !cfg.DisableDHT || cfg.Token != "secret-token" || cfg.ListenPort != 0 || cfg.Seed {
		t.Fatalf("unexpected config %+v", cfg)
	}
	var help strings.Builder
	_, _ = ParseConfig([]string{"-h"}, func(k string) string { return env[k] }, &help)
	if strings.Contains(help.String(), "secret-token") {
		t.Fatal("help exposed token")
	}
}

func TestConfigRejectsInvalidAddresses(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:9091", ":9091", "192.168.0.4:9091", "[::]:9091", "example.com:9091", "127.0.0.1:99999"} {
		if _, err := ParseConfig([]string{"-addr=" + addr}, func(string) string { return "" }, io.Discard); err == nil {
			t.Errorf("accepted %s", addr)
		}
	}
	for _, addr := range []string{"localhost:9091", "127.0.0.1:9091", "[::1]:9091"} {
		if _, err := ParseConfig([]string{"-addr=" + addr}, func(string) string { return "" }, io.Discard); err != nil {
			t.Errorf("rejected %s: %v", addr, err)
		}
	}
}

func TestRequestSpec(t *testing.T) {
	hash := strings.Repeat("ab", 20)
	for _, req := range []OpenRequest{{InfoHash: hash}, {Magnet: "magnet:?xt=urn:btih:" + hash, Trackers: []string{"udp://tracker.example:80"}}} {
		spec, err := requestSpec(req)
		if err != nil || spec.InfoHash.HexString() != hash || !spec.DeferStorageOpen {
			t.Fatalf("spec validation failed: %v", err)
		}
	}
	for _, req := range []OpenRequest{{}, {InfoHash: "nope"}, {Magnet: "not a magnet"}, {InfoHash: hash, Magnet: "magnet:?xt=urn:btih:" + strings.Repeat("bb", 20)}, {InfoHash: hash, Trackers: []string{"file:///tmp/test"}}} {
		if _, err := requestSpec(req); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
}

func TestCacheBudgetWithAvailableSpace(t *testing.T) {
	for _, tc := range []struct {
		name                                  string
		requested, free, wantTotal, wantRemux int64
	}{
		{"default", 4 * GiB, 12 * GiB, 4 * GiB, 4 * GiB / 3},
		{"larger", 8 * GiB, 12 * GiB, 8 * GiB, 2 * GiB},
		{"low disk", 4 * GiB, 2 * GiB, GiB, GiB / 3},
		{"insufficient disk", 4 * GiB, GiB, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseConfig(nil, func(key string) string {
				if key == "TORRENTD_CACHE_BYTES" {
					return strconv.FormatInt(tc.requested, 10)
				}
				return ""
			}, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			err = cfg.limitCacheToFreeBytes(tc.free)
			if tc.wantTotal == 0 {
				if err == nil {
					t.Fatal("expected insufficient disk error")
				}
				return
			}
			if err != nil || cfg.CacheBytes != tc.wantTotal || cfg.RemuxCacheBytes != tc.wantRemux {
				t.Fatalf("cache total=%d remux=%d err=%v", cfg.CacheBytes, cfg.RemuxCacheBytes, err)
			}
		})
	}
}
