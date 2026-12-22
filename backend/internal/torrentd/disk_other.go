//go:build !darwin && !linux && !freebsd && !dragonfly && !windows

package torrentd

import "errors"

func diskFreeBytes(string) (int64, error) {
	return 0, errors.New("disk space measurement unavailable on this platform")
}
