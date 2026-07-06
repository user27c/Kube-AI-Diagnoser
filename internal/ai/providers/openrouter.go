package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kube-ai-diagnoser/diagnoser/internal/aischema"
	"github.com/kube-ai-diagnoser/diagnoser/internal/config"
	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

// ChatCompletions calls OpenAI-compatible chat/completions APIs (DeepSeek, OpenRouter, etc.).
type ChatCompletions struct {
	cfg    config.AIConfig
	client *http.Client
}

func NewChatCompletions(cfg config.AIConfig) *ChatCompletions {
	return &ChatCompletions{
		cfg: cfg,
		client: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

// NewOpenRouter keeps backward compatibility.
func NewOpenRouter(cfg config.AIConfig) *ChatCompletions {
	return NewChatCompletions(cfg)
}

func (c *ChatCompletions) Diagnose(ctx context.Context, systemPrompt, userPrompt string) (*models.DiagnosisResult, error) {
	systemPrompt = c.enrichSystemPrompt(systemPrompt)
	body := c.buildRequest(systemPrompt, userPrompt)

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	url := chatCompletionsURL(c.cfg.BaseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("llm error %d: %s", resp.StatusCode, string(respBody))
	}

	return parseDiagnosisResponse(respBody)
}

func (c *ChatCompletions) enrichSystemPrompt(systemPrompt string) string {
	if c.useJSONObjectMode() {
		return systemPrompt + "\n\nYou MUST respond with valid JSON only, matching this schema:\n" + aischema.DiagnosisSchemaJSON
	}
	return systemPrompt
}

func (c *ChatCompletions) buildRequest(systemPrompt, userPrompt string) chatRequest {
	req := chatRequest{
		Model: c.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}

	if c.useJSONObjectMode() {
		req.ResponseFormat = &responseFormat{Type: "json_object"}
		req.Thinking = &thinkingConfig{Type: "disabled"}
	} else {
		req.ResponseFormat = &responseFormat{
			Type: "json_schema",
			JSONSchema: &jsonSchemaWrapper{
				Name:   "diagnosis_result",
				Strict: true,
				Schema: json.RawMessage(aischema.DiagnosisSchemaJSON),
			},
		}
	}
	return req
}

func (c *ChatCompletions) useJSONObjectMode() bool {
	switch c.cfg.Provider {
	case "deepseek", "deepseek-v4-flash":
		return true
	default:
		return strings.Contains(c.cfg.BaseURL, "deepseek.com")
	}
}

func chatCompletionsURL(baseURL string) string {
	base := strings.TrimSuffix(baseURL, "/")
	if strings.HasSuffix(base, "/v1") {
		return base + "/chat/completions"
	}
	return base + "/chat/completions"
}

func parseDiagnosisResponse(respBody []byte) (*models.DiagnosisResult, error) {
	var chatResp chatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return nil, err
	}
	if len(chatResp.Choices) == 0 {
		return nil, fmt.Errorf("empty choices from llm")
	}

	content := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result models.DiagnosisResult
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, fmt.Errorf("parse diagnosis json: %w", err)
	}
	result.DiagnosedAt = time.Now()
	return &result, nil
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
	Thinking       *thinkingConfig `json:"thinking,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type       string             `json:"type"`
	JSONSchema *jsonSchemaWrapper `json:"json_schema,omitempty"`
}

type jsonSchemaWrapper struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

type thinkingConfig struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}
