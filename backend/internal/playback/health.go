package playback

import (
	"errors"
	"sync"
	"time"
)

// ErrNoSources marks a resolver outcome where the provider answered normally
// but has nothing for this title. It is tracked separately from hard failures
// so an empty catalogue result never opens a provider's circuit breaker.
var ErrNoSources = errors.New("no sources found")

const (
	failureThreshold = 2
	baseCooldown     = 60 * time.Second
	maxCooldown      = 10 * time.Minute
)

type providerStats struct {
	name                string
	priority            int
	consecutiveFailures int
	cooldownUntil       time.Time
	successes           int64
	failures            int64
	empty               int64
	ewmaLatencyMs       float64
	lastError           string
	lastSuccessAt       time.Time
}

// ProviderHealth is the JSON view of a resolver's circuit state.
type ProviderHealth struct {
	Name                string `json:"name"`
	Priority            int    `json:"priority"`
	Available           bool   `json:"available"`
	Circuit             string `json:"circuit"`
	CooldownUntilMs     int64  `json:"cooldownUntilMs,omitempty"`
	CooldownRemainingS  int64  `json:"cooldownRemainingS,omitempty"`
	ConsecutiveFailures int    `json:"consecutiveFailures"`
	Successes           int64  `json:"successes"`
	Failures            int64  `json:"failures"`
	Empty               int64  `json:"empty"`
	EWMALatencyMs       int64  `json:"ewmaLatencyMs"`
	LastError           string `json:"lastError,omitempty"`
	LastSuccessAtMs     int64  `json:"lastSuccessAtMs,omitempty"`
}

type healthTracker struct {
	mu    sync.Mutex
	stats map[string]*providerStats
}

func newHealthTracker() *healthTracker {
	return &healthTracker{stats: make(map[string]*providerStats)}
}

func (h *healthTracker) register(name string, priority int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.stats[name]; !ok {
		h.stats[name] = &providerStats{name: name, priority: priority}
	}
}

// allow reports whether a resolver may be called now. An open circuit whose
// cooldown elapsed is allowed through once (half-open probe).
func (h *healthTracker) allow(name string, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	st, ok := h.stats[name]
	if !ok {
		return true
	}
	return st.consecutiveFailures < failureThreshold || !now.Before(st.cooldownUntil)
}

func (h *healthTracker) record(name string, err error, found bool, latency time.Duration, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st, ok := h.stats[name]
	if !ok {
		return
	}
	if st.ewmaLatencyMs == 0 {
		st.ewmaLatencyMs = float64(latency.Milliseconds())
	} else {
		st.ewmaLatencyMs = 0.7*st.ewmaLatencyMs + 0.3*float64(latency.Milliseconds())
	}

	if err == nil {
		st.successes++
		st.consecutiveFailures = 0
		st.cooldownUntil = time.Time{}
		st.lastError = ""
		st.lastSuccessAt = now
		return
	}
	if errors.Is(err, ErrNoSources) {
		st.empty++
		return
	}

	st.failures++
	st.consecutiveFailures++
	st.lastError = err.Error()
	if st.consecutiveFailures >= failureThreshold {
		cooldown := baseCooldown
		// Each consecutive trip doubles the cooldown up to maxCooldown.
		for i := failureThreshold; i < st.consecutiveFailures; i++ {
			cooldown *= 2
			if cooldown >= maxCooldown {
				cooldown = maxCooldown
				break
			}
		}
		st.cooldownUntil = now.Add(cooldown)
	}
}

func (h *healthTracker) snapshot(now time.Time) []ProviderHealth {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]ProviderHealth, 0, len(h.stats))
	for _, st := range h.stats {
		open := st.consecutiveFailures >= failureThreshold && now.Before(st.cooldownUntil)
		circuit := "closed"
		if open {
			circuit = "open"
		} else if st.consecutiveFailures >= failureThreshold {
			circuit = "half-open"
		}
		entry := ProviderHealth{
			Name:                st.name,
			Priority:            st.priority,
			Available:           !open,
			Circuit:             circuit,
			ConsecutiveFailures: st.consecutiveFailures,
			Successes:           st.successes,
			Failures:            st.failures,
			Empty:               st.empty,
			EWMALatencyMs:       int64(st.ewmaLatencyMs),
			LastError:           st.lastError,
		}
		if !st.cooldownUntil.IsZero() && now.Before(st.cooldownUntil) {
			entry.CooldownUntilMs = st.cooldownUntil.UnixMilli()
			entry.CooldownRemainingS = int64(st.cooldownUntil.Sub(now).Seconds())
		}
		if !st.lastSuccessAt.IsZero() {
			entry.LastSuccessAtMs = st.lastSuccessAt.UnixMilli()
		}
		out = append(out, entry)
	}
	// Stable priority order matching resolver registration.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Priority < out[j-1].Priority; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
