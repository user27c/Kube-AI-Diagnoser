package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// Notifier sends Feishu interactive cards.
type Notifier struct {
	webhookURL string
	client     *http.Client
}

func New(webhookURL string) *Notifier {
	return &Notifier{
		webhookURL: webhookURL,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (n *Notifier) Send(ctx context.Context, alert models.AlertEvent, result *models.DiagnosisResult) error {
	var payload any
	if isFlowWebhook(n.webhookURL) {
		payload = buildFlowPayload(alert, result)
	} else {
		payload = buildCard(alert, result)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.webhookURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("feishu webhook error %d: %s", resp.StatusCode, string(body))
	}
	// Flow webhooks return {"code":0} on success but do not send chat messages directly.
	if strings.Contains(n.webhookURL, "/flow/api/trigger-webhook/") {
		slog.Info("feishu flow webhook triggered", "response", strings.TrimSpace(string(body)))
	}
	return nil
}

func buildCard(alert models.AlertEvent, result *models.DiagnosisResult) map[string]any {
	headerTemplate := severityColor(result.Severity)
	title := fmt.Sprintf("[%s] %s/%s", severityLabelCN(result.Severity), alert.Namespace, alert.PodName)

	elements := []any{}

	if result.Degraded {
		elements = append(elements, map[string]any{
			"tag": "div",
			"text": map[string]any{
				"tag":     "plain_text",
				"content": "⚠️ 降级模式：AI 不可用，展示原始故障现场",
			},
		})
	}

	elements = append(elements,
		fieldBlock("原因", alert.Reason),
		fieldBlock("置信度", fmt.Sprintf("%.0f%%", result.Confidence*100)),
		markdownBlock("故障概述", result.Summary),
		markdownBlock("根本原因", result.RootCause),
		listBlock("支撑证据", result.Evidence),
		listBlock("排查步骤", result.RemediationSteps),
		map[string]any{
			"tag": "div",
			"text": map[string]any{
				"tag":     "plain_text",
				"content": fmt.Sprintf("Event UID: %s | 耗时: %dms", alert.EventUID, result.ProcessingTimeMs),
			},
		},
	)

	return map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"header": map[string]any{
				"title": map[string]any{
					"tag":     "plain_text",
					"content": title,
				},
				"template": headerTemplate,
			},
			"elements": elements,
		},
	}
}

func severityColor(severity string) string {
	switch strings.ToLower(severity) {
	case "critical":
		return "red"
	case "warning":
		return "orange"
	default:
		return "blue"
	}
}

func fieldBlock(label, value string) map[string]any {
	return map[string]any{
		"tag": "div",
		"fields": []any{
			map[string]any{
				"is_short": true,
				"text": map[string]any{
					"tag":     "lark_md",
					"content": fmt.Sprintf("**%s**\n%s", label, value),
				},
			},
		},
	}
}

func markdownBlock(label, content string) map[string]any {
	return map[string]any{
		"tag": "div",
		"text": map[string]any{
			"tag":     "lark_md",
			"content": fmt.Sprintf("**%s**\n%s", label, content),
		},
	}
}

func listBlock(label string, items []string) map[string]any {
	if len(items) == 0 {
		return markdownBlock(label, "-")
	}
	var b strings.Builder
	for i, item := range items {
		b.WriteString(fmt.Sprintf("%d. %s\n", i+1, item))
	}
	return markdownBlock(label, strings.TrimSpace(b.String()))
}

// BuildCardForTest exposes card building for unit tests.
func BuildCardForTest(alert models.AlertEvent, result *models.DiagnosisResult) map[string]any {
	return buildCard(alert, result)
}

func isFlowWebhook(url string) bool {
	return strings.Contains(url, "/flow/api/trigger-webhook/")
}

func buildFlowPayload(alert models.AlertEvent, result *models.DiagnosisResult) map[string]any {
	timeStr := flowTimeString(result.DiagnosedAt)
	return map[string]any{
		"msg_type": "text",
		// 飞书 Flow 若将 time 识别为「日期」类型会只显示到天，故同时写入 datetime 备用字段。
		"time":     timeStr,
		"datetime": timeStr,
		"msg":      buildFlowMessage(alert, result, timeStr),
	}
}

func flowTimeString(ts time.Time) string {
	if ts.IsZero() {
		ts = time.Now()
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return ts.In(loc).Format("2006/01/02 15:04")
}

func buildFlowMessage(alert models.AlertEvent, result *models.DiagnosisResult, timeStr string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "⏰ %s\n", timeStr)
	fmt.Fprintf(&b, "🚨 [%s] %s/%s\n", severityLabelCN(result.Severity), alert.Namespace, alert.PodName)
	fmt.Fprintf(&b, "原因: %s\n", alert.Reason)
	if result.Degraded {
		b.WriteString("⚠️ 降级模式（AI 不可用，以下为原始现场）\n")
	}
	fmt.Fprintf(&b, "\n📋 故障概述\n%s\n", result.Summary)
	fmt.Fprintf(&b, "\n🔍 根本原因\n%s\n", result.RootCause)
	if len(result.Evidence) > 0 {
		b.WriteString("\n📎 支撑证据\n")
		for _, e := range result.Evidence {
			fmt.Fprintf(&b, "• %s\n", e)
		}
	}
	if len(result.RemediationSteps) > 0 {
		b.WriteString("\n🛠 排查步骤\n")
		for i, step := range result.RemediationSteps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, step)
		}
	}
	fmt.Fprintf(&b, "\n置信度: %.0f%% | 诊断耗时: %dms", result.Confidence*100, result.ProcessingTimeMs)
	return strings.TrimSpace(b.String())
}

func severityLabelCN(severity string) string {
	switch strings.ToLower(severity) {
	case "critical":
		return "严重"
	case "warning":
		return "警告"
	default:
		return "信息"
	}
}

// BuildFlowPayloadForTest exposes flow payload for unit tests.
func BuildFlowPayloadForTest(alert models.AlertEvent, result *models.DiagnosisResult) map[string]any {
	return buildFlowPayload(alert, result)
}
