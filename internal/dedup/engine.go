package dedup

import (
	"sync"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/metrics"
)

type entry struct {
	lastSeen time.Time
}

// Engine suppresses duplicate alerts within a sliding window and cooldown period.
type Engine struct {
	mu         sync.Mutex
	entries    map[string]entry
	window     time.Duration
	cooldown   time.Duration
	maxEntries int
}

func New(cfg config.DedupConfig) *Engine {
	return &Engine{
		entries:    make(map[string]entry),
		window:     cfg.Window,
		cooldown:   cfg.Cooldown,
		maxEntries: cfg.MaxEntries,
	}
}

// Allow returns true if the fingerprint should proceed to diagnosis.
func (e *Engine) Allow(fingerprint string, now time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.evict(now)

	if existing, ok := e.entries[fingerprint]; ok {
		if now.Sub(existing.lastSeen) < e.cooldown {
			metrics.DedupSuppressed.Inc()
			return false
		}
	}

	e.entries[fingerprint] = entry{lastSeen: now}
	return true
}

func (e *Engine) evict(now time.Time) {
	for fp, ent := range e.entries {
		if now.Sub(ent.lastSeen) > e.cooldown+e.window {
			delete(e.entries, fp)
		}
	}

	if len(e.entries) <= e.maxEntries {
		return
	}

	// Drop oldest entries when over capacity.
	type kv struct {
		fp  string
		age time.Duration
	}
	oldest := make([]kv, 0, len(e.entries))
	for fp, ent := range e.entries {
		oldest = append(oldest, kv{fp: fp, age: now.Sub(ent.lastSeen)})
	}
	for i := 0; i < len(oldest)-1; i++ {
		for j := i + 1; j < len(oldest); j++ {
			if oldest[j].age > oldest[i].age {
				oldest[i], oldest[j] = oldest[j], oldest[i]
			}
		}
	}
	toRemove := len(e.entries) - e.maxEntries
	for i := 0; i < toRemove; i++ {
		delete(e.entries, oldest[i].fp)
	}
}
