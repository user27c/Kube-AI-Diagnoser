package ai

import (
	"encoding/json"

	"github.com/kube-ai-diagnoser/diagnoser/pkg/models"
)

const systemPrompt = `你是一名资深 Kubernetes SRE 专家。请根据提供的故障上下文进行诊断，并返回结构化 JSON。

要求：
- 只读分析，不要建议自动修改集群资源
- 结论必须基于提供的日志、Pod 状态和事件
- 简洁、可执行
- 所有文本字段（summary、root_cause、evidence、remediation_steps）必须使用简体中文
- 输出必须严格符合 JSON Schema`

func BuildUserPrompt(ctx *models.HarvestedContext) string {
	data, err := json.Marshal(ctx)
	if err != nil {
		return "请诊断以下 Kubernetes Pod 故障，用简体中文回答。上下文：{}"
	}
	return "请诊断以下 Kubernetes Pod 故障，所有结论用简体中文输出。上下文：\n" + string(data)
}

func SystemPrompt() string {
	return systemPrompt
}
