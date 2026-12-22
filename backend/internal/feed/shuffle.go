package feed

import (
	"hash/fnv"
	"time"

	"github.com/playback/backend/internal/model"
)

// DailySeed returns a stable YYYY-MM-DD seed for feed rails.
func DailySeed(now time.Time) string {
	return now.UTC().Format("2006-01-02")
}

// DeterministicShuffle orders items predictably for a given seed string.
func DeterministicShuffle(titles []model.MediaTitle, seed string) []model.MediaTitle {
	out := make([]model.MediaTitle, len(titles))
	copy(out, titles)
	if len(out) <= 1 {
		return out
	}

	state := seedHash(seed)
	for i := len(out) - 1; i > 0; i-- {
		state = xorshift64(state)
		j := int(state % uint64(i+1))
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func seedHash(seed string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	v := h.Sum64()
	if v == 0 {
		return 0x9e3779b97f4a7c15
	}
	return v
}

func xorshift64(x uint64) uint64 {
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	return x
}
