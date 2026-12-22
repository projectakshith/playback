package torrentd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPruneCache(t *testing.T) {
	root := t.TempDir()
	old := strings.Repeat("ab", 20)
	recent := strings.Repeat("cd", 20)
	active := strings.Repeat("ef", 20)
	for i, name := range []string{old, recent, active, "other"} {
		p := filepath.Join(root, name)
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(p, "video.part")
		if err := os.WriteFile(f, []byte("12345678"), 0600); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(time.Duration(i-4) * time.Hour)
		if err := os.Chtimes(f, when, when); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneCache(root, map[string]bool{active: true}, 16); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, old)); !os.IsNotExist(err) {
		t.Fatal("old entry was not evicted")
	}
	for _, name := range []string{recent, active, "other"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("unexpected eviction of %s", name)
		}
	}
	if err := pruneCache(root, map[string]bool{active: true}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, active)); err != nil {
		t.Fatal("active entry removed")
	}
}
