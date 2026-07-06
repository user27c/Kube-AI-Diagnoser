package pipeline

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"k8s.io/client-go/kubernetes"

	"github.com/kube-ai-diagnoser/diagnoser/internal/ai"
	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/dedup"
	"github.com/kube-ai-diagnoser/diagnoser/internal/harvester"
	"github.com/kube-ai-diagnoser/diagnoser/internal/notify"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// Pipeline processes alert events through dedup, harvest, AI, and notify.
type Pipeline struct {
	cfg       config.PipelineConfig
	dedup     *dedup.Engine
	harvester *harvester.Harvester
	ai        *ai.Orchestrator
	notify    *notify.Dispatcher
	events    <-chan models.AlertEvent
	wg        sync.WaitGroup
}

func New(
	cfg config.Config,
	client kubernetes.Interface,
	events <-chan models.AlertEvent,
) (*Pipeline, error) {
	notifier, err := notify.New(cfg.Notify)
	if err != nil {
		return nil, err
	}

	return &Pipeline{
		cfg:       cfg.Pipeline,
		dedup:     dedup.New(cfg.Dedup),
		harvester: harvester.New(client, cfg.Harvester),
		ai:        ai.NewOrchestrator(cfg.AI),
		notify:    notifier,
		events:    events,
	}, nil
}

func (p *Pipeline) Run(ctx context.Context) {
	for i := 0; i < p.cfg.Workers; i++ {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}
}

func (p *Pipeline) Wait() {
	p.wg.Wait()
}

func (p *Pipeline) worker(ctx context.Context, id int) {
	defer p.wg.Done()
	slog.Info("pipeline worker started", "worker", id)

	for {
		select {
		case <-ctx.Done():
			return
		case alert, ok := <-p.events:
			if !ok {
				return
			}
			p.process(ctx, alert)
		}
	}
}

func (p *Pipeline) process(ctx context.Context, alert models.AlertEvent) {
	logger := slog.With(
		"fingerprint", alert.Fingerprint,
		"namespace", alert.Namespace,
		"pod", alert.PodName,
		"reason", alert.Reason,
	)

	if !p.dedup.Allow(alert.Fingerprint, time.Now()) {
		logger.Debug("event suppressed by dedup")
		return
	}

	harvestCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	harvested, err := p.harvester.Collect(harvestCtx, alert)
	cancel()
	if err != nil {
		logger.Error("harvest failed", "error", err)
		return
	}

	result := p.ai.Diagnose(ctx, alert, harvested)

	notifyCtx, cancelNotify := context.WithTimeout(ctx, 10*time.Second)
	err = p.notify.Dispatch(notifyCtx, alert, result)
	cancelNotify()
	if err != nil {
		logger.Error("notify failed", "error", err)
		return
	}

	logger.Info("diagnosis pipeline completed",
		"degraded", result.Degraded,
		"severity", result.Severity,
	)
}
