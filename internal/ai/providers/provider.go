package providers

import (
	"context"

	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// Provider calls an LLM for structured diagnosis.
type Provider interface {
	Diagnose(ctx context.Context, systemPrompt, userPrompt string) (*models.DiagnosisResult, error)
}
