package watcher

import (
	"context"
	"log/slog"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/metrics"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// Watcher listens to K8s Events via SharedInformer.
type Watcher struct {
	clientset kubernetes.Interface
	cfg       config.WatcherConfig
	out       chan<- models.AlertEvent
}

func New(clientset kubernetes.Interface, cfg config.WatcherConfig, out chan<- models.AlertEvent) *Watcher {
	return &Watcher{clientset: clientset, cfg: cfg, out: out}
}

func (w *Watcher) Run(ctx context.Context) error {
	factory := informers.NewSharedInformerFactory(w.clientset, w.cfg.ResyncPeriod)
	eventInformer := factory.Core().V1().Events().Informer()

	handler := cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			w.handle(obj)
		},
		UpdateFunc: func(_, newObj any) {
			w.handle(newObj)
		},
	}

	eventInformer.AddEventHandler(handler)

	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), eventInformer.HasSynced) {
		return context.Canceled
	}

	slog.Info("event watcher started", "resync", w.cfg.ResyncPeriod)
	<-ctx.Done()
	return ctx.Err()
}

func (w *Watcher) handle(obj any) {
	metrics.EventsReceived.Inc()

	alert := EventFromObject(obj, w.cfg)
	if alert == nil {
		metrics.EventsSkipped.WithLabelValues("filtered").Inc()
		return
	}

	select {
	case w.out <- *alert:
	default:
		metrics.PipelineDropped.Inc()
		slog.Warn("pipeline buffer full, dropping event",
			"fingerprint", alert.Fingerprint,
			"pod", alert.PodName,
			"namespace", alert.Namespace,
		)
	}
}

// NamespaceList returns namespaces to watch (empty = all).
func NamespaceList(cfg config.WatcherConfig) []string {
	if len(cfg.Namespaces) == 0 {
		return []string{corev1.NamespaceAll}
	}
	return cfg.Namespaces
}

// ResyncPeriod helper for tests.
func ResyncPeriod(d time.Duration) time.Duration { return d }
