package notify

import (
	"context"
	"log/slog"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/metrics"
	"github.com/kube-ai-diagnoser/diagnoser/internal/notify/feishu"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// Dispatcher routes diagnosis results to configured channels.
type Dispatcher struct {
	feishu *feishu.Notifier
	cfg    config.NotifyConfig
}

func New(cfg config.NotifyConfig) (*Dispatcher, error) {
	d := &Dispatcher{cfg: cfg}
	if cfg.Feishu.Enabled {
		if cfg.Feishu.WebhookURL == "" {
			slog.Warn("feishu enabled but webhook URL empty; notifications will be logged only")
			return d, nil
		}
		d.feishu = feishu.New(cfg.Feishu.WebhookURL)
	}
	return d, nil
}

func (d *Dispatcher) Dispatch(ctx context.Context, alert models.AlertEvent, result *models.DiagnosisResult) error {
	start := time.Now()
	defer func() {
		metrics.NotifyDuration.Observe(time.Since(start).Seconds())
	}()

	if d.feishu != nil {
		if err := d.feishu.Send(ctx, alert, result); err != nil {
			slog.Error("feishu dispatch failed", "error", err, "fingerprint", alert.Fingerprint)
			return err
		}
		slog.Info("notification sent", "channel", "feishu", "fingerprint", alert.Fingerprint)
		return nil
	}

	slog.Info("notification skipped (no channel configured)",
		"fingerprint", alert.Fingerprint,
		"summary", result.Summary,
		"degraded", result.Degraded,
	)
	return nil
}
