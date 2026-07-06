package ai

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/internal/ai/providers"
	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/metrics"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// Orchestrator runs LLM diagnosis with fallback on failure.
type Orchestrator struct {
	provider providers.Provider
	cfg      config.AIConfig
}

func NewOrchestrator(cfg config.AIConfig) *Orchestrator {
	p := providers.NewChatCompletions(cfg)
	return &Orchestrator{provider: p, cfg: cfg}
}

func (o *Orchestrator) Diagnose(ctx context.Context, alert models.AlertEvent, harvested *models.HarvestedContext) *models.DiagnosisResult {
	start := time.Now()
	defer func() {
		metrics.AIDuration.Observe(time.Since(start).Seconds())
	}()

	ctx, cancel := context.WithTimeout(ctx, o.cfg.Timeout)
	defer cancel()

	userPrompt := BuildUserPrompt(harvested)
	result, err := o.diagnoseWithRetry(ctx, userPrompt)
	if err != nil {
		slog.Warn("ai diagnosis failed, using fallback", "error", err, "fingerprint", alert.Fingerprint)
		metrics.DiagnosisTotal.WithLabelValues("fallback").Inc()
		return buildFallback(alert, harvested, time.Since(start))
	}

	result.Degraded = false
	result.DiagnosedAt = time.Now()
	result.ProcessingTimeMs = time.Since(start).Milliseconds()
	metrics.DiagnosisTotal.WithLabelValues("success").Inc()
	return result
}

func (o *Orchestrator) diagnoseWithRetry(ctx context.Context, userPrompt string) (*models.DiagnosisResult, error) {
	result, err := o.provider.Diagnose(ctx, SystemPrompt(), userPrompt)
	if err == nil {
		return result, nil
	}
	// Retry once on network-like errors.
	if !isRetryable(err) {
		return nil, err
	}
	return o.provider.Diagnose(ctx, SystemPrompt(), userPrompt)
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "connection") ||
		strings.Contains(msg, "429")
}

func buildFallback(alert models.AlertEvent, ctx *models.HarvestedContext, elapsed time.Duration) *models.DiagnosisResult {
	steps := logLines(ctx.FilteredLog, 20)
	if len(steps) == 0 {
		steps = []string{
			"执行 kubectl describe pod " + alert.PodName + " -n " + alert.Namespace + " 查看详情",
			"执行 kubectl logs " + alert.PodName + " -n " + alert.Namespace + " --previous 查看上次退出日志",
		}
	}

	rootCause := "事件原因: " + alert.Reason
	if ctx.Phase != "" {
		rootCause += "；Pod 状态: " + string(ctx.Phase)
	}
	if ctx.Reason != "" {
		rootCause += "；状态原因: " + ctx.Reason
	}

	return &models.DiagnosisResult{
		Severity:         mapSeverity(alert.Severity),
		Summary:          "AI 诊断不可用，以下为原始故障现场",
		RootCause:        rootCause,
		Evidence:         []string{alert.Message},
		RemediationSteps: steps,
		Confidence:       0,
		Degraded:         true,
		DiagnosedAt:      time.Now(),
		ProcessingTimeMs: elapsed.Milliseconds(),
	}
}

func mapSeverity(s string) string {
	switch strings.ToLower(s) {
	case "warning":
		return "warning"
	case "critical":
		return "critical"
	default:
		return "info"
	}
}

func logLines(log string, max int) []string {
	if log == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if len(lines) > max {
		lines = lines[:max]
	}
	return lines
}
