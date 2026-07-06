package feishu

import (
	"strings"
	"testing"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

func TestBuildCardCritical(t *testing.T) {
	alert := models.AlertEvent{
		Namespace: "default",
		PodName:   "crash-demo",
		Reason:    "BackOff",
		EventUID:  "uid-1",
	}
	result := &models.DiagnosisResult{
		Severity:         "critical",
		Summary:          "Pod crash loop",
		RootCause:        "Container exits with code 1",
		Evidence:         []string{"exit code 1"},
		RemediationSteps: []string{"check logs"},
		Confidence:       0.9,
		ProcessingTimeMs: 1200,
		DiagnosedAt:      time.Now(),
	}

	card := BuildCardForTest(alert, result)
	if card["msg_type"] != "interactive" {
		t.Fatalf("unexpected msg_type: %v", card["msg_type"])
	}
	header, ok := card["card"].(map[string]any)["header"].(map[string]any)
	if !ok {
		t.Fatal("missing header")
	}
	if header["template"] != "red" {
		t.Fatalf("expected red template, got %v", header["template"])
	}
}

func TestBuildFlowPayload(t *testing.T) {
	alert := models.AlertEvent{
		Namespace: "default",
		PodName:   "pod-1",
		Reason:    "BackOff",
		EventUID:  "uid",
	}
	result := &models.DiagnosisResult{
		Severity:         "warning",
		Summary:          "test",
		RootCause:        "exit 1",
		Evidence:         []string{"log line"},
		RemediationSteps: []string{"kubectl logs pod-1"},
		Confidence:       0.5,
	}
	payload := BuildFlowPayloadForTest(alert, result)
	if payload["msg_type"] != "text" {
		t.Fatalf("unexpected msg_type: %v", payload["msg_type"])
	}
	timeStr, _ := payload["time"].(string)
	if timeStr == "" {
		t.Fatal("expected non-empty time")
	}
	if !strings.Contains(timeStr, ":") {
		t.Fatalf("time should include hour:minute, got %q", timeStr)
	}
	if payload["datetime"] != timeStr {
		t.Fatalf("datetime should match time, got %v vs %v", payload["datetime"], timeStr)
	}
	msg, ok := payload["msg"].(string)
	if !ok || msg == "" {
		t.Fatal("expected non-empty msg")
	}
	if !strings.Contains(msg, timeStr) {
		t.Fatalf("msg should include time at top: %q", msg)
	}
	if !strings.Contains(msg, "故障概述") || !strings.Contains(msg, "pod-1") {
		t.Fatalf("msg should be Chinese with pod name: %q", msg)
	}
	if !isFlowWebhook("https://www.feishu.cn/flow/api/trigger-webhook/x") {
		t.Fatal("flow webhook should be detected")
	}
}

func TestBuildCardDegraded(t *testing.T) {
	alert := models.AlertEvent{Namespace: "ns", PodName: "pod", EventUID: "uid"}
	result := &models.DiagnosisResult{
		Severity:  "warning",
		Summary:   "fallback",
		Degraded:  true,
		RootCause: "OOMKilled",
	}

	card := BuildCardForTest(alert, result)
	elements := card["card"].(map[string]any)["elements"].([]any)
	if len(elements) == 0 {
		t.Fatal("expected elements")
	}
}
