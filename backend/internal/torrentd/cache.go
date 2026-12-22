package torrentd

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type cacheEntry struct {
	path string
	size int64
	used time.Time
}

// Evict only inactive infohash directories owned by the daemon. Sparse/partial
// files are accounted by logical size; this is conservative and best effort.
func pruneCache(root string, active map[string]bool, budget int64) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	var total int64
	var candidates []cacheEntry
	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() || len(entry.Name()) != 40 {
			continue
		}
		if _, err := hex.DecodeString(entry.Name()); err != nil {
			continue
		}
		path := filepath.Join(root, entry.Name())
		info, err := entry.Info()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		item := cacheEntry{path: path, used: info.ModTime()}
		err = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			stat, err := entry.Info()
			if err != nil {
				return err
			}
			item.size += stat.Size()
			if stat.ModTime().After(item.used) {
				item.used = stat.ModTime()
			}
			return nil
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		total += item.size
		if !active[entry.Name()] {
			candidates = append(candidates, item)
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].used.Before(candidates[j].used) })
	for _, item := range candidates {
		if total <= budget {
			break
		}
		if err := os.RemoveAll(item.path); err != nil {
			errs = append(errs, err)
			continue
		}
		total -= item.size
	}
	return errors.Join(errs...)
}
