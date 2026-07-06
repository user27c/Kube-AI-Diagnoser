package dedup

import (
	"testing"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
)

func TestEngineAllowSuppressesWithinCooldown(t *testing.T) {
	e := New(config.DedupConfig{
		Window:     10 * time.Second,
		Cooldown:   5 * time.Minute,
		MaxEntries: 100,
	})
	now := time.Now()

	if !e.Allow("fp1", now) {
		t.Fatal("first event should pass")
	}
	if e.Allow("fp1", now.Add(2*time.Second)) {
		t.Fatal("duplicate within cooldown should be suppressed")
	}
	if !e.Allow("fp1", now.Add(6*time.Minute)) {
		t.Fatal("event after cooldown should pass")
	}
}
