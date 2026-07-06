# Kube-AI-Diagnoser

`Kube-AI-Diagnoser` is an intelligent, cloud-native alert deduplication and automated diagnosis service for Kubernetes clusters. By leveraging the Kubernetes `SharedInformer` mechanism, it listens to cluster `Warning` events in real-time, automatically harvests relevant runtime contexts (such as container logs and status), orchestrates diagnosis using Large Language Models (LLMs), and dispatches structured diagnostic results to instant messaging platforms (e.g., Feishu/Lark).

---

## 🚀 Key Features

- **Real-time Event Watcher**: Low-overhead event streaming via the Kubernetes Go SDK's `SharedInformer` API.
- **Sliding-Window Deduplication**: A robust dedup engine with sliding-windows and cooldown periods to prevent alert fatigue, filtering out over **80% of repetitive warnings**.
- **Context Harvester**: Automatically grabs the last 100 lines of container logs, current pod status (`ContainerStatus`), and related events immediately when an anomaly is detected.
- **LLM Orchestration**: Directs LLMs (e.g., DeepSeek) via strict JSON Schema prompts to perform root-cause analysis and formulate mitigation steps.
- **Instant Messaging Dispatcher**: Sends interactive flow payloads to Lark/Feishu webhooks for SRE remediation.
- **High Availability & Fallback**: Fail-safe template-based diagnostic degradation in case of LLM API timeouts or parsing exceptions.

---

## 🛠️ System Architecture

```
      Kubernetes Warning Events
                 │
                 ▼
  [ Event Watcher ] (SharedInformer Stream)
                 │
                 ▼
  [ Dedup Engine ] (Sliding-Window & Cooldown Filter)
                 │
                 ▼
 [ Context Harvester ] (Automated Logs & Status Collector)
                 │
                 ▼
  [ AI Orchestrator ] (Prompt Guiding & JSON Output Schema)
                 │
                 ▼
 [ Feishu Dispatcher ] (Structured Remediation Payload)
```

---

## 📦 Getting Started

### Prerequisites

- Go 1.22+
- A running Kubernetes cluster (Kind, Minikube, or a managed remote cluster)
- LLM API Key (OpenRouter, DeepSeek, or any OpenAI-compatible endpoint)
- Lark/Feishu Webhook URL (configured with flow automation)

### Local Run

```bash
# 1. Export necessary secrets
export AI_API_KEY="sk-or-..."
export FEISHU_WEBHOOK_URL="https://open.feishu.cn/open-apis/bot/v2/hook/..."

# 2. Start the diagnoser locally
go run ./cmd/diagnoser -config config.example.yaml
```

### Build & Push to Registry

```bash
# Build Linux binary & build Docker image
make docker IMAGE=your-registry/kube-ai-diagnoser/diagnoser:v1.0.0
docker push your-registry/kube-ai-diagnoser/diagnoser:v1.0.0
```

### Deployment to Kubernetes

```bash
# 1. Edit the secret template with your API keys
vi deploy/secret.example.yaml

# 2. Deploy manifests to the cluster
kubectl apply -f deploy/secret.example.yaml
kubectl apply -f deploy/rbac.yaml
kubectl apply -f deploy/configmap.yaml
kubectl apply -f deploy/deployment.yaml
```

---

## 🔒 Security & SRE Best Practices

- **Role-Based Access Control (RBAC)**: Configured with minimal read-only permissions for Pods and Events, preventing privilege escalation.
- **Rootless Containers**: Dockerfile is set up to run under a non-root, restricted user ID (`nobody`).
- **Resource Constraints**: Built-in CPU/Memory request and limit settings in K8s manifests prevent OOM propagation on the host node.
