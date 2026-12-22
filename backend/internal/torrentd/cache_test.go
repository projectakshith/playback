package torrentd

import (
	"bytes"
	"os"
	"testing"
)

func TestPieceCacheEvictsDuringWrites(t *testing.T) {
	cache, err := newPieceCache(t.TempDir(), 2*MiB)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"completed/first", "completed/second", "completed/third"} {
		f, err := cache.OpenFile(key, os.O_CREATE|os.O_WRONLY)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(bytes.Repeat([]byte{1}, int(MiB))); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if info := cache.Info(); info.Filled > 2*MiB {
		t.Fatalf("over budget: %+v", info)
	}
	if _, err := cache.Stat("completed/first"); !os.IsNotExist(err) {
		t.Fatalf("oldest piece wasn't evicted: %v", err)
	}
}
