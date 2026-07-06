package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	EventsReceived = promauto.NewCounter(prometheus.CounterOpts{
		Name: "diagnoser_events_received_total",
		Help: "Total K8s warning events received",
	})

	EventsSkipped = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "diagnoser_events_skipped_total",
		Help: "Events skipped by reason",
	}, []string{"reason"})

	DedupSuppressed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "diagnoser_dedup_suppressed_total",
		Help: "Events suppressed by dedup engine",
	})

	PipelineDropped = promauto.NewCounter(prometheus.CounterOpts{
		Name: "diagnoser_pipeline_dropped_total",
		Help: "Events dropped due to full pipeline buffer",
	})

	DiagnosisTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "diagnoser_diagnosis_total",
		Help: "Diagnosis outcomes",
	}, []string{"status"})

	HarvestDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "diagnoser_harvest_duration_seconds",
		Help:    "Context harvest duration",
		Buckets: prometheus.DefBuckets,
	})

	AIDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "diagnoser_ai_duration_seconds",
		Help:    "AI diagnosis duration",
		Buckets: prometheus.DefBuckets,
	})

	NotifyDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "diagnoser_notify_duration_seconds",
		Help:    "Notification dispatch duration",
		Buckets: prometheus.DefBuckets,
	})
)
