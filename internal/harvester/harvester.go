package harvester

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/internal/metrics"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// Harvester collects logs, pod status, and optional metrics.
type Harvester struct {
	client kubernetes.Interface
	cfg    config.HarvesterConfig
	prom   *PrometheusClient
}

func New(client kubernetes.Interface, cfg config.HarvesterConfig) *Harvester {
	var prom *PrometheusClient
	if cfg.Prometheus.Enabled {
		prom = NewPrometheusClient(cfg.Prometheus.URL)
	}
	return &Harvester{client: client, cfg: cfg, prom: prom}
}

func (h *Harvester) Collect(ctx context.Context, alert models.AlertEvent) (*models.HarvestedContext, error) {
	start := time.Now()
	defer func() {
		metrics.HarvestDuration.Observe(time.Since(start).Seconds())
	}()

	ctx, cancel := context.WithTimeout(ctx, h.cfg.Timeout)
	defer cancel()

	result := &models.HarvestedContext{
		Namespace:   alert.Namespace,
		PodName:     alert.PodName,
		EventReason: alert.Reason,
		EventMsg:    alert.Message,
		HarvestedAt: time.Now(),
	}

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		pod, err := h.fetchPodStatus(gctx, alert)
		if err != nil {
			slog.Warn("fetch pod status failed", "error", err, "pod", alert.PodName)
			return nil
		}
		applyPodStatus(result, pod)
		return nil
	})

	g.Go(func() error {
		logs, err := h.fetchLogs(gctx, alert)
		if err != nil {
			slog.Warn("fetch logs failed", "error", err, "pod", alert.PodName)
			return nil
		}
		result.FilteredLog = logs
		return nil
	})

	if h.prom != nil {
		g.Go(func() error {
			series, err := h.prom.FetchPodMetrics(gctx, alert.Namespace, alert.PodName)
			if err != nil {
				slog.Warn("fetch prometheus metrics failed", "error", err)
				return nil
			}
			result.Metrics = series
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	h.truncateContext(result)
	return result, nil
}

func (h *Harvester) fetchPodStatus(ctx context.Context, alert models.AlertEvent) (*corev1.Pod, error) {
	if alert.InvolvedKind != "Pod" {
		// Try to find a pod by prefix when event is on workload.
		pods, err := h.client.CoreV1().Pods(alert.Namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, err
		}
		for i := range pods.Items {
			p := &pods.Items[i]
			if strings.HasPrefix(p.Name, alert.PodName) || strings.Contains(p.Name, alert.PodName) {
				return p, nil
			}
		}
		return nil, fmt.Errorf("pod not found for workload %s", alert.PodName)
	}
	return h.client.CoreV1().Pods(alert.Namespace).Get(ctx, alert.PodName, metav1.GetOptions{})
}

func applyPodStatus(result *models.HarvestedContext, pod *corev1.Pod) {
	result.Phase = string(pod.Status.Phase)
	result.Reason = pod.Status.Reason
	result.Message = pod.Status.Message

	for _, c := range pod.Status.ContainerStatuses {
		cs := models.ContainerStatus{
			Name:         c.Name,
			RestartCount: c.RestartCount,
		}
		if c.State.Waiting != nil {
			cs.State = "Waiting: " + c.State.Waiting.Reason
		} else if c.State.Running != nil {
			cs.State = "Running"
		} else if c.State.Terminated != nil {
			cs.State = "Terminated"
			cs.LastTerminationReason = c.State.Terminated.Reason
			cs.ExitCode = c.State.Terminated.ExitCode
		}
		if c.LastTerminationState.Terminated != nil {
			cs.LastTerminationReason = c.LastTerminationState.Terminated.Reason
			cs.ExitCode = c.LastTerminationState.Terminated.ExitCode
		}
		for _, spec := range pod.Spec.Containers {
			if spec.Name == c.Name {
				if spec.Resources.Requests != nil {
					if cpu := spec.Resources.Requests.Cpu(); cpu != nil {
						cs.CPURequest = cpu.String()
					}
					if mem := spec.Resources.Requests.Memory(); mem != nil {
						cs.MemoryRequest = mem.String()
					}
				}
				if spec.Resources.Limits != nil {
					if cpu := spec.Resources.Limits.Cpu(); cpu != nil {
						cs.CPULimit = cpu.String()
					}
					if mem := spec.Resources.Limits.Memory(); mem != nil {
						cs.MemoryLimit = mem.String()
					}
				}
			}
		}
		result.Containers = append(result.Containers, cs)
	}

	for _, cond := range pod.Status.Conditions {
		result.Conditions = append(result.Conditions, models.PodConditionSummary{
			Type:    string(cond.Type),
			Status:  string(cond.Status),
			Reason:  cond.Reason,
			Message: cond.Message,
		})
	}
}

func (h *Harvester) fetchLogs(ctx context.Context, alert models.AlertEvent) (string, error) {
	pod, err := h.fetchPodStatus(ctx, alert)
	if err != nil {
		return h.fetchSingleContainerLogs(ctx, alert.Namespace, alert.PodName, "", true)
	}

	containerNames := targetContainers(pod)
	if len(containerNames) == 0 {
		return h.fetchSingleContainerLogs(ctx, alert.Namespace, pod.Name, "", true)
	}

	var b strings.Builder
	for _, name := range containerNames {
		logs, err := h.fetchSingleContainerLogs(ctx, alert.Namespace, pod.Name, name, true)
		if err != nil {
			continue
		}
		if logs != "" {
			b.WriteString(fmt.Sprintf("=== container: %s ===\n", name))
			b.WriteString(logs)
			b.WriteString("\n")
		}
	}
	return filterLogs(b.String(), h.cfg.LogFilterRegex), nil
}

func targetContainers(pod *corev1.Pod) []string {
	var names []string
	for _, c := range pod.Status.ContainerStatuses {
		if c.LastTerminationState.Terminated != nil || c.State.Terminated != nil {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		for _, c := range pod.Spec.Containers {
			names = append(names, c.Name)
		}
	}
	return names
}

func (h *Harvester) fetchSingleContainerLogs(ctx context.Context, ns, pod, container string, previous bool) (string, error) {
	tail := h.cfg.LogTailLines
	opts := &corev1.PodLogOptions{
		TailLines:  &tail,
		Timestamps: true,
		Previous:   previous,
	}
	if container != "" {
		opts.Container = container
	}

	req := h.client.CoreV1().Pods(ns).GetLogs(pod, opts)
	stream, err := req.Stream(ctx)
	if err != nil {
		if previous {
			opts.Previous = false
			req = h.client.CoreV1().Pods(ns).GetLogs(pod, opts)
			stream, err = req.Stream(ctx)
		}
		if err != nil {
			return "", err
		}
	}
	defer stream.Close()

	raw, err := io.ReadAll(stream)
	if err != nil {
		return "", err
	}
	return filterLogs(string(raw), h.cfg.LogFilterRegex), nil
}

func filterLogs(raw, pattern string) string {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return raw
	}

	var filtered []string
	scanner := bufio.NewScanner(bytes.NewReader([]byte(raw)))
	for scanner.Scan() {
		line := scanner.Text()
		if re.MatchString(line) {
			filtered = append(filtered, line)
		}
	}

	if len(filtered) > 0 {
		return strings.Join(filtered, "\n")
	}

	// Fallback: last 20 lines of raw log.
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) > 20 {
		lines = lines[len(lines)-20:]
	}
	return strings.Join(lines, "\n")
}

func (h *Harvester) truncateContext(ctx *models.HarvestedContext) {
	data, err := json.Marshal(ctx)
	if err != nil {
		return
	}
	if len(data) <= h.cfg.MaxContextBytes {
		return
	}

	// Truncate log field first.
	maxLog := h.cfg.MaxContextBytes / 2
	if len(ctx.FilteredLog) > maxLog {
		ctx.FilteredLog = ctx.FilteredLog[:maxLog] + "\n... [truncated]"
	}
}
