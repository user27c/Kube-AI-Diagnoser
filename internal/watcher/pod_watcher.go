package watcher

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/metrics"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// ignoredEventReasons are ASK/ECI infrastructure warnings, not app failures.
var ignoredEventReasons = map[string]struct{}{
	"MissingClusterDNS":       {},
	"ImageCacheMissed":        {},
	"ImageCacheNotFullMatch":  {},
	"StopCharge":              {},
}

// PodWatcher emits alerts when pods fail (container exit != 0).
// ACK Serverless often does not emit Failed/BackOff Warning events for crash pods.
type PodWatcher struct {
	clientset kubernetes.Interface
	cfg       config.WatcherConfig
	out       chan<- models.AlertEvent
	seen      syncSeen
}

type syncSeen struct {
	mu sync.Mutex
	m  map[string]struct{}
}

func NewPodWatcher(clientset kubernetes.Interface, cfg config.WatcherConfig, out chan<- models.AlertEvent) *PodWatcher {
	return &PodWatcher{
		clientset: clientset,
		cfg:       cfg,
		out:       out,
		seen:      syncSeen{m: make(map[string]struct{})},
	}
}

func (w *PodWatcher) Run(ctx context.Context) error {
	factory := informers.NewSharedInformerFactory(w.clientset, w.cfg.ResyncPeriod)
	podInformer := factory.Core().V1().Pods().Informer()

	podInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) { w.handlePod(obj) },
		UpdateFunc: func(_, newObj any) { w.handlePod(newObj) },
	})

	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), podInformer.HasSynced) {
		return context.Canceled
	}

	slog.Info("pod failure watcher started", "resync", w.cfg.ResyncPeriod)
	<-ctx.Done()
	return ctx.Err()
}

func (w *PodWatcher) handlePod(obj any) {
	pod, ok := obj.(*corev1.Pod)
	if !ok {
		return
	}

	if len(w.cfg.Namespaces) > 0 {
		found := false
		for _, ns := range w.cfg.Namespaces {
			if pod.Namespace == ns {
				found = true
				break
			}
		}
		if !found {
			return
		}
	}

	if ShouldIgnoreSelfPod(pod.Namespace, pod.Name) {
		return
	}

	alert := AlertFromFailedPod(pod)
	if alert == nil {
		return
	}

	key := pod.Namespace + "/" + pod.Name + "/" + alert.Reason
	if w.seen.has(key) {
		return
	}
	w.seen.add(key)

	metrics.EventsReceived.Inc()
	select {
	case w.out <- *alert:
	default:
		metrics.PipelineDropped.Inc()
		slog.Warn("pipeline buffer full, dropping pod failure",
			"pod", pod.Name, "namespace", pod.Namespace)
	}
}

func (s *syncSeen) has(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.m[key]
	return ok
}

func (s *syncSeen) add(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = struct{}{}
}

// AlertFromFailedPod builds an alert when a container exits non-zero or pod phase is Failed.
func AlertFromFailedPod(pod *corev1.Pod) *models.AlertEvent {
	if pod == nil {
		return nil
	}

	reason, message, exitCode := failedContainerInfo(pod)
	if exitCode == 0 && pod.Status.Phase != corev1.PodFailed {
		return nil
	}
	if reason == "" {
		reason = string(pod.Status.Phase)
	}
	if reason == "" {
		reason = "Failed"
	}
	if message == "" {
		message = pod.Status.Message
	}

	fingerprint := PodFailureFingerprint(pod.Namespace, pod.Name, reason, exitCode)

	return &models.AlertEvent{
		Fingerprint:  fingerprint,
		Namespace:    pod.Namespace,
		PodName:      pod.Name,
		Reason:       reason,
		Message:      message,
		Severity:     "warning",
		FirstSeen:    time.Now(),
		InvolvedKind: "Pod",
		EventUID:     string(pod.UID),
	}
}

func failedContainerInfo(pod *corev1.Pod) (reason, message string, exitCode int32) {
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
			return cs.State.Terminated.Reason,
				fmt.Sprintf("container %s exit code %d: %s", cs.Name, cs.State.Terminated.ExitCode, cs.State.Terminated.Message),
				cs.State.Terminated.ExitCode
		}
		if cs.LastTerminationState.Terminated != nil && cs.LastTerminationState.Terminated.ExitCode != 0 {
			t := cs.LastTerminationState.Terminated
			return t.Reason,
				fmt.Sprintf("container %s exit code %d: %s", cs.Name, t.ExitCode, t.Message),
				t.ExitCode
		}
	}
	if pod.Status.Phase == corev1.PodFailed {
		return pod.Status.Reason, pod.Status.Message, 1
	}
	return "", "", 0
}

// PodFailureFingerprint dedup key per pod failure (full pod name).
func PodFailureFingerprint(namespace, podName, reason string, exitCode int32) string {
	raw := fmt.Sprintf("%s/%s/%s/%d", namespace, podName, reason, exitCode)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8])
}

// ShouldIgnoreEventReason returns true for infrastructure noise on ASK.
func ShouldIgnoreEventReason(reason string) bool {
	_, ok := ignoredEventReasons[reason]
	return ok
}

// ShouldIgnoreSelfPod skips alerts for the diagnoser's own workload (avoid self-diagnosis loops).
func ShouldIgnoreSelfPod(namespace, podName string) bool {
	return namespace == "kube-system" && strings.HasPrefix(podName, "kube-ai-diagnoser")
}
