package watcher

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

var allowedKinds = []string{"Pod", "Deployment", "ReplicaSet", "StatefulSet"}

// Filter converts a K8s Event into an AlertEvent, or nil if it should be skipped.
func Filter(ev *corev1.Event, cfg config.WatcherConfig) *models.AlertEvent {
	if ev == nil {
		return nil
	}

	if !slices.Contains(cfg.SeverityFilter, ev.Type) {
		return nil
	}

	kind := ev.InvolvedObject.Kind
	if !slices.Contains(allowedKinds, kind) {
		return nil
	}

	if len(cfg.Namespaces) > 0 && !slices.Contains(cfg.Namespaces, ev.InvolvedObject.Namespace) {
		return nil
	}

	podName, ok := resolvePodName(ev)
	if !ok {
		return nil
	}

	reason := ev.Reason
	if reason == "" {
		reason = "Unknown"
	}

	if ShouldIgnoreEventReason(reason) {
		return nil
	}

	if ShouldIgnoreSelfPod(ev.InvolvedObject.Namespace, podName) {
		return nil
	}

	msg := ev.Message
	fingerprint := Fingerprint(ev.InvolvedObject.Namespace, podName, kind, reason, msg)

	firstSeen := ev.FirstTimestamp.Time
	if firstSeen.IsZero() {
		firstSeen = time.Now()
	}

	return &models.AlertEvent{
		Fingerprint:  fingerprint,
		Namespace:    ev.InvolvedObject.Namespace,
		PodName:      podName,
		Reason:       reason,
		Message:      msg,
		Severity:     strings.ToLower(ev.Type),
		FirstSeen:    firstSeen,
		InvolvedKind: kind,
		EventUID:     string(ev.UID),
	}
}

func resolvePodName(ev *corev1.Event) (string, bool) {
	obj := ev.InvolvedObject
	switch obj.Kind {
	case "Pod":
		if obj.Name == "" {
			return "", false
		}
		return obj.Name, true
	case "ReplicaSet", "Deployment", "StatefulSet":
		// Event message often contains pod name, e.g. "pod crash-demo-abc123".
		if name := extractPodFromMessage(ev.Message); name != "" {
			return name, true
		}
		// Fall back to involved object name for workload-level grouping.
		if obj.Name != "" {
			return obj.Name, true
		}
		return "", false
	default:
		return "", false
	}
}

func extractPodFromMessage(msg string) string {
	fields := strings.Fields(msg)
	for _, f := range fields {
		f = strings.Trim(f, ".,;:")
		if strings.Contains(f, "-") && len(f) > 3 {
			// Heuristic: pod names contain hyphens.
			return f
		}
	}
	return ""
}

// Fingerprint builds a dedup key grouped by workload and reason.
func Fingerprint(namespace, podOrWorkload, kind, reason, message string) string {
	workload := podOrWorkload
	if kind == "Pod" {
		workload = trimPodSuffix(podOrWorkload)
	}
	normalizedMsg := normalizeMessage(message)
	raw := fmt.Sprintf("%s/%s/%s/%s", namespace, workload, reason, normalizedMsg)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8])
}

func trimPodSuffix(podName string) string {
	parts := strings.Split(podName, "-")
	if len(parts) <= 1 {
		return podName
	}
	// Strip pod random suffix; replicaset-level names still group same workload.
	return strings.Join(parts[:len(parts)-1], "-")
}

func normalizeMessage(msg string) string {
	msg = strings.ToLower(strings.TrimSpace(msg))
	if len(msg) > 64 {
		msg = msg[:64]
	}
	return msg
}

// EventFromObject handles informer add/update callbacks.
func EventFromObject(obj any, cfg config.WatcherConfig) *models.AlertEvent {
	switch o := obj.(type) {
	case *corev1.Event:
		return Filter(o, cfg)
	case corev1.Event:
		return Filter(&o, cfg)
	default:
		return nil
	}
}

// For tests: ensure metav1 types compile.
var _ = metav1.Time{}
