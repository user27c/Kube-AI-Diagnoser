package watcher

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
)

func TestFilterWarningPodEvent(t *testing.T) {
	cfg := config.WatcherConfig{SeverityFilter: []string{"Warning"}}
	ev := &corev1.Event{
		Type:    "Warning",
		Reason:  "BackOff",
		Message: "Back-off restarting failed container",
		InvolvedObject: corev1.ObjectReference{
			Kind:      "Pod",
			Namespace: "default",
			Name:      "crash-demo-abc123",
		},
		FirstTimestamp: metav1.Time{Time: time.Now()},
	}

	alert := Filter(ev, cfg)
	if alert == nil {
		t.Fatal("expected alert")
	}
	if alert.PodName != "crash-demo-abc123" {
		t.Fatalf("pod name = %q", alert.PodName)
	}
	if alert.Fingerprint == "" {
		t.Fatal("fingerprint should not be empty")
	}
}

func TestFilterIgnoresNormalEvent(t *testing.T) {
	cfg := config.WatcherConfig{SeverityFilter: []string{"Warning"}}
	ev := &corev1.Event{
		Type: "Normal",
		InvolvedObject: corev1.ObjectReference{
			Kind:      "Pod",
			Namespace: "default",
			Name:      "ok-pod",
		},
	}
	if Filter(ev, cfg) != nil {
		t.Fatal("normal event should be filtered")
	}
}

func TestFingerprintGroupsPodSuffix(t *testing.T) {
	fp1 := Fingerprint("default", "app-abc123", "Pod", "OOMKilled", "container oom")
	fp2 := Fingerprint("default", "app-def456", "Pod", "OOMKilled", "container oom")
	if fp1 != fp2 {
		t.Fatalf("expected same workload fingerprint, got %s vs %s", fp1, fp2)
	}
}
